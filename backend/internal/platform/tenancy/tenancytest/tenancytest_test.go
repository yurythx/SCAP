package tenancytest

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/tenancy"
)

// A conexão sem cliente roda em modo sistema; com cliente, leva o cliente.
func TestPool(t *testing.T) {
	pool := Pool(t)
	ctx := context.Background()
	ler := func(ctx context.Context) (cliente, sistema string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT current_setting('app.cliente_id', true), current_setting('app.sistema', true)`).Scan(&cliente, &sistema); err != nil {
			t.Fatal(err)
		}
		return
	}
	if c, s := ler(ctx); c != "" || s != "on" {
		t.Fatalf("sem cliente: %q %q", c, s)
	}
	id := uuid.New()
	if c, s := ler(tenancy.ComCliente(ctx, id)); c != id.String() || s != "" {
		t.Fatalf("com cliente: %q %q", c, s)
	}
}
