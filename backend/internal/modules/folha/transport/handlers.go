package transport

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/folha/application"
	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/pkg/httputil"
)

const (
	PermRead   auth.Permission = "folha:read"
	PermManage auth.Permission = "folha:manage"
	PermFechar auth.Permission = "folha:fechar"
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
	fechar := auth.RequirePermission(logger, PermFechar)
	r.Route("/folha", func(r chi.Router) {
		r.With(ler).Get("/rubricas", h.ListRubricas)
		r.With(gerir).Post("/rubricas", h.CriarRubrica)
		r.With(ler).Get("/competencias", h.ListCompetencias)
		r.With(gerir).Post("/competencias", h.CriarCompetencia)
		r.With(gerir).Post("/competencias/{id}/calcular", h.CalcularCompetencia)
		r.With(fechar).Post("/competencias/{id}/fechar", h.FecharCompetencia)
		r.With(ler).Get("/competencias/{id}/contracheques", h.ListContracheques)
		r.With(gerir).Post("/competencias/{id}/lancamentos", h.LancarManual)
		r.With(ler).Get("/competencias/{id}/esocial", h.ListEventosESocial)
		r.With(ler).Get("/parametros/{entidade_id}", h.GetParametrosEntidade)
		r.With(gerir).Put("/parametros/{entidade_id}", h.SalvarParametrosEntidade)
	})
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	httputil.WriteError(w, r, h.logger, application.MapError(err))
}

type RubricaRequest struct {
	Codigo        string `json:"codigo" validate:"required,max=20"`
	Nome          string `json:"nome" validate:"required,max=160"`
	Natureza      string `json:"natureza" validate:"required,oneof=provento desconto informativo"`
	CodigoESocial string `json:"codigo_esocial" validate:"max=20"`
	IncideINSS    bool   `json:"incide_inss"`
	IncideIRRF    bool   `json:"incide_irrf"`
	IncideFGTS    bool   `json:"incide_fgts"`
	Ativo         *bool  `json:"ativo"`
}

type CompetenciaRequest struct {
	EntidadeID uuid.UUID `json:"entidade_id" validate:"required"`
	Ano        int       `json:"ano" validate:"required,min=2000,max=2100"`
	Mes        int       `json:"mes" validate:"required,min=1,max=13"`
	Tipo       string    `json:"tipo" validate:"omitempty,oneof=mensal complementar decimo_terceiro rescisao"`
}

type LancamentoManualRequest struct {
	VinculoID  uuid.UUID `json:"vinculo_id" validate:"required"`
	RubricaID  uuid.UUID `json:"rubrica_id" validate:"required"`
	Referencia float64   `json:"referencia"`
	Valor      float64   `json:"valor" validate:"gte=0"`
}

type ParametrosEntidadeRequest struct {
	AliquotaRPPSServidor float64 `json:"aliquota_rpps_servidor" validate:"gte=0,lte=0.5"`
	AliquotaRPPSPatronal float64 `json:"aliquota_rpps_patronal" validate:"gte=0,lte=0.5"`
	AliquotaINSSPatronal float64 `json:"aliquota_inss_patronal" validate:"gte=0,lte=0.5"`
	AliquotaRAT          float64 `json:"aliquota_rat" validate:"gte=0,lte=0.1"`
	FAP                  float64 `json:"fap" validate:"gte=0.5,lte=2"`
	AliquotaTerceiros    float64 `json:"aliquota_terceiros" validate:"gte=0,lte=0.2"`
}

// ListRubricas godoc
// @Summary      Lista rubricas de folha de pagamento
// @Tags         Folha
// @Produce      json
// @Success      200 {object} httputil.Response[[]domain.Rubrica]
// @Router       /api/v1/folha/rubricas [get]
func (h *Handlers) ListRubricas(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListRubricas(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, items)
}

