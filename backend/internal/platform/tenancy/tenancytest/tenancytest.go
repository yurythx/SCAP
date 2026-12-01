// Package tenancytest reúne o banco de teste com o multicliente (ADR 093):
// o gancho que grava o cliente da requisição na conexão e, para a
// preparação dos testes (que grava direto, sem cliente), o modo sistema.
package tenancytest

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/tenancy"
)

// SistemaSemCliente ajusta o pool (depois de tenancy.PrepararPool) para que
// a conexão pedida sem cliente rode em modo sistema. Só para testes: com o
// papel da aplicação e o RLS estrito, a preparação que grava direto no
// banco não veria nada; as requisições levam o cliente e seguem isoladas.
func SistemaSemCliente(cfg *pgxpool.Config) {
	comCliente := cfg.PrepareConn
	cfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		if _, ok := tenancy.Cliente(ctx); !ok {
			ctx = tenancy.ComoSistema(ctx)
		}
		return comCliente(ctx, conn)
	}
}

// Pool abre o banco de teste (TEST_DATABASE_URL) com o gancho do cliente e
// a preparação em modo sistema, ou pula o teste sem o banco.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	tenancy.PrepararPool(cfg)
	SistemaSemCliente(cfg)
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
