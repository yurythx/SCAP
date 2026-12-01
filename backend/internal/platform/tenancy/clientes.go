package tenancy

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Administração dos clientes (ADR 093): provisionar, listar, exportar e
// apagar. Roda com o dono das tabelas (comando clientes); o papel da
// aplicação não grava no controle e não consegue nada disto.

// ClienteCadastrado é uma linha do controle, para a listagem.
type ClienteCadastrado struct {
	ID         uuid.UUID `json:"id"`
	Nome       string    `json:"nome"`
	Ativo      bool      `json:"ativo"`
	Hosts      []string  `json:"hosts"`
	EmissorSSO string    `json:"emissor_sso,omitempty"`
	CriadoEm   time.Time `json:"criado_em"`
}

// Provisionar cria o cliente com os domínios e o realm do SSO, e copia do
// primeiro cliente os dados de produto (controle.provisionar_cliente).
func Provisionar(ctx context.Context, db *pgxpool.Pool, nome string, hosts []string, emissorSSO string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ComoSistema(ctx), `SELECT controle.provisionar_cliente($1, $2, $3)`, nome, hosts, emissorSSO).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("provisionar o cliente: %w", err)
	}
	return id, nil
}

// AdicionarDominio liga mais um host ao cliente. Com mais de um cliente,
// host sem cadastro não entra em nenhum: o primeiro cliente precisa do
// domínio dele antes de o segundo existir.
func AdicionarDominio(ctx context.Context, db *pgxpool.Pool, cliente uuid.UUID, host string) error {
	_, err := db.Exec(ComoSistema(ctx), `INSERT INTO controle.dominios (host, cliente_id) VALUES (lower(btrim($1)), $2)`, host, cliente)
	if err != nil {
		return fmt.Errorf("adicionar o domínio: %w", err)
	}
	return nil
}

// ListarClientes devolve todos os clientes, do mais antigo ao mais novo.
func ListarClientes(ctx context.Context, db *pgxpool.Pool) ([]ClienteCadastrado, error) {
	// O erro da consulta chega pelo CollectRows (o pgx o adia para as linhas).
	rows, _ := db.Query(ComoSistema(ctx), `
SELECT c.id, c.nome, c.ativo, coalesce(c.emissor_sso, ''), c.created_at,
       coalesce(array_agg(d.host ORDER BY d.host) FILTER (WHERE d.host IS NOT NULL), '{}')
  FROM controle.clientes c LEFT JOIN controle.dominios d ON d.cliente_id = c.id
 GROUP BY c.id ORDER BY c.created_at, c.id`)
	lista, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClienteCadastrado, error) {
		var c ClienteCadastrado
		return c, r.Scan(&c.ID, &c.Nome, &c.Ativo, &c.EmissorSSO, &c.CriadoEm, &c.Hosts)
	})
	if err != nil {
		return nil, fmt.Errorf("listar os clientes: %w", err)
	}
	return lista, nil
}

// ExportarCliente grava em dir um CSV por tabela com as linhas do cliente
// (as tabelas de negócio, a trilha, o outbox e a numeração) e o registro
// dele no controle (cliente.json). Devolve quantas tabelas tinham linhas.
// É o que se guarda antes de apagar o cliente ou de movê-lo para um silo.
func ExportarCliente(ctx context.Context, db *pgxpool.Pool, cliente uuid.UUID, dir string) (int, error) {
	ctx = ComoSistema(ctx)
	clientes, err := ListarClientes(ctx, db)
	if err != nil {
		return 0, err
	}
	var registro *ClienteCadastrado
	for i := range clientes {
		if clientes[i].ID == cliente {
			registro = &clientes[i]
		}
	}
	if registro == nil {
		return 0, fmt.Errorf("exportar: o cliente %s não existe", cliente)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, fmt.Errorf("exportar: %w", err)
	}
	ficha, _ := json.MarshalIndent(registro, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "cliente.json"), ficha, 0o600); err != nil {
		return 0, fmt.Errorf("exportar: %w", err)
	}
	comLinhas := 0
	err = db.AcquireFunc(ctx, func(conn *pgxpool.Conn) error {
		rows, _ := conn.Query(ctx, sqlTabelasComCliente)
		tabelas, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, t := range tabelas {
			n, err := copiarTabela(ctx, conn, t, cliente, filepath.Join(dir, t+".csv"))
			if err != nil {
				return fmt.Errorf("%s: %w", t, err)
			}
			if n > 0 {
				comLinhas++
			}
		}
		return nil
	})
	if err != nil {
		return comLinhas, fmt.Errorf("exportar: %w", err)
	}
	return comLinhas, nil
}

// sqlTabelasComCliente lista as tabelas com a coluna cliente_id (variável
// só para o teste simular a falha do banco no meio da exportação).
var sqlTabelasComCliente = `
SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'cliente_id' AND NOT a.attisdropped
 WHERE n.nspname = 'public' AND c.relkind = 'r' ORDER BY 1`

