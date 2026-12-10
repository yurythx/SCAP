package application_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

// Os dependentes do RH reduzem o IRRF, e quem tem dois vínculos no órgão os
// deduz uma vez só (no primeiro vínculo pela matrícula). Dependente com
// vigência encerrada antes da competência, sem dedução marcada ou filho que
// já passou da idade não contam.
func TestDependentesDoRHNoIRRF(t *testing.T) {
	e := novoEnv(t)
	v := dbtest.VinculoCom(t, e.pool, "clt", "rgps", 8000)
	var segundo uuid.UUID
	if err := e.pool.QueryRow(e.ctx, `INSERT INTO rh_vinculos (pessoa_id, entidade_id, cargo_id, matricula, regime_trabalho, regime_previdencia, salario_mensal, data_admissao)
		VALUES ($1, $2, $3, $4, 'clt', 'rgps', 8000, '2020-01-01') RETURNING id`, v.PessoaID, v.EntidadeID, v.CargoID, "ZZ-"+uuid.NewString()[:8]).Scan(&segundo); err != nil {
		t.Fatal(err)
	}
	dep := func(parentesco, nascimento, inicio string, fim any, deduz bool) {
		t.Helper()
		p := dbtest.Pessoa(t, e.pool)
		if nascimento != "" {
			if _, err := e.pool.Exec(e.ctx, `UPDATE pessoas SET nascimento = $2 WHERE id = $1`, p, nascimento); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := e.pool.Exec(e.ctx, `INSERT INTO rh_dependentes (servidor_pessoa_id, dependente_pessoa_id, parentesco, deduz_irrf, inicio, fim)
			VALUES ($1, $2, $3, $4, $5, $6)`, v.PessoaID, p, parentesco, deduz, inicio, fim); err != nil {
			t.Fatal(err)
		}
	}
	dep("conjuge", "", "2020-01-01", nil, true)         // conta
	dep("filho", "2015-02-01", "2020-01-01", nil, true) // conta
	dep("filho", "2000-02-01", "2020-01-01", nil, true) // 25 anos em 2025: não conta
	dep("pais", "", "2020-01-01", "2025-05-31", true)   // vigência acabou antes de junho
	dep("avos", "", "2020-01-01", nil, false)           // sem dedução marcada

	c := e.comp(v.EntidadeID, "")
	s := e.real()
	if _, err := s.CalcularCompetencia(e.ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	ccs, err := s.ListContracheques(e.ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	comp := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	for _, cc := range ccs {
		want := 0
		if cc.VinculoID == v.ID {
			want = 2
		}
		esperado := domain.CalcularIRRFNaCompetencia(cc.BaseINSS, cc.ValorINSS, want, comp)
		if cc.ValorIRRF != esperado.Valor || cc.BaseIRRF != esperado.Base {
			t.Errorf("vínculo %s: IRRF %.2f base %.2f, esperado %d dependentes → %.2f base %.2f",
				cc.VinculoID, cc.ValorIRRF, cc.BaseIRRF, want, esperado.Valor, esperado.Base)
		}
	}
	if len(ccs) != 2 {
		t.Fatalf("esperava 2 contracheques, veio %d", len(ccs))
	}
}
