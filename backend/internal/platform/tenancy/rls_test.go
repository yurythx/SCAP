package tenancy

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

// Toda tabela de negócio nasce com cliente e política (ADR 093). Uma
// tabela nova sem cliente_id ou sem RLS falha aqui: ou ganha os dois, ou
// entra na lista da plataforma (controle.tabelas_da_plataforma) com o
// motivo.
func TestTodaTabelaTemClienteEPolitica(t *testing.T) {
	pool := dbtest.Pool(t)
	rows, err := pool.Query(context.Background(), `
SELECT c.relname,
       coalesce((SELECT a.attnotnull FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'cliente_id' AND NOT a.attisdropped), false),
       c.relrowsecurity,
       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid AND p.polname = 'por_cliente')
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition
   AND c.relname <> ALL (controle.tabelas_da_plataforma())
 ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	type linha struct {
		nome                   string
		cliente, rls, politica bool
	}
	tabelas, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (linha, error) {
		var l linha
		return l, r.Scan(&l.nome, &l.cliente, &l.rls, &l.politica)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tabelas) < 100 {
		t.Fatalf("só %d tabelas de negócio: a consulta está errada?", len(tabelas))
	}
	var faltando []string
	for _, l := range tabelas {
		if !l.cliente || !l.rls || !l.politica {
			faltando = append(faltando, l.nome)
		}
	}
	if len(faltando) > 0 {
		t.Fatalf("tabelas sem cliente_id NOT NULL, RLS ou a política por_cliente: %s", strings.Join(faltando, ", "))
	}
}

// poolDoPapel conecta com o papel da aplicação (sem superusuário), para o
// RLS valer, com o gancho que grava o cliente na conexão.
func poolDoPapel(t *testing.T) *pgxpool.Pool {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	dono, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dono.Close() }()
	const papel, senha = "scap_app_rls_teste", "senha-do-teste-de-rls-0123"
	if err := database.GarantirPapelDaAplicacao(context.Background(), dono, papel, senha); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(papel, senha)
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 2
	PrepararPool(cfg)
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Com dois clientes, cada requisição só vê e só grava o que é do seu
// cliente; a chave natural vale por cliente; o modo sistema vê os dois.
func TestRLSIsolaOsClientes(t *testing.T) {
	dbtest.ExigeDono(t)
	_, dono := resolverDeTeste(t)
	app := poolDoPapel(t)
	bg := context.Background()
	var a uuid.UUID
	if err := dono.QueryRow(bg, `SELECT controle.cliente_unico()`).Scan(&a); err != nil || a == uuid.Nil {
		t.Fatalf("o cliente principal: %v %v", a, err)
	}
	b := clienteExtra(t, dono)
	// Roda antes da limpeza do cliente B (as limpezas rodam do fim para o
	// começo): as linhas dele saem antes dele.
	t.Cleanup(func() {
		_, _ = dono.Exec(bg, `DELETE FROM calendar_rooms WHERE name LIKE 'rls-teste-%'`)
	})
	ctxA, ctxB := ComCliente(bg, a), ComCliente(bg, b)

	// A mesma chave natural nos dois clientes.
	for _, ctx := range []context.Context{ctxA, ctxB} {
		if _, err := app.Exec(ctx, `INSERT INTO calendar_rooms (name) VALUES ('rls-teste-sala')`); err != nil {
			t.Fatalf("sala no cliente: %v", err)
		}
	}
	if _, err := app.Exec(ctxB, `INSERT INTO calendar_rooms (name, location) VALUES ('rls-teste-so-b', 'b')`); err != nil {
		t.Fatal(err)
	}
	contar := func(ctx context.Context) (n int) {
		t.Helper()
		if err := app.QueryRow(ctx, `SELECT count(*) FROM calendar_rooms WHERE name LIKE 'rls-teste-%'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := contar(ctxA); n != 1 {
		t.Fatalf("o cliente A vê %d salas, quer 1", n)
	}
	if n := contar(ctxB); n != 2 {
		t.Fatalf("o cliente B vê %d salas, quer 2", n)
	}
	if n := contar(ComoSistema(bg)); n != 3 {
		t.Fatalf("o modo sistema vê %d salas, quer 3", n)
	}
	// Modo estrito: sem cliente e fora do modo sistema, nada.
	if n := contar(bg); n != 0 {
		t.Fatalf("a conexão sem cliente vê %d salas, quer 0", n)
	}
	if _, err := app.Exec(bg, `INSERT INTO calendar_rooms (name, cliente_id) VALUES ('rls-teste-sem-cliente', $1)`, a); err == nil {
		t.Fatal("gravar sem cliente deveria ser recusado")
	}

	// A não grava em nome de B, nem altera ou apaga o que é de B.
	if _, err := app.Exec(ctxA, `INSERT INTO calendar_rooms (name, cliente_id) VALUES ('rls-teste-invasao', $1)`, b); err == nil {
		t.Fatal("gravar com o cliente de outro deveria ser recusado")
	}
	tag, err := app.Exec(ctxA, `UPDATE calendar_rooms SET location = 'invadido' WHERE name = 'rls-teste-so-b'`)
	if err != nil || tag.RowsAffected() != 0 {
		t.Fatalf("alterar o de outro: %v %v", tag, err)
	}
	tag, err = app.Exec(ctxA, `DELETE FROM calendar_rooms WHERE name = 'rls-teste-so-b'`)
	if err != nil || tag.RowsAffected() != 0 {
		t.Fatalf("apagar o de outro: %v %v", tag, err)
	}
	if _, err := app.Exec(ctxA, `UPDATE calendar_rooms SET cliente_id = $1 WHERE name = 'rls-teste-sala'`, b); err == nil {
		t.Fatal("mover a linha para outro cliente deveria ser recusado")
	}
	var local string
	if err := app.QueryRow(ctxB, `SELECT location FROM calendar_rooms WHERE name = 'rls-teste-so-b'`).Scan(&local); err != nil || local != "b" {
		t.Fatalf("a sala de B continua intacta: %q %v", local, err)
	}
}
