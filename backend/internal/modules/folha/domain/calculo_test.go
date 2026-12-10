package domain

import "testing"

func TestCalcularPrevidenciaRGPS(t *testing.T) {
	if got := CalcularPrevidencia(0, "rgps"); got != 0 {
		t.Fatalf("esperado 0, obteve %.2f", got)
	}
	if got := CalcularPrevidencia(1518.00, "rgps"); got != 113.85 {
		t.Fatalf("faixa 1 RGPS esperado 113.85, obteve %.2f", got)
	}
	// Acima do teto (8.157,41) deve limitar ao teto.
	teto := CalcularPrevidencia(8157.41, "rgps")
	acima := CalcularPrevidencia(15000.00, "rgps")
	if teto != acima || teto <= 900 {
		t.Fatalf("teto RGPS inconsistente: teto=%.2f acima=%.2f", teto, acima)
	}
}

func TestCalcularPrevidenciaRPPS(t *testing.T) {
	if got := CalcularPrevidencia(10000.00, "rpps"); got != 1400.00 {
		t.Fatalf("RPPS 14%% esperado 1400.00, obteve %.2f", got)
	}
}

func TestCalcularIRRF(t *testing.T) {
	base, irrf := CalcularIRRF(2000.00, 150.00)
	if base != 1850.00 || irrf != 0 {
		t.Fatalf("isento esperado base=1850 irrf=0, obteve base=%.2f irrf=%.2f", base, irrf)
	}
	base, irrf = CalcularIRRF(6000.00, 649.55)
	if base != 5350.45 || irrf <= 0 {
		t.Fatalf("faixa 27,5%% esperada > 0, obteve base=%.2f irrf=%.2f", base, irrf)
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
