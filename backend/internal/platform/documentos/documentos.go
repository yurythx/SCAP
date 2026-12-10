// Package documentos implementa o serviço de documento eletrônico da
// plataforma (entrega 0.6): modelos configuráveis por órgão, renderização
// com variáveis, integridade por SHA-256, assinatura eletrônica/ICP-Brasil
// e verificação pública de autenticidade.
package documentos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/database"
)

const (
	StatusEmitido  = "emitido"
	StatusAssinado = "assinado"
	StatusRevogado = "revogado"

	AssinaturaEletronica  = "eletronica"
	AssinaturaICPBrasilA1 = "icp_brasil_a1"
	AssinaturaICPBrasilA3 = "icp_brasil_a3"
)

var (
	ErrNaoEncontrado = errors.New("documentos: registro não encontrado")
	ErrInvalido      = errors.New("documentos: dados inválidos")
	// ErrConflito: o documento já foi assinado ou revogado; a assinatura
	// registrada não pode ser sobrescrita.
	ErrConflito = errors.New("documentos: documento já assinado ou revogado")
	codigoRe    = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,60}$`)
)

// Modelo é um template configurável de documento oficial.
type Modelo struct {
	ID             uuid.UUID `json:"id"`
	Codigo         string    `json:"codigo"`
	Nome           string    `json:"nome"`
	Tipo           string    `json:"tipo"`
	SerieNumeracao string    `json:"serie_numeracao"`
	TemplateCorpo  string    `json:"template_corpo"`
	Ativo          bool      `json:"ativo"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Documento é um documento oficial emitido pela plataforma.
type Documento struct {
	ID                    uuid.UUID  `json:"id"`
	ModeloID              *uuid.UUID `json:"modelo_id,omitempty"`
	Tipo                  string     `json:"tipo"`
	Numero                string     `json:"numero"`
	Exercicio             int        `json:"exercicio"`
	EntidadeID            *uuid.UUID `json:"entidade_id,omitempty"`
	UnidadeID             *uuid.UUID `json:"unidade_id,omitempty"`
	Titulo                string     `json:"titulo"`
	CorpoRenderizado      string     `json:"corpo_renderizado"`
	HashSHA256            string     `json:"hash_sha256"`
	CodigoVerificacao     string     `json:"codigo_verificacao"`
	Status                string     `json:"status"`
	AssinaturaTipo        string     `json:"assinatura_tipo,omitempty"`
	AssinaturaTitular     string     `json:"assinatura_titular,omitempty"`
	AssinaturaCertificado string     `json:"assinatura_certificado,omitempty"`
	AssinadoEm            *time.Time `json:"assinado_em,omitempty"`
	EmitidoPor            *uuid.UUID `json:"emitido_por,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// VerificacaoPublica expõe apenas os metadados de autenticidade (sem corpo privado).
type VerificacaoPublica struct {
	CodigoVerificacao     string     `json:"codigo_verificacao"`
	Tipo                  string     `json:"tipo"`
	Numero                string     `json:"numero"`
	Exercicio             int        `json:"exercicio"`
	Titulo                string     `json:"titulo"`
	HashSHA256            string     `json:"hash_sha256"`
	Status                string     `json:"status"`
	AssinaturaTipo        string     `json:"assinatura_tipo,omitempty"`
	AssinaturaTitular     string     `json:"assinatura_titular,omitempty"`
	AssinaturaCertificado string     `json:"assinatura_certificado,omitempty"`
	AssinadoEm            *time.Time `json:"assinado_em,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
}

// EmitirPedido solicita a emissão de um documento oficial.
type EmitirPedido struct {
	ModeloCodigo string
	Tipo         string
	Numero       string
	Exercicio    int
	EntidadeID   *uuid.UUID
	UnidadeID    *uuid.UUID
	Titulo       string
	Corpo        string
	Variaveis    map[string]string
	EmitidoPor   *uuid.UUID
}

// Store gerencia modelos e documentos emitidos.
type Store struct {
	db database.DBTX // o pool, em produção
}

// NewStore cria o serviço.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{db: pool} }

func tipoValido(t string) bool {
	switch t {
	case "oficio", "memorando", "portaria", "despacho", "termo", "declaracao", "outro":
		return true
	default:
		return false
	}
}

func assinaturaTipoValido(t string) bool {
	switch t {
	case AssinaturaEletronica, AssinaturaICPBrasilA1, AssinaturaICPBrasilA3:
		return true
	default:
		return false
	}
}

