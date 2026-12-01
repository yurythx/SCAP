// Package fuso guarda o fuso da instalação: o de "hoje", das datas legais
// (prazo, recibo, vencimento) e dos dias úteis. Cada instalação atende um
// contratante (ADR 094), então o fuso é dela, lido de SCAP_FUSO (nome da
// base IANA, ex.: America/Cuiaba). Sem a variável, vale o de Brasília.
//
// Nenhum módulo fixa fuso no código: todos perguntam a Local().
package fuso

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	// A base de fusos vai no binário: a imagem slim pode não trazer
	// /usr/share/zoneinfo.
	_ "time/tzdata"
)

// Padrao é o fuso de Brasília, a referência da hora legal do país.
const Padrao = "America/Sao_Paulo"

// Variavel é a variável de ambiente que escolhe o fuso da instalação.
const Variavel = "SCAP_FUSO"

var (
	mu    sync.RWMutex
	atual *time.Location
)

// Carregar valida o nome e devolve o fuso. Vazio é o Padrao. Só aceita
// fusos do Brasil: um nome trocado (UTC, Europe/...) mudaria todo prazo.
func Carregar(nome string) (*time.Location, error) {
	nome = strings.TrimSpace(nome)
	if nome == "" {
		nome = Padrao
	}
	if !strings.HasPrefix(nome, "America/") && nome != "Brazil/East" && nome != "Brazil/West" && nome != "Brazil/Acre" && nome != "Brazil/DeNoronha" {
		return nil, fmt.Errorf("%s: %q não é um fuso do Brasil (ex.: America/Cuiaba)", Variavel, nome)
	}
	loc, err := time.LoadLocation(nome)
	if err != nil {
		return nil, fmt.Errorf("%s: fuso desconhecido %q", Variavel, nome)
	}
	return loc, nil
}

// Local é o fuso da instalação. Na primeira chamada lê SCAP_FUSO; um nome
// inválido cai no Padrao, mas config.Load já recusou a subida antes.
func Local() *time.Location {
	mu.RLock()
	loc := atual
	mu.RUnlock()
	if loc != nil {
		return loc
	}
	mu.Lock()
	defer mu.Unlock()
	if atual == nil {
		var err error
		if atual, err = Carregar(os.Getenv(Variavel)); err != nil {
			atual, _ = Carregar(Padrao)
		}
	}
	return atual
}

// Nome é o nome IANA do fuso da instalação, para o AT TIME ZONE do SQL.
func Nome() string { return Local().String() }

// Hoje é a data civil de t no fuso da instalação, à meia-noite.
func Hoje(t time.Time) time.Time {
	t = t.In(Local())
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Local())
}

// ParaTeste troca o fuso da instalação durante o teste e restaura no fim.
func ParaTeste(t testing.TB, nome string) {
	t.Helper()
	loc, err := Carregar(nome)
	if err != nil {
		t.Fatal(err)
		return
	}
	mu.Lock()
	antes := atual
	atual = loc
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		atual = antes
		mu.Unlock()
	})
}
