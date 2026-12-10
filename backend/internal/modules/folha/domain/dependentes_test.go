package domain

import (
	"testing"
	"time"
)

func nasc(ano int) *time.Time {
	t := time.Date(ano, 6, 15, 0, 0, 0, 0, time.UTC)
	return &t
}

func TestContarDependentesIRRF(t *testing.T) {
	casos := []struct {
		nome string
		dep  DependenteIRRF
		vale bool
	}{
		{"cônjuge sem idade", DependenteIRRF{Parentesco: "conjuge"}, true},
		{"pais", DependenteIRRF{Parentesco: "pais", Nascimento: nasc(1950)}, true},
		{"filho de 10 anos", DependenteIRRF{Parentesco: "filho", Nascimento: nasc(2016)}, true},
		{"filho que faz 21 no ano", DependenteIRRF{Parentesco: "filho", Nascimento: nasc(2005)}, true},
		{"filho que faz 22 no ano", DependenteIRRF{Parentesco: "filho", Nascimento: nasc(2004)}, false},
		{"universitário de 24", DependenteIRRF{Parentesco: "enteado", Nascimento: nasc(2002), Universitario: true}, true},
		{"universitário de 25", DependenteIRRF{Parentesco: "filho", Nascimento: nasc(2001), Universitario: true}, false},
		{"menor sob guarda não estende a 24", DependenteIRRF{Parentesco: "menor_guarda", Nascimento: nasc(2003), Universitario: true}, false},
		{"filho incapaz de 40", DependenteIRRF{Parentesco: "filho", Nascimento: nasc(1986), Incapaz: true}, true},
		{"filho sem nascimento", DependenteIRRF{Parentesco: "filho"}, false},
	}
	for _, c := range casos {
		want := 0
		if c.vale {
			want = 1
		}
		if got := ContarDependentesIRRF([]DependenteIRRF{c.dep}, 2026); got != want {
			t.Errorf("%s: contou %d, esperava %d", c.nome, got, want)
		}
	}
}

// Dois dependentes reduzem o IRRF em 2 × 189,59 na base (tabela de 2026).
func TestIRRFComDependentesDoRH(t *testing.T) {
	comp := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	sem := CalcularIRRFNaCompetencia(9000, 988.09, 0, comp)
	com := CalcularIRRFNaCompetencia(9000, 988.09, ContarDependentesIRRF([]DependenteIRRF{{Parentesco: "conjuge"}, {Parentesco: "filho", Nascimento: nasc(2015)}}, 2026), comp)
	if com.Valor >= sem.Valor || Round2(sem.Base-com.Base) != Round2(2*189.59) {
		t.Fatalf("dependentes não reduziram a base: sem %+v com %+v", sem, com)
	}
}
