package documentos

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

// Handlers expõe modelos, emissão, assinatura e verificação pública.
type Handlers struct {
	store  *Store
	logger *slog.Logger
}

// NewHandlers cria os handlers.
func NewHandlers(store *Store, logger *slog.Logger) *Handlers {
	return &Handlers{store: store, logger: logger}
}

// RegisterRoutes monta as rotas autenticadas de /documentos.
func (h *Handlers) RegisterRoutes(r chi.Router) {
	gerir := auth.RequirePermission(h.logger, auth.PermParametrosManage)
	r.Route("/documentos", func(r chi.Router) {
		r.Get("/modelos", h.ListarModelos)
		r.With(gerir).Put("/modelos/{codigo}", h.SalvarModelo)
		r.Post("/emitir", h.Emitir)
		r.Get("/{id}", h.Obter)
		r.Post("/{id}/assinar", h.Assinar)
	})
}

// RegisterPublicRoutes monta a verificação pública de autenticidade.
func (h *Handlers) RegisterPublicRoutes(r chi.Router) {
	r.Get("/documentos/verificar/{codigo}", h.VerificarPublico)
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNaoEncontrado):
		httputil.WriteError(w, r, h.logger, apperrors.NotFound(err.Error()))
	case errors.Is(err, ErrInvalido):
		httputil.WriteError(w, r, h.logger, apperrors.Validation(strings.TrimPrefix(err.Error(), ErrInvalido.Error()+": ")))
	case errors.Is(err, ErrConflito):
		httputil.WriteError(w, r, h.logger, apperrors.Conflict(err.Error()))
	default:
		httputil.WriteError(w, r, h.logger, err)
	}
}

// SalvarModeloRequest é o corpo do PUT /documentos/modelos/{codigo}.
type SalvarModeloRequest struct {
	Nome           string `json:"nome" validate:"required,max=160"`
	Tipo           string `json:"tipo" validate:"required,oneof=oficio memorando portaria despacho termo declaracao outro"`
	SerieNumeracao string `json:"serie_numeracao" validate:"max=60"`
	TemplateCorpo  string `json:"template_corpo" validate:"required"`
	Ativo          *bool  `json:"ativo"`
}

// EmitirRequest é o corpo do POST /documentos/emitir.
type EmitirRequest struct {
	ModeloCodigo string            `json:"modelo_codigo" validate:"max=60"`
	Tipo         string            `json:"tipo" validate:"omitempty,oneof=oficio memorando portaria despacho termo declaracao outro"`
	Numero       string            `json:"numero" validate:"max=40"`
	Exercicio    int               `json:"exercicio"`
	EntidadeID   *uuid.UUID        `json:"entidade_id"`
	UnidadeID    *uuid.UUID        `json:"unidade_id"`
	Titulo       string            `json:"titulo" validate:"required,max=200"`
	Corpo        string            `json:"corpo"`
	Variaveis    map[string]string `json:"variaveis"`
}

// AssinarRequest é o corpo do POST /documentos/{id}/assinar.
type AssinarRequest struct {
	Tipo        string `json:"tipo" validate:"required,oneof=eletronica icp_brasil_a1 icp_brasil_a3"`
	Titular     string `json:"titular" validate:"required,max=160"`
	Certificado string `json:"certificado" validate:"max=200"`
}

func (h *Handlers) ListarModelos(w http.ResponseWriter, r *http.Request) {
	out, err := h.store.ListarModelos(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) SalvarModelo(w http.ResponseWriter, r *http.Request) {
	var req SalvarModeloRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	ativo := true
	if req.Ativo != nil {
		ativo = *req.Ativo
	}
	out, err := h.store.SalvarModelo(r.Context(), Modelo{
		Codigo:         chi.URLParam(r, "codigo"),
		Nome:           req.Nome,
		Tipo:           req.Tipo,
		SerieNumeracao: req.SerieNumeracao,
		TemplateCorpo:  req.TemplateCorpo,
		Ativo:          ativo,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) Emitir(w http.ResponseWriter, r *http.Request) {
	var req EmitirRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	var ator *uuid.UUID
	if id, ok := auth.IdentityFromContext(r.Context()); ok && id.UserID != uuid.Nil {
		ator = &id.UserID
	}
	out, err := h.store.Emitir(r.Context(), EmitirPedido{
		ModeloCodigo: req.ModeloCodigo,
		Tipo:         req.Tipo,
		Numero:       req.Numero,
		Exercicio:    req.Exercicio,
		EntidadeID:   req.EntidadeID,
		UnidadeID:    req.UnidadeID,
		Titulo:       req.Titulo,
		Corpo:        req.Corpo,
		Variaveis:    req.Variaveis,
		EmitidoPor:   ator,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) Obter(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.Obter(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) Assinar(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	var req AssinarRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.RegistrarAssinatura(r.Context(), id, req.Tipo, req.Titular, req.Certificado)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) VerificarPublico(w http.ResponseWriter, r *http.Request) {
	out, err := h.store.VerificarPublico(r.Context(), chi.URLParam(r, "codigo"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}
