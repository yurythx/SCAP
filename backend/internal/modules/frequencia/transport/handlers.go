package transport

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/frequencia/application"
	"github.com/yurythx/scap/internal/modules/frequencia/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "frequencia:read"
	PermManage auth.Permission = "frequencia:manage"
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
	r.Route("/frequencia", func(r chi.Router) {
		r.With(ler).Get("/marcacoes", h.ListMarcacoes)
		r.With(gerir).Post("/marcacoes", h.RegistrarMarcacao)
		r.With(ler).Get("/abonos", h.ListAbonos)
		r.With(gerir).Post("/abonos", h.SolicitarAbono)
		r.With(gerir).Post("/abonos/{id}/decidir", h.DecidirAbono)
		r.With(ler).Get("/espelhos", h.ListEspelhos)
		r.With(gerir).Post("/espelhos", h.AbrirEspelho)
		r.With(gerir).Post("/espelhos/{id}/homologar", h.HomologarEspelho)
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

type MarcacaoRequest struct {
	VinculoID     uuid.UUID `json:"vinculo_id" validate:"required"`
	DataHora      time.Time `json:"data_hora" validate:"required"`
	Tipo          string    `json:"tipo" validate:"required,oneof=entrada saida_intervalo retorno_intervalo saida"`
	Origem        string    `json:"origem" validate:"omitempty,oneof=web rep_p rep_c manual ajuste"`
	NSR           string    `json:"nsr" validate:"max=30"`
	Justificativa string    `json:"justificativa" validate:"max=300"`
}

type AbonoRequest struct {
	VinculoID       uuid.UUID `json:"vinculo_id" validate:"required"`
	DataReferencia  string    `json:"data_referencia" validate:"required,len=10"`
	MinutosAbonados int       `json:"minutos_abonados" validate:"required,min=1,max=1440"`
	Motivo          string    `json:"motivo" validate:"required,max=300"`
}

type DecidirAbonoRequest struct {
	Status     string `json:"status" validate:"required,oneof=aprovado recusado"`
	Observacao string `json:"observacao" validate:"max=300"`
}

type EspelhoRequest struct {
	VinculoID        uuid.UUID `json:"vinculo_id" validate:"required"`
	Competencia      string    `json:"competencia" validate:"required,len=7"`
	HorasPrevistas   float64   `json:"horas_previstas"`
	HorasTrabalhadas float64   `json:"horas_trabalhadas"`
	HorasExtras      float64   `json:"horas_extras"`
	HorasFalta       float64   `json:"horas_falta"`
}

func (h *Handlers) ListMarcacoes(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalUUID(r.URL.Query().Get("vinculo_id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListMarcacoes(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) RegistrarMarcacao(w http.ResponseWriter, r *http.Request) {
	var req MarcacaoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.RegistrarMarcacao(r.Context(), domain.Marcacao{
		VinculoID: req.VinculoID, DataHora: req.DataHora, Tipo: req.Tipo,
		Origem: req.Origem, NSR: req.NSR, Justificativa: req.Justificativa,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListAbonos(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalUUID(r.URL.Query().Get("vinculo_id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListAbonos(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) SolicitarAbono(w http.ResponseWriter, r *http.Request) {
	var req AbonoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.SolicitarAbono(r.Context(), domain.Abono{
		VinculoID: req.VinculoID, DataReferencia: req.DataReferencia,
		MinutosAbonados: req.MinutosAbonados, Motivo: req.Motivo,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) DecidirAbono(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	var req DecidirAbonoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.DecidirAbono(r.Context(), id, req.Status, req.Observacao)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) ListEspelhos(w http.ResponseWriter, r *http.Request) {
	vid, err := parseOptionalUUID(r.URL.Query().Get("vinculo_id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.ListEspelhos(r.Context(), vid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) AbrirEspelho(w http.ResponseWriter, r *http.Request) {
	var req EspelhoRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.AbrirEspelho(r.Context(), domain.Espelho{
		VinculoID: req.VinculoID, Competencia: req.Competencia,
		HorasPrevistas: req.HorasPrevistas, HorasTrabalhadas: req.HorasTrabalhadas,
		HorasExtras: req.HorasExtras, HorasFalta: req.HorasFalta,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) HomologarEspelho(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	out, err := h.svc.HomologarEspelho(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}
