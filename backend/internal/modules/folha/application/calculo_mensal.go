package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/folha/domain"
)

// rubricasSistema são as rubricas automáticas garantidas antes do cálculo.
type rubricasSistema struct {
	sal, inss, irrf, fgts uuid.UUID
}

// totaisFolha acumula os totais da competência.
type totaisFolha struct {
	bruto, descontos, liquido, fgts float64
}

func (t *totaisFolha) somar(bruto, descontos, liquido, fgts float64) {
	t.bruto = domain.Round2(t.bruto + bruto)
	t.descontos = domain.Round2(t.descontos + descontos)
	t.liquido = domain.Round2(t.liquido + liquido)
	t.fgts = domain.Round2(t.fgts + fgts)
}

// calcularMensal calcula a folha mensal de todos os vínculos da competência.
func (s *Service) calcularMensal(ctx context.Context, tx pgx.Tx, comp domain.Competencia, rubs rubricasSistema) (totaisFolha, error) {
	var tot totaisFolha
	competencia := domain.Competencia1oDia(comp.Ano, comp.Mes)
	fimMes := competencia.AddDate(0, 1, -1)
	vinculos, err := s.repo.ListVinculosAtivos(ctx, tx, comp.EntidadeID, competencia, fimMes)
	if err != nil {
		return tot, err
	}
	manter := make([]uuid.UUID, 0, len(vinculos))
	for _, v := range vinculos {
		manter = append(manter, v.VinculoID)
	}
	if err := s.repo.RemoverContrachequesFora(ctx, tx, comp.ID, manter); err != nil {
		return tot, err
	}
	manuais, err := s.repo.ListLancamentosManuais(ctx, tx, comp.ID)
	if err != nil {
		return tot, err
	}
	dependentes, err := s.repo.ListDependentesIRRF(ctx, tx, comp.EntidadeID, competencia, fimMes)
	if err != nil {
		return tot, err
	}
	// Quem tem dois vínculos no órgão deduz os dependentes uma vez só (no
	// primeiro vínculo pela matrícula); ver HANDOFF §6.7 sobre somar vínculos.
	deduzidos := map[uuid.UUID]bool{}

	for _, v := range vinculos {
		// Mês comercial de 30 dias, proporcional à admissão e ao
		// desligamento no mês (2ª auditoria, B2).
		dias := domain.DiasNoMes(comp.Ano, comp.Mes, &v.DataAdmissao, v.DataDesligamento)
		salarioMes := domain.Round2(v.SalarioMensal / 30 * float64(dias))
		proventos := salarioMes
		descontos := 0.0
		baseINSS := proventos
		baseIRRFProv := proventos
		baseFGTS := proventos

		for _, m := range manuais[v.VinculoID] {
			switch m.Natureza {
			case "provento":
				proventos = domain.Round2(proventos + m.Valor)
				if m.IncideINSS {
					baseINSS = domain.Round2(baseINSS + m.Valor)
				}
				if m.IncideIRRF {
					baseIRRFProv = domain.Round2(baseIRRFProv + m.Valor)
				}
				if m.IncideFGTS {
					baseFGTS = domain.Round2(baseFGTS + m.Valor)
				}
			case "desconto":
				descontos = domain.Round2(descontos + m.Valor)
			}
		}

		valINSS := domain.CalcularPrevidenciaNaCompetencia(baseINSS, v.RegimePrevidencia, competencia)
		nDep := 0
		if !deduzidos[v.PessoaID] {
			nDep = domain.ContarDependentesIRRF(dependentes[v.PessoaID], comp.Ano)
			deduzidos[v.PessoaID] = true
		}
		irrf := domain.CalcularIRRFNaCompetencia(baseIRRFProv, valINSS, nDep, competencia)
		baseIRRF, valIRRF := irrf.Base, irrf.Valor
		valFGTS := domain.CalcularFGTS(baseFGTS, v.RegimeTrabalho)

		descontos = domain.Round2(descontos + valINSS + valIRRF)
		liquido := domain.Round2(proventos - descontos)
		if liquido < 0 {
			// Descontos maiores que os proventos: não zerar em silêncio.
			return tot, fmt.Errorf("%w: líquido negativo na matrícula %s (descontos %.2f > proventos %.2f); revise os lançamentos", domain.ErrValidation, v.Matricula, descontos, proventos)
		}

		cc, err := s.repo.UpsertContracheque(ctx, tx, domain.Contracheque{
			CompetenciaID:     comp.ID,
			VinculoID:         v.VinculoID,
			PessoaID:          v.PessoaID,
			RegimeTrabalho:    v.RegimeTrabalho,
			RegimePrevidencia: v.RegimePrevidencia,
			SalarioBase:       v.SalarioMensal,
			TotalProventos:    proventos,
			TotalDescontos:    descontos,
			ValorLiquido:      liquido,
			BaseINSS:          baseINSS,
			ValorINSS:         valINSS,
			BaseIRRF:          baseIRRF,
			ValorIRRF:         valIRRF,
			BaseFGTS:          baseFGTS,
			ValorFGTS:         valFGTS,
		})
		if err != nil {
			return tot, err
		}
		if err := s.repo.LimparItensAutomaticos(ctx, tx, cc.ID); err != nil {
			return tot, err
		}
		if salarioMes > 0 {
			if _, err := s.repo.InserirItem(ctx, tx, domain.ItemFolha{
				ContrachequeID: cc.ID, RubricaID: rubs.sal, Referencia: float64(dias), Valor: salarioMes, Origem: "automatica",
			}); err != nil {
				return tot, err
			}
		}
		if valINSS > 0 {
			if _, err := s.repo.InserirItem(ctx, tx, domain.ItemFolha{
				ContrachequeID: cc.ID, RubricaID: rubs.inss, Referencia: baseINSS, Valor: valINSS, Origem: "automatica",
			}); err != nil {
				return tot, err
			}
		}
		if valIRRF > 0 {
			if _, err := s.repo.InserirItem(ctx, tx, domain.ItemFolha{
				ContrachequeID: cc.ID, RubricaID: rubs.irrf, Referencia: baseIRRF, Valor: valIRRF, Origem: "automatica",
			}); err != nil {
				return tot, err
			}
		}
		if valFGTS > 0 {
			if _, err := s.repo.InserirItem(ctx, tx, domain.ItemFolha{
				ContrachequeID: cc.ID, RubricaID: rubs.fgts, Referencia: 8, Valor: valFGTS, Origem: "automatica",
			}); err != nil {
				return tot, err
			}
		}

		tot.somar(proventos, descontos, liquido, valFGTS)
	}
	return tot, nil
}