func renderizar(tmpl string, vars map[string]string) string {
	out := tmpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

// SalvarModelo cria ou atualiza um modelo de documento.
func (s *Store) SalvarModelo(ctx context.Context, m Modelo) (Modelo, error) {
	m.Codigo = strings.TrimSpace(m.Codigo)
	m.Nome = strings.TrimSpace(m.Nome)
	if !codigoRe.MatchString(m.Codigo) || m.Nome == "" || !tipoValido(m.Tipo) || strings.TrimSpace(m.TemplateCorpo) == "" {
		return Modelo{}, fmt.Errorf("%w: código, nome, tipo ou template inválidos", ErrInvalido)
	}
	var out Modelo
	err := s.db.QueryRow(ctx, `
		INSERT INTO public.documento_modelos (codigo, nome, tipo, serie_numeracao, template_corpo, ativo)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (cliente_id, codigo) DO UPDATE SET
			nome = EXCLUDED.nome,
			tipo = EXCLUDED.tipo,
			serie_numeracao = EXCLUDED.serie_numeracao,
			template_corpo = EXCLUDED.template_corpo,
			ativo = EXCLUDED.ativo,
			updated_at = now()
		RETURNING id, codigo, nome, tipo, serie_numeracao, template_corpo, ativo, created_at, updated_at`,
		m.Codigo, m.Nome, m.Tipo, strings.TrimSpace(m.SerieNumeracao), m.TemplateCorpo, m.Ativo).
		Scan(&out.ID, &out.Codigo, &out.Nome, &out.Tipo, &out.SerieNumeracao, &out.TemplateCorpo, &out.Ativo, &out.CreatedAt, &out.UpdatedAt)
	return out, err
}

// ListarModelos lista todos os modelos do cliente.
func (s *Store) ListarModelos(ctx context.Context) ([]Modelo, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, codigo, nome, tipo, serie_numeracao, template_corpo, ativo, created_at, updated_at
		FROM public.documento_modelos ORDER BY codigo`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Modelo{}
	for rows.Next() {
		var m Modelo
		if err := rows.Scan(&m.ID, &m.Codigo, &m.Nome, &m.Tipo, &m.SerieNumeracao, &m.TemplateCorpo, &m.Ativo, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Emitir gera um documento oficial com hash SHA-256 e código de verificação.
func (s *Store) Emitir(ctx context.Context, req EmitirPedido) (Documento, error) {
	return s.EmitirTx(ctx, s.db, req)
}

// EmitirTx gera um documento oficial dentro de uma transação já aberta.
func (s *Store) EmitirTx(ctx context.Context, db database.DBTX, req EmitirPedido) (Documento, error) {
	var modeloID *uuid.UUID
	tipo := strings.TrimSpace(req.Tipo)
	corpo := req.Corpo
	if mc := strings.TrimSpace(req.ModeloCodigo); mc != "" {
		var mid uuid.UUID
		var mTipo, mCorpo string
		err := db.QueryRow(ctx, `SELECT id, tipo, template_corpo FROM public.documento_modelos WHERE codigo = $1 AND ativo`, mc).
			Scan(&mid, &mTipo, &mCorpo)
		if database.IsNoRows(err) {
			return Documento{}, ErrNaoEncontrado
		}
		if err != nil {
			return Documento{}, err
		}
		modeloID = &mid
		if tipo == "" {
			tipo = mTipo
		}
		if strings.TrimSpace(corpo) == "" {
			corpo = mCorpo
		}
	}
	if !tipoValido(tipo) || strings.TrimSpace(req.Titulo) == "" || strings.TrimSpace(corpo) == "" {
		return Documento{}, fmt.Errorf("%w: tipo, título e corpo são obrigatórios", ErrInvalido)
	}
	ex := req.Exercicio
	if ex <= 0 {
		ex = time.Now().Year()
	}
	render := renderizar(corpo, req.Variaveis)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d|%s|%s", tipo, req.Numero, ex, req.Titulo, render)))
	hashHex := hex.EncodeToString(sum[:])
	codVerif := strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:12])

	var doc Documento
	err := db.QueryRow(ctx, `
		INSERT INTO public.documentos_emitidos
			(modelo_id, tipo, numero, exercicio, entidade_id, unidade_id, titulo, corpo_renderizado, hash_sha256, codigo_verificacao, status, emitido_por)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING id, modelo_id, tipo, numero, exercicio, entidade_id, unidade_id, titulo, corpo_renderizado, hash_sha256, codigo_verificacao,
		          status, assinatura_tipo, assinatura_titular, assinatura_certificado, assinado_em, emitido_por, created_at, updated_at`,
		modeloID, tipo, strings.TrimSpace(req.Numero), ex, req.EntidadeID, req.UnidadeID,
		strings.TrimSpace(req.Titulo), render, hashHex, codVerif, StatusEmitido, req.EmitidoPor).
		Scan(&doc.ID, &doc.ModeloID, &doc.Tipo, &doc.Numero, &doc.Exercicio, &doc.EntidadeID, &doc.UnidadeID,
			&doc.Titulo, &doc.CorpoRenderizado, &doc.HashSHA256, &doc.CodigoVerificacao,
			&doc.Status, &doc.AssinaturaTipo, &doc.AssinaturaTitular, &doc.AssinaturaCertificado,
			&doc.AssinadoEm, &doc.EmitidoPor, &doc.CreatedAt, &doc.UpdatedAt)
	return doc, err
}

// RegistrarAssinatura assina um documento (eletrônica ou ICP-Brasil A1/A3).
func (s *Store) RegistrarAssinatura(ctx context.Context, id uuid.UUID, tipoAssinatura, titular, certificado string) (Documento, error) {
	if !assinaturaTipoValido(tipoAssinatura) || strings.TrimSpace(titular) == "" {
		return Documento{}, fmt.Errorf("%w: tipo de assinatura e titular obrigatórios", ErrInvalido)
	}
	var doc Documento
	err := s.db.QueryRow(ctx, `
		UPDATE public.documentos_emitidos
		SET status = $2, assinatura_tipo = $3, assinatura_titular = $4, assinatura_certificado = $5, assinado_em = now(), updated_at = now()
		WHERE id = $1 AND status = $6
		RETURNING id, modelo_id, tipo, numero, exercicio, entidade_id, unidade_id, titulo, corpo_renderizado, hash_sha256, codigo_verificacao,
		          status, assinatura_tipo, assinatura_titular, assinatura_certificado, assinado_em, emitido_por, created_at, updated_at`,
		id, StatusAssinado, tipoAssinatura, strings.TrimSpace(titular), strings.TrimSpace(certificado), StatusEmitido).
		Scan(&doc.ID, &doc.ModeloID, &doc.Tipo, &doc.Numero, &doc.Exercicio, &doc.EntidadeID, &doc.UnidadeID,
			&doc.Titulo, &doc.CorpoRenderizado, &doc.HashSHA256, &doc.CodigoVerificacao,
			&doc.Status, &doc.AssinaturaTipo, &doc.AssinaturaTitular, &doc.AssinaturaCertificado,
			&doc.AssinadoEm, &doc.EmitidoPor, &doc.CreatedAt, &doc.UpdatedAt)
	if database.IsNoRows(err) {
		// Só assina documento ainda "emitido": diferencia inexistente de
		// já assinado/revogado (a assinatura anterior não é sobrescrita).
		var existe bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.documentos_emitidos WHERE id = $1)`, id).Scan(&existe); err != nil {
			return Documento{}, err
		}
		if existe {
			return Documento{}, ErrConflito
		}
		return Documento{}, ErrNaoEncontrado
	}
	return doc, err
}

