package calendario

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/fuso"
	"github.com/yurythx/scap/pkg/httputil"
)

// Handlers expõe o calendário único à tela Configuração > Feriados.
type Handlers struct {
	store  *Store
	logger *slog.Logger
	agora  func() int // ano corrente, no fuso da instalação
}

// NewHandlers cria os handlers.
func NewHandlers(store *Store, logger *slog.Logger) *Handlers {
	return &Handlers{store: store, logger: logger, agora: func() int { return fuso.Hoje(time.Now()).Year() }}
}

// RegisterRoutes monta GET /feriados?ano= (qualquer sessão: o calendário
// vale para todos) e POST e DELETE (feriados:manage).
func (h *Handlers) RegisterRoutes(r chi.Router) {
	gerir := auth.RequirePermission(h.logger, auth.PermFeriadosManage)
	r.Get("/feriados", h.Ano)
	r.With(gerir).Post("/feriados", h.Criar)
	r.With(gerir).Delete("/feriados/{id}", h.Excluir)
}

// Ano — GET /feriados?ano=2026 (sem ano, o corrente).
func (h *Handlers) Ano(w http.ResponseWriter, r *http.Request) {
	ano := h.agora()
	if s := r.URL.Query().Get("ano"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1900 || n > 2200 {
			httputil.WriteError(w, r, h.logger, apperrors.BadRequest("ano inválido"))
			return
		}
		ano = n
	}
	lista, err := h.store.Ano(r.Context(), ano)
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	httputil.WriteOK(w, lista)
}

// Criar — POST /feriados
func (h *Handlers) Criar(w http.ResponseWriter, r *http.Request) {
	var in Novo
	if err := httputil.DecodeJSON(w, r, &in); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	it, err := h.store.Criar(r.Context(), in)
	if err != nil {
		httputil.WriteError(w, r, h.logger, mapear(err))
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, it, nil)
}

// Excluir — DELETE /feriados/{id}
func (h *Handlers) Excluir(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteError(w, r, h.logger, apperrors.BadRequest("id inválido"))
		return
	}
	if err := h.store.Excluir(r.Context(), id); err != nil {
		httputil.WriteError(w, r, h.logger, mapear(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func mapear(err error) error {
	switch {
	case errors.Is(err, ErrInvalido):
		return apperrors.Validation(strings.TrimPrefix(err.Error(), ErrInvalido.Error()+": "))
	case errors.Is(err, ErrRepetido):
		return apperrors.Conflict("já há feriado nesta data para o mesmo alcance")
	case errors.Is(err, ErrNaoEncontrado):
		return apperrors.NotFound("feriado não encontrado")
	}
	return err
}
