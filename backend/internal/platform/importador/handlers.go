package importador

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

// Handlers expõe a API do importador genérico de migração (entrega 0.8).
type Handlers struct {
	store  *Store
	logger *slog.Logger
}

// NewHandlers cria os handlers.
func NewHandlers(store *Store, logger *slog.Logger) *Handlers {
	return &Handlers{store: store, logger: logger}
}

// RegisterRoutes monta as rotas de /importador sob parametros:manage.
func (h *Handlers) RegisterRoutes(r chi.Router) {
	gerir := auth.RequirePermission(h.logger, auth.PermParametrosManage)
	r.Route("/importador", func(r chi.Router) {
		r.Use(gerir)
		r.Get("/lotes", h.ListarLotes)
		r.Post("/lotes", h.PrepararLote)
		r.Get("/lotes/{id}", h.ObterLote)
		r.Get("/lotes/{id}/itens", h.ListarItens)
		r.Post("/lotes/{id}/efetivar", h.EfetivarLote)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNaoEncontrado):
		httputil.WriteError(w, r, h.logger, apperrors.NotFound(err.Error()))
	case errors.Is(err, ErrInvalido):
		httputil.WriteError(w, r, h.logger, apperrors.Validation(strings.TrimPrefix(err.Error(), ErrInvalido.Error()+": ")))
	default:
		httputil.WriteError(w, r, h.logger, err)
	}
}

// PrepararLoteRequest é o corpo do POST /importador/lotes.
type PrepararLoteRequest struct {
	Origem          string      `json:"origem" validate:"required,max=80"`
	EntidadeDestino string      `json:"entidade_destino" validate:"required,max=80"`
	Itens           []ItemBruto `json:"itens" validate:"required,min=1,max=5000"`
}

// ListarLotes — GET /importador/lotes
func (h *Handlers) ListarLotes(w http.ResponseWriter, r *http.Request) {
	out, err := h.store.ListarLotes(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// PrepararLote — POST /importador/lotes
func (h *Handlers) PrepararLote(w http.ResponseWriter, r *http.Request) {
	var req PrepararLoteRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	var ator *uuid.UUID
	if id, ok := auth.IdentityFromContext(r.Context()); ok && id.UserID != uuid.Nil {
		ator = &id.UserID
	}
	out, err := h.store.PrepararLote(r.Context(), PrepararPedido{
		Origem:          req.Origem,
		EntidadeDestino: req.EntidadeDestino,
		CriadoPor:       ator,
		Itens:           req.Itens,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

// ObterLote — GET /importador/lotes/{id}
func (h *Handlers) ObterLote(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.ObterLote(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// ListarItens — GET /importador/lotes/{id}/itens?status=
func (h *Handlers) ListarItens(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.ListarItens(r.Context(), id, r.URL.Query().Get("status"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// EfetivarLote — POST /importador/lotes/{id}/efetivar
func (h *Handlers) EfetivarLote(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.EfetivarLote(r.Context(), id, nil)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}
