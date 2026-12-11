package transport

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/sesmt/application"
	"github.com/yurythx/scap/internal/modules/sesmt/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "sesmt:read"
	PermManage auth.Permission = "sesmt:manage"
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
	r.Route("/sesmt", func(r chi.Router) {
		r.With(ler).Get("/asos", h.ListASOs)
		r.With(gerir).Post("/asos", h.RegistrarASO)
		r.With(ler).Get("/cats", h.ListCATs)
		r.With(gerir).Post("/cats", h.RegistrarCAT)
		r.With(ler).Get("/riscos", h.ListRiscos)
		r.With(gerir).Post("/riscos", h.RegistrarRisco)
		r.With(ler).Get("/epis-entregas", h.ListEPIEntregas)
		r.With(gerir).Post("/epis-entregas", h.RegistrarEPIEntrega)
		r.With(ler).Get("/treinamentos", h.ListTreinamentos)
		r.With(gerir).Post("/treinamentos", h.RegistrarTreinamento)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

func parseOptionalUUID(raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, domain.ErrInvalid
	}
	return &id, nil
}

type ASORequest struct {
	VinculoID  uuid.UUID `json:"vinculo_id" validate:"required"`
	Tipo       string    `json:"tipo" validate:"required,oneof=admissional periodico retorno_trabalho mudanca_risco demissional"`
	DataExame  string    `json:"data_exame" validate:"required,len=10"`
	Validade   *string   `json:"validade" validate:"omitempty,len=10"`
	Resultado  string    `json:"resultado" validate:"required,oneof=apto inapto apto_com_restricao"`
	MedicoCRM  string    `json:"medico_crm" validate:"max=40"`
	Observacao string    `json:"observacao" validate:"max=500"`
}

type CATRequest struct {
	VinculoID        uuid.UUID `json:"vinculo_id" validate:"required"`
	DataOcorrencia   time.Time `json:"data_ocorrencia" validate:"required"`
	Tipo             string    `json:"tipo" validate:"required,oneof=tipico trajeto doenca_ocupacional"`
	NumeroCAT        string    `json:"numero_cat" validate:"max=40"`
	CID              string    `json:"cid" validate:"max=20"`
	Descricao        string    `json:"descricao" validate:"required,max=1000"`
	HouveAfastamento bool      `json:"houve_afastamento"`
}

type RiscoRequest struct {
	UnidadeID       *uuid.UUID `json:"unidade_id"`
	CargoID         *uuid.UUID `json:"cargo_id"`
	AgenteCodigo    string     `json:"agente_codigo" validate:"required,max=30"`
	AgenteDescricao string     `json:"agente_descricao" validate:"required,max=240"`
	Intensidade     string     `json:"intensidade" validate:"max=80"`
	EPIEficaz       bool       `json:"epi_eficaz"`
	EPCEficaz       bool       `json:"epc_eficaz"`
	VigenciaInicio  string     `json:"vigencia_inicio" validate:"required,len=10"`
	VigenciaFim     *string    `json:"vigencia_fim" validate:"omitempty,len=10"`
}

type EPIEntregaRequest struct {
	VinculoID                uuid.UUID  `json:"vinculo_id" validate:"required"`
	CANumero                 string     `json:"ca_numero" validate:"required,max=30"`
	DescricaoEPI             string     `json:"descricao_epi" validate:"required,max=200"`
	Quantidade               int        `json:"quantidade" validate:"omitempty,min=1"`
	DataEntrega              string     `json:"data_entrega" validate:"required,len=10"`
	ValidadeCA               *string    `json:"validade_ca" validate:"omitempty,len=10"`
	ReferenciaAlmoxarifadoID *uuid.UUID `json:"referencia_almoxarifado_id"`
}

type TreinamentoRequest struct {
	VinculoID         uuid.UUID `json:"vinculo_id" validate:"required"`
	NRCodigo          string    `json:"nr_codigo" validate:"required,max=20"`
	Titulo            string    `json:"titulo" validate:"required,max=200"`
	CargaHoraria      int       `json:"carga_horaria" validate:"required,min=1"`
	DataRealizacao    string    `json:"data_realizacao" validate:"required,len=10"`
	Validade          *string   `json:"validade" validate:"omitempty,len=10"`
	Ministrante       string    `json:"ministrante" validate:"max=160"`
	CertificadoNumero string    `json:"certificado_numero" validate:"max=60"`
}

func (h *Handlers) ListASOs(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalUUID(r.URL.Query().Get("vinculo_id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListASOs(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarASO(w http.ResponseWriter, r *http.Request) {
	var req ASORequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarASO(r.Context(), domain.ASO{
		VinculoID: req.VinculoID, Tipo: req.Tipo, DataExame: req.DataExame,
		Validade: req.Validade, Resultado: req.Resultado, MedicoCRM: req.MedicoCRM, Observacao: req.Observacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListCATs(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalUUID(r.URL.Query().Get("vinculo_id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListCATs(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarCAT(w http.ResponseWriter, r *http.Request) {
	var req CATRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarCAT(r.Context(), domain.CAT{
		VinculoID: req.VinculoID, DataOcorrencia: req.DataOcorrencia, Tipo: req.Tipo,
		NumeroCAT: req.NumeroCAT, CID: req.CID, Descricao: req.Descricao, HouveAfastamento: req.HouveAfastamento,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListRiscos(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListRiscos(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarRisco(w http.ResponseWriter, r *http.Request) {
	var req RiscoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarRisco(r.Context(), domain.AmbienteRisco{
		UnidadeID: req.UnidadeID, CargoID: req.CargoID, AgenteCodigo: req.AgenteCodigo,
		AgenteDescricao: req.AgenteDescricao, Intensidade: req.Intensidade,
		EPIEficaz: req.EPIEficaz, EPCEficaz: req.EPCEficaz, VigenciaInicio: req.VigenciaInicio, VigenciaFim: req.VigenciaFim,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListEPIEntregas(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalUUID(r.URL.Query().Get("vinculo_id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListEPIEntregas(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarEPIEntrega(w http.ResponseWriter, r *http.Request) {
	var req EPIEntregaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarEPIEntrega(r.Context(), domain.EPIEntrega{
		VinculoID: req.VinculoID, CANumero: req.CANumero, DescricaoEPI: req.DescricaoEPI,
		Quantidade: req.Quantidade, DataEntrega: req.DataEntrega, ValidadeCA: req.ValidadeCA,
		ReferenciaAlmoxarifadoID: req.ReferenciaAlmoxarifadoID,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListTreinamentos(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalUUID(r.URL.Query().Get("vinculo_id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListTreinamentos(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarTreinamento(w http.ResponseWriter, r *http.Request) {
	var req TreinamentoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarTreinamento(r.Context(), domain.Treinamento{
		VinculoID: req.VinculoID, NRCodigo: req.NRCodigo, Titulo: req.Titulo,
		CargaHoraria: req.CargaHoraria, DataRealizacao: req.DataRealizacao,
		Validade: req.Validade, Ministrante: req.Ministrante, CertificadoNumero: req.CertificadoNumero,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}
