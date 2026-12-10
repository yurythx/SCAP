package application_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

// ferias registra um afastamento de férias para o vínculo.
func (e *env) ferias(vinculo uuid.UUID, inicio, fim, status string) {
	e.t.Helper()
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO rh_afastamentos (vinculo_id, tipo, inicio, fim, status) VALUES ($1, 'ferias', $2, $3, $4)`,
		vinculo, inicio, fim, status); err != nil {
		e.t.Fatal(err)
	}
}

// As férias aprovadas no RH saem do salário do mês e são pagas como férias
// + 1/3 no mês de gozo. A contribuição é uma só, sobre a base do mês (no RPPS
// sem o 1/3), e o IRRF das férias é calculado em separado. Férias só
// solicitadas não mudam nada.
func TestFeriasNaFolhaMensal(t *testing.T) {
	e := novoEnv(t)
	ent := dbtest.Entidade(t, e.pool)
	clt := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 6000)
	est := dbtest.VinculoEm(t, e.pool, ent, "estatutario", "rpps", 6000)
	pend := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 6000)
	e.ferias(clt.ID, "2025-06-11", "2025-07-10", "aprovado") // 20 dias em junho
	e.ferias(est.ID, "2025-06-01", "2025-06-30", "aprovado") // junho inteiro
	e.ferias(pend.ID, "2025-06-01", "2025-06-30", "solicitado")

	c := e.comp(ent, "mensal")
	s := e.real()
	if _, err := s.CalcularCompetencia(e.ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	ccs, err := s.ListContracheques(e.ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ccs) != 3 {
		t.Fatalf("esperava 3 contracheques, veio %d", len(ccs))
	}
	comp := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	type esperado struct{ salario, ferias, terco, basePrev float64 }
	casos := map[uuid.UUID]esperado{
		clt.ID:  {2000, 4000, 1333.33, 7333.33},
		est.ID:  {0, 6000, 2000, 6000},
		pend.ID: {6000, 0, 0, 6000},
	}
	for _, cc := range ccs {
		x := casos[cc.VinculoID]
		valFerias := domain.Round2(x.ferias + x.terco)
		if cc.TotalProventos != domain.Round2(x.salario+valFerias) {
			t.Errorf("%s: proventos %.2f", cc.VinculoID, cc.TotalProventos)
		}
		if cc.BaseINSS != x.basePrev {
			t.Errorf("%s: base previdência %.2f, esperado %.2f", cc.VinculoID, cc.BaseINSS, x.basePrev)
		}
		if cc.BaseFGTS != domain.Round2(x.salario+valFerias) {
			t.Errorf("%s: base FGTS %.2f", cc.VinculoID, cc.BaseFGTS)
		}
		prevFerias := x.ferias
		if cc.RegimePrevidencia == "rgps" {
			prevFerias = valFerias
		}
		inssM, inssF := domain.RatearPrevidencia(cc.ValorINSS, cc.BaseINSS, prevFerias)
		irrf := domain.CalcularIRRFNaCompetencia(x.salario, inssM, 0, comp).Valor +
			domain.CalcularIRRFNaCompetencia(valFerias, inssF, 0, comp).Valor
		if cc.ValorIRRF != domain.Round2(irrf) {
			t.Errorf("%s: IRRF %.2f, esperado %.2f (mensal e férias em separado)", cc.VinculoID, cc.ValorIRRF, irrf)
		}
		if cc.ValorLiquido != domain.Round2(cc.TotalProventos-cc.TotalDescontos) {
			t.Errorf("%s: líquido inconsistente", cc.VinculoID)
		}
	}

	// Férias, 1/3 e IRRF de férias aparecem em rubricas próprias.
	var itens int
	if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM folha_itens i JOIN folha_rubricas r ON r.id = i.rubrica_id
		JOIN folha_contracheques cc ON cc.id = i.contracheque_id
		WHERE cc.competencia_id = $1 AND r.codigo IN ('0002','0003','0903')`, c.ID).Scan(&itens); err != nil {
		t.Fatal(err)
	}
	if itens != 6 {
		t.Errorf("esperava 6 itens de férias (férias, 1/3 e IRRF nos dois vínculos), veio %d", itens)
	}
}
