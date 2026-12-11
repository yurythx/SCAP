package transport

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/financeiro/application"
	"github.com/yurythx/scap/internal/modules/financeiro/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "financeiro:read"
	PermManage auth.Permission = "financeiro:manage"
	PermPagar  auth.Permission = "financeiro:pagar"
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
	pagar := auth.RequirePermission(logger, PermPagar)
	r.Route("/financeiro", func(r chi.Router) {
		r.With(ler).Get("/contas", h.ListContas)
		r.With(gerir).Post("/contas", h.CriarConta)
		r.With(ler).Get("/plano-contas", h.ListPlano)
		r.With(gerir).Post("/plano-contas", h.CriarPlano)
		r.With(ler).Get("/titulos", h.ListTitulos)
		r.With(gerir).Post("/titulos", h.CriarTitulo)
		r.With(pagar).Post("/titulos/{id}/baixar", h.BaixarTitulo)
		r.With(ler).Get("/lancamentos", h.ListLancamentos)
		r.With(gerir).Post("/lancamentos", h.RegistrarLancamento)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

type ContaRequest struct {
	EntidadeID  uuid.UUID `json:"entidade_id" validate:"required"`
	Codigo      string    `json:"codigo" validate:"required,max=30"`
	Nome        string    `json:"nome" validate:"required,max=160"`
	BancoCodigo string    `json:"banco_codigo" validate:"max=10"`
	Agencia     string    `json:"agencia" validate:"max=20"`
	Conta       string    `json:"conta" validate:"max=30"`
	SaldoAtual  float64   `json:"saldo_atual"`
	Ativo       *bool     `json:"ativo"`
}

type PlanoRequest struct {
	Padrao           string `json:"padrao" validate:"omitempty,oneof=pcasp cpc"`
	Codigo           string `json:"codigo" validate:"required,max=40"`
	Nome             string `json:"nome" validate:"required,max=200"`
	Tipo             string `json:"tipo" validate:"required,oneof=ativo passivo patrimonio_liquido receita despesa"`
	Natureza         string `json:"natureza" validate:"required,oneof=devedora credora"`
	AceitaLancamento *bool  `json:"aceita_lancamento"`
}

type TituloRequest struct {
	EntidadeID      uuid.UUID `json:"entidade_id" validate:"required"`
	PessoaID        uuid.UUID `json:"pessoa_id" validate:"required"`
	Tipo            string    `json:"tipo" validate:"required,oneof=pagar receber"`
	NumeroDocumento string    `json:"numero_documento" validate:"max=60"`
	NumeroEmpenho   string    `json:"numero_empenho" validate:"max=60"`
	Descricao       string    `json:"descricao" validate:"required,max=300"`
	ValorOriginal   float64   `json:"valor_original" validate:"required,gt=0"`
	DataEmissao     string    `json:"data_emissao" validate:"required,len=10"`
	DataVencimento  string    `json:"data_vencimento" validate:"required,len=10"`
}

type BaixaRequest struct {
	ContaBancariaID uuid.UUID `json:"conta_bancaria_id" validate:"required"`
	DataBaixa       string    `json:"data_baixa" validate:"required,len=10"`
	Valor           float64   `json:"valor" validate:"required,gt=0"`
	Observacao      string    `json:"observacao" validate:"max=300"`
}

type LancamentoItemRequest struct {
	ContaID uuid.UUID `json:"conta_id" validate:"required"`
	Tipo    string    `json:"tipo" validate:"required,oneof=debito credito"`
	Valor   float64   `json:"valor" validate:"required,gt=0"`
}

type LancamentoRequest struct {
	EntidadeID     uuid.UUID               `json:"entidade_id" validate:"required"`
	DataLancamento string                  `json:"data_lancamento" validate:"required,len=10"`
	Historico      string                  `json:"historico" validate:"required,max=500"`
	Itens          []LancamentoItemRequest `json:"itens" validate:"required,min=2,dive"`
}

func (h *Handlers) ListContas(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListContasBancarias(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) CriarConta(w http.ResponseWriter, r *http.Request) {
	var req ContaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(req.EntidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	ativo := true
	if req.Ativo != nil {
		ativo = *req.Ativo
	}
	out, err := h.svc.CriarContaBancaria(r.Context(), domain.ContaBancaria{
		EntidadeID: req.EntidadeID, Codigo: req.Codigo, Nome: req.Nome,
		BancoCodigo: req.BancoCodigo, Agencia: req.Agencia, Conta: req.Conta,
		SaldoAtual: req.SaldoAtual, Ativo: ativo,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListPlano(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListPlanoContas(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) CriarPlano(w http.ResponseWriter, r *http.Request) {
	var req PlanoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	aceita := true
	if req.AceitaLancamento != nil {
		aceita = *req.AceitaLancamento
	}
	out, err := h.svc.CriarContaContabil(r.Context(), domain.ContaContabil{
		Padrao: req.Padrao, Codigo: req.Codigo, Nome: req.Nome,
		Tipo: req.Tipo, Natureza: req.Natureza, AceitaLancamento: aceita,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

// statusTitulo aceita os status separados por vírgula; "todos" (ou vazio)
// não filtra.
var statusTitulo = map[string]bool{"aberto": true, "parcial": true, "liquidado": true, "cancelado": true}

func (h *Handlers) ListTitulos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := domain.FiltroTitulos{
		Tipo:    q.Get("tipo"),
		Texto:   httputil.Query(r, "q", 100),
		VencDe:  q.Get("vencimento_de"),
		VencAte: q.Get("vencimento_ate"),
	}
	if f.Tipo != "" && f.Tipo != "pagar" && f.Tipo != "receber" {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	for _, st := range strings.Split(q.Get("status"), ",") {
		st = strings.TrimSpace(st)
		switch {
		case st == "" || st == "todos":
		case statusTitulo[st]:
			f.Status = append(f.Status, st)
		default:
			h.fail(w, r, domain.ErrInvalid)
			return
		}
	}
	if !dataOpcional(f.VencDe) || !dataOpcional(f.VencAte) {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	ent, err := httputil.OptionalUUIDQuery(r, "entidade_id")
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	f.EntidadeID = ent
	p := httputil.Page(r, pagination.AbsoluteMaxPageSize)
	out, total, err := h.svc.ListTitulos(r.Context(), f, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, out, p, total)
}

// dataOpcional aceita vazio ou AAAA-MM-DD.
func dataOpcional(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func (h *Handlers) CriarTitulo(w http.ResponseWriter, r *http.Request) {
	var req TituloRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(req.EntidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	out, err := h.svc.CriarTitulo(r.Context(), domain.Titulo{
		EntidadeID: req.EntidadeID, PessoaID: &req.PessoaID, Origem: "manual", Tipo: req.Tipo,
		NumeroDocumento: req.NumeroDocumento, NumeroEmpenho: req.NumeroEmpenho, Descricao: req.Descricao,
		ValorOriginal: req.ValorOriginal, DataEmissao: req.DataEmissao, DataVencimento: req.DataVencimento,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) BaixarTitulo(w http.ResponseWriter, r *http.Request) {
	tid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	var req BaixaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.BaixarTitulo(r.Context(), domain.Baixa{
		TituloID: tid, ContaBancariaID: req.ContaBancariaID,
		DataBaixa: req.DataBaixa, Valor: req.Valor, Observacao: req.Observacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListLancamentos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := domain.FiltroLancamentos{De: q.Get("de"), Ate: q.Get("ate")}
	if !dataOpcional(f.De) || !dataOpcional(f.Ate) {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	ent, err := httputil.OptionalUUIDQuery(r, "entidade_id")
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	f.EntidadeID = ent
	p := httputil.Page(r, pagination.AbsoluteMaxPageSize)
	out, total, err := h.svc.ListLancamentos(r.Context(), f, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WritePage(w, out, p, total)
}

func (h *Handlers) RegistrarLancamento(w http.ResponseWriter, r *http.Request) {
	var req LancamentoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(req.EntidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	itens := make([]domain.LancamentoItem, len(req.Itens))
	for i, it := range req.Itens {
		itens[i] = domain.LancamentoItem{ContaID: it.ContaID, Tipo: it.Tipo, Valor: it.Valor}
	}
	out, err := h.svc.RegistrarLancamento(r.Context(), domain.Lancamento{
		EntidadeID: req.EntidadeID, DataLancamento: req.DataLancamento,
		Historico: req.Historico, Itens: itens,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}
