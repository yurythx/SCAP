package dbtest

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool conecta ao banco de teste (TEST_DATABASE_URL, já migrado) ou pula o
// teste quando ele não está configurado. As conexões rodam em modo sistema
// (app.sistema = on): os testes de repositório não têm cliente e, com o
// papel da aplicação, o RLS estrito não os deixaria ver nada (ADR 093).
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
	cfg.ConnConfig.RuntimeParams["app.sistema"] = "on"
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// User cria um usuário local e devolve o id.
func User(t testing.TB, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	name := "u_" + uuid.NewString()[:12]
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO users (username, email, display_name, keycloak_subject) VALUES ($1, $1 || '@nova.test', 'Usuário ' || $1, $1) RETURNING id`,
		name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// Unidade cria uma entidade com uma unidade e devolve o id da unidade.
func Unidade(t testing.TB, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	slug := "t-" + uuid.NewString()[:12]
	var ent, un uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO entidades (nome, slug) VALUES ($1, $1) RETURNING id`, slug).Scan(&ent); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO unidades (entidade_id, nome, slug) VALUES ($1, $2, $2) RETURNING id`, ent, slug).Scan(&un); err != nil {
		t.Fatal(err)
	}
	return un
}

// Exclusivo segura até o fim do teste a trava nome no banco: os testes de
// pacotes diferentes que mexem nos mesmos dados globais (o registro da
// importação do GLPI) se revezam em vez de apagar o que o outro gravou.
func Exclusivo(t testing.TB, pool *pgxpool.Pool, nome string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext($1))`, nome); err != nil {
		conn.Release()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtext($1))`, nome)
		conn.Release()
	})
}

// ExigeDono pula o teste na rodada com o papel da aplicação
// (TEST_PAPEL_APLICACAO=1): ele faz o que só o dono das tabelas pode
// (criar papéis e clientes, mexer no schema), e o papel da aplicação é
// recusado nisso de propósito (ADR 093).
func ExigeDono(t testing.TB) {
	t.Helper()
	if os.Getenv("TEST_PAPEL_APLICACAO") == "1" {
		t.Skip("exige o dono das tabelas; esta rodada usa o papel da aplicação")
	}
}
