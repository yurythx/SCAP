package modkit

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/platform/storage"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

// Tipos de conteúdo aceitos por categoria de upload.
var (
	ImageTypes    = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}
	DocumentTypes = []string{
		"application/pdf", "text/plain", "text/csv", "text/markdown",
		"application/msword", "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/vnd.ms-excel", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"application/vnd.ms-powerpoint", "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"application/vnd.oasis.opendocument.text", "application/vnd.oasis.opendocument.spreadsheet",
		"application/zip", "image/png", "image/jpeg", "image/webp", "image/gif",
	}
)

var extPattern = regexp.MustCompile(`^[a-z0-9]{1,8}$`)

// UploadTicket autoriza o navegador a enviar um arquivo DIRETO ao MinIO
// (PUT na URL pré-assinada) — o corpo nunca atravessa a API, o que mantém
// os timeouts curtos do servidor HTTP (anti-Slowloris) compatíveis com
// arquivos grandes.
type UploadTicket struct {
	ObjectKey string            `json:"object_key"`
	UploadURL string            `json:"upload_url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// PrefixoDoCliente põe o cliente da requisição na frente do prefixo do
// módulo: c/<cliente>/<prefixo>. Os objetos de cada cliente ficam numa
// pasta própria, o que permite exportar ou apagar um cliente inteiro e
// mover só os arquivos dele para um silo (ADR 093). Sem cliente no
// contexto (rotina da plataforma), fica o prefixo do módulo.
func PrefixoDoCliente(ctx context.Context, prefix string) string {
	p := strings.Trim(prefix, "/")
	if c, ok := tenancy.Cliente(ctx); ok {
		return "c/" + c.String() + "/" + p
	}
	return p
}

// DoPrefixo informa se a chave é de um objeto do prefixo do módulo para o
// cliente da requisição. Vale também a chave sem cliente: são os objetos
// gravados antes do multicliente, todos do primeiro cliente, ainda
// referenciados no banco (uma capa que não mudou é conferida de novo na
// edição). Essas chaves terminam num uuid aleatório e não se adivinham.
func DoPrefixo(ctx context.Context, key, prefix string) bool {
	if strings.Contains(key, "..") {
		return false
	}
	p := strings.Trim(prefix, "/") + "/"
	return strings.HasPrefix(key, PrefixoDoCliente(ctx, prefix)+"/") || strings.HasPrefix(key, p)
}

// NewUpload gera a chave do objeto (c/<cliente>/prefixo/AAAA/MM/uuid.ext —
// o nome original nunca vira caminho, sem path traversal) e a URL
// pré-assinada.
func NewUpload(ctx context.Context, store storage.Provider, bucket, prefix, filename, contentType string, allowed []string, expiry time.Duration) (UploadTicket, error) {
	contentType = strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if !slices.Contains(allowed, contentType) {
		return UploadTicket{}, apperrors.Validation(fmt.Sprintf("tipo de arquivo não permitido: %q", contentType))
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(filename)), ".")
	if !extPattern.MatchString(ext) {
		ext = "bin"
	}
	now := time.Now().UTC()
	key := fmt.Sprintf("%s/%04d/%02d/%s.%s", PrefixoDoCliente(ctx, prefix), now.Year(), now.Month(), uuid.NewString(), ext)
	url, err := store.PresignedPutURL(ctx, bucket, key, expiry)
	if err != nil {
		return UploadTicket{}, apperrors.DependencyUnavailable("armazenamento indisponível").WithCause(err)
	}
	return UploadTicket{
		ObjectKey: key, UploadURL: url, Method: "PUT",
		Headers: map[string]string{"Content-Type": contentType}, ExpiresAt: now.Add(expiry),
	}, nil
}

// ConfirmUpload confere que o objeto existe, respeita o tamanho máximo e
// o tipo permitido. Um objeto fora da política é removido.
func ConfirmUpload(ctx context.Context, store storage.Provider, bucket, key, expectedPrefix string, maxBytes int64, allowed []string) (storage.ObjectInfo, error) {
	if !DoPrefixo(ctx, key, expectedPrefix) {
		return storage.ObjectInfo{}, apperrors.Validation("chave de objeto inválida para este módulo")
	}
	info, err := store.Stat(ctx, bucket, key)
	if errors.Is(err, storage.ErrObjectNotFound) {
		return storage.ObjectInfo{}, apperrors.Validation("o arquivo ainda não foi enviado")
	}
	if err != nil {
		return storage.ObjectInfo{}, apperrors.DependencyUnavailable("armazenamento indisponível").WithCause(err)
	}
	ct := strings.ToLower(strings.SplitN(info.ContentType, ";", 2)[0])
	if info.Size > maxBytes || info.Size == 0 || !slices.Contains(allowed, ct) {
		_ = store.Delete(ctx, bucket, key)
		return storage.ObjectInfo{}, apperrors.Validation(fmt.Sprintf("arquivo recusado (tamanho máximo %d MB, tipos permitidos)", maxBytes/1024/1024))
	}
	return info, nil
}
