package relatorios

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

// Handlers expõe o catálogo, histórico e exportação de relatórios.
type Handlers struct {
	engine *Engine
	logger *slog.Logger
}

// NewHandlers cria os handlers.
func NewHandlers(engine *Engine, logger *slog.Logger) *Handlers {
	return &Handlers{engine: engine, logger: logger}
}

// RegisterRoutes monta as rotas de /relatorios para usuários autenticados.
func (h *Handlers) RegisterRoutes(r chi.Router) {
	r.Route("/relatorios", func(r chi.Router) {
		r.Get("/", h.Catalogo)
		r.Get("/historico", h.Historico)
		r.Post("/{chave}/gerar", h.Gerar)
	})
}

// GerarRequest é o corpo do POST /relatorios/{chave}/gerar.
type GerarRequest struct {
	Formato    string            `json:"formato" validate:"omitempty,oneof=csv json"`
	Parametros map[string]string `json:"parametros"`
}

// Catalogo — GET /relatorios
func (h *Handlers) Catalogo(w http.ResponseWriter, r *http.Request) {
	httputil.WriteOK(w, h.engine.Catalogo())
}

// Historico — GET /relatorios/historico
func (h *Handlers) Historico(w http.ResponseWriter, r *http.Request) {
	out, err := h.engine.Historico(r.Context())
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	httputil.WriteOK(w, out)
}

// Gerar — POST /relatorios/{chave}/gerar
func (h *Handlers) Gerar(w http.ResponseWriter, r *http.Request) {
	var req GerarRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	var ator *uuid.UUID
	if id, ok := auth.IdentityFromContext(r.Context()); ok && id.UserID != uuid.Nil {
		ator = &id.UserID
	}
	res, err := h.engine.Gerar(r.Context(), chi.URLParam(r, "chave"), req.Formato, req.Parametros, ator)
	switch {
	case errors.Is(err, ErrNaoEncontrado):
		httputil.WriteError(w, r, h.logger, apperrors.NotFound(err.Error()))
	case errors.Is(err, ErrFormatoInvalido):
		httputil.WriteError(w, r, h.logger, apperrors.Validation(err.Error()))
	case err != nil:
		httputil.WriteError(w, r, h.logger, err)
	default:
		w.Header().Set("Content-Type", res.ContentType)
		w.Header().Set("Content-Disposition", `attachment; filename="`+res.Filename+`"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(res.Dados)
	}
}
