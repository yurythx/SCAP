package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/folha/domain"
)

// calcularRescisao calcula as verbas rescisórias dos vínculos desligados na
// competência: saldo de salário, 13º proporcional (descontando adiantamento
// pago) e férias proporcionais indenizadas + 1/3 (isentas de INSS/IRRF/FGTS).
func (s *Service) calcularRescisao(ctx context.Context, tx pgx.Tx, comp domain.Competencia, rubs rubricasSistema, params domain.ParametrosEntidade) (totaisFolha, error) {
	var tot totaisFolha
	competencia := domain.Competencia1oDia(comp.Ano, comp.Mes)
	fimMes := competencia.AddDate(0, 1, -1)
	vinculos, err := s.repo.ListVinculosAtivos(ctx, tx, comp.EntidadeID, competencia, fimMes)
	if err != nil {
		return tot, err
	}
	desligados := make([]domain.VinculoAtivo, 0)
	manter := make([]uuid.UUID, 0)
	for _, v := range vinculos {
		if v.DataDesligamento != nil && !v.DataDesligamento.Before(competencia) && !v.DataDesligamento.After(fimMes) {
			desligados = append(desligados, v)
			manter = append(manter, v.VinculoID)
		}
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
	iniAno := domain.Competencia1oDia(comp.Ano, 1)
	licencas, err := s.repo.ListLicencasMedicasAprovadas(ctx, tx, comp.EntidadeID, iniAno, fimMes)
	if err != nil {
		return tot, err
	}
	adiantados, err := s.repo.Adiantamentos13Pagos(ctx, tx, comp.EntidadeID, comp.Ano)
	if err != nil {
		return tot, err
	}
	rub13Prop, err := s.repo.EnsureRubricaSistema(ctx, tx, "0012", "13º Salário Proporcional (Rescisão)", "provento", "5001", true, true, true)
	if err != nil {
		return tot, err
	}
	rubDescAdiant, err := s.repo.EnsureRubricaSistema(ctx, tx, "0911", "13º Salário — Desconto do adiantamento", "desconto", "9214", false, false, true)
	if err != nil {
		return tot, err
	}
	rubFeriasProp, err := s.repo.EnsureRubricaSistema(ctx, tx, "0013", "Férias Proporcionais (Rescisão)", "provento", "1020", false, false, false)
	if err != nil {
		return tot, err
	}
	rubTercoResc, err := s.repo.EnsureRubricaSistema(ctx, tx, "0014", "1/3 Férias Proporcionais (Rescisão)", "provento", "1021", false, false, false)
	if err != nil {
		return tot, err
	}
	deduzidos := map[uuid.UUID]bool{}

	for _, v := range desligados {
		dias := domain.DiasNoMes(comp.Ano, comp.Mes, &v.DataAdmissao, v.DataDesligamento)
		diasBen := min(domain.DiasBeneficioNoMes(comp.Ano, comp.Mes, licencas[v.VinculoID]), dias)
		saldoSal := domain.Round2(v.SalarioMensal / 30 * float64(dias-diasBen))
		avos13 := domain.AvosDecimoTerceiroComAfastamentos(comp.Ano, comp.Mes, v.DataAdmissao, v.DataDesligamento, licencas[v.VinculoID])
		val13 := domain.Valor13(v.SalarioMensal, avos13)
		adiantado := adiantados[v.VinculoID]
		avosFerias := domain.AvosFeriasProporcionais(v.DataAdmissao, *v.DataDesligamento)
		valFerias := domain.Round2(v.SalarioMensal * float64(avosFerias) / 12)
		valTerco := domain.TercoFerias(valFerias)

		proventos := domain.Round2(saldoSal + val13 + valFerias + valTerco)
		baseINSS := domain.Round2(saldoSal + val13)
		baseIRRFProv := domain.Round2(saldoSal + val13)
		baseFGTS := max(0, domain.Round2(saldoSal+val13-adiantado))
		descontos := adiantado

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
			return tot, fmt.Errorf("%w: líquido negativo na rescisão da matrícula %s", domain.ErrValidation, v.Matricula)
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
			{RubricaID: rubs.sal, Referencia: float64(dias - diasBen), Valor: saldoSal},
			{RubricaID: rub13Prop, Referencia: float64(avos13), Valor: val13},
			{RubricaID: rubDescAdiant, Referencia: 0, Valor: adiantado},
			{RubricaID: rubFeriasProp, Referencia: float64(avosFerias), Valor: valFerias},
			{RubricaID: rubTercoResc, Referencia: valFerias, Valor: valTerco},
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
