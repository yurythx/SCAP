package fuso

import (
	"testing"
	"time"
)

func TestCarregar(t *testing.T) {
	for _, nome := range []string{"", "America/Cuiaba", "America/Sao_Paulo", "America/Manaus", "America/Noronha", "Brazil/West"} {
		if _, err := Carregar(nome); err != nil {
			t.Errorf("Carregar(%q): %v", nome, err)
		}
	}
	for _, nome := range []string{"UTC", "Europe/Lisbon", "America/Nao_Existe", "Local"} {
		if _, err := Carregar(nome); err == nil {
			t.Errorf("Carregar(%q) deveria recusar", nome)
		}
	}
	if loc, _ := Carregar(" "); loc.String() != Padrao {
		t.Errorf("vazio = %s", loc)
	}
}

func TestLocalLeAVariavelUmaVez(t *testing.T) {
	mu.Lock()
	atual = nil
	mu.Unlock()
	t.Cleanup(func() { mu.Lock(); atual = nil; mu.Unlock() })

	t.Setenv(Variavel, "America/Cuiaba")
	if Nome() != "America/Cuiaba" {
		t.Fatalf("Nome = %s", Nome())
	}
	t.Setenv(Variavel, "America/Manaus")
	if Nome() != "America/Cuiaba" {
		t.Fatalf("leu de novo: %s", Nome())
	}

	mu.Lock()
	atual = nil
	mu.Unlock()
	t.Setenv(Variavel, "UTC")
	if Nome() != Padrao {
		t.Fatalf("inválido deveria cair no padrão: %s", Nome())
	}
}

func TestHojeEParaTeste(t *testing.T) {
	ParaTeste(t, "America/Cuiaba")
	// 03:30 UTC do dia 2 ainda é dia 1 em Cuiabá (UTC−4).
	h := Hoje(time.Date(2026, 12, 2, 3, 30, 0, 0, time.UTC))
	if h.Format(time.DateOnly) != "2026-12-01" || h.Hour() != 0 || h.Location().String() != "America/Cuiaba" {
		t.Fatalf("Hoje = %s", h)
	}
	t.Run("aninhado", func(t *testing.T) {
		ParaTeste(t, "America/Sao_Paulo")
		if Nome() != "America/Sao_Paulo" {
			t.Fatal(Nome())
		}
	})
	if Nome() != "America/Cuiaba" {
		t.Fatalf("não restaurou: %s", Nome())
	}
}

func TestParaTesteRecusaInvalido(t *testing.T) {
	ft := &falhaT{TB: t}
	ParaTeste(ft, "UTC")
	if !ft.falhou {
		t.Fatal("deveria falhar")
	}
}

type falhaT struct {
	testing.TB
	falhou bool
}

func (f *falhaT) Helper()           {}
func (f *falhaT) Fatal(...any)      { f.falhou = true }
func (f *falhaT) Cleanup(fn func()) { f.TB.Cleanup(fn) }
