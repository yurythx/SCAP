package domain_test

import (
	"testing"
	"time"

	"github.com/yurythx/scap/internal/modules/folha/domain"
)

func dUTC(a int, m time.Month, d int) time.Time {
	return time.Date(a, m, d, 0, 0, 0, 0, time.UTC)
}

func TestAfastamentoBeneficioEFeriasProporcionais(t *testing.T) {
	if got := domain.DiasBeneficioNoMes(2026, 6, nil); got != 0 {
		t.Fatalf("sem licenças: %d", got)
	}
	// Licença de 15 dias (01/06 a 15/06): 0 dias de benefício (100% paga pelo órgão).
	curta := []domain.PeriodoFerias{{Inicio: dUTC(2026, 6, 1), Fim: dUTC(2026, 6, 15)}}
	if got := domain.DiasBeneficioNoMes(2026, 6, curta); got != 0 {
		t.Fatalf("licença 15d: %d", got)
	}
	// Licença de 60 dias (01/05 a 29/06): maio tem 16 dias de benefício (16..31), junho tem 29 dias (01..29).
	longa := []domain.PeriodoFerias{{Inicio: dUTC(2026, 5, 1), Fim: dUTC(2026, 6, 29)}}
	if got := domain.DiasBeneficioNoMes(2026, 5, longa); got != 16 {
		t.Fatalf("maio benefício: got %d, want 16", got)
	}
	if got := domain.DiasBeneficioNoMes(2026, 6, longa); got != 29 {
		t.Fatalf("junho benefício: got %d, want 29", got)
	}
	// 13º com licença longa em maio e junho: maio tem 31-16=15d (conta), junho tem 30-29=1d (não conta) => 11 avos no ano.
	if avos := domain.AvosDecimoTerceiroComAfastamentos(2026, 12, dUTC(2025, 1, 1), nil, longa); avos != 11 {
		t.Fatalf("avos 13º com benefício: got %d, want 11", avos)
	}

	// Férias proporcionais na rescisão.
	if got := domain.AvosFeriasProporcionais(dUTC(2026, 6, 10), dUTC(2026, 6, 1)); got != 0 {
		t.Fatalf("desligamento antes admissão: %d", got)
	}
	// Admissão 01/01/2024, desligamento 20/06/2026 -> período aquisitivo 2026: 5 meses cheios + 20 dias (>=15) = 6 avos.
	if got := domain.AvosFeriasProporcionais(dUTC(2024, 1, 1), dUTC(2026, 6, 20)); got != 6 {
		t.Fatalf("férias proporcionais 6 avos: got %d, want 6", got)
	}
	// Admissão 01/01/2026, desligamento 10/03/2026 -> 2 meses cheios + 10 dias (<15) = 2 avos.
	if got := domain.AvosFeriasProporcionais(dUTC(2026, 1, 1), dUTC(2026, 3, 10)); got != 2 {
		t.Fatalf("férias proporcionais 2 avos: got %d, want 2", got)
	}
}
