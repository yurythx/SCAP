// Package infrastructure implementa o cadastro de pessoas em PostgreSQL
// (queries parametrizadas via pgx).
package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/pessoas/domain"
	"github.com/yurythx/scap/internal/platform/database"
)

const cols = `p.id, p.tipo, p.documento_tipo, p.documento, p.nome, p.nome_social, p.nome_fantasia,
	to_char(p.nascimento, 'YYYY-MM-DD'), p.email, p.telefone, p.created_at, p.updated_at`

// PostgresRepository implementa domain.Repository.
type PostgresRepository struct{}

// NewPostgresRepository cria o repositório.
func NewPostgresRepository() *PostgresRepository { return &PostgresRepository{} }

func scan(row pgx.Row) (domain.Pessoa, error) {
	var p domain.Pessoa
	err := row.Scan(&p.ID, &p.Tipo, &p.DocumentoTipo, &p.Documento, &p.Nome, &p.NomeSocial, &p.NomeFantasia,
		&p.Nascimento, &p.Email, &p.Telefone, &p.CreatedAt, &p.UpdatedAt)
	p.Enderecos, p.Papeis = []domain.Endereco{}, []domain.Papel{}
	return p, err
}

// Inserir grava a pessoa e os endereços na transação recebida.
func (r *PostgresRepository) Inserir(ctx context.Context, db database.DBTX, p domain.Pessoa) error {
	_, err := db.Exec(ctx, `INSERT INTO pessoas (id, tipo, documento_tipo, documento, nome, nome_social, nome_fantasia,
		nascimento, email, telefone, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::date,$9,$10,$11,$12)`,
		p.ID, p.Tipo, p.DocumentoTipo, p.Documento, p.Nome, p.NomeSocial, p.NomeFantasia, p.Nascimento,
		p.Email, p.Telefone, p.CreatedAt, p.UpdatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrDocumentoRepetido
	}
	if err != nil {
		return fmt.Errorf("pessoas.Inserir: %w", err)
	}
	return gravarEnderecos(ctx, db, p)
}

