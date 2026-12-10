package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidarCargo(t *testing.T) {
	if err := ValidarCargo(&Cargo{Codigo: " ", Nome: "x"}); !errors.Is(err, ErrInvalido) {
		t.Fatal("código vazio")
	}
	if err := ValidarCargo(&Cargo{Codigo: "C", Nome: "N", SalarioBase: -1}); !errors.Is(err, ErrInvalido) {
		t.Fatal("salário negativo")
	}
	c := Cargo{Codigo: " C1 ", Nome: " Nome ", CBO: " 1 "}
	if err := ValidarCargo(&c); err != nil || c.Codigo != "C1" || c.Nome != "Nome" || c.CBO != "1" {
		t.Fatalf("%v %+v", err, c)
	}
}

func TestValidarVinculo(t *testing.T) {
	ok := func() Vinculo {
		return Vinculo{PessoaID: uuid.New(), EntidadeID: uuid.New(), CargoID: uuid.New(), Matricula: " M1 ",
			RegimeTrabalho: RegimeCLT, RegimePrevidencia: PrevidenciaRGPS, DataAdmissao: "2026-01-01"}
	}
	casos := map[string]func(*Vinculo){
		"sem pessoa":           func(v *Vinculo) { v.PessoaID = uuid.Nil },
		"regime inválido":      func(v *Vinculo) { v.RegimeTrabalho = "x" },
		"previdência inválida": func(v *Vinculo) { v.RegimePrevidencia = "x" },
		"rpps fora estatut.":   func(v *Vinculo) { v.RegimePrevidencia = PrevidenciaRPPS },
		"carga alta":           func(v *Vinculo) { v.CargaHorariaSemanal = 61 },
		"salário negativo":     func(v *Vinculo) { v.SalarioMensal = -1 },
		"data inválida":        func(v *Vinculo) { v.DataAdmissao = "01/01/2026" },
	}
	for nome, muda := range casos {
		v := ok()
		muda(&v)
		if err := ValidarVinculo(&v); !errors.Is(err, ErrInvalido) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	v := ok()
	if err := ValidarVinculo(&v); err != nil || v.CargaHorariaSemanal != 40 || v.Situacao != SituacaoAtivo || v.Matricula != "M1" {
		t.Fatalf("%v %+v", err, v)
	}
	v = ok()
	v.Situacao, v.CargaHorariaSemanal = SituacaoFerias, 30
	v.RegimeTrabalho, v.RegimePrevidencia = RegimeEstatutario, PrevidenciaRPPS
	if err := ValidarVinculo(&v); err != nil || v.Situacao != SituacaoFerias || v.CargaHorariaSemanal != 30 {
		t.Fatalf("%v %+v", err, v)
	}
}

func TestValidarAfastamento(t *testing.T) {
	if err := ValidarAfastamento(&Afastamento{}); !errors.Is(err, ErrInvalido) {
		t.Fatal("sem vínculo")
	}
	if err := ValidarAfastamento(&Afastamento{VinculoID: uuid.New(), Tipo: "x"}); !errors.Is(err, ErrInvalido) {
		t.Fatal("tipo")
	}
	if err := ValidarAfastamento(&Afastamento{VinculoID: uuid.New(), Tipo: "ferias", Inicio: "2026-02-10", Fim: "2026-02-01"}); !errors.Is(err, ErrInvalido) {
		t.Fatal("período")
	}
	if err := ValidarAfastamento(&Afastamento{VinculoID: uuid.New(), Tipo: "outro", Inicio: "2026-02-01", Fim: "2026-02-01"}); err != nil {
		t.Fatal(err)
	}
}

func TestPeriodoEmCurso(t *testing.T) {
	hoje := time.Date(2026, 12, 10, 23, 0, 0, 0, time.FixedZone("x", -4*3600))
	if !PeriodoEmCurso("2026-12-10", "2026-12-10", hoje) || PeriodoEmCurso("2026-12-11", "2026-12-20", hoje) ||
		PeriodoEmCurso("2026-12-01", "2026-12-09", hoje) || PeriodoEmCurso("x", "2026-12-20", hoje) {
		t.Fatal("período em curso")
	}
}
