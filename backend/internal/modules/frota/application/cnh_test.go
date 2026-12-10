package application

import "testing"

func TestCNHCompativel(t *testing.T) {
	casos := []struct {
		tipo, cat string
		ok        bool
	}{
		{"caminhao", "ACC", false}, // ACC não é categoria C
		{"leve", "ACC", false},
		{"moto", "ACC", false},
		{"moto", "AB", true},
		{"leve", "AB", true},
		{"caminhao", "AB", false},
		{"caminhao", "C", true},
		{"caminhao", "AD", true},
		{"onibus", "C", false},
		{"onibus", "D", true},
		{"onibus", "AE", true},
		{"maquina_pesada", "B", false},
		{"leve", "b", true},
		{"leve", "X", false},
		{"leve", "", false},
	}
	for _, c := range casos {
		if got := cnhCompativel(c.tipo, c.cat); got != c.ok {
			t.Errorf("cnhCompativel(%q,%q)=%v, quero %v", c.tipo, c.cat, got, c.ok)
		}
	}
}