// Atualizar grava os dados e troca os endereços.
func (r *PostgresRepository) Atualizar(ctx context.Context, db database.DBTX, p domain.Pessoa) error {
	tag, err := db.Exec(ctx, `UPDATE pessoas SET nome=$2, nome_social=$3, nome_fantasia=$4, nascimento=$5::date,
		email=$6, telefone=$7, updated_at=$8 WHERE id=$1`,
		p.ID, p.Nome, p.NomeSocial, p.NomeFantasia, p.Nascimento, p.Email, p.Telefone, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("pessoas.Atualizar: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNaoEncontrada
	}
	if _, err := db.Exec(ctx, `DELETE FROM pessoas_enderecos WHERE pessoa_id = $1`, p.ID); err != nil {
		return fmt.Errorf("pessoas.Atualizar endereços: %w", err)
	}
	return gravarEnderecos(ctx, db, p)
}

func gravarEnderecos(ctx context.Context, db database.DBTX, p domain.Pessoa) error {
	for i, e := range p.Enderecos {
		if _, err := db.Exec(ctx, `INSERT INTO pessoas_enderecos (pessoa_id, ordem, cep, logradouro, numero, complemento,
			bairro, municipio_ibge, uf, principal) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			p.ID, i+1, e.CEP, e.Logradouro, e.Numero, e.Complemento, e.Bairro, e.MunicipioIBGE, e.UF, e.Principal); err != nil {
			return fmt.Errorf("pessoas: gravar endereço: %w", err)
		}
	}
	return nil
}

// Obter devolve a pessoa com endereços e papéis.
func (r *PostgresRepository) Obter(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Pessoa, error) {
	return r.uma(ctx, db, `WHERE p.id = $1`, id)
}

// PorDocumento acha a pessoa pelo documento normalizado.
func (r *PostgresRepository) PorDocumento(ctx context.Context, db database.DBTX, tipo, documento string) (domain.Pessoa, error) {
	return r.uma(ctx, db, `WHERE p.documento_tipo = $1 AND p.documento = $2`, tipo, documento)
}

func (r *PostgresRepository) uma(ctx context.Context, db database.DBTX, where string, args ...any) (domain.Pessoa, error) {
	p, err := scan(db.QueryRow(ctx, `SELECT `+cols+` FROM pessoas p `+where, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Pessoa{}, domain.ErrNaoEncontrada
	}
	if err != nil {
		return domain.Pessoa{}, fmt.Errorf("pessoas.Obter: %w", err)
	}
	rows, err := db.Query(ctx, `SELECT cep, logradouro, numero, complemento, bairro, municipio_ibge, uf, principal
		FROM pessoas_enderecos WHERE pessoa_id = $1 ORDER BY ordem`, p.ID)
	if err != nil {
		return domain.Pessoa{}, fmt.Errorf("pessoas.Obter endereços: %w", err)
	}
	p.Enderecos, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Endereco, error) {
		var e domain.Endereco
		err := row.Scan(&e.CEP, &e.Logradouro, &e.Numero, &e.Complemento, &e.Bairro, &e.MunicipioIBGE, &e.UF, &e.Principal)
		return e, err
	})
	if err != nil {
		return domain.Pessoa{}, fmt.Errorf("pessoas.Obter endereços: %w", err)
	}
	papeis, err := r.papeis(ctx, db, []uuid.UUID{p.ID})
	if err != nil {
		return domain.Pessoa{}, err
	}
	p.Papeis = papeis[p.ID]
	if p.Papeis == nil {
		p.Papeis = []domain.Papel{}
	}
	return p, nil
}

func (r *PostgresRepository) papeis(ctx context.Context, db database.DBTX, ids []uuid.UUID) (map[uuid.UUID][]domain.Papel, error) {
	rows, err := db.Query(ctx, `SELECT pessoa_id, papel, origem, base_legal, desde FROM pessoas_papeis
		WHERE pessoa_id = ANY($1) ORDER BY desde, papel`, ids)
	if err != nil {
		return nil, fmt.Errorf("pessoas: papéis: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID][]domain.Papel{}
	for rows.Next() {
		var id uuid.UUID
		var x domain.Papel
		if err := rows.Scan(&id, &x.Papel, &x.Origem, &x.BaseLegal, &x.Desde); err != nil {
			return nil, fmt.Errorf("pessoas: papéis: %w", err)
		}
		out[id] = append(out[id], x)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pessoas: papéis: %w", err)
	}
	return out, nil
}

// Buscar pagina pelo nome (sem diferença de caixa, por pedaço: o texto é
// literal, sem curingas) ou pelo começo do documento, e pelo papel.
func (r *PostgresRepository) Buscar(ctx context.Context, db database.DBTX, f domain.Filtro, p pagination.Params) ([]domain.Pessoa, int64, error) {
	texto := strings.TrimSpace(f.Texto)
	doc := domain.Digitos(texto)
	if doc == "" {
		doc = strings.ToUpper(texto)
	}
	where := `WHERE ($1 = '' OR strpos(lower(p.nome), lower($1)) > 0 OR strpos(lower(p.nome_social), lower($1)) > 0
		OR starts_with(p.documento, $2))
		AND ($3 = '' OR EXISTS (SELECT 1 FROM pessoas_papeis x WHERE x.pessoa_id = p.id AND x.papel = $3))`
	var total int64
	if err := db.QueryRow(ctx, `SELECT count(*) FROM pessoas p `+where, texto, doc, f.Papel).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("pessoas.Buscar count: %w", err)
	}
	rows, err := db.Query(ctx, `SELECT `+cols+` FROM pessoas p `+where+` ORDER BY lower(p.nome), p.id LIMIT $4 OFFSET $5`,
		texto, doc, f.Papel, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("pessoas.Buscar: %w", err)
	}
	lista, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Pessoa, error) { return scan(row) })
	if err != nil {
		return nil, 0, fmt.Errorf("pessoas.Buscar: %w", err)
	}
	ids := make([]uuid.UUID, len(lista))
	for i, x := range lista {
		ids[i] = x.ID
	}
	papeis, err := r.papeis(ctx, db, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range lista {
		if ps := papeis[lista[i].ID]; ps != nil {
			lista[i].Papeis = ps
		}
	}
	return lista, total, nil
}

// AdicionarPapel dá o papel à pessoa; false se ela já o tinha.
func (r *PostgresRepository) AdicionarPapel(ctx context.Context, db database.DBTX, id uuid.UUID, x domain.Papel) (bool, error) {
	tag, err := db.Exec(ctx, `INSERT INTO pessoas_papeis (pessoa_id, papel, origem, base_legal, desde)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT (pessoa_id, papel) DO NOTHING`, id, x.Papel, x.Origem, x.BaseLegal, x.Desde)
	if err != nil {
		return false, fmt.Errorf("pessoas.AdicionarPapel: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
