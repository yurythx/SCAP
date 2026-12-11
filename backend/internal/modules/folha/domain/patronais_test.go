package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/folha/domain"
)

func TestParametrosEEncargosPatronais(t *testing.T) {
	ent := uuid.New()
	p := domain.ParametrosPadrao(ent)
	if err := p.Validar(); err != nil {
		t.Fatalf("padrão deveria ser válido: %v", err)
	}
	if err := (domain.ParametrosEntidade{}).Validar(); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("sem entidade deveria falhar: %v", err)
	}
	inval := p
	inval.FAP = 0.2
	if err := inval.Validar(); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("FAP fora da faixa deveria falhar: %v", err)
	}

	if inss, rpps := domain.CalcularEncargosPatronais(0, "rgps", p); inss != 0 || rpps != 0 {
		t.Fatalf("base zero: %v %v", inss, rpps)
	}
	// RGPS: 10000 * (0.20 + 0.02*1.0 + 0.058) = 2780.00
	if inss, rpps := domain.CalcularEncargosPatronais(10000, "rgps", p); inss != 2780 || rpps != 0 {
		t.Fatalf("RGPS patronal: got (%v, %v), want (2780, 0)", inss, rpps)
	}
	// RPPS: 6000 * 0.16 = 960.00
	p.AliquotaRPPSPatronal = 0.16
	if inss, rpps := domain.CalcularEncargosPatronais(6000, "rpps", p); inss != 0 || rpps != 960 {
		t.Fatalf("RPPS patronal: got (%v, %v), want (0, 960)", inss, rpps)
	}
	// Servidor RPPS com alíquota customizada (11%)
	comp := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	if v := domain.CalcularPrevidenciaServidor(5000, "rpps", comp, 0.11); v != 550 {
		t.Fatalf("RPPS servidor 11%%: got %v, want 550", v)
	}
	if v := domain.CalcularPrevidenciaServidor(0, "rpps", comp, 0.11); v != 0 {
		t.Fatalf("base zero: got %v", v)
	}
	// Desconto de faltas da frequência (CLT art. 64: divisor = carga_semanal * 5).
	if v := domain.CalcularDescontoFaltas(0, 4000, 10, 40); v != 0 {
		t.Fatalf("salário zero: %v", v)
	}
	if v := domain.CalcularDescontoFaltas(4000, 4000, 20, 0); v != 400 {
		t.Fatalf("4000/200 * 20h = 400: got %v", v)
	}
	if v := domain.CalcularDescontoFaltas(4000, 300, 50, 40); v != 300 {
		t.Fatalf("teto no salário do mês (300): got %v", v)
	}
}
