package transport

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/frota/application"
	"github.com/yurythx/scap/internal/modules/frota/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "frota:read"
	PermManage auth.Permission = "frota:manage"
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
	r.Route("/frota", func(r chi.Router) {
		r.With(ler).Get("/veiculos", h.ListVeiculos)
		r.With(gerir).Post("/veiculos", h.CreateVeiculo)
		r.With(ler).Get("/motoristas", h.ListMotoristas)
		r.With(gerir).Post("/motoristas", h.CreateMotorista)
		r.With(ler).Get("/abastecimentos", h.ListAbastecimentos)
		r.With(gerir).Post("/abastecimentos", h.RegistrarAbastecimento)
		r.With(ler).Get("/multas", h.ListMultas)
		r.With(gerir).Post("/multas", h.RegistrarMulta)
		r.With(ler).Get("/taxas", h.ListTaxas)
		r.With(gerir).Post("/taxas", h.RegistrarTaxa)
		r.With(ler).Get("/diarios", h.ListDiarios)
		r.With(gerir).Post("/diarios", h.RegistrarDiario)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

type VeiculoRequest struct {
	EntidadeID    uuid.UUID `json:"entidade_id" validate:"required"`
	CodigoFrota   string    `json:"codigo_frota" validate:"required,max=30"`
	Placa         string    `json:"placa" validate:"max=15"`
	Tipo          string    `json:"tipo" validate:"omitempty,oneof=leve caminhao maquina_pesada moto onibus outro"`
	MarcaModelo   string    `json:"marca_modelo" validate:"required,max=160"`
	AnoFabricacao int       `json:"ano_fabricacao"`
	MedidorTipo   string    `json:"medidor_tipo" validate:"omitempty,oneof=hodometro horimetro"`
	MedidorAtual  float64   `json:"medidor_atual"`
}

type MotoristaRequest struct {
	PessoaID     uuid.UUID `json:"pessoa_id" validate:"required"`
	CNHNumero    string    `json:"cnh_numero" validate:"required,max=30"`
	CNHCategoria string    `json:"cnh_categoria" validate:"required,max=10"`
	CNHValidade  string    `json:"cnh_validade" validate:"required,len=10"`
	Ativo        *bool     `json:"ativo"`
}

type AbastecimentoRequest struct {
	VeiculoID      uuid.UUID  `json:"veiculo_id" validate:"required"`
	MotoristaID    *uuid.UUID `json:"motorista_id"`
	DataHora       time.Time  `json:"data_hora" validate:"required"`
	Combustivel    string     `json:"combustivel" validate:"required,max=40"`
	Litros         float64    `json:"litros" validate:"required,gt=0"`
	ValorTotal     float64    `json:"valor_total"`
	MedidorLeitura float64    `json:"medidor_leitura"`
}

type MultaRequest struct {
	VeiculoID     uuid.UUID  `json:"veiculo_id" validate:"required"`
	MotoristaID   *uuid.UUID `json:"motorista_id"`
	AutoInfracao  string     `json:"auto_infracao" validate:"max=60"`
	DataInfracao  string     `json:"data_infracao" validate:"required,len=10"`
	Vencimento    *string    `json:"vencimento" validate:"omitempty,len=10"`
	Descricao     string     `json:"descricao" validate:"required,max=300"`
	LocalInfracao string     `json:"local_infracao" validate:"max=200"`
	Pontos        int        `json:"pontos" validate:"gte=0"`
	Valor         float64    `json:"valor" validate:"required,gt=0"`
	Status        string     `json:"status" validate:"omitempty,oneof=aberta paga recorrida cancelada"`
}

type TaxaRequest struct {
	VeiculoID  uuid.UUID `json:"veiculo_id" validate:"required"`
	Tipo       string    `json:"tipo" validate:"required,oneof=ipva licenciamento dpvat seguro tacografo outro"`
	Exercicio  int       `json:"exercicio" validate:"required,min=1990,max=2100"`
	Vencimento string    `json:"vencimento" validate:"required,len=10"`
	Valor      float64   `json:"valor" validate:"gte=0"`
	Status     string    `json:"status" validate:"omitempty,oneof=aberta paga isenta"`
	Observacao string    `json:"observacao" validate:"max=300"`
}

type DiarioBordoRequest struct {
	VeiculoID      uuid.UUID  `json:"veiculo_id" validate:"required"`
	MotoristaID    *uuid.UUID `json:"motorista_id"`
	SaidaEm        time.Time  `json:"saida_em" validate:"required"`
	ChegadaEm      *time.Time `json:"chegada_em"`
	MedidorInicial float64    `json:"medidor_inicial" validate:"gte=0"`
	MedidorFinal   *float64   `json:"medidor_final"`
	Origem         string     `json:"origem" validate:"max=200"`
	Destino        string     `json:"destino" validate:"max=200"`
	Observacao     string     `json:"observacao" validate:"max=500"`
}

func (h *Handlers) ListVeiculos(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListVeiculos(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out = auth.FilterByScopeContext(r.Context(), PermRead, out, func(v domain.Veiculo) auth.Target { return auth.InEntidade(v.EntidadeID) })
	httputil.WriteOK(w, out)
}

func (h *Handlers) CreateVeiculo(w http.ResponseWriter, r *http.Request) {
	var req VeiculoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(req.EntidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	out, err := h.svc.CreateVeiculo(r.Context(), domain.Veiculo{
		EntidadeID: req.EntidadeID, CodigoFrota: req.CodigoFrota, Placa: req.Placa,
		Tipo: req.Tipo, MarcaModelo: req.MarcaModelo, AnoFabricacao: req.AnoFabricacao,
		MedidorTipo: req.MedidorTipo, MedidorAtual: req.MedidorAtual,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListMotoristas(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListMotoristas(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) CreateMotorista(w http.ResponseWriter, r *http.Request) {
	var req MotoristaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	ativo := true
	if req.Ativo != nil {
		ativo = *req.Ativo
	}
	out, err := h.svc.CreateMotorista(r.Context(), domain.Motorista{
		PessoaID: req.PessoaID, CNHNumero: req.CNHNumero,
		CNHCategoria: req.CNHCategoria, CNHValidade: req.CNHValidade, Ativo: ativo,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func parseOptionalVeiculoID(r *http.Request) (*uuid.UUID, error) {
	raw := r.URL.Query().Get("veiculo_id")
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, domain.ErrInvalid
	}
	return &id, nil
}

func (h *Handlers) ListAbastecimentos(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalVeiculoID(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListAbastecimentos(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarAbastecimento(w http.ResponseWriter, r *http.Request) {
	var req AbastecimentoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarAbastecimento(r.Context(), domain.Abastecimento{
		VeiculoID: req.VeiculoID, MotoristaID: req.MotoristaID, DataHora: req.DataHora,
		Combustivel: req.Combustivel, Litros: req.Litros, ValorTotal: req.ValorTotal, MedidorLeitura: req.MedidorLeitura,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListMultas(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalVeiculoID(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListMultas(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarMulta(w http.ResponseWriter, r *http.Request) {
	var req MultaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarMulta(r.Context(), domain.Multa{
		VeiculoID: req.VeiculoID, MotoristaID: req.MotoristaID, AutoInfracao: req.AutoInfracao,
		DataInfracao: req.DataInfracao, Vencimento: req.Vencimento, Descricao: req.Descricao,
		LocalInfracao: req.LocalInfracao, Pontos: req.Pontos, Valor: req.Valor, Status: req.Status,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListTaxas(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalVeiculoID(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListTaxas(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarTaxa(w http.ResponseWriter, r *http.Request) {
	var req TaxaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarTaxa(r.Context(), domain.Taxa{
		VeiculoID: req.VeiculoID, Tipo: req.Tipo, Exercicio: req.Exercicio,
		Vencimento: req.Vencimento, Valor: req.Valor, Status: req.Status, Observacao: req.Observacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListDiarios(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalVeiculoID(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListDiarios(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarDiario(w http.ResponseWriter, r *http.Request) {
	var req DiarioBordoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarDiario(r.Context(), domain.DiarioBordo{
		VeiculoID: req.VeiculoID, MotoristaID: req.MotoristaID, SaidaEm: req.SaidaEm, ChegadaEm: req.ChegadaEm,
		MedidorInicial: req.MedidorInicial, MedidorFinal: req.MedidorFinal,
		Origem: req.Origem, Destino: req.Destino, Observacao: req.Observacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}
