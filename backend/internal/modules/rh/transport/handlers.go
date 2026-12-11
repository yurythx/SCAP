package transport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/rh/application"
	"github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "rh:read"
	PermManage auth.Permission = "rh:manage"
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
	r.Route("/rh", func(r chi.Router) {
		r.With(ler).Get("/cargos", h.ListCargos)
		r.With(gerir).Post("/cargos", h.CreateCargo)
		r.With(ler).Get("/vinculos", h.ListVinculos)
		r.With(gerir).Post("/vinculos", h.CreateVinculo)
		r.With(ler).Get("/vinculos/{id}", h.GetVinculo)
		r.With(ler).Get("/afastamentos", h.ListAfastamentos)
		r.With(gerir).Post("/afastamentos", h.SolicitarAfastamento)
		r.With(gerir).Post("/afastamentos/{id}/decidir", h.DecidirAfastamento)
		r.With(ler).Get("/pessoas/{id}/dependentes", h.ListDependentes)
		r.With(gerir).Post("/dependentes", h.CreateDependente)
		r.With(gerir).Post("/dependentes/{id}/encerrar", h.EncerrarDependente)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

type CargoRequest struct {
	Codigo      string  `json:"codigo" validate:"required,max=30"`
	Nome        string  `json:"nome" validate:"required,max=160"`
	CBO         string  `json:"cbo" validate:"max=10"`
	SalarioBase float64 `json:"salario_base"`
	Ativo       *bool   `json:"ativo"`
}

type VinculoRequest struct {
	PessoaID            uuid.UUID  `json:"pessoa_id" validate:"required"`
	EntidadeID          uuid.UUID  `json:"entidade_id" validate:"required"`
	UnidadeID           *uuid.UUID `json:"unidade_id"`
	DepartamentoID      *uuid.UUID `json:"departamento_id"`
	CargoID             uuid.UUID  `json:"cargo_id" validate:"required"`
	Matricula           string     `json:"matricula" validate:"required,max=30"`
	RegimeTrabalho      string     `json:"regime_trabalho" validate:"required,oneof=estatutario clt comissionado temporario estagiario"`
	RegimePrevidencia   string     `json:"regime_previdencia" validate:"required,oneof=rpps rgps"`
	CargaHorariaSemanal int        `json:"carga_horaria_semanal"`
	SalarioMensal       float64    `json:"salario_mensal"`
	DataAdmissao        string     `json:"data_admissao" validate:"required,len=10"`
	CTPSNumero          string     `json:"ctps_numero" validate:"max=20"`
	CTPSSerie           string     `json:"ctps_serie" validate:"max=20"`
	NITPIS              string     `json:"nit_pis" validate:"max=20"`
}

type AfastamentoRequest struct {
	VinculoID  uuid.UUID `json:"vinculo_id" validate:"required"`
	Tipo       string    `json:"tipo" validate:"required,oneof=ferias licenca_medica licenca_premio licenca_maternidade licenca_paternidade outro"`
	Inicio     string    `json:"inicio" validate:"required,len=10"`
	Fim        string    `json:"fim" validate:"required,len=10"`
	Observacao string    `json:"observacao" validate:"max=500"`
}

type DecidirAfastamentoRequest struct {
	Status     string `json:"status" validate:"required,oneof=aprovado recusado cancelado"`
	Observacao string `json:"observacao" validate:"max=500"`
}

func (h *Handlers) ListCargos(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListCargos(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) CreateCargo(w http.ResponseWriter, r *http.Request) {
	var req CargoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	ativo := true
	if req.Ativo != nil {
		ativo = *req.Ativo
	}
	out, err := h.svc.CreateCargo(r.Context(), domain.Cargo{
		Codigo: req.Codigo, Nome: req.Nome, CBO: req.CBO, SalarioBase: req.SalarioBase, Ativo: ativo,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

var situacoesVinculo = map[string]bool{"": true, domain.SituacaoAtivo: true, domain.SituacaoAfastado: true, domain.SituacaoFerias: true, domain.SituacaoDesligado: true}

var statusAfastamento = map[string]bool{"": true, domain.AfastamentoSolicitado: true, domain.AfastamentoAprovado: true, domain.AfastamentoRecusado: true, domain.AfastamentoCancelado: true}

// ListVinculos aceita q (nome, matrícula ou CPF), situacao, entidade_id e
// paginação; o escopo da identidade é aplicado no banco.
func (h *Handlers) ListVinculos(w http.ResponseWriter, r *http.Request) {
	f := domain.FiltroVinculos{Texto: httputil.Query(r, "q", 100), Situacao: r.URL.Query().Get("situacao")}
	ent, err := httputil.OptionalUUIDQuery(r, "entidade_id")
	if err != nil || !situacoesVinculo[f.Situacao] {
		h.fail(w, r, domain.ErrInvalido)
		return
	}
	f.EntidadeID = ent
	p := httputil.Page(r, pagination.AbsoluteMaxPageSize)
	out, total, err := h.svc.ListVinculos(r.Context(), f, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, out, p, total)
}

func (h *Handlers) GetVinculo(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.GetVinculo(r.Context(), id)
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

func (h *Handlers) CreateVinculo(w http.ResponseWriter, r *http.Request) {
	var req VinculoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(req.EntidadeID, req.UnidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	out, err := h.svc.CreateVinculo(r.Context(), domain.Vinculo{
		PessoaID: req.PessoaID, EntidadeID: req.EntidadeID, UnidadeID: req.UnidadeID,
		DepartamentoID: req.DepartamentoID, CargoID: req.CargoID, Matricula: req.Matricula,
		RegimeTrabalho: req.RegimeTrabalho, RegimePrevidencia: req.RegimePrevidencia,
		CargaHorariaSemanal: req.CargaHorariaSemanal, SalarioMensal: req.SalarioMensal,
		DataAdmissao: req.DataAdmissao, CTPSNumero: req.CTPSNumero, CTPSSerie: req.CTPSSerie, NITPIS: req.NITPIS,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

// ListAfastamentos aceita vinculo_id, status e paginação.
func (h *Handlers) ListAfastamentos(w http.ResponseWriter, r *http.Request) {
	f := domain.FiltroAfastamentos{Status: r.URL.Query().Get("status")}
	vid, err := httputil.OptionalUUIDQuery(r, "vinculo_id")
	if err != nil || !statusAfastamento[f.Status] {
		h.fail(w, r, domain.ErrInvalido)
		return
	}
	f.VinculoID = vid
	p := httputil.Page(r, pagination.AbsoluteMaxPageSize)
	out, total, err := h.svc.ListAfastamentos(r.Context(), f, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, out, p, total)
}

func (h *Handlers) SolicitarAfastamento(w http.ResponseWriter, r *http.Request) {
	var req AfastamentoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.SolicitarAfastamento(r.Context(), domain.Afastamento{
		VinculoID: req.VinculoID, Tipo: req.Tipo, Inicio: req.Inicio, Fim: req.Fim, Observacao: req.Observacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) DecidirAfastamento(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req DecidirAfastamentoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.DecidirAfastamento(r.Context(), id, req.Status, req.Observacao)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// DependenteRequest é o corpo do POST /rh/dependentes.
type DependenteRequest struct {
	ServidorPessoaID   uuid.UUID `json:"servidor_pessoa_id" validate:"required"`
	DependentePessoaID uuid.UUID `json:"dependente_pessoa_id" validate:"required"`
	Parentesco         string    `json:"parentesco" validate:"required,max=20"`
	DeduzIRRF          *bool     `json:"deduz_irrf"`
	Universitario      bool      `json:"universitario"`
	Incapaz            bool      `json:"incapaz"`
	Inicio             string    `json:"inicio" validate:"required,max=10"`
	Fim                *string   `json:"fim" validate:"omitempty,max=10"`
}

// EncerrarDependenteRequest é o corpo do POST /rh/dependentes/{id}/encerrar.
type EncerrarDependenteRequest struct {
	Fim string `json:"fim" validate:"required,max=10"`
}

func (h *Handlers) ListDependentes(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListDependentes(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) CreateDependente(w http.ResponseWriter, r *http.Request) {
	var req DependenteRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	deduz := req.DeduzIRRF == nil || *req.DeduzIRRF
	out, err := h.svc.CreateDependente(r.Context(), domain.Dependente{
		ServidorPessoaID: req.ServidorPessoaID, DependentePessoaID: req.DependentePessoaID, Parentesco: req.Parentesco,
		DeduzIRRF: deduz, Universitario: req.Universitario, Incapaz: req.Incapaz, Inicio: req.Inicio, Fim: req.Fim,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) EncerrarDependente(w http.ResponseWriter, r *http.Request) {
	id, err := httputil.UUIDParam(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var req EncerrarDependenteRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.EncerrarDependente(r.Context(), id, req.Fim)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}
