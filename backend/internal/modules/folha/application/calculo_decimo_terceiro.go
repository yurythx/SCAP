package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/folha/domain"
)

// calcularDecimoTerceiro calcula a 1ª parcela (mês 1 a 11) ou a parcela final
// (mês 12 ou 13) do 13º salário. Regras em domain/decimo_terceiro.go.
func (s *Service) calcularDecimoTerceiro(ctx context.Context, tx pgx.Tx, comp domain.Competencia, rubs rubricasSistema, params domain.ParametrosEntidade) (totaisFolha, error) {
	var tot totaisFolha
	adiant := domain.Adiantamento13(comp.Mes)

	// Uma 1ª parcela e uma parcela final por ano (contam as já calculadas ou
	// fechadas); a final só desconta adiantamento pago (competência fechada).
	outras, err := s.repo.ListOutras13DoAno(ctx, tx, comp.EntidadeID, comp.Ano, comp.ID)
	if err != nil {
		return tot, err
	}
	for _, o := range outras {
		if o.Status == "aberta" {
			continue // criada e nunca calculada: não paga nada nem bloqueia
		}
		switch {
		case adiant && domain.Adiantamento13(o.Mes):
			return tot, fmt.Errorf("%w: já existe a 1ª parcela do 13º de %d (mês %d)", domain.ErrDuplicate, comp.Ano, o.Mes)
		case adiant:
			return tot, fmt.Errorf("%w: a parcela final do 13º de %d já existe; a 1ª parcela vem antes dela", domain.ErrInvalidTransition, comp.Ano)
		case !domain.Adiantamento13(o.Mes):
			return tot, fmt.Errorf("%w: já existe a parcela final do 13º de %d (mês %d)", domain.ErrDuplicate, comp.Ano, o.Mes)
		case o.Status != "fechada":
			return tot, fmt.Errorf("%w: feche a 1ª parcela do 13º (mês %d) antes de calcular a final: só o adiantamento pago é descontado", domain.ErrValidation, o.Mes)
		}
	}

	manuais, err := s.repo.ListLancamentosManuais(ctx, tx, comp.ID)
	if err != nil {
		return tot, err
	}
	if adiant && len(manuais) > 0 {
		return tot, fmt.Errorf("%w: a 1ª parcela do 13º não aceita lançamentos manuais (médias e variáveis entram na parcela final)", domain.ErrValidation)
	}

	// Na 1ª parcela entra quem está no órgão no mês do pagamento; na final,
	// quem está em dezembro (quem sai antes recebe o 13º na rescisão).
	mesRef := comp.Mes
	if !adiant {
		mesRef = 12
	}
	ini := domain.Competencia1oDia(comp.Ano, mesRef)
	fim := ini.AddDate(0, 1, -1)
	vinculos, err := s.repo.ListVinculosAtivos(ctx, tx, comp.EntidadeID, ini, fim)
	if err != nil {
		return tot, err
	}
	iniAno := domain.Competencia1oDia(comp.Ano, 1)
	fimAno := domain.Competencia1oDia(comp.Ano, 12).AddDate(0, 1, -1)
	licencas, err := s.repo.ListLicencasMedicasAprovadas(ctx, tx, comp.EntidadeID, iniAno, fimAno)
	if err != nil {
		return tot, err
	}
	avos := map[uuid.UUID]int{}
	manter := make([]uuid.UUID, 0, len(vinculos))
	for _, v := range vinculos {
		avos[v.VinculoID] = domain.AvosDecimoTerceiroComAfastamentos(comp.Ano, 12, v.DataAdmissao, v.DataDesligamento, licencas[v.VinculoID])
		if avos[v.VinculoID] > 0 || len(manuais[v.VinculoID]) > 0 {
			manter = append(manter, v.VinculoID)
		}
	}
	if err := s.repo.RemoverContrachequesFora(ctx, tx, comp.ID, manter); err != nil {
		return tot, err
	}

	rub13, err := s.repo.EnsureRubricaSistema(ctx, tx, "0010", "13º Salário", "provento", "5001", true, true, true)
	if err != nil {
		return tot, err
	}
	rubAdiant, err := s.repo.EnsureRubricaSistema(ctx, tx, "0011", "13º Salário — Adiantamento", "provento", "5504", false, false, true)
	if err != nil {
		return tot, err
	}
	rubDescAdiant, err := s.repo.EnsureRubricaSistema(ctx, tx, "0911", "13º Salário — Desconto do adiantamento", "desconto", "9214", false, false, true)
	if err != nil {
		return tot, err
	}

	var adiantados map[uuid.UUID]float64
	var dependentes map[uuid.UUID][]domain.DependenteIRRF
	if !adiant {
		if adiantados, err = s.repo.Adiantamentos13Pagos(ctx, tx, comp.EntidadeID, comp.Ano); err != nil {
			return tot, err
		}
		if dependentes, err = s.repo.ListDependentesIRRF(ctx, tx, comp.EntidadeID, ini, fim); err != nil {
			return tot, err
		}
	}
	// IRRF e INSS do 13º usam as tabelas de dezembro do ano.
	dezembro := domain.Competencia1oDia(comp.Ano, 12)
	deduzidos := map[uuid.UUID]bool{}

	for _, v := range vinculos {
		a := avos[v.VinculoID]
		if a == 0 && len(manuais[v.VinculoID]) == 0 {
			continue
		}
		cc := domain.Contracheque{
			CompetenciaID: comp.ID, VinculoID: v.VinculoID, PessoaID: v.PessoaID,
			RegimeTrabalho: v.RegimeTrabalho, RegimePrevidencia: v.RegimePrevidencia, SalarioBase: v.SalarioMensal,
		}
		var itens []domain.ItemFolha
		if adiant {
			valor := domain.ValorAdiantamento13(v.SalarioMensal, a)
			fgts := domain.CalcularFGTS(valor, v.RegimeTrabalho)
			cc.TotalProventos, cc.ValorLiquido, cc.BaseFGTS, cc.ValorFGTS = valor, valor, valor, fgts
			itens = append(itens,
				domain.ItemFolha{RubricaID: rubAdiant, Referencia: float64(a), Valor: valor},
				domain.ItemFolha{RubricaID: rubs.fgts, Referencia: 8, Valor: fgts})
		} else {
			integral := domain.Valor13(v.SalarioMensal, a)
			proventos, baseINSS, baseIRRF, baseFGTS, descontos := integral, integral, integral, integral, 0.0
			for _, m := range manuais[v.VinculoID] {
				switch m.Natureza {
				case "provento":
					proventos = domain.Round2(proventos + m.Valor)
					if m.IncideINSS {
						baseINSS = domain.Round2(baseINSS + m.Valor)
					}
					if m.IncideIRRF {
						baseIRRF = domain.Round2(baseIRRF + m.Valor)
					}
					if m.IncideFGTS {
						baseFGTS = domain.Round2(baseFGTS + m.Valor)
					}
				case "desconto":
					descontos = domain.Round2(descontos + m.Valor)
				}
			}
			inss := domain.CalcularPrevidenciaServidor(baseINSS, v.RegimePrevidencia, dezembro, params.AliquotaRPPSServidor)
			inssPat, rppsPat := domain.CalcularEncargosPatronais(baseINSS, v.RegimePrevidencia, params)
			nDep := 0
			if !deduzidos[v.PessoaID] {
				nDep = domain.ContarDependentesIRRF(dependentes[v.PessoaID], comp.Ano)
				deduzidos[v.PessoaID] = true
			}
			irrf := domain.CalcularIRRFNaCompetencia(baseIRRF, inss, nDep, dezembro)
			adiantado := adiantados[v.VinculoID]
			baseFGTS = domain.Round2(baseFGTS - adiantado)
			if baseFGTS < 0 {
				baseFGTS = 0
			}
			fgts := domain.CalcularFGTS(baseFGTS, v.RegimeTrabalho)
			descontos = domain.Round2(descontos + inss + irrf.Valor + adiantado)
			liquido := domain.Round2(proventos - descontos)
			if liquido < 0 {
				return tot, fmt.Errorf("%w: líquido negativo no 13º da matrícula %s (adiantamento %.2f maior que o devido?); revise", domain.ErrValidation, v.Matricula, adiantado)
			}
			cc.TotalProventos, cc.TotalDescontos, cc.ValorLiquido = proventos, descontos, liquido
			cc.BaseINSS, cc.ValorINSS, cc.BaseIRRF, cc.ValorIRRF = baseINSS, inss, irrf.Base, irrf.Valor
			cc.BaseFGTS, cc.ValorFGTS = baseFGTS, fgts
			cc.ValorINSSPatronal, cc.ValorRPPSPatronal = inssPat, rppsPat
			itens = append(itens,
				domain.ItemFolha{RubricaID: rub13, Referencia: float64(a), Valor: integral},
				domain.ItemFolha{RubricaID: rubs.inss, Referencia: baseINSS, Valor: inss},
				domain.ItemFolha{RubricaID: rubs.irrf, Referencia: irrf.Base, Valor: irrf.Valor},
				domain.ItemFolha{RubricaID: rubDescAdiant, Referencia: 0, Valor: adiantado},
				domain.ItemFolha{RubricaID: rubs.fgts, Referencia: 8, Valor: fgts})
		}
		if err := s.gravarContracheque(ctx, tx, cc, itens); err != nil {
			return tot, err
		}
		tot.somar(cc.TotalProventos, cc.TotalDescontos, cc.ValorLiquido, cc.ValorFGTS, cc.ValorINSSPatronal, cc.ValorRPPSPatronal)
	}
	return tot, nil
}

// gravarContracheque grava o contracheque e refaz seus itens automáticos
// (itens de valor zero não são gravados; os manuais ficam).
func (s *Service) gravarContracheque(ctx context.Context, tx pgx.Tx, cc domain.Contracheque, itens []domain.ItemFolha) error {
	salvo, err := s.repo.UpsertContracheque(ctx, tx, cc)
	if err != nil {
		return err
	}
	if err := s.repo.LimparItensAutomaticos(ctx, tx, salvo.ID); err != nil {
		return err
	}
	for _, it := range itens {
		if it.Valor <= 0 {
			continue
		}
		it.ContrachequeID, it.Origem = salvo.ID, "automatica"
		if _, err := s.repo.InserirItem(ctx, tx, it); err != nil {
			return err
		}
	}
	return nil
}