// CriarRubrica godoc
// @Summary      Cadastra rubrica parametrizável de folha
// @Tags         Folha
// @Accept       json
// @Produce      json
// @Param        body body RubricaRequest true "Rubrica"
// @Success      201 {object} httputil.Response[domain.Rubrica]
// @Router       /api/v1/folha/rubricas [post]
func (h *Handlers) CriarRubrica(w http.ResponseWriter, r *http.Request) {
	var req RubricaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	ativo := true
	if req.Ativo != nil {
		ativo = *req.Ativo
	}
	out, err := h.svc.CriarRubrica(r.Context(), domain.Rubrica{
		Codigo:        req.Codigo,
		Nome:          req.Nome,
		Natureza:      req.Natureza,
		CodigoESocial: req.CodigoESocial,
		IncideINSS:    req.IncideINSS,
		IncideIRRF:    req.IncideIRRF,
		IncideFGTS:    req.IncideFGTS,
		Ativo:         ativo,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

// ListCompetencias godoc
// @Summary      Lista competências de folha de pagamento
// @Tags         Folha
// @Produce      json
// @Success      200 {object} httputil.Response[[]domain.Competencia]
// @Router       /api/v1/folha/competencias [get]
func (h *Handlers) ListCompetencias(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListCompetencias(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items = auth.FilterByScopeContext(r.Context(), PermRead, items, func(c domain.Competencia) auth.Target { return auth.InEntidade(c.EntidadeID) })
	httputil.WriteOK(w, items)
}

// CriarCompetencia godoc
// @Summary      Abre competência de folha de pagamento por entidade
// @Tags         Folha
// @Accept       json
// @Produce      json
// @Param        body body CompetenciaRequest true "Competência"
// @Success      201 {object} httputil.Response[domain.Competencia]
// @Router       /api/v1/folha/competencias [post]
func (h *Handlers) CriarCompetencia(w http.ResponseWriter, r *http.Request) {
	var req CompetenciaRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(req.EntidadeID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	out, err := h.svc.CriarCompetencia(r.Context(), domain.Competencia{
		EntidadeID: req.EntidadeID,
		Ano:        req.Ano,
		Mes:        req.Mes,
		Tipo:       req.Tipo,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

// CalcularCompetencia godoc
// @Summary      Executa o cálculo progressivo da competência (INSS/RPPS, IRRF e FGTS)
// @Tags         Folha
// @Produce      json
// @Param        id path string true "ID da competência"
// @Success      200 {object} httputil.Response[domain.Competencia]
// @Router       /api/v1/folha/competencias/{id}/calcular [post]
func (h *Handlers) CalcularCompetencia(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteError(w, r, h.logger, apperrors.Validation("id inválido"))
		return
	}
	out, err := h.svc.CalcularCompetencia(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// FecharCompetencia godoc
// @Summary      Fecha competência calculada e gera eventos periódicos do eSocial
// @Tags         Folha
// @Produce      json
// @Param        id path string true "ID da competência"
// @Success      200 {object} httputil.Response[domain.Competencia]
// @Router       /api/v1/folha/competencias/{id}/fechar [post]
func (h *Handlers) FecharCompetencia(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteError(w, r, h.logger, apperrors.Validation("id inválido"))
		return
	}
	ator := ""
	if idt, ok := auth.IdentityFromContext(r.Context()); ok {
		ator = idt.Username
	}
	out, err := h.svc.FecharCompetencia(r.Context(), id, ator)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// ListContracheques godoc
// @Summary      Lista contracheques calculados da competência
// @Tags         Folha
// @Produce      json
// @Param        id path string true "ID da competência"
// @Success      200 {object} httputil.Response[[]domain.Contracheque]
// @Router       /api/v1/folha/competencias/{id}/contracheques [get]
func (h *Handlers) ListContracheques(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteError(w, r, h.logger, apperrors.Validation("id inválido"))
		return
	}
	items, err := h.svc.ListContracheques(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, items)
}

// LancarManual godoc
// @Summary      Lança rubrica manual para vínculo na competência
// @Tags         Folha
// @Accept       json
// @Produce      json
// @Param        id path string true "ID da competência"
// @Param        body body LancamentoManualRequest true "Lançamento manual"
// @Success      201 {object} httputil.Response[domain.ItemFolha]
// @Router       /api/v1/folha/competencias/{id}/lancamentos [post]
func (h *Handlers) LancarManual(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteError(w, r, h.logger, apperrors.Validation("id inválido"))
		return
	}
	var req LancamentoManualRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.LancarManual(r.Context(), id, req.VinculoID, req.RubricaID, req.Referencia, req.Valor)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteCreated(w, out)
}

// ListEventosESocial godoc
// @Summary      Lista eventos periódicos do eSocial gerados para a competência
// @Tags         Folha
// @Produce      json
// @Param        id path string true "ID da competência"
// @Success      200 {object} httputil.Response[[]domain.EventoESocial]
// @Router       /api/v1/folha/competencias/{id}/esocial [get]
func (h *Handlers) ListEventosESocial(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httputil.WriteError(w, r, h.logger, apperrors.Validation("id inválido"))
		return
	}
	items, err := h.svc.ListEventosESocial(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, items)
}

// GetParametrosEntidade godoc
// @Summary      Consulta parâmetros previdenciários e patronais da entidade
// @Tags         Folha
// @Produce      json
// @Param        entidade_id path string true "ID da entidade"
// @Success      200 {object} httputil.Response[domain.ParametrosEntidade]
// @Router       /api/v1/folha/parametros/{entidade_id} [get]
func (h *Handlers) GetParametrosEntidade(w http.ResponseWriter, r *http.Request) {
	entID, err := uuid.Parse(chi.URLParam(r, "entidade_id"))
	if err != nil {
		httputil.WriteError(w, r, h.logger, apperrors.Validation("entidade_id inválido"))
		return
	}
	if !auth.CanContext(r.Context(), PermRead, auth.InEntidade(entID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	out, err := h.svc.GetParametrosEntidade(r.Context(), entID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}

// SalvarParametrosEntidade godoc
// @Summary      Salva parâmetros previdenciários e patronais da entidade
// @Tags         Folha
// @Accept       json
// @Produce      json
// @Param        entidade_id path string true "ID da entidade"
// @Param        body body ParametrosEntidadeRequest true "Parâmetros"
// @Success      200 {object} httputil.Response[domain.ParametrosEntidade]
// @Router       /api/v1/folha/parametros/{entidade_id} [put]
func (h *Handlers) SalvarParametrosEntidade(w http.ResponseWriter, r *http.Request) {
	entID, err := uuid.Parse(chi.URLParam(r, "entidade_id"))
	if err != nil {
		httputil.WriteError(w, r, h.logger, apperrors.Validation("entidade_id inválido"))
		return
	}
	if !auth.CanContext(r.Context(), PermManage, auth.InEntidade(entID)) {
		httputil.WriteError(w, r, h.logger, apperrors.Forbidden("sem permissão nesta entidade"))
		return
	}
	var req ParametrosEntidadeRequest
	if err := httputil.Bind(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.svc.SalvarParametrosEntidade(r.Context(), domain.ParametrosEntidade{
		EntidadeID:           entID,
		AliquotaRPPSServidor: req.AliquotaRPPSServidor,
		AliquotaRPPSPatronal: req.AliquotaRPPSPatronal,
		AliquotaINSSPatronal: req.AliquotaINSSPatronal,
		AliquotaRAT:          req.AliquotaRAT,
		FAP:                  req.FAP,
		AliquotaTerceiros:    req.AliquotaTerceiros,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httputil.WriteOK(w, out)
}
