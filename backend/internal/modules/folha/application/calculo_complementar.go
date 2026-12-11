package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/folha/domain"
)

// calcularComplementar calcula diferenças/verbas lançadas manualmente na
// competência complementar (sem relançar o salário base mensal).
func (s *Service) calcularComplementar(ctx context.Context, tx pgx.Tx, comp domain.Competencia, rubs rubricasSistema, params domain.ParametrosEntidade) (totaisFolha, error) {
	var tot totaisFolha
	competencia := domain.Competencia1oDia(comp.Ano, comp.Mes)
	fimMes := competencia.AddDate(0, 1, -1)
	vinculos, err := s.repo.ListVinculosAtivos(ctx, tx, comp.EntidadeID, competencia, fimMes)
	if err != nil {
		return tot, err
	}
	manuais, err := s.repo.ListLancamentosManuais(ctx, tx, comp.ID)
	if err != nil {
		return tot, err
	}
	manter := make([]uuid.UUID, 0, len(vinculos))
	for _, v := range vinculos {
		if len(manuais[v.VinculoID]) > 0 {
			manter = append(manter, v.VinculoID)
		}
	}
	if err := s.repo.RemoverContrachequesFora(ctx, tx, comp.ID, manter); err != nil {
		return tot, err
	}
	dependentes, err := s.repo.ListDependentesIRRF(ctx, tx, comp.EntidadeID, competencia, fimMes)
	if err != nil {
		return tot, err
	}
	deduzidos := map[uuid.UUID]bool{}

	for _, v := range vinculos {
		itensMan := manuais[v.VinculoID]
		if len(itensMan) == 0 {
			continue
		}
		var proventos, descontos, baseINSS, baseIRRFProv, baseFGTS float64
		for _, m := range itensMan {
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
		valINSS := domain.CalcularPrevidenciaServidor(baseINSS, v.RegimePrevidencia, competencia, params.AliquotaRPPSServidor)
		valINSSPat, valRPPSPat := domain.CalcularEncargosPatronais(baseINSS, v.RegimePrevidencia, params)
		nDep := 0
		if !deduzidos[v.PessoaID] {
			nDep = domain.ContarDependentesIRRF(dependentes[v.PessoaID], comp.Ano)
			deduzidos[v.PessoaID] = true
		}
		irrf := domain.CalcularIRRFNaCompetencia(baseIRRFProv, valINSS, nDep, competencia)
		valFGTS := domain.CalcularFGTS(baseFGTS, v.RegimeTrabalho)
		descontos = domain.Round2(descontos + valINSS + irrf.Valor)
		liquido := domain.Round2(proventos - descontos)
		if liquido < 0 {
			return tot, fmt.Errorf("%w: líquido negativo na complementar da matrícula %s", domain.ErrValidation, v.Matricula)
		}
		cc := domain.Contracheque{
			CompetenciaID: comp.ID, VinculoID: v.VinculoID, PessoaID: v.PessoaID,
			RegimeTrabalho: v.RegimeTrabalho, RegimePrevidencia: v.RegimePrevidencia,
			SalarioBase: v.SalarioMensal, TotalProventos: proventos, TotalDescontos: descontos,
			ValorLiquido: liquido, BaseINSS: baseINSS, ValorINSS: valINSS,
			BaseIRRF: irrf.Base, ValorIRRF: irrf.Valor, BaseFGTS: baseFGTS, ValorFGTS: valFGTS,
			ValorINSSPatronal: valINSSPat, ValorRPPSPatronal: valRPPSPat,
		}
		itens := []domain.ItemFolha{
			{RubricaID: rubs.inss, Referencia: baseINSS, Valor: valINSS},
			{RubricaID: rubs.irrf, Referencia: irrf.Base, Valor: irrf.Valor},
			{RubricaID: rubs.fgts, Referencia: 8, Valor: valFGTS},
		}
		if err := s.gravarContracheque(ctx, tx, cc, itens); err != nil {
			return tot, err
		}
		tot.somar(proventos, descontos, liquido, valFGTS, valINSSPat, valRPPSPat)
	}
	return tot, nil
}
