package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type Service struct {
	pool   *pgxpool.Pool
	repo   domain.Repository
	outbox *outbox.Writer
}

func NewService(pool *pgxpool.Pool, repo domain.Repository, ob *outbox.Writer) *Service {
	return &Service{pool: pool, repo: repo, outbox: ob}
}

func MapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrNotFound):
		return apperrors.NotFound(err.Error())
	case errors.Is(err, domain.ErrDuplicate), errors.Is(err, domain.ErrCompetenciaClosed), errors.Is(err, domain.ErrInvalidTransition):
		return apperrors.Conflict(err.Error())
	case errors.Is(err, domain.ErrValidation):
		return apperrors.Validation(err.Error())
	default:
		return err
	}
}

func (s *Service) ListRubricas(ctx context.Context) ([]domain.Rubrica, error) {
	return s.repo.ListRubricas(ctx, s.pool)
}

func (s *Service) CriarRubrica(ctx context.Context, r domain.Rubrica) (domain.Rubrica, error) {
	r.Codigo = strings.TrimSpace(r.Codigo)
	r.Nome = strings.TrimSpace(r.Nome)
	if r.Codigo == "" || r.Nome == "" {
		return domain.Rubrica{}, fmt.Errorf("%w: código e nome são obrigatórios", domain.ErrValidation)
	}
	var out domain.Rubrica
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CriarRubrica(ctx, tx, r)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "folha.rubrica.criar", "folha_rubrica", out.ID.String(), nil, out))
	})
	return out, err
}

// ListCompetencias lista as competências das entidades em que a identidade
// tem folha:read (ADR 013, filtro no banco).
func (s *Service) ListCompetencias(ctx context.Context) ([]domain.Competencia, error) {
	return s.repo.ListCompetencias(ctx, s.pool, auth.EscopoDoContexto(ctx, auth.PermFolhaRead))
}

func (s *Service) CriarCompetencia(ctx context.Context, c domain.Competencia) (domain.Competencia, error) {
	if c.EntidadeID == uuid.Nil || c.Ano < 2000 || c.Ano > 2100 || c.Mes < 1 || c.Mes > 13 {
		return domain.Competencia{}, fmt.Errorf("%w: entidade, ano (2000-2100) e mês (1-13) são obrigatórios", domain.ErrValidation)
	}
	if c.Tipo == "" {
		c.Tipo = "mensal"
	}
	var out domain.Competencia
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CriarCompetencia(ctx, tx, c)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "folha.competencia.criar", "folha_competencia", out.ID.String(), nil, out))
	})
	return out, err
}

// LancarManual registra uma rubrica manual para um vínculo em competência aberta ou calculada.
func (s *Service) LancarManual(ctx context.Context, compID, vinculoID, rubricaID uuid.UUID, referencia, valor float64) (domain.ItemFolha, error) {
	if valor < 0 {
		return domain.ItemFolha{}, fmt.Errorf("%w: valor não pode ser negativo", domain.ErrValidation)
	}
	var out domain.ItemFolha
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		comp, err := s.repo.GetCompetenciaForUpdate(ctx, tx, compID)
		if err != nil {
			return err
		}
		if err := auth.ExigirEscopo(ctx, auth.PermFolhaManage, auth.InEntidade(comp.EntidadeID)); err != nil {
			return err
		}
		if comp.Status == "fechada" {
			return domain.ErrCompetenciaClosed
		}
		vinc, err := s.repo.GetVinculo(ctx, tx, vinculoID)
		if err != nil {
			return err
		}
		if vinc.EntidadeID != comp.EntidadeID {
			return fmt.Errorf("%w: o vínculo é de outra entidade", domain.ErrValidation)
		}
		if comp.Status == "calculada" {
			// Os totais calculados deixam de valer: o fechamento exige recálculo.
			if err := s.repo.ReabrirCompetencia(ctx, tx, compID); err != nil {
				return err
			}
		}
		cc, err := s.repo.UpsertContracheque(ctx, tx, domain.Contracheque{
			CompetenciaID:     compID,
			VinculoID:         vinc.VinculoID,
			PessoaID:          vinc.PessoaID,
			RegimeTrabalho:    vinc.RegimeTrabalho,
			RegimePrevidencia: vinc.RegimePrevidencia,
			SalarioBase:       vinc.SalarioMensal,
		})
		if err != nil {
			return err
		}
		out, err = s.repo.InserirItem(ctx, tx, domain.ItemFolha{
			ContrachequeID: cc.ID,
			RubricaID:      rubricaID,
			Referencia:     referencia,
			Valor:          domain.Round2(valor),
			Origem:         "manual",
		})
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "folha.lancamento.manual", "folha_item", out.ID.String(), nil, out))
	})
	return out, err
}

