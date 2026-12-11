package transport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/compras/application"
	"github.com/yurythx/scap/internal/modules/compras/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead    auth.Permission = "compras:read"
	PermManage  auth.Permission = "compras:manage"
	PermAprovar auth.Permission = "compras:aprovar"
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
	aprovar := auth.RequirePermission(logger, PermAprovar)
	r.Route("/compras", func(r chi.Router) {
		r.With(ler).Get("/requisicoes", h.ListRequisicoes)
		r.With(gerir).Post("/requisicoes", h.CriarRequisicao)
		r.With(aprovar).Post("/requisicoes/{id}/decidir", h.DecidirRequisicao)
		r.With(ler).Get("/cotacoes", h.ListCotacoes)
		r.With(gerir).Post("/cotacoes", h.RegistrarCotacao)
		r.With(ler).Get("/ordens", h.ListOrdens)
		r.With(gerir).Post("/ordens", h.EmitirOrdem)
		r.With(ler).Get("/medicoes", h.ListMedicoes)
		r.With(gerir).Post("/medicoes", h.RegistrarMedicao)
		r.With(aprovar).Post("/medicoes/{id}/atestar", h.AtestarMedicao)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

type RequisicaoRequest struct {
	EntidadeID        uuid.UUID  `json:"entidade_id" validate:"required"`
	UnidadeID         *uuid.UUID `json:"unidade_id"`
	PerfilContratacao string     `json:"perfil_contratacao" validate:"required,oneof=lei_14133 lei_13303 privado"`
	Objeto            string     `json:"objeto" validate:"required,max=500"`
	Justificativa     string     `json:"justificativa" validate:"max=1000"`
	ValorEstimado     float64    `json:"valor_estimado" validate:"required,gt=0"`
}

type DecidirRequisicaoRequest struct {
	Status        string `json:"status" validate:"required,oneof=aprovada recusada cancelada"`
	Justificativa string `json:"justificativa" validate:"max=500"`
}

type CotacaoRequest struct {
	RequisicaoID       uuid.UUID `json:"requisicao_id" validate:"required"`
	FornecedorPessoaID uuid.UUID `json:"fornecedor_pessoa_id" validate:"required"`
	ValorTotal         float64   `json:"valor_total" validate:"required,gt=0"`
	PrazoEntregaDias   int       `json:"prazo_entrega_dias" validate:"gte=0"`
	Vencedora          bool      `json:"vencedora"`
	Observacao         string    `json:"observacao" validate:"max=500"`
}

type OrdemRequest struct {
	RequisicaoID       uuid.UUID `json:"requisicao_id" validate:"required"`
	FornecedorPessoaID uuid.UUID `json:"fornecedor_pessoa_id" validate:"required"`
	ValorTotal         float64   `json:"valor_total" validate:"required,gt=0"`
}

type MedicaoRequest struct {
	OrdemID     uuid.UUID `json:"ordem_id" validate:"required"`
	DataMedicao string    `json:"data_medicao" validate:"required,len=10"`
	ValorMedido float64   `json:"valor_medido" validate:"required,gt=0"`
	NotaFiscal  string    `json:"nota_fiscal" validate:"max=60"`
	Observacao  string    `json:"observacao" validate:"max=500"`
}

type AtestarMedicaoRequest struct {
	Status string `json:"status" validate:"required,oneof=aprovada recusada"`
}

var (
	statusRequisicao = map[string]bool{"": true, "rascunho": true, "em_aprovacao": true, "aprovada": true, "recusada": true, "cancelada": true}
	statusOrdem      = map[string]bool{"": true, "emitida": true, "em_execucao": true, "concluida": true, "cancelada": true}
	statusMedicao    = map[string]bool{"": true, "aguardando_atesto": true, "aprovada": true, "recusada": true}
)

func (h *Handlers) ListRequisicoes(w http.ResponseWriter, r *http.Request) {
	f := domain.FiltroRequisicoes{Status: r.URL.Query().Get("status"), Texto: httputil.Query(r, "q", 100)}
	ent, err := httputil.OptionalUUIDQuery(r, "entidade_id")
	if err != nil || !statusRequisicao[f.Status] {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	f.EntidadeID = ent
	p := httputil.Page(r, pagination.AbsoluteMaxPageSize)
	out, total, err := h.svc.ListRequisicoes(r.Context(), f, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, out, p, total)
}

// filtroCompras lê requisicao_id, ordem_id e status (validado em aceitos).
func filtroCompras(r *http.Request, aceitos map[string]bool) (domain.FiltroCompras, error) {
	f := domain.FiltroCompras{Status: r.URL.Query().Get("status")}
	req, err1 := httputil.OptionalUUIDQuery(r, "requisicao_id")
	ord, err2 := httputil.OptionalUUIDQuery(r, "ordem_id")
	if err1 != nil || err2 != nil || !aceitos[f.Status] {
		return f, domain.ErrInvalid
	}
	f.RequisicaoID, f.OrdemID = req, ord
	return f, nil
}

func (h *Handlers) CriarRequisicao(w http.ResponseWriter, r *http.Request) {
	var req RequisicaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(req.EntidadeID, req.UnidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	out, err := h.svc.CriarRequisicao(r.Context(), domain.Requisicao{
		EntidadeID: req.EntidadeID, UnidadeID: req.UnidadeID, PerfilContratacao: req.PerfilContratacao,
		Objeto: req.Objeto, Justificativa: req.Justificativa, ValorEstimado: req.ValorEstimado,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) DecidirRequisicao(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	var req DecidirRequisicaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.DecidirRequisicao(r.Context(), id, req.Status, req.Justificativa)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) ListCotacoes(w http.ResponseWriter, r *http.Request) {
	f, err := filtroCompras(r, map[string]bool{"": true})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := httputil.Page(r, pagination.AbsoluteMaxPageSize)
	out, total, err := h.svc.ListCotacoes(r.Context(), f, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, out, p, total)
}

func (h *Handlers) RegistrarCotacao(w http.ResponseWriter, r *http.Request) {
	var req CotacaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarCotacao(r.Context(), domain.Cotacao{
		RequisicaoID: req.RequisicaoID, FornecedorPessoaID: req.FornecedorPessoaID,
		ValorTotal: req.ValorTotal, PrazoEntregaDias: req.PrazoEntregaDias,
		Vencedora: req.Vencedora, Observacao: req.Observacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListOrdens(w http.ResponseWriter, r *http.Request) {
	f, err := filtroCompras(r, statusOrdem)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := httputil.Page(r, pagination.AbsoluteMaxPageSize)
	out, total, err := h.svc.ListOrdens(r.Context(), f, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, out, p, total)
}

func (h *Handlers) EmitirOrdem(w http.ResponseWriter, r *http.Request) {
	var req OrdemRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.EmitirOrdem(r.Context(), domain.OrdemFornecimento{
		RequisicaoID: req.RequisicaoID, FornecedorPessoaID: req.FornecedorPessoaID, ValorTotal: req.ValorTotal,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListMedicoes(w http.ResponseWriter, r *http.Request) {
	f, err := filtroCompras(r, statusMedicao)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p := httputil.Page(r, pagination.AbsoluteMaxPageSize)
	out, total, err := h.svc.ListMedicoes(r.Context(), f, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, out, p, total)
}

func (h *Handlers) RegistrarMedicao(w http.ResponseWriter, r *http.Request) {
	var req MedicaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarMedicao(r.Context(), domain.Medicao{
		OrdemID: req.OrdemID, DataMedicao: req.DataMedicao,
		ValorMedido: req.ValorMedido, NotaFiscal: req.NotaFiscal, Observacao: req.Observacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) AtestarMedicao(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	var req AtestarMedicaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.AtestarMedicao(r.Context(), id, req.Status)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}
