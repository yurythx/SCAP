package domain

import (
	"testing"
	"time"
)

func dia(a, m, d int) time.Time { return time.Date(a, time.Month(m), d, 0, 0, 0, 0, time.UTC) }

func TestAvosDecimoTerceiro(t *testing.T) {
	desl := func(a, m, d int) *time.Time { x := dia(a, m, d); return &x }
	casos := []struct {
		nome string
		adm  time.Time
		desl *time.Time
		ate  int
		avos int
	}{
		{"ano inteiro", dia(2020, 1, 1), nil, 12, 12},
		{"admitido em 17/07 (15 dias corridos conta)", dia(2026, 7, 17), nil, 12, 6},
		{"admitido em 18/07 (14 dias não conta)", dia(2026, 7, 18), nil, 12, 5},
		{"admitido em 15/02 (14 dias em fevereiro)", dia(2026, 2, 15), nil, 12, 10},
		{"admitido em 14/02 (15 dias em fevereiro)", dia(2026, 2, 14), nil, 12, 11},
		{"desligado em 14/09", dia(2020, 1, 1), desl(2026, 9, 14), 12, 8},
		{"desligado em 15/09", dia(2020, 1, 1), desl(2026, 9, 15), 12, 9},
		{"até novembro", dia(2020, 1, 1), nil, 11, 11},
		{"admitido no ano seguinte", dia(2027, 1, 1), nil, 12, 0},
		{"ateMes acima de 12 limita", dia(2020, 1, 1), nil, 13, 12},
	}
	for _, c := range casos {
		if got := AvosDecimoTerceiro(2026, c.ate, c.adm, c.desl); got != c.avos {
			t.Errorf("%s: %d avos, esperava %d", c.nome, got, c.avos)
		}
	}
}

func TestValores13(t *testing.T) {
	if v := Valor13(3000, 12); v != 3000 {
		t.Errorf("integral: %.2f", v)
	}
	if v := Valor13(3000, 5); v != 1250 {
		t.Errorf("5 avos: %.2f", v)
	}
	if v := ValorAdiantamento13(3000, 12); v != 1500 {
		t.Errorf("adiantamento ano inteiro: %.2f", v)
	}
	if v := ValorAdiantamento13(3100, 7); v != 904.17 {
		t.Errorf("adiantamento 7 avos: %.2f", v)
	}
	if !Adiantamento13(11) || Adiantamento13(12) || Adiantamento13(13) {
		t.Error("parcela pelo mês")
	}
	if d := DiasCorridosNoMes(2026, 3, dia(2026, 3, 20), nil); d != 12 {
		t.Errorf("dias corridos: %d", d)
	}
}

func TestPeriodoESocial(t *testing.T) {
	casos := []struct {
		c   Competencia
		per string
		ind int
	}{
		{Competencia{Ano: 2026, Mes: 3, Tipo: "mensal"}, "2026-03", 1},
		{Competencia{Ano: 2026, Mes: 11, Tipo: "decimo_terceiro"}, "2026-11", 1},
		{Competencia{Ano: 2026, Mes: 13, Tipo: "decimo_terceiro"}, "2026", 2},
		{Competencia{Ano: 2026, Mes: 12, Tipo: "decimo_terceiro"}, "2026", 2},
	}
	for _, c := range casos {
		if per, ind := PeriodoESocial(c.c); per != c.per || ind != c.ind {
			t.Errorf("%+v: %s/%d, esperava %s/%d", c.c, per, ind, c.per, c.ind)
		}
	}
}
