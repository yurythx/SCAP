package domain_test

import (
	"testing"

	"github.com/yurythx/scap/internal/modules/frequencia/domain"
)

func TestApurarJornadaDiaria(t *testing.T) {
	// Sem compensação automática entre dias: 10h no dia 1 + 6h no dia 2 (previstas 16h, jornada 8h)
	// => 16h trabalhadas, 2h extras e 2h falta.
	trab, ext, fal := domain.ApurarJornadaDiaria(map[string]float64{"2026-06-10": 10, "2026-06-11": 6}, 16, 0)
	if trab != 16 || ext != 2 || fal != 2 {
		t.Fatalf("sem compensação: got (%.2f, %.2f, %.2f), want (16, 2, 2)", trab, ext, fal)
	}
	// Sem previsão: extras e faltas zeradas.
	trab, ext, fal = domain.ApurarJornadaDiaria(map[string]float64{"2026-06-10": 5}, 0, 8)
	if trab != 5 || ext != 0 || fal != 0 {
		t.Fatalf("sem previsão: got (%.2f, %.2f, %.2f), want (5, 0, 0)", trab, ext, fal)
	}
	// Mais dias normais que o previsto: excesso vira extra.
	trab, ext, fal = domain.ApurarJornadaDiaria(map[string]float64{"2026-06-10": 4, "2026-06-11": 2}, 4, 8)
	if trab != 6 || ext != 2 || fal != 0 {
		t.Fatalf("acima do previsto: got (%.2f, %.2f, %.2f), want (6, 2, 0)", trab, ext, fal)
	}
}
