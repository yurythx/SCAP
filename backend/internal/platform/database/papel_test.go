package database

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/yurythx/scap/internal/platform/config"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func abrirSQL(t *testing.T, cfg config.DatabaseConfig) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", cfg.DSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// O papel da aplicação lê e grava as tabelas, só lê o controle e não faz
// DDL; não é superusuário, então o RLS vale para ele (ADR 093).
func TestGarantirPapelDaAplicacao(t *testing.T) {
	dbtest.ExigeDono(t)
	ctx := context.Background()
	cfg := testConfig(t)
	dono := abrirSQL(t, cfg)
	const papel, senha = "scap_app_teste", "senha-de-teste-0123456789"
	t.Cleanup(func() {
		_, _ = dono.Exec(`DROP OWNED BY scap_app_teste; DROP ROLE IF EXISTS scap_app_teste`)
	})
	// Cria e, na segunda vez, atualiza.
	for range 2 {
		if err := GarantirPapelDaAplicacao(ctx, dono, papel, senha); err != nil {
			t.Fatal(err)
		}
	}
	var super, bypass bool
	if err := dono.QueryRow(`SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = $1`, papel).Scan(&super, &bypass); err != nil || super || bypass {
		t.Fatalf("sem superusuário nem BYPASSRLS: %v %v %v", super, bypass, err)
	}

	app := cfg
	app.User, app.Password = papel, senha
	db := abrirSQL(t, app)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM controle.clientes`).Scan(&n); err != nil || n < 1 {
		t.Fatalf("lê o controle: %d %v", n, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM numeracao`).Scan(&n); err != nil {
		t.Fatalf("lê as tabelas: %v", err)
	}
	for _, proibido := range []string{
		`INSERT INTO controle.clientes (nome) VALUES ('x')`,
		`CREATE TABLE papel_teste (x int)`,
		`TRUNCATE numeracao`,
		`CREATE ROLE outro_papel`,
	} {
		if _, err := db.Exec(proibido); err == nil {
			t.Errorf("deveria ser recusado: %s", proibido)
		}
	}
}

func TestGarantirPapelDaAplicacaoRecusa(t *testing.T) {
	dbtest.ExigeDono(t)
	ctx := context.Background()
	cfg := testConfig(t)
	dono := abrirSQL(t, cfg)
	for nome, c := range map[string]struct{ papel, senha, erro string }{
		"nome com aspas":  {`x"; DROP`, "senha-de-teste-0123456789", "nome inválido"},
		"senha com aspas": {"scap_app_teste", "senha'; DROP ROLE x; --", "a senha precisa"},
		"senha curta":     {"scap_app_teste", "curta", "a senha precisa"},
		"o próprio dono":  {cfg.User, "senha-de-teste-0123456789", "é o dono das tabelas"},
		"nome reservado":  {"pg_scap_teste", "senha-de-teste-0123456789", "reserved"},
	} {
		if err := GarantirPapelDaAplicacao(ctx, dono, c.papel, c.senha); err == nil || !strings.Contains(err.Error(), c.erro) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	fechado := abrirSQL(t, cfg)
	_ = fechado.Close()
	if err := GarantirPapelDaAplicacao(ctx, fechado, "scap_app_teste", "senha-de-teste-0123456789"); err == nil {
		t.Fatal("banco fechado")
	}
}