// copiarTabela grava as linhas do cliente numa tabela em CSV (com
// cabeçalho); arquivo vazio de linhas é apagado.
func copiarTabela(ctx context.Context, conn *pgxpool.Conn, tabela string, cliente uuid.UUID, caminho string) (int64, error) {
	// #nosec G304 -- caminho é a pasta que o operador passou em -dir mais o nome de uma tabela do catálogo
	f, err := os.OpenFile(filepath.Clean(caminho), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	// O uuid é do tipo uuid.UUID (sem aspas possíveis) e o nome da tabela
	// vem do catálogo, escapado como identificador.
	sql := fmt.Sprintf(`COPY (SELECT * FROM %s WHERE cliente_id = '%s') TO STDOUT WITH (FORMAT csv, HEADER)`,
		pgx.Identifier{tabela}.Sanitize(), cliente)
	tag, err := conn.Conn().PgConn().CopyTo(ctx, f, sql)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, os.Remove(caminho)
	}
	return tag.RowsAffected(), nil
}

// ApagarCliente apaga o cliente inteiro; confirmacao precisa ser o nome
// exato dele (controle.apagar_cliente). Devolve quantas linhas saíram.
func ApagarCliente(ctx context.Context, db *pgxpool.Pool, cliente uuid.UUID, confirmacao string) (int64, error) {
	var n int64
	err := db.QueryRow(ComoSistema(ctx), `SELECT controle.apagar_cliente($1, $2)`, cliente, confirmacao).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("apagar o cliente: %w", err)
	}
	return n, nil
}

// ImportarCliente recria num banco (o mesmo, depois de apagado, ou outro,
// para um silo) o cliente exportado em dir por ExportarCliente: a ficha no
// controle (mesmo id, roteamento e domínios) e as linhas de cada tabela,
// pelas colunas do cabeçalho do CSV. Tudo numa transação, com gatilhos e
// chaves estrangeiras suspensos só nela (a trilha volta com os hashes
// originais); antes de confirmar, confere que cada tabela tem do cliente
// exatamente as linhas do arquivo. Recusa cliente que já existe. Exige o
// dono das tabelas como superusuário (session_replication_role).
func ImportarCliente(ctx context.Context, db *pgxpool.Pool, dir string) (map[string]int64, error) {
	ctx = ComoSistema(ctx)
	// #nosec G304 -- dir é a pasta que o operador passou em -dir
	ficha, err := os.ReadFile(filepath.Join(filepath.Clean(dir), "cliente.json"))
	if err != nil {
		return nil, fmt.Errorf("importar: %w", err)
	}
	var c ClienteCadastrado
	if err := json.Unmarshal(ficha, &c); err != nil || c.ID == uuid.Nil || c.Nome == "" {
		return nil, fmt.Errorf("importar: cliente.json inválido (%v)", err)
	}
	arquivos, err := filepath.Glob(filepath.Join(filepath.Clean(dir), "*.csv"))
	if err != nil {
		return nil, fmt.Errorf("importar: %w", err)
	}
	totais := map[string]int64{}
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `WITH novo AS (
				INSERT INTO controle.clientes (id, nome, ativo, emissor_sso) VALUES ($1, $2, $3, nullif($4, '')) RETURNING id)
			INSERT INTO controle.roteamento (cliente_id) SELECT id FROM novo`,
			c.ID, c.Nome, c.Ativo, c.EmissorSSO); err != nil {
			return fmt.Errorf("o cliente %s: %w", c.ID, err)
		}
		for _, h := range c.Hosts {
			if _, err := tx.Exec(ctx, `INSERT INTO controle.dominios (host, cliente_id) VALUES ($1, $2)`, h, c.ID); err != nil {
				return fmt.Errorf("o domínio %s: %w", h, err)
			}
		}
		for _, arquivo := range arquivos {
			tabela := strings.TrimSuffix(filepath.Base(arquivo), ".csv")
			n, err := carregarTabela(ctx, tx, tabela, arquivo)
			if err != nil {
				return fmt.Errorf("%s: %w", tabela, err)
			}
			var naTabela int64
			sql := fmt.Sprintf(`SELECT count(*) FROM %s WHERE cliente_id = $1`, pgx.Identifier{tabela}.Sanitize())
			if err := tx.QueryRow(ctx, sql, c.ID).Scan(&naTabela); err != nil || naTabela != n {
				return fmt.Errorf("%s: o arquivo tem %d linhas do cliente e a tabela ficou com %d (%v)", tabela, n, naTabela, err)
			}
			totais[tabela] = n
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("importar: %w", err)
	}
	return totais, nil
}

// carregarTabela copia um CSV (com cabeçalho) para a tabela, pelas colunas
// do cabeçalho, e devolve quantas linhas entraram.
func carregarTabela(ctx context.Context, tx pgx.Tx, tabela, arquivo string) (int64, error) {
	f, err := os.Open(filepath.Clean(arquivo)) // #nosec G304 -- arquivo da pasta que o operador passou em -dir
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	leitor := bufio.NewReader(f)
	cabecalho, err := leitor.ReadString('\n')
	if err != nil {
		return 0, fmt.Errorf("cabeçalho: %w", err)
	}
	colunas := strings.Split(strings.TrimRight(cabecalho, "\r\n"), ",")
	for i, col := range colunas {
		colunas[i] = pgx.Identifier{strings.Trim(col, `"`)}.Sanitize()
	}
	sql := fmt.Sprintf(`COPY %s (%s) FROM STDIN WITH (FORMAT csv)`, pgx.Identifier{tabela}.Sanitize(), strings.Join(colunas, ", "))
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, leitor, sql)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
