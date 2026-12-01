package parametros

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

// Handlers expõe os parâmetros à tela Configuração > Parâmetros.
type Handlers struct {
	store  *Store
	logger *slog.Logger
}

// NewHandlers cria os handlers.
func NewHandlers(store *Store, logger *slog.Logger) *Handlers {
	return &Handlers{store: store, logger: logger}
}

// RegisterRoutes monta GET /parametros e PUT /parametros/{chave}
// (parametros:manage).
func (h *Handlers) RegisterRoutes(r chi.Router) {
	gerir := auth.RequirePermission(h.logger, auth.PermParametrosManage)
	r.With(gerir).Get("/parametros", h.Listar)
	r.With(gerir).Put("/parametros/{chave}", h.Salvar)
}

// Listar — GET /parametros
func (h *Handlers) Listar(w http.ResponseWriter, r *http.Request) {
	lista, err := h.store.Listar(r.Context())
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	httputil.WriteOK(w, lista)
}

// SalvarParametro é o corpo do PUT: valor nulo volta ao padrão.
type SalvarParametro struct {
	Valor *int `json:"valor"`
}

// Salvar — PUT /parametros/{chave}
func (h *Handlers) Salvar(w http.ResponseWriter, r *http.Request) {
	var in SalvarParametro
	if err := httputil.DecodeJSON(w, r, &in); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	var ator *uuid.UUID
	if id, ok := auth.IdentityFromContext(r.Context()); ok && id.UserID != uuid.Nil {
		ator = &id.UserID
	}
	p, err := h.store.Salvar(r.Context(), chi.URLParam(r, "chave"), in.Valor, ator)
	switch {
	case errors.Is(err, ErrForaDaFaixa):
		httputil.WriteError(w, r, h.logger, apperrors.Validation(strings.TrimPrefix(err.Error(), ErrForaDaFaixa.Error()+": ")))
	case errors.Is(err, ErrDesconhecido):
		httputil.WriteError(w, r, h.logger, apperrors.NotFound("parâmetro desconhecido"))
	case err != nil:
		httputil.WriteError(w, r, h.logger, err)
	default:
		httputil.WriteOK(w, p)
	}
}