// CalcularCompetencia executa o motor de cálculo de folha de forma idempotente para todos os vínculos ativos.
func (s *Service) CalcularCompetencia(ctx context.Context, compID uuid.UUID) (domain.Competencia, error) {
	var out domain.Competencia
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		comp, err := s.repo.GetCompetenciaForUpdate(ctx, tx, compID)
		if err != nil {
			return err
		}
		if err := auth.ExigirEscopo(ctx, auth.PermFolhaManage, auth.InEntidade(comp.EntidadeID)); err != nil {
			return err
		}
		if comp.Status == "fechada" {
			return domain.ErrCompetenciaClosed
		}

		rubSal, err := s.repo.EnsureRubricaSistema(ctx, tx, "0001", "Salário Base", "provento", "1000", true, true, true)
		if err != nil {
			return err
		}
		rubINSS, err := s.repo.EnsureRubricaSistema(ctx, tx, "0901", "Previdência Oficial (INSS/RPPS)", "desconto", "9201", false, false, false)
		if err != nil {
			return err
		}
		rubIRRF, err := s.repo.EnsureRubricaSistema(ctx, tx, "0902", "IRRF", "desconto", "9203", false, false, false)
		if err != nil {
			return err
		}
		rubFGTS, err := s.repo.EnsureRubricaSistema(ctx, tx, "0990", "FGTS Mensal (8%)", "informativo", "9908", false, false, false)
		if err != nil {
			return err
		}

		rubs := rubricasSistema{sal: rubSal, inss: rubINSS, irrf: rubIRRF, fgts: rubFGTS}
		params, err := s.repo.GetParametrosEntidade(ctx, tx, comp.EntidadeID)
		if errors.Is(err, domain.ErrNotFound) {
			params = domain.ParametrosPadrao(comp.EntidadeID)
		} else if err != nil {
			return err
		}
		var tot totaisFolha
		switch comp.Tipo {
		case "mensal":
			tot, err = s.calcularMensal(ctx, tx, comp, rubs, params)
		case "decimo_terceiro":
			tot, err = s.calcularDecimoTerceiro(ctx, tx, comp, rubs, params)
		case "complementar":
			tot, err = s.calcularComplementar(ctx, tx, comp, rubs, params)
		case "rescisao":
			tot, err = s.calcularRescisao(ctx, tx, comp, rubs, params)
		default:
			err = fmt.Errorf("%w: tipo de competência desconhecido %q", domain.ErrValidation, comp.Tipo)
		}
		if err != nil {
			return err
		}

		out, err = s.repo.AtualizarTotaisCompetencia(ctx, tx, compID, tot.bruto, tot.descontos, tot.liquido, tot.fgts, tot.inssPat, tot.rppsPat)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "folha.competencia.calcular", "folha_competencia", out.ID.String(), comp, out))
	})
	return out, err
}

