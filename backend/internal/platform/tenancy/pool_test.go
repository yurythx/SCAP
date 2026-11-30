package tenancy

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// poolComGancho abre o banco de teste com o gancho do multicliente, ou
// pula sem TEST_DATABASE_URL.
func poolComGancho(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return poolComGanchoN(t, 1) // a mesma conexão volta a cada uso: prova que nada vaza
}

// poolComGanchoN é o mesmo pool com até n conexões (a escuta do NOTIFY
// segura uma para sempre).
func poolComGanchoN(t *testing.T, n int32) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = n
	PrepararPool(cfg)
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestGanchoGravaOClienteEmCadaEntrega(t *testing.T) {
	pool := poolComGancho(t)
	bg := context.Background()
	ler := func(ctx context.Context) (cliente *uuid.UUID, sistema bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT controle.cliente_atual(), controle.modo_sistema()`).Scan(&cliente, &sistema); err != nil {
			t.Fatal(err)
		}
		return cliente, sistema
	}
	c := uuid.New()
	if got, sis := ler(ComCliente(bg, c)); got == nil || *got != c || sis {
		t.Fatalf("com cliente: %v %v", got, sis)
	}
	// A mesma conexão, entregue a outro contexto, perde o cliente anterior.
	if got, sis := ler(bg); got != nil || sis {
		t.Fatalf("sem cliente: %v %v", got, sis)
	}
	if got, sis := ler(ComoSistema(bg)); got != nil || !sis {
		t.Fatalf("modo sistema: %v %v", got, sis)
	}
	// Dentro de transação também vale (a entrega é no Begin).
	tx, err := pool.Begin(ComCliente(bg, c))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(bg) }()
	var got *uuid.UUID
	if err := tx.QueryRow(bg, `SELECT controle.cliente_atual()`).Scan(&got); err != nil || got == nil || *got != c {
		t.Fatalf("na transação: %v %v", got, err)
	}
}

func TestGanchoRecusaConexaoQueFalha(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(context.Background())
	cfg := &pgxpool.Config{}
	PrepararPool(cfg)
	if ok, err := cfg.PrepareConn(context.Background(), conn); ok || err == nil {
		t.Fatalf("conexão fechada não pode ser entregue: %v %v", ok, err)
	}
}

func TestUUIDv7NoBanco(t *testing.T) {
	pool := poolComGancho(t)
	var a, b uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT controle.uuid_v7(), controle.uuid_v7()`).Scan(&a, &b); err != nil {
		t.Fatal(err)
	}
	if a.Version() != 7 || b.Version() != 7 || a.Variant() != uuid.RFC4122 {
		t.Fatalf("versão e variante: %v %v %v", a.Version(), b.Version(), a.Variant())
	}
	// No mesmo milissegundo, o resto é sorteado (RFC 9562 permite): a
	// ordem garantida é a do carimbo de tempo, os primeiros 48 bits.
	if a.String()[:13] > b.String()[:13] {
		t.Fatalf("ordenados pelo tempo: %s > %s", a, b)
	}
}
