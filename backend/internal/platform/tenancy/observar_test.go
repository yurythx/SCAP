package tenancy

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestObservarSemCliente(t *testing.T) {
	avisos := 0
	observar := ObservarSemCliente(func(context.Context) { avisos++ })

	// Sem gancho anterior: só observa.
	cfg := &pgxpool.Config{}
	observar(cfg)
	bg := context.Background()
	for _, ctx := range []context.Context{bg, ComCliente(bg, uuid.New()), ComoSistema(bg)} {
		if ok, err := cfg.PrepareConn(ctx, nil); !ok || err != nil {
			t.Fatalf("entrega: %v %v", ok, err)
		}
	}
	if avisos != 1 {
		t.Fatalf("só a conexão sem cliente e fora do modo sistema avisa: %d", avisos)
	}

	// Com o gancho do cliente antes: o resultado dele vale.
	falha := errors.New("gancho")
	cfg.PrepareConn = func(context.Context, *pgx.Conn) (bool, error) { return false, falha }
	observar(cfg)
	if ok, err := cfg.PrepareConn(bg, nil); ok || !errors.Is(err, falha) || avisos != 2 {
		t.Fatalf("gancho anterior: %v %v %d", ok, err, avisos)
	}
}
