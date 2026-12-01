package kernel

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/tenancy"
)

// O worker comum roda com o cliente; o da plataforma, em modo sistema; sem
// a lista de clientes, roda como sempre (ADR 093).
func TestWorkerPorCliente(t *testing.T) {
	cliente := uuid.New()
	pare := errors.New("pare")
	var visto context.Context
	w := Worker{Name: "w", Run: func(ctx context.Context) error { visto = ctx; return pare }}

	k := New(nil, nil)
	if err := k.porCliente(w)(context.Background()); !errors.Is(err, pare) {
		t.Fatal(err)
	}
	if _, ok := tenancy.Cliente(visto); ok || tenancy.Sistema(visto) {
		t.Fatal("sem a lista, sem cliente")
	}

	k.ComClientes(func() []uuid.UUID { return []uuid.UUID{cliente} })
	k.conferirClientes = time.Hour
	if err := k.porCliente(w)(context.Background()); !errors.Is(err, pare) {
		t.Fatal(err)
	}
	if c, ok := tenancy.Cliente(visto); !ok || c != cliente {
		t.Fatalf("com o cliente: %v", c)
	}

	w.Plataforma = true
	if err := k.porCliente(w)(context.Background()); !errors.Is(err, pare) {
		t.Fatal(err)
	}
	if _, ok := tenancy.Cliente(visto); ok || !tenancy.Sistema(visto) {
		t.Fatal("o da plataforma roda em modo sistema, sem cliente")
	}
}

// O Supervise roda o worker de módulo uma vez por cliente e o da
// plataforma em modo sistema (o teste passa pelo supervisor de verdade).
func TestSuperviseRodaOsWorkersPorCliente(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	vistos := make(chan string, 8)
	registrar := func(ctx context.Context) error {
		c, ok := tenancy.Cliente(ctx)
		switch {
		case ok:
			vistos <- c.String()
		case tenancy.Sistema(ctx):
			vistos <- "sistema"
		default:
			vistos <- "sem cliente"
		}
		<-ctx.Done()
		return nil
	}
	p := &fakePlugin{m: Manifest{Key: "egress", DefaultEnabled: true}, workers: []Worker{
		{Name: "comum", Process: ProcessWorker, Run: registrar},
		{Name: "plataforma", Process: ProcessWorker, Run: registrar, Plataforma: true},
	}}
	k, _ := newKernel(t, p)
	k.ComClientes(func() []uuid.UUID { return []uuid.UUID{a, b} })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = k.Supervise(ctx, ProcessWorker, nil, nil); close(done) }()

	got := map[string]int{}
	for range 3 {
		select {
		case v := <-vistos:
			got[v]++
		case <-time.After(2 * time.Second):
			t.Fatalf("workers não iniciaram: %v", got)
		}
	}
	cancel()
	<-done
	if got[a.String()] != 1 || got[b.String()] != 1 || got["sistema"] != 1 || got["sem cliente"] != 0 {
		t.Fatalf("um por cliente e um em modo sistema: %v", got)
	}
}