// FecharCompetencia fecha a competência calculada, gera eventos periódicos do eSocial
// (S-1200/S-1202, S-1210 e S-1299) e publica folha.competencia.fechada no Outbox.
func (s *Service) FecharCompetencia(ctx context.Context, compID uuid.UUID, ator string) (domain.Competencia, error) {
	var out domain.Competencia
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		comp, err := s.repo.GetCompetenciaForUpdate(ctx, tx, compID)
		if err != nil {
			return err
		}
		if err := auth.ExigirEscopo(ctx, auth.PermFolhaFechar, auth.InEntidade(comp.EntidadeID)); err != nil {
			return err
		}
		if comp.Status == "fechada" {
			return domain.ErrCompetenciaClosed
		}
		if comp.Status != "calculada" {
			return fmt.Errorf("%w: competência precisa estar calculada antes do fechamento", domain.ErrInvalidTransition)
		}

		ccs, err := s.repo.ListContrachequesTx(ctx, tx, compID)
		if err != nil {
			return err
		}
		if len(ccs) == 0 {
			return fmt.Errorf("%w: não é possível fechar competência sem contracheques calculados", domain.ErrInvalidTransition)
		}

		var totPrevRGPS, totPrevRPPS, totIRRF float64
		for _, cc := range ccs {
			if cc.RegimePrevidencia == "rpps" {
				totPrevRPPS += cc.ValorINSS
			} else {
				totPrevRGPS += cc.ValorINSS
			}
			totIRRF += cc.ValorIRRF
		}
		totPrevRGPS, totPrevRPPS, totIRRF = domain.Round2(totPrevRGPS), domain.Round2(totPrevRPPS), domain.Round2(totIRRF)

		perApur, indApuracao := domain.PeriodoESocial(comp)
		for _, cc := range ccs {
			ccID := cc.ID
			tipoRemun := "S-1200"
			if cc.RegimePrevidencia == "rpps" {
				tipoRemun = "S-1202"
			}
			remPayload, _ := json.Marshal(map[string]any{
				"competencia":     perApur,
				"ind_apuracao":    indApuracao,
				"matricula":       cc.Matricula,
				"pessoa_id":       cc.PessoaID,
				"regime_prev":     cc.RegimePrevidencia,
				"total_proventos": cc.TotalProventos,
				"valor_inss":      cc.ValorINSS,
				"valor_irrf":      cc.ValorIRRF,
				"valor_fgts":      cc.ValorFGTS,
			})
			if _, err := s.repo.InserirEventoESocial(ctx, tx, domain.EventoESocial{
				CompetenciaID:  compID,
				ContrachequeID: &ccID,
				TipoEvento:     tipoRemun,
				Status:         "gerado",
				Payload:        remPayload,
			}); err != nil {
				return err
			}

			pagPayload, _ := json.Marshal(map[string]any{
				"competencia":   perApur,
				"ind_apuracao":  indApuracao,
				"matricula":     cc.Matricula,
				"pessoa_id":     cc.PessoaID,
				"valor_liquido": cc.ValorLiquido,
			})
			if _, err := s.repo.InserirEventoESocial(ctx, tx, domain.EventoESocial{
				CompetenciaID:  compID,
				ContrachequeID: &ccID,
				TipoEvento:     "S-1210",
				Status:         "gerado",
				Payload:        pagPayload,
			}); err != nil {
				return err
			}
		}

		fechPayload, _ := json.Marshal(map[string]any{
			"competencia":         perApur,
			"ind_apuracao":        indApuracao,
			"entidade_id":         comp.EntidadeID,
			"contracheques":       len(ccs),
			"total_bruto":         comp.TotalBruto,
			"total_descontos":     comp.TotalDescontos,
			"total_liquido":       comp.TotalLiquido,
			"total_fgts":          comp.TotalFGTS,
			"total_inss_patronal": comp.TotalINSSPatronal,
			"total_rpps_patronal": comp.TotalRPPSPatronal,
		})
		if _, err := s.repo.InserirEventoESocial(ctx, tx, domain.EventoESocial{
			CompetenciaID: compID,
			TipoEvento:    "S-1299",
			Status:        "gerado",
			Payload:       fechPayload,
		}); err != nil {
			return err
		}

		out, err = s.repo.FecharCompetencia(ctx, tx, compID, ator)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "folha.competencia.fechar", "folha_competencia", out.ID.String(), comp, out)); err != nil {
			return err
		}
		if s.outbox != nil {
			return s.outbox.Write(ctx, tx, "folha.competencia.fechada", "folha_competencia", out.ID.String(), uuid.Nil, map[string]any{
				"competencia_id":      out.ID.String(),
				"entidade_id":         out.EntidadeID.String(),
				"ano":                 out.Ano,
				"mes":                 out.Mes,
				"tipo":                out.Tipo,
				"total_bruto":         out.TotalBruto,
				"total_descontos":     out.TotalDescontos,
				"total_liquido":       out.TotalLiquido,
				"total_fgts":          out.TotalFGTS,
				"total_prev_rgps":     totPrevRGPS,
				"total_prev_rpps":     totPrevRPPS,
				"total_irrf":          totIRRF,
				"total_inss_patronal": out.TotalINSSPatronal,
				"total_rpps_patronal": out.TotalRPPSPatronal,
			})
		}
		return nil
	})
	return out, err
}

// lerCompetencia exige folha:read na entidade da competência.
func (s *Service) lerCompetencia(ctx context.Context, compID uuid.UUID) error {
	comp, err := s.repo.GetCompetencia(ctx, s.pool, compID)
	if err != nil {
		return err
	}
	return auth.ExigirEscopo(ctx, auth.PermFolhaRead, auth.InEntidade(comp.EntidadeID))
}

func (s *Service) ListContracheques(ctx context.Context, compID uuid.UUID) ([]domain.Contracheque, error) {
	if err := s.lerCompetencia(ctx, compID); err != nil {
		return nil, err
	}
	return s.repo.ListContracheques(ctx, s.pool, compID)
}

func (s *Service) ListEventosESocial(ctx context.Context, compID uuid.UUID) ([]domain.EventoESocial, error) {
	if err := s.lerCompetencia(ctx, compID); err != nil {
		return nil, err
	}
	return s.repo.ListEventosESocial(ctx, s.pool, compID)
}

// GetParametrosEntidade devolve as alíquotas previdenciárias/patronais da
// entidade ou os padrões legais quando ainda não parametrizadas.
func (s *Service) GetParametrosEntidade(ctx context.Context, entidadeID uuid.UUID) (domain.ParametrosEntidade, error) {
	out, err := s.repo.GetParametrosEntidade(ctx, s.pool, entidadeID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ParametrosPadrao(entidadeID), nil
	}
	return out, err
}

// SalvarParametrosEntidade cria ou atualiza as alíquotas previdenciárias e
// patronais da entidade com auditoria.
func (s *Service) SalvarParametrosEntidade(ctx context.Context, p domain.ParametrosEntidade) (domain.ParametrosEntidade, error) {
	if err := p.Validar(); err != nil {
		return domain.ParametrosEntidade{}, err
	}
	var out domain.ParametrosEntidade
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.UpsertParametrosEntidade(ctx, tx, p)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "folha.parametros.salvar", "folha_parametros_entidade", out.EntidadeID.String(), nil, out))
	})
	return out, err
}
