package transport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/patrimonio/application"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "patrimonio:read"
	PermManage auth.Permission = "patrimonio:manage"
)

type Handlers struct {
	svc    *application.Service
	logger *slog.Logger
}

func NewHandlers(svc *application.Service, logger *slog.Logger) *Handlers {
	return &Handlers{svc: svc, logger: logger}
}

func RegisterRoutes(r chi.Router, h *Handlers, logger *slog.Logger) {
	ler := auth.RequirePermission(logger, PermRead)
	gerir := auth.RequirePermission(logger, PermManage)
	r.Route("/patrimonio", func(r chi.Router) {
		r.With(ler).Get("/bens", h.ListBens)
		r.With(gerir).Post("/bens", h.TombarBem)
		r.With(ler).Get("/bens/{id}", h.GetBem)
		r.With(ler).Get("/movimentacoes", h.ListMovimentacoes)
		r.With(gerir).Post("/movimentacoes", h.RegistrarMovimentacao)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

type BemRequest struct {
	EntidadeID           uuid.UUID  `json:"entidade_id" validate:"required"`
	UnidadeID            *uuid.UUID `json:"unidade_id"`
	ResponsavelPessoaID  *uuid.UUID `json:"responsavel_pessoa_id"`
	Tombamento           string     `json:"tombamento" validate:"required,max=40"`
	Descricao            string     `json:"descricao" validate:"required,max=240"`
	Categoria            string     `json:"categoria" validate:"max=60"`
	PadraoContabil       string     `json:"padrao_contabil" validate:"omitempty,oneof=mcasp cpc"`
	DataAquisicao        string     `json:"data_aquisicao" validate:"required,len=10"`
	ValorAquisicao       float64    `json:"valor_aquisicao" validate:"gt=0"`
	ValorAtual           *float64   `json:"valor_atual"`
	TaxaDepreciacaoAnual float64    `json:"taxa_depreciacao_anual"`
}

type MovimentacaoRequest struct {
	BemID                uuid.UUID  `json:"bem_id" validate:"required"`
	Tipo                 string     `json:"tipo" validate:"required,oneof=transferencia depreciacao reavaliacao baixa inventario"`
	UnidadeDestinoID     *uuid.UUID `json:"unidade_destino_id"`
	ResponsavelDestinoID *uuid.UUID `json:"responsavel_destino_id"`
	ValorAjuste          float64    `json:"valor_ajuste"`
	Motivo               string     `json:"motivo" validate:"max=500"`
	DataMovimento        string     `json:"data_movimento" validate:"required,len=10"`
}

func (h *Handlers) ListBens(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListBens(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out = auth.FilterByScopeContext(r.Context(), PermRead, out, func(b domain.Bem) auth.Target { return auth.InEntidade(b.EntidadeID, b.UnidadeID) })
	httputil.WriteOK(w, out)
}

func (h *Handlers) TombarBem(w http.ResponseWriter, r *http.Request) {
	var req BemRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(req.EntidadeID, req.UnidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	var valAtual float64
	if req.ValorAtual != nil {
		valAtual = *req.ValorAtual
	}
	out, err := h.svc.TombarBem(r.Context(), domain.Bem{
		EntidadeID: req.EntidadeID, UnidadeID: req.UnidadeID, ResponsavelPessoaID: req.ResponsavelPessoaID,
		Tombamento: req.Tombamento, Descricao: req.Descricao, Categoria: req.Categoria,
		PadraoContabil: req.PadraoContabil, DataAquisicao: req.DataAquisicao,
		ValorAquisicao: req.ValorAquisicao, ValorAtual: valAtual, TaxaDepreciacaoAnual: req.TaxaDepreciacaoAnual,
	}, req.ValorAtual != nil)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) GetBem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	out, err := h.svc.GetBem(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermRead, auth.InEntidade(out.EntidadeID, out.UnidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) ListMovimentacoes(w http.ResponseWriter, r *http.Request) {
	var bemID *uuid.UUID
	if raw := r.URL.Query().Get("bem_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			h.fail(w, r, domain.ErrInvalid)
			return
		}
		bemID = &id
	}
	out, err := h.svc.ListMovimentacoes(r.Context(), bemID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarMovimentacao(w http.ResponseWriter, r *http.Request) {
	var req MovimentacaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarMovimentacao(r.Context(), domain.Movimentacao{
		BemID: req.BemID, Tipo: req.Tipo, UnidadeDestinoID: req.UnidadeDestinoID,
		ResponsavelDestinoID: req.ResponsavelDestinoID, ValorAjuste: req.ValorAjuste,
		Motivo: req.Motivo, DataMovimento: req.DataMovimento,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}
