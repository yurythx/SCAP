// Package transport expõe o cadastro de pessoas via HTTP.
package transport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/pessoas/application"
	"github.com/yurythx/scap/internal/modules/pessoas/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

// Permissões do cadastro (globais, fora de ScopedPermissions: a pessoa é
// do órgão, não de uma unidade).
const (
	PermRead   auth.Permission = "pessoas:read"
	PermManage auth.Permission = "pessoas:manage"
)

// PessoaRequest é o corpo do cadastro e da alteração (na alteração, o
// tipo e o documento são ignorados).
type PessoaRequest struct {
	Tipo          string            `json:"tipo" validate:"max=20"`
	DocumentoTipo string            `json:"documento_tipo" validate:"max=20"`
	Documento     string            `json:"documento" validate:"max=40"`
	Nome          string            `json:"nome" validate:"max=160"`
	NomeSocial    string            `json:"nome_social" validate:"max=160"`
	NomeFantasia  string            `json:"nome_fantasia" validate:"max=160"`
	Nascimento    *string           `json:"nascimento" validate:"omitempty,max=10"`
	Email         string            `json:"email" validate:"max=200"`
	Telefone      string            `json:"telefone" validate:"max=20"`
	Enderecos     []domain.Endereco `json:"enderecos" validate:"max=5"`
}

func (r PessoaRequest) dados() domain.Dados {
	return domain.Dados{Tipo: r.Tipo, DocumentoTipo: r.DocumentoTipo, Documento: r.Documento, Nome: r.Nome,
		NomeSocial: r.NomeSocial, NomeFantasia: r.NomeFantasia, Nascimento: r.Nascimento, Email: r.Email,
		Telefone: r.Telefone, Enderecos: r.Enderecos}
}

// Handlers agrupa os handlers HTTP.
type Handlers struct {
	service     *application.Service
	logger      *slog.Logger
	maxPageSize int
}

// NewHandlers cria os handlers.
func NewHandlers(service *application.Service, logger *slog.Logger) *Handlers {
	return &Handlers{service: service, logger: logger, maxPageSize: 100}
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

// completo: o documento inteiro só para quem gere o cadastro (LGPD).
func completo(r *http.Request) bool {
	id, ok := auth.IdentityFromContext(r.Context())
	return ok && auth.HasPermission(id, PermManage)
}

// Buscar — GET /pessoas?q=&papel=&page=&page_size=
func (h *Handlers) Buscar(w http.ResponseWriter, r *http.Request) {
	p := httputil.Page(r, h.maxPageSize)
	f := domain.Filtro{Texto: r.URL.Query().Get("q"), Papel: r.URL.Query().Get("papel")}
	lista, total, err := h.service.Buscar(r.Context(), f, p, completo(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, lista, p, total)
}

// Encontrar — GET /pessoas/documento?tipo=cpf&numero=... (encontrar antes
// de criar: 404 quando não há).
func (h *Handlers) Encontrar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, err := h.service.Encontrar(r.Context(), q.Get("tipo"), q.Get("numero"), completo(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, p)
}

// Obter — GET /pessoas/{id}
func (h *Handlers) Obter(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, apperrors.BadRequest("ID inválido"))
		return
	}
	p, err := h.service.Obter(r.Context(), id, completo(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, p)
}

// Cadastrar — POST /pessoas (pessoas:manage)
func (h *Handlers) Cadastrar(w http.ResponseWriter, r *http.Request) {
	var req PessoaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	p, err := h.service.Cadastrar(r.Context(), req.dados())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, p)
}

// Alterar — PUT /pessoas/{id} (pessoas:manage)
func (h *Handlers) Alterar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, apperrors.BadRequest("ID inválido"))
		return
	}
	var req PessoaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	p, err := h.service.Alterar(r.Context(), id, req.dados())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, p)
}
