package domain

import "testing"

func TestDiasFeriasNoMes(t *testing.T) {
	p := func(a1, m1, d1, a2, m2, d2 int) PeriodoFerias {
		return PeriodoFerias{Inicio: dia(a1, m1, d1), Fim: dia(a2, m2, d2)}
	}
	casos := []struct {
		nome     string
		ano, mes int
		per      []PeriodoFerias
		want     int
	}{
		{"sem férias", 2025, 6, nil, 0},
		{"mês inteiro de 30", 2025, 6, []PeriodoFerias{p(2025, 6, 1, 2025, 6, 30)}, 30},
		{"mês de 31 até o dia 30", 2025, 7, []PeriodoFerias{p(2025, 7, 1, 2025, 7, 30)}, 30},
		{"fevereiro inteiro conta 30", 2025, 2, []PeriodoFerias{p(2025, 2, 1, 2025, 2, 28)}, 30},
		{"começa no meio e atravessa o mês", 2025, 6, []PeriodoFerias{p(2025, 6, 11, 2025, 7, 10)}, 20},
		{"veio do mês anterior", 2025, 7, []PeriodoFerias{p(2025, 6, 11, 2025, 7, 10)}, 10},
		{"começa no dia 31", 2025, 7, []PeriodoFerias{p(2025, 7, 31, 2025, 8, 29)}, 1},
		{"dois períodos no mês", 2025, 6, []PeriodoFerias{p(2025, 6, 1, 2025, 6, 5), p(2025, 6, 21, 2025, 6, 30)}, 15},
		{"fora do mês", 2025, 6, []PeriodoFerias{p(2025, 5, 1, 2025, 5, 30), p(2025, 7, 1, 2025, 7, 30)}, 0},
		{"período invertido é ignorado", 2025, 6, []PeriodoFerias{p(2025, 6, 20, 2025, 6, 10)}, 0},
		{"soma acima de 30 é limitada", 2025, 6, []PeriodoFerias{p(2025, 6, 1, 2025, 6, 30), p(2025, 6, 1, 2025, 6, 30)}, 30},
	}
	for _, c := range casos {
		if got := DiasFeriasNoMes(c.ano, c.mes, c.per); got != c.want {
			t.Errorf("%s: %d dias, esperado %d", c.nome, got, c.want)
		}
	}
}

func TestValoresFerias(t *testing.T) {
	if v := ValorFerias(6000, 20); v != 4000 {
		t.Errorf("férias de 20 dias: %.2f", v)
	}
	if ValorFerias(6000, 0) != 0 || ValorFerias(0, 10) != 0 {
		t.Error("sem dias ou sem salário deveria dar zero")
	}
	if v := TercoFerias(4000); v != 1333.33 {
		t.Errorf("1/3: %.2f", v)
	}
	if TercoFerias(0) != 0 {
		t.Error("1/3 de zero")
	}
	if TercoIncidePrevidencia("rpps") || !TercoIncidePrevidencia("rgps") {
		t.Error("1/3 incide no RGPS e não no RPPS")
	}
}

func TestRatearPrevidencia(t *testing.T) {
	casos := []struct {
		contrib, total, ferias, wantM, wantF float64
	}{
		{900, 9000, 3000, 600, 300},
		{100, 300, 100, 66.67, 33.33},
		{500, 5000, 5000, 0, 500},
		{500, 5000, 0, 500, 0},
		{0, 5000, 1000, 0, 0},
		{500, 0, 1000, 500, 0},
	}
	for _, c := range casos {
		m, f := RatearPrevidencia(c.contrib, c.total, c.ferias)
		if m != c.wantM || f != c.wantF {
			t.Errorf("RatearPrevidencia(%v,%v,%v) = %v,%v; esperado %v,%v", c.contrib, c.total, c.ferias, m, f, c.wantM, c.wantF)
		}
	}
}
