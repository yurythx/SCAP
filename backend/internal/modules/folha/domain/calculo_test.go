package domain

import (
	"math"
	"testing"
	"time"
)

func comp(a, m int) time.Time { return Competencia1oDia(a, m) }

func perto(t *testing.T, nome string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.011 {
		t.Fatalf("%s: esperado %.2f, obteve %.2f", nome, want, got)
	}
}

// Casos de referência conferidos contra a Portaria Interministerial
// MPS/MF nº 13/2026 e a nº 6/2025 (2ª auditoria, A2).
func TestINSSPorVigencia(t *testing.T) {
	perto(t, "zero", CalcularINSS(0, comp(2026, 1)), 0)
	perto(t, "2026 salário mínimo", CalcularINSS(1621.00, comp(2026, 1)), 121.58)
	perto(t, "2026 R$ 4.000", CalcularINSS(4000.00, comp(2026, 12)), 368.60)
	perto(t, "2026 teto", CalcularINSS(8475.55, comp(2026, 6)), 988.09)
	perto(t, "2026 acima do teto", CalcularINSS(15000.00, comp(2026, 6)), 988.09)
	// Competência de 2025 continua com a tabela de 2025 (recálculo estável).
	perto(t, "2025 R$ 4.000", CalcularINSS(4000.00, comp(2025, 12)), 373.41)
	perto(t, "2025 salário mínimo", CalcularINSS(1518.00, comp(2025, 3)), 113.85)
}

func TestPrevidenciaRPPS(t *testing.T) {
	perto(t, "RPPS 14%", CalcularPrevidenciaNaCompetencia(10000, "rpps", comp(2026, 1)), 1400)
	perto(t, "RGPS usa INSS", CalcularPrevidenciaNaCompetencia(4000, "rgps", comp(2026, 1)), 368.60)
}

func TestIRRF2026ComRedutor(t *testing.T) {
	// R$ 4.000: simplificado (607,20) > INSS; tabela daria 114,76; redutor zera.
	r := CalcularIRRFNaCompetencia(4000, 368.60, 0, comp(2026, 12))
	if !r.Simplificado {
		t.Fatalf("deveria usar o desconto simplificado: %+v", r)
	}
	perto(t, "4000 base", r.Base, 3392.80)
	perto(t, "4000 bruto", r.Bruto, 114.76)
	perto(t, "4000 valor", r.Valor, 0)

	// R$ 5.000: limite da isenção; bruto 312,89 = redução máxima.
	r = CalcularIRRFNaCompetencia(5000, 501.51, 0, comp(2026, 1))
	perto(t, "5000 bruto", r.Bruto, 312.89)
	perto(t, "5000 valor", r.Valor, 0)

	// R$ 6.000: transição; redução 978,62 − 0,133145 × 6.000 = 179,75.
	r = CalcularIRRFNaCompetencia(6000, 641.51, 0, comp(2026, 1))
	if r.Simplificado {
		t.Fatalf("INSS (641,51) supera o simplificado: %+v", r)
	}
	perto(t, "6000 base", r.Base, 5358.49)
	perto(t, "6000 redução", r.Reducao, 179.75)
	perto(t, "6000 valor", r.Valor, r.Bruto-179.75)

	// R$ 8.000: acima de 7.350, sem redução.
	r = CalcularIRRFNaCompetencia(8000, 921.51, 0, comp(2026, 1))
	perto(t, "8000 redução", r.Reducao, 0)
	perto(t, "8000 valor", r.Valor, 1037.85)

	// Dependentes: 2 × 189,59 somados ao INSS.
	r = CalcularIRRFNaCompetencia(9000, 988.09, 2, comp(2026, 1))
	perto(t, "dependentes dedução", r.Deducao, 1367.27)
	perto(t, "dependentes valor", r.Valor, 1190.27)
}

func TestIRRFAntesDoRedutor(t *testing.T) {
	// Em 2025 (após maio) não havia redutor: R$ 4.000 paga 114,76.
	r := CalcularIRRFNaCompetencia(4000, 373.41, 0, comp(2025, 6))
	perto(t, "2025 valor", r.Valor, 114.76)
	// Isento na faixa até 2.428,80.
	r = CalcularIRRFNaCompetencia(2500, 200, 0, comp(2025, 6))
	perto(t, "2025 isento", r.Valor, 0)
}

func TestDiasNoMes(t *testing.T) {
	d := func(a, m, dia int) *time.Time {
		x := time.Date(a, time.Month(m), dia, 0, 0, 0, 0, time.UTC)
		return &x
	}
	casos := []struct {
		nome      string
		ano, mes  int
		adm, desl *time.Time
		esperado  int
	}{
		{"mês completo", 2026, 12, d(2026, 1, 10), nil, 30},
		{"admitido em 20/12", 2026, 12, d(2026, 12, 20), nil, 11},
		{"admitido no dia 31", 2026, 1, d(2026, 1, 31), nil, 1},
		{"desligado em 15/03", 2026, 3, d(2025, 1, 1), d(2026, 3, 15), 15},
		{"desligado no último dia de fevereiro", 2026, 2, d(2025, 1, 1), d(2026, 2, 28), 30},
		{"admitido depois do mês", 2026, 11, d(2026, 12, 1), nil, 0},
		{"desligado antes do mês", 2026, 12, d(2025, 1, 1), d(2026, 11, 30), 0},
		{"desligado no dia 31 de um mês de 31", 2026, 1, d(2025, 1, 1), d(2026, 1, 31), 30},
		{"desligamento anterior à admissão no mês", 2026, 5, d(2026, 5, 20), d(2026, 5, 10), 0},
	}
	for _, c := range casos {
		if got := DiasNoMes(c.ano, c.mes, c.adm, c.desl); got != c.esperado {
			t.Fatalf("%s: esperado %d, obteve %d", c.nome, c.esperado, got)
		}
	}
}

func TestIRRFDependentesNegativosValemZero(t *testing.T) {
	if a, b := CalcularIRRFNaCompetencia(9000, 800, -2, comp(2026, 1)), CalcularIRRFNaCompetencia(9000, 800, 0, comp(2026, 1)); a != b {
		t.Fatalf("%+v != %+v", a, b)
	}
}

func TestCalcularFGTS(t *testing.T) {
	if got := CalcularFGTS(5000.00, "clt"); got != 400.00 {
		t.Fatalf("CLT FGTS esperado 400.00, obteve %.2f", got)
	}
	if got := CalcularFGTS(5000.00, "estatutario"); got != 0 {
		t.Fatalf("estatutário não recolhe FGTS, obteve %.2f", got)
	}
}
