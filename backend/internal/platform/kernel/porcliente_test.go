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
