package transport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/almoxarifado/application"
	"github.com/yurythx/scap/internal/modules/almoxarifado/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "almoxarifado:read"
	PermManage auth.Permission = "almoxarifado:manage"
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
	r.Route("/almoxarifado", func(r chi.Router) {
		r.With(ler).Get("/itens", h.ListItens)
		r.With(gerir).Post("/itens", h.CreateItem)
		r.With(gerir).Put("/itens/{id}", h.UpdateItem)
		r.With(ler).Get("/movimentacoes", h.ListMovimentacoes)
		r.With(gerir).Post("/movimentacoes", h.RegistrarMovimentacao)
		r.With(ler).Get("/epis-entregas", h.ListEPIEntregas)
		r.With(gerir).Post("/epis-entregas", h.EntregarEPI)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

type ItemRequest struct {
	Codigo        string  `json:"codigo" validate:"required,max=40"`
	Descricao     string  `json:"descricao" validate:"required,max=240"`
	UnidadeMedida string  `json:"unidade_medida" validate:"max=15"`
	Categoria     string  `json:"categoria" validate:"omitempty,oneof=consumo peca_oficina epi combustivel outro"`
	EstoqueMinimo float64 `json:"estoque_minimo"`
	EhEPI         bool    `json:"eh_epi"`
	CANumero      string  `json:"ca_numero" validate:"max=30"`
	CAValidade    *string `json:"ca_validade" validate:"omitempty,len=10"`
	VidaUtilDias  int     `json:"vida_util_dias"`
	CodigoBarras  string  `json:"codigo_barras" validate:"max=14"`
	NCM           string  `json:"ncm" validate:"max=10"`
	Grupo         string  `json:"grupo" validate:"max=80"`
	Ativo         *bool   `json:"ativo"`
}

func (req ItemRequest) item() domain.Item {
	ativo := true
	if req.Ativo != nil {
		ativo = *req.Ativo
	}
	return domain.Item{
		Codigo: req.Codigo, Descricao: req.Descricao, UnidadeMedida: req.UnidadeMedida,
		Categoria: req.Categoria, EstoqueMinimo: req.EstoqueMinimo, EhEPI: req.EhEPI,
		CANumero: req.CANumero, CAValidade: req.CAValidade, VidaUtilDias: req.VidaUtilDias, Ativo: ativo,
		CodigoBarras: req.CodigoBarras, NCM: req.NCM, Grupo: req.Grupo,
	}
}

type MovimentacaoRequest struct {
	ItemID           uuid.UUID  `json:"item_id" validate:"required"`
	Tipo             string     `json:"tipo" validate:"required,oneof=entrada saida ajuste_entrada ajuste_saida baixa_oficina"`
	Quantidade       float64    `json:"quantidade" validate:"required,gt=0"`
	ValorUnitario    float64    `json:"valor_unitario"`
	DocumentoRef     string     `json:"documento_ref" validate:"max=60"`
	ChaveNFe         string     `json:"chave_nfe" validate:"max=44"`
	UnidadeDestinoID *uuid.UUID `json:"unidade_destino_id"`
	Observacao       string     `json:"observacao" validate:"max=500"`
}

type EPIEntregaRequest struct {
	ItemID        uuid.UUID `json:"item_id" validate:"required"`
	PessoaID      uuid.UUID `json:"pessoa_id" validate:"required"`
	Quantidade    float64   `json:"quantidade"`
	DataEntrega   string    `json:"data_entrega" validate:"required,len=10"`
	CANumero      string    `json:"ca_numero" validate:"max=30"`
	CAValidade    *string   `json:"ca_validade" validate:"omitempty,len=10"`
	Tamanho       string    `json:"tamanho" validate:"max=20"`
	TermoAssinado bool      `json:"termo_assinado"`
}

func (h *Handlers) ListItens(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListItens(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) CreateItem(w http.ResponseWriter, r *http.Request) {
	var req ItemRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.CreateItem(r.Context(), req.item())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) UpdateItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, domain.ErrInvalid)
		return
	}
	var req ItemRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.UpdateItem(r.Context(), id, req.item())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) ListMovimentacoes(w http.ResponseWriter, r *http.Request) {
	var itemID *uuid.UUID
	if raw := r.URL.Query().Get("item_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			h.fail(w, r, domain.ErrInvalid)
			return
		}
		itemID = &id
	}
	out, err := h.svc.ListMovimentacoes(r.Context(), itemID)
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
		ItemID: req.ItemID, Tipo: req.Tipo, Quantidade: req.Quantidade,
		ValorUnitario: req.ValorUnitario, DocumentoRef: req.DocumentoRef,
		ChaveNFe: req.ChaveNFe, UnidadeDestinoID: req.UnidadeDestinoID, Observacao: req.Observacao,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

func (h *Handlers) ListEPIEntregas(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListEPIEntregas(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

func (h *Handlers) EntregarEPI(w http.ResponseWriter, r *http.Request) {
	var req EPIEntregaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.EntregarEPI(r.Context(), domain.EPIEntrega{
		ItemID: req.ItemID, PessoaID: req.PessoaID, Quantidade: req.Quantidade,
		DataEntrega: req.DataEntrega, CANumero: req.CANumero, CAValidade: req.CAValidade,
		Tamanho: req.Tamanho, TermoAssinado: req.TermoAssinado,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}
