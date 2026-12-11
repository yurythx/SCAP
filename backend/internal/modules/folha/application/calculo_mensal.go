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
	bruto, descontos, liquido, fgts, inssPat, rppsPat float64
}

func (t *totaisFolha) somar(bruto, descontos, liquido, fgts, inssPat, rppsPat float64) {
	t.bruto = domain.Round2(t.bruto + bruto)
	t.descontos = domain.Round2(t.descontos + descontos)
	t.liquido = domain.Round2(t.liquido + liquido)
	t.fgts = domain.Round2(t.fgts + fgts)
	t.inssPat = domain.Round2(t.inssPat + inssPat)
	t.rppsPat = domain.Round2(t.rppsPat + rppsPat)
}

// calcularMensal calcula a folha mensal de todos os vínculos da competência.
func (s *Service) calcularMensal(ctx context.Context, tx pgx.Tx, comp domain.Competencia, rubs rubricasSistema, params domain.ParametrosEntidade) (totaisFolha, error) {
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
	ferias, err := s.repo.ListFeriasAprovadas(ctx, tx, comp.EntidadeID, competencia, fimMes)
	if err != nil {
		return tot, err
	}
	licencas, err := s.repo.ListLicencasMedicasAprovadas(ctx, tx, comp.EntidadeID, competencia, fimMes)
	if err != nil {
		return tot, err
	}
	faltas, err := s.repo.ListHorasFaltaHomologadas(ctx, tx, comp.EntidadeID, fmt.Sprintf("%04d-%02d", comp.Ano, comp.Mes))
	if err != nil {
		return tot, err
	}
	rubFerias, err := s.repo.EnsureRubricaSistema(ctx, tx, "0002", "Férias", "provento", "1016", true, true, true)
	if err != nil {
		return tot, err
	}
	rubTerco, err := s.repo.EnsureRubricaSistema(ctx, tx, "0003", "1/3 Constitucional de Férias", "provento", "1017", true, true, true)
	if err != nil {
		return tot, err
	}
	rubIRRFFerias, err := s.repo.EnsureRubricaSistema(ctx, tx, "0903", "IRRF sobre Férias", "desconto", "9203", false, false, false)
	if err != nil {
		return tot, err
	}
	rubFaltas, err := s.repo.EnsureRubricaSistema(ctx, tx, "0904", "Faltas / Atrasos (Frequência)", "desconto", "9207", false, false, false)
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
		// Dias de férias aprovadas no RH saem do salário e são pagos como
		// férias + 1/3 no mês de gozo (HANDOFF §6.7.3). Licença médica > 15
		// dias passa a benefício previdenciário (Lei 8.213/91 art. 60, §3º).
		diasFerias := min(domain.DiasFeriasNoMes(comp.Ano, comp.Mes, ferias[v.VinculoID]), dias)
		diasBen := min(domain.DiasBeneficioNoMes(comp.Ano, comp.Mes, licencas[v.VinculoID]), dias-diasFerias)
		salarioMes := domain.Round2(v.SalarioMensal / 30 * float64(dias-diasFerias-diasBen))
		valFerias := domain.ValorFerias(v.SalarioMensal, diasFerias)
		valTerco := domain.TercoFerias(valFerias)
		horasFalta := faltas[v.VinculoID]
		valFalta := domain.CalcularDescontoFaltas(v.SalarioMensal, salarioMes, horasFalta, v.CargaHorariaSemanal)
		proventos := salarioMes
		descontos := valFalta
		baseINSS := max(0, domain.Round2(proventos-valFalta))
		baseIRRFProv := max(0, domain.Round2(proventos-valFalta))
		baseFGTS := max(0, domain.Round2(proventos-valFalta+valFerias+valTerco))
		// Base previdenciária das férias: o 1/3 fica fora no RPPS (Tema 163).
		basePrevFerias := valFerias
		if domain.TercoIncidePrevidencia(v.RegimePrevidencia) {
			basePrevFerias = domain.Round2(valFerias + valTerco)
		}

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

		proventos = domain.Round2(proventos + valFerias + valTerco)
		baseINSS = domain.Round2(baseINSS + basePrevFerias)
		// Contribuição única sobre a base do mês (salário + férias); a parte
		// das férias é separada só para deduzir no IRRF de férias.
		valINSS := domain.CalcularPrevidenciaServidor(baseINSS, v.RegimePrevidencia, competencia, params.AliquotaRPPSServidor)
		valINSSPat, valRPPSPat := domain.CalcularEncargosPatronais(baseINSS, v.RegimePrevidencia, params)
		inssMensal, inssFerias := domain.RatearPrevidencia(valINSS, baseINSS, basePrevFerias)
		nDep := 0
		if !deduzidos[v.PessoaID] {
			nDep = domain.ContarDependentesIRRF(dependentes[v.PessoaID], comp.Ano)
			deduzidos[v.PessoaID] = true
		}
		irrf := domain.CalcularIRRFNaCompetencia(baseIRRFProv, inssMensal, nDep, competencia)
		baseIRRF, valIRRF := irrf.Base, irrf.Valor
		// IRRF de férias em separado dos demais rendimentos do mês.
		irrfFerias := domain.CalcularIRRFNaCompetencia(domain.Round2(valFerias+valTerco), inssFerias, nDep, competencia)
		valFGTS := domain.CalcularFGTS(baseFGTS, v.RegimeTrabalho)

		descontos = domain.Round2(descontos + valINSS + valIRRF + irrfFerias.Valor)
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
			BaseIRRF:          domain.Round2(baseIRRF + irrfFerias.Base),
			ValorIRRF:         domain.Round2(valIRRF + irrfFerias.Valor),
			BaseFGTS:          baseFGTS,
			ValorFGTS:         valFGTS,
			ValorINSSPatronal: valINSSPat,
			ValorRPPSPatronal: valRPPSPat,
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
		if diasFerias > 0 {
			if _, err := s.repo.InserirItem(ctx, tx, domain.ItemFolha{
				ContrachequeID: cc.ID, RubricaID: rubFerias, Referencia: float64(diasFerias), Valor: valFerias, Origem: "automatica",
			}); err != nil {
				return tot, err
			}
			if _, err := s.repo.InserirItem(ctx, tx, domain.ItemFolha{
				ContrachequeID: cc.ID, RubricaID: rubTerco, Referencia: valFerias, Valor: valTerco, Origem: "automatica",
			}); err != nil {
				return tot, err
			}
		}
		if irrfFerias.Valor > 0 {
			if _, err := s.repo.InserirItem(ctx, tx, domain.ItemFolha{
				ContrachequeID: cc.ID, RubricaID: rubIRRFFerias, Referencia: irrfFerias.Base, Valor: irrfFerias.Valor, Origem: "automatica",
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
		if valFalta > 0 {
			if _, err := s.repo.InserirItem(ctx, tx, domain.ItemFolha{
				ContrachequeID: cc.ID, RubricaID: rubFaltas, Referencia: horasFalta, Valor: valFalta, Origem: "automatica",
			}); err != nil {
				return tot, err
			}
		}

		tot.somar(proventos, descontos, liquido, valFGTS, valINSSPat, valRPPSPat)
	}
	return tot, nil
}
