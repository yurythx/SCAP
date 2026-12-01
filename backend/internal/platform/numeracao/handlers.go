package numeracao

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

// Handlers expõe a configuração das séries à tela de Configuração.
type Handlers struct {
	store  *Store
	logger *slog.Logger
}

// NewHandlers cria os handlers.
func NewHandlers(store *Store, logger *slog.Logger) *Handlers {
	return &Handlers{store: store, logger: logger}
}

// RegisterRoutes monta GET /numeracao/series e PUT /numeracao/series/{serie}
// (numeracao:manage).
func (h *Handlers) RegisterRoutes(r chi.Router) {
	gerir := auth.RequirePermission(h.logger, auth.PermNumeracaoManage)
	r.With(gerir).Get("/numeracao/series", h.Listar)
	r.With(gerir).Put("/numeracao/series/{serie}", h.Salvar)
}

// Listar — GET /numeracao/series
func (h *Handlers) Listar(w http.ResponseWriter, r *http.Request) {
	lista, err := h.store.Listar(r.Context())
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	httputil.WriteOK(w, lista)
}

// SalvarSerie é o corpo do PUT.
type SalvarSerie struct {
	Escopo  string `json:"escopo"`
	Formato string `json:"formato"`
	Anual   bool   `json:"anual"`
}

// Salvar — PUT /numeracao/series/{serie}
func (h *Handlers) Salvar(w http.ResponseWriter, r *http.Request) {
	var in SalvarSerie
	if err := httputil.DecodeJSON(w, r, &in); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	var ator *uuid.UUID
	if id, ok := auth.IdentityFromContext(r.Context()); ok && id.UserID != uuid.Nil {
		ator = &id.UserID
	}
	s, err := h.store.Salvar(r.Context(), Serie{Serie: chi.URLParam(r, "serie"), Escopo: in.Escopo, Formato: in.Formato, Anual: in.Anual}, ator)
	var invalida *Invalida
	switch {
	case errors.As(err, &invalida):
		httputil.WriteError(w, r, h.logger, apperrors.Validation(invalida.Motivo))
	case errors.Is(err, ErrSerieDesconhecida):
		httputil.WriteError(w, r, h.logger, apperrors.NotFound("série de numeração desconhecida"))
	case err != nil:
		httputil.WriteError(w, r, h.logger, err)
	default:
		httputil.WriteOK(w, s)
	}
}
