package database

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

// Papel da aplicação (ADR 093): a API e o worker conectam com um papel
// sem superusuário e sem BYPASSRLS, para que as políticas de RLS valham
// para eles. As migrações seguem com o dono das tabelas (o usuário do
// container do Postgres), que é quem cria e altera o schema.
//
// O papel recebe só o que a aplicação usa: ler e gravar as tabelas do
// schema public, ler o mapa dos clientes (schema controle) e usar as
// sequências. Nada de DDL, TRUNCATE ou criação de papéis.

var (
	nomeDoPapel  = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)
	senhaDoPapel = regexp.MustCompile(`^[A-Za-z0-9_.~+/=-]{16,200}$`)
)

// GarantirPapelDaAplicacao cria o papel (ou atualiza a senha e os
// atributos dele) e reaplica os privilégios. Roda a cada migração: as
// tabelas novas entram pelos privilégios padrão e as antigas pelo GRANT
// em todas. Idempotente.
func GarantirPapelDaAplicacao(ctx context.Context, db *sql.DB, papel, senha string) error {
	// DDL de papel não aceita parâmetro: nome e senha entram no texto, por
	// isso só passam nomes e senhas de um alfabeto sem aspas.
	if !nomeDoPapel.MatchString(papel) {
		return fmt.Errorf("papel da aplicação: nome inválido %q", papel)
	}
	if !senhaDoPapel.MatchString(senha) {
		return fmt.Errorf("papel da aplicação: a senha precisa de 16 a 200 caracteres de [A-Za-z0-9_.~+/=-]")
	}
	var dono string
	var existe bool
	err := db.QueryRowContext(ctx, `SELECT current_user, EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, papel).Scan(&dono, &existe)
	if err != nil {
		return fmt.Errorf("papel da aplicação: %w", err)
	}
	if dono == papel {
		return fmt.Errorf("papel da aplicação: %q é o dono das tabelas; use outro nome", papel)
	}
	verbo := "CREATE"
	if existe {
		verbo = "ALTER"
	}
	// Um Exec com vários comandos roda numa transação só (protocolo
	// simples): ou fica tudo, ou nada. A senha não aparece nos erros do
	// Postgres.
	script := strings.Join([]string{
		fmt.Sprintf(`%s ROLE %s LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION INHERIT PASSWORD '%s'`, verbo, papel, senha),
		fmt.Sprintf(`DO $$ BEGIN EXECUTE format('GRANT CONNECT, TEMPORARY ON DATABASE %%I TO %s', current_database()); END $$`, papel),
		fmt.Sprintf(`GRANT USAGE ON SCHEMA public, controle TO %s`, papel),
		fmt.Sprintf(`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %s`, papel),
		fmt.Sprintf(`GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO %s`, papel),
		fmt.Sprintf(`GRANT SELECT ON ALL TABLES IN SCHEMA controle TO %s`, papel),
		fmt.Sprintf(`GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public, controle TO %s`, papel),
		fmt.Sprintf(`ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %s`, papel),
		fmt.Sprintf(`ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO %s`, papel),
		fmt.Sprintf(`ALTER DEFAULT PRIVILEGES IN SCHEMA controle GRANT SELECT ON TABLES TO %s`, papel),
	}, ";\n")
	if _, err := db.ExecContext(ctx, script); err != nil {
		return fmt.Errorf("papel da aplicação: %w", err)
	}
	return nil
}
