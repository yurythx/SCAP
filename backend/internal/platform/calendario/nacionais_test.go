package calendario

import (
	"testing"
	"time"
)

func TestPascoa(t *testing.T) {
	// Datas conhecidas da Páscoa.
	for ano, data := range map[int]string{
		2019: "2019-04-21", 2024: "2024-03-31", 2025: "2025-04-20",
		2026: "2026-04-05", 2027: "2027-03-28", 2038: "2038-04-25",
	} {
		if got := Pascoa(ano).Format(time.DateOnly); got != data {
			t.Errorf("Páscoa %d = %s, quer %s", ano, got, data)
		}
	}
}

func TestNacionais2026(t *testing.T) {
	quer := map[string]string{
		"2026-01-01": TipoNacional,
		"2026-02-16": TipoPontoFacultativo, // Carnaval
		"2026-02-17": TipoPontoFacultativo,
		"2026-04-03": TipoNacional, // Sexta-feira Santa
		"2026-04-21": TipoNacional,
		"2026-05-01": TipoNacional,
		"2026-06-04": TipoPontoFacultativo, // Corpus Christi
		"2026-09-07": TipoNacional,
		"2026-10-12": TipoNacional,
		"2026-11-02": TipoNacional,
		"2026-11-15": TipoNacional,
		"2026-11-20": TipoNacional,
		"2026-12-25": TipoNacional,
	}
	got := Nacionais(2026)
	if len(got) != len(quer) {
		t.Fatalf("%d feriados, quer %d: %v", len(got), len(quer), got)
	}
	for i, f := range got {
		if quer[f.Data] != f.Tipo || f.Nome == "" {
			t.Errorf("inesperado: %+v", f)
		}
		if i > 0 && got[i-1].Data >= f.Data {
			t.Errorf("fora de ordem em %s", f.Data)
		}
	}
}

func TestConscienciaNegraSoDesde2024(t *testing.T) {
	for _, f := range Nacionais(2023) {
		if f.Data == "2023-11-20" {
			t.Fatal("20 de novembro só é nacional desde 2024")
		}
	}
	if len(Nacionais(2023)) != 12 {
		t.Fatalf("2023: %d", len(Nacionais(2023)))
	}
}

func TestNacionaisEntre(t *testing.T) {
	got := NacionaisEntre("2026-12-20", "2027-01-05")
	if len(got) != 2 || got[0].Data != "2026-12-25" || got[1].Data != "2027-01-01" {
		t.Fatalf("virada do ano: %v", got)
	}
	for _, c := range [][2]string{{"x", "2026-01-01"}, {"2026-01-01", "y"}, {"2026-02-01", "2026-01-01"}} {
		if got := NacionaisEntre(c[0], c[1]); got == nil || len(got) != 0 {
			t.Errorf("%v: %v", c, got)
		}
	}
}
