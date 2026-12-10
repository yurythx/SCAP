package fluxo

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

// Handlers expõe configuração de fluxos, delegações e consulta de instâncias.
type Handlers struct {
	store  *Store
	logger *slog.Logger
}

// NewHandlers cria os handlers.
func NewHandlers(store *Store, logger *slog.Logger) *Handlers {
	return &Handlers{store: store, logger: logger}
}

// RegisterRoutes monta as rotas de /fluxos.
func (h *Handlers) RegisterRoutes(r chi.Router) {
	gerir := auth.RequirePermission(h.logger, auth.PermParametrosManage)
	r.Route("/fluxos", func(r chi.Router) {
		r.Get("/definicoes", h.ListarDefinicoes)
		r.With(gerir).Put("/definicoes/{tipo}", h.SalvarDefinicao)
		r.Get("/delegacoes", h.ListarDelegacoes)
		r.Post("/delegacoes", h.CriarDelegacao)
		r.Get("/instancias/{id}", h.ObterInstancia)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNaoEncontrado):
		httputil.WriteError(w, r, h.logger, apperrors.NotFound(err.Error()))
	case errors.Is(err, ErrNaoAutorizado):
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden(err.Error()))
	case errors.Is(err, ErrInvalido), errors.Is(err, ErrEncerrado):
		httputil.WriteError(w, r, h.logger, apperrors.Validation(strings.TrimPrefix(err.Error(), ErrInvalido.Error()+": ")))
	default:
		httputil.WriteError(w, r, h.logger, err)
	}
}

// ListarDefinicoes — GET /fluxos/definicoes
func (h *Handlers) ListarDefinicoes(w http.ResponseWriter, r *http.Request) {
	out, err := h.store.ListarDefinicoes(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// SalvarDefinicaoRequest é o corpo do PUT /fluxos/definicoes/{tipo}.
type SalvarDefinicaoRequest struct {
	Nome      string  `json:"nome" validate:"required,max=160"`
	Descricao string  `json:"descricao" validate:"max=500"`
	Ativo     *bool   `json:"ativo"`
	Etapas    []Etapa `json:"etapas" validate:"required,min=1,max=20"`
}

// SalvarDefinicao — PUT /fluxos/definicoes/{tipo} (parametros:manage)
func (h *Handlers) SalvarDefinicao(w http.ResponseWriter, r *http.Request) {
	var req SalvarDefinicaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	ativo := true
	if req.Ativo != nil {
		ativo = *req.Ativo
	}
	out, err := h.store.SalvarDefinicao(r.Context(), Definicao{
		Tipo:      chi.URLParam(r, "tipo"),
		Nome:      req.Nome,
		Descricao: req.Descricao,
		Ativo:     ativo,
		Etapas:    req.Etapas,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// ListarDelegacoes — GET /fluxos/delegacoes
func (h *Handlers) ListarDelegacoes(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, r, h.logger, apperrors.Unauthorized("não autenticado"))
		return
	}
	out, err := h.store.ListarDelegacoes(r.Context(), id.UserID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// CriarDelegacaoRequest é o corpo do POST /fluxos/delegacoes.
type CriarDelegacaoRequest struct {
	DelegadoID uuid.UUID `json:"delegado_id" validate:"required"`
	Tipo       string    `json:"tipo" validate:"max=60"`
	Inicio     string    `json:"inicio" validate:"required,len=10"`
	Fim        string    `json:"fim" validate:"required,len=10"`
}

// CriarDelegacao — POST /fluxos/delegacoes
func (h *Handlers) CriarDelegacao(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, r, h.logger, apperrors.Unauthorized("não autenticado"))
		return
	}
	var req CriarDelegacaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.CriarDelegacao(r.Context(), Delegacao{
		DeleganteID: id.UserID,
		DelegadoID:  req.DelegadoID,
		Tipo:        req.Tipo,
		Inicio:      req.Inicio,
		Fim:         req.Fim,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

// ObterInstancia — GET /fluxos/instancias/{id}
func (h *Handlers) ObterInstancia(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, r, h.logger, apperrors.Unauthorized("não autenticado"))
		return
	}
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		httputil.WriteError(w, r, h.logger, err)
		return
	}
	out, err := h.store.ObterInstancia(r.Context(), h.store.pool, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	podeVer := auth.HasPermission(actor, auth.PermParametrosManage) || out.SolicitanteID == actor.UserID
	if !podeVer {
		for _, d := range out.Decisoes {
			if d.DecididoPorID == actor.UserID || (d.AprovadorEsperadoID != nil && *d.AprovadorEsperadoID == actor.UserID) {
				podeVer = true
				break
			}
		}
	}
	if !podeVer {
		h.fail(w, r, ErrNaoAutorizado)
		return
	}
	httputil.WriteOK(w, out)
}
