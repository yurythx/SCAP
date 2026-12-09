package transport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/oficina/application"
	"github.com/yurythx/scap/internal/modules/oficina/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "oficina:read"
	PermManage auth.Permission = "oficina:manage"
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
	r.Route("/oficina", func(r chi.Router) {
		r.With(ler).Get("/os", h.ListOS)
		r.With(gerir).Post("/os", h.AbrirOS)
		r.With(gerir).Post("/os/{id}/itens", h.AdicionarItemOS)
		r.With(gerir).Post("/os/{id}/concluir", h.ConcluirOS)
		r.With(ler).Get("/pneus", h.ListPneus)
		r.With(gerir).Post("/pneus", h.CadastrarPneu)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

type OSRequest struct {
	VeiculoID         uuid.UUID `json:"veiculo_id" validate:"required"`
	Numero            string    `json:"numero" validate:"required,max=30"`
	Tipo              string    `json:"tipo" validate:"omitempty,oneof=preventiva corretiva revisao lubrificacao"`
	MedidorAbertura   float64   `json:"medidor_abertura"`
	DescricaoProblema string    `json:"descricao_problema" validate:"required,max=1000"`
}

type OSItemRequest struct {
	Tipo          string     `json:"tipo" validate:"required,oneof=peca mao_obra"`
	AlmoxItemID   *uuid.UUID `json:"almox_item_id"`
	Descricao     string     `json:"descricao" validate:"required,max=240"`
	Quantidade    float64    `json:"quantidade" validate:"required,gt=0"`
	ValorUnitario float64    `json:"valor_unitario"`
}

type PneuRequest struct {
	NumeroFogo  string     `json:"numero_fogo" validate:"required,max=40"`
	MarcaModelo string     `json:"marca_modelo" validate:"required,max=120"`
	Medida      string     `json:"medida" validate:"required,max=40"`
	DOT         string     `json:"dot" validate:"max=20"`
	VeiculoID   *uuid.UUID `json:"veiculo_id"`
	Posicao     string     `json:"posicao" validate:"max=40"`
	SulcoMM     float64    `json:"sulco_mm"`
	Recapagens  int        `json:"recapagens"`
	Situacao    string     `json:"situacao" validate:"omitempty,oneof=estoque montado recapagem sucateado"`
}

func (h *Handlers) ListOS(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListOS(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) AbrirOS(w http.ResponseWriter, r *http.Request) {
	var req OSRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.AbrirOS(r.Context(), domain.OrdemServico{
		VeiculoID: req.VeiculoID, Numero: req.Numero, Tipo: req.Tipo,
		MedidorAbertura: req.MedidorAbertura, DescricaoProblema: req.DescricaoProblema,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) AdicionarItemOS(w http.ResponseWriter, r *http.Request) {
	osID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	var req OSItemRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.AdicionarItemOS(r.Context(), domain.OSItem{
		OSID: osID, Tipo: req.Tipo, AlmoxItemID: req.AlmoxItemID,
		Descricao: req.Descricao, Quantidade: req.Quantidade, ValorUnitario: req.ValorUnitario,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ConcluirOS(w http.ResponseWriter, r *http.Request) {
	osID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	out, err := h.svc.ConcluirOS(r.Context(), osID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) ListPneus(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListPneus(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) CadastrarPneu(w http.ResponseWriter, r *http.Request) {
	var req PneuRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.CadastrarPneu(r.Context(), domain.Pneu{
		NumeroFogo: req.NumeroFogo, MarcaModelo: req.MarcaModelo, Medida: req.Medida,
		DOT: req.DOT, VeiculoID: req.VeiculoID, Posicao: req.Posicao,
		SulcoMM: req.SulcoMM, Recapagens: req.Recapagens, Situacao: req.Situacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}