// Obter busca um documento pelo ID.
func (s *Store) Obter(ctx context.Context, id uuid.UUID) (Documento, error) {
	var doc Documento
	err := s.db.QueryRow(ctx, `
		SELECT id, modelo_id, tipo, numero, exercicio, entidade_id, unidade_id, titulo, corpo_renderizado, hash_sha256, codigo_verificacao,
		       status, assinatura_tipo, assinatura_titular, assinatura_certificado, assinado_em, emitido_por, created_at, updated_at
		FROM public.documentos_emitidos WHERE id = $1`, id).
		Scan(&doc.ID, &doc.ModeloID, &doc.Tipo, &doc.Numero, &doc.Exercicio, &doc.EntidadeID, &doc.UnidadeID,
			&doc.Titulo, &doc.CorpoRenderizado, &doc.HashSHA256, &doc.CodigoVerificacao,
			&doc.Status, &doc.AssinaturaTipo, &doc.AssinaturaTitular, &doc.AssinaturaCertificado,
			&doc.AssinadoEm, &doc.EmitidoPor, &doc.CreatedAt, &doc.UpdatedAt)
	if database.IsNoRows(err) {
		return Documento{}, ErrNaoEncontrado
	}
	return doc, err
}

// VerificarPublico consulta autenticidade pelo código verificador (sem corpo).
func (s *Store) VerificarPublico(ctx context.Context, codigo string) (VerificacaoPublica, error) {
	var v VerificacaoPublica
	err := s.db.QueryRow(ctx, `
		SELECT codigo_verificacao, tipo, numero, exercicio, titulo, hash_sha256, status,
		       assinatura_tipo, assinatura_titular, assinatura_certificado, assinado_em, created_at
		FROM public.documentos_emitidos
		WHERE codigo_verificacao = $1`, strings.ToUpper(strings.TrimSpace(codigo))).
		Scan(&v.CodigoVerificacao, &v.Tipo, &v.Numero, &v.Exercicio, &v.Titulo, &v.HashSHA256,
			&v.Status, &v.AssinaturaTipo, &v.AssinaturaTitular, &v.AssinaturaCertificado, &v.AssinadoEm, &v.CreatedAt)
	if database.IsNoRows(err) {
		return VerificacaoPublica{}, ErrNaoEncontrado
	}
	return v, err
}
