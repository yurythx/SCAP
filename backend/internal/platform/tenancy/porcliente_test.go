package tenancy

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// lista é uma lista de clientes que o teste muda.
type lista struct {
	mu sync.Mutex
	c  []uuid.UUID
}

func (l *lista) pegar() []uuid.UUID {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]uuid.UUID(nil), l.c...)
}

func (l *lista) trocar(c ...uuid.UUID) {
	l.mu.Lock()
	l.c = c
	l.mu.Unlock()
}

// ativos registra quais clientes têm uma cópia rodando.
type ativos struct {
	mu sync.Mutex
	m  map[uuid.UUID]int
}

func (a *ativos) rotina(ctx context.Context) error {
	c, _ := Cliente(ctx)
	a.mu.Lock()
	a.m[c]++
	a.mu.Unlock()
	<-ctx.Done()
	a.mu.Lock()
	a.m[c]--
	a.mu.Unlock()
	return ctx.Err()
}

func (a *ativos) rodando(c uuid.UUID) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.m[c]
}

func TestPorClienteAcompanhaOsClientes(t *testing.T) {
	x, y := uuid.New(), uuid.New()
	l := &lista{c: []uuid.UUID{x}}
	a := &ativos{m: map[uuid.UUID]int{}}
	ctx, cancel := context.WithCancel(context.Background())
	fim := make(chan error, 1)
	go func() { fim <- PorCliente(l.pegar, 5*time.Millisecond, a.rotina)(ctx) }()

	esperar(t, func() bool { return a.rodando(x) == 1 })
	l.trocar(x, y) // entra um cliente
	esperar(t, func() bool { return a.rodando(y) == 1 && a.rodando(x) == 1 })
	l.trocar(y) // sai outro
	esperar(t, func() bool { return a.rodando(x) == 0 && a.rodando(y) == 1 })
	cancel()
	if err := <-fim; err != nil {
		t.Fatalf("parada pelo contexto: %v", err)
	}
	if a.rodando(y) != 0 {
		t.Fatal("todas as cópias param junto")
	}
}

func TestPorClienteDevolveAFalha(t *testing.T) {
	x := uuid.New()
	um := func() []uuid.UUID { return []uuid.UUID{x} }
	for nome, c := range map[string]struct {
		rotina func(context.Context) error
		erro   string
	}{
		"erro":              {func(context.Context) error { return errors.New("banco fora") }, "banco fora"},
		"terminou sem erro": {func(context.Context) error { return nil }, "terminou antes da hora"},
		"pânico":            {func(context.Context) error { panic("bug") }, "panic: bug"},
	} {
		err := PorCliente(um, time.Hour, c.rotina)(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.erro) || !strings.Contains(err.Error(), x.String()) {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

// Duas cópias falhando juntas: só a primeira falha volta, a outra não
// trava esperando.
func TestPorClienteDuasFalhas(t *testing.T) {
	dois := func() []uuid.UUID { return []uuid.UUID{uuid.New(), uuid.New()} }
	var pronto sync.WaitGroup
	pronto.Add(2)
	err := PorCliente(dois, time.Hour, func(context.Context) error {
		pronto.Done()
		pronto.Wait()
		return errors.New("falha")
	})(context.Background())
	if err == nil {
		t.Fatal("a falha volta")
	}
}
