package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
	"github.com/yurythx/scap/internal/platform/database"
)

type Repository struct{}

func NewRepository() *Repository { return &Repository{} }

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return domain.ErrConflict
		case "22P02", "22007", "22008", "23503", "23514":
			return domain.ErrInvalid
		}
	}
	return err
}

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) CreateBem(ctx context.Context, db database.DBTX, b domain.Bem) (domain.Bem, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO patrimonio_bens (entidade_id, unidade_id, responsavel_pessoa_id, tombamento, descricao, categoria, padrao_contabil, data_aquisicao, valor_aquisicao, valor_atual, taxa_depreciacao_anual)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9, $10, $11)
		RETURNING id, entidade_id, unidade_id, responsavel_pessoa_id, tombamento, descricao, categoria, padrao_contabil, to_char(data_aquisicao, 'YYYY-MM-DD'), valor_aquisicao, valor_atual, taxa_depreciacao_anual, situacao, created_at, updated_at`,
		b.EntidadeID, b.UnidadeID, b.ResponsavelPessoaID, b.Tombamento, b.Descricao, b.Categoria, b.PadraoContabil, b.DataAquisicao, b.ValorAquisicao, b.ValorAtual, b.TaxaDepreciacaoAnual,
	).Scan(&b.ID, &b.EntidadeID, &b.UnidadeID, &b.ResponsavelPessoaID, &b.Tombamento, &b.Descricao, &b.Categoria, &b.PadraoContabil, &b.DataAquisicao, &b.ValorAquisicao, &b.ValorAtual, &b.TaxaDepreciacaoAnual, &b.Situacao, &b.CreatedAt, &b.UpdatedAt)
	return b, mapErr(err)
}

func (r *Repository) GetBem(ctx context.Context, db database.DBTX, id uuid.UUID, forUpdate bool) (domain.Bem, error) {
	q := `
		SELECT id, entidade_id, unidade_id, responsavel_pessoa_id, tombamento, descricao, categoria, padrao_contabil, to_char(data_aquisicao, 'YYYY-MM-DD'), valor_aquisicao, valor_atual, taxa_depreciacao_anual, situacao, created_at, updated_at
		FROM patrimonio_bens WHERE id = $1`
	if forUpdate {
		q += " FOR UPDATE"
	}
	var b domain.Bem
	err := db.QueryRow(ctx, q, id).Scan(&b.ID, &b.EntidadeID, &b.UnidadeID, &b.ResponsavelPessoaID, &b.Tombamento, &b.Descricao, &b.Categoria, &b.PadraoContabil, &b.DataAquisicao, &b.ValorAquisicao, &b.ValorAtual, &b.TaxaDepreciacaoAnual, &b.Situacao, &b.CreatedAt, &b.UpdatedAt)
	return b, mapErr(err)
}

func (r *Repository) ListBens(ctx context.Context, db database.DBTX, f domain.FiltroBens, p pagination.Params) ([]domain.Bem, int64, error) {
	like, _ := database.PadraoBusca(f.Texto)
	rows, err := db.Query(ctx, `
		SELECT id, entidade_id, unidade_id, responsavel_pessoa_id, tombamento, descricao, categoria, padrao_contabil, to_char(data_aquisicao, 'YYYY-MM-DD'), valor_aquisicao, valor_atual, taxa_depreciacao_anual, situacao, created_at, updated_at, count(*) OVER ()
		FROM patrimonio_bens
		WHERE ($1 OR entidade_id = ANY($2) OR unidade_id = ANY($3))
		  AND ($4 = '' OR tombamento ILIKE $4 OR descricao ILIKE $4)
		  AND ($5 = '' OR situacao = $5)
		  AND ($6 = '' OR categoria = $6)
		  AND ($7::uuid IS NULL OR entidade_id = $7)
		  AND ($8::uuid IS NULL OR unidade_id = $8)
		ORDER BY tombamento, id
		LIMIT $9 OFFSET $10`, f.Escopo.Todos, f.Escopo.Entidades, f.Escopo.Unidades, like, f.Situacao, f.Categoria, f.EntidadeID, f.UnidadeID, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Bem{}
	var total int64
	for rows.Next() {
		var b domain.Bem
		if err := rows.Scan(&b.ID, &b.EntidadeID, &b.UnidadeID, &b.ResponsavelPessoaID, &b.Tombamento, &b.Descricao, &b.Categoria, &b.PadraoContabil, &b.DataAquisicao, &b.ValorAquisicao, &b.ValorAtual, &b.TaxaDepreciacaoAnual, &b.Situacao, &b.CreatedAt, &b.UpdatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, b)
	}
	return out, total, mapErr(rows.Err())
}

func (r *Repository) UpdateBemEstado(ctx context.Context, db database.DBTX, b domain.Bem) error {
	_, err := db.Exec(ctx, `
		UPDATE patrimonio_bens
		SET unidade_id = $2, responsavel_pessoa_id = $3, valor_atual = $4, situacao = $5, updated_at = now()
		WHERE id = $1`, b.ID, b.UnidadeID, b.ResponsavelPessoaID, b.ValorAtual, b.Situacao)
	return mapErr(err)
}

func (r *Repository) CreateMovimentacao(ctx context.Context, db database.DBTX, m domain.Movimentacao) (domain.Movimentacao, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO patrimonio_movimentacoes (bem_id, tipo, unidade_destino_id, responsavel_destino_id, valor_ajuste, motivo, data_movimento)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date)
		RETURNING id, bem_id, tipo, unidade_destino_id, responsavel_destino_id, valor_ajuste, motivo, to_char(data_movimento, 'YYYY-MM-DD'), created_at`,
		m.BemID, m.Tipo, m.UnidadeDestinoID, m.ResponsavelDestinoID, m.ValorAjuste, m.Motivo, m.DataMovimento,
	).Scan(&m.ID, &m.BemID, &m.Tipo, &m.UnidadeDestinoID, &m.ResponsavelDestinoID, &m.ValorAjuste, &m.Motivo, &m.DataMovimento, &m.CreatedAt)
	return m, mapErr(err)
}

func (r *Repository) ListMovimentacoes(ctx context.Context, db database.DBTX, f domain.FiltroMovimentacoes, p pagination.Params) ([]domain.Movimentacao, int64, error) {
	rows, err := db.Query(ctx, `
		SELECT m.id, m.bem_id, m.tipo, m.unidade_destino_id, m.responsavel_destino_id, m.valor_ajuste, m.motivo, to_char(m.data_movimento, 'YYYY-MM-DD'), m.created_at, count(*) OVER ()
		FROM patrimonio_movimentacoes m
		JOIN patrimonio_bens b ON b.id = m.bem_id
		WHERE ($1 OR b.entidade_id = ANY($2) OR b.unidade_id = ANY($3))
		  AND ($4::uuid IS NULL OR m.bem_id = $4)
		  AND ($5 = '' OR m.tipo = $5)
		ORDER BY m.data_movimento DESC, m.created_at DESC, m.id
		LIMIT $6 OFFSET $7`, f.Escopo.Todos, f.Escopo.Entidades, f.Escopo.Unidades, f.BemID, f.Tipo, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Movimentacao{}
	var total int64
	for rows.Next() {
		var m domain.Movimentacao
		if err := rows.Scan(&m.ID, &m.BemID, &m.Tipo, &m.UnidadeDestinoID, &m.ResponsavelDestinoID, &m.ValorAjuste, &m.Motivo, &m.DataMovimento, &m.CreatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, m)
	}
	return out, total, mapErr(rows.Err())
}

// UnidadeDaEntidade informa se a unidade existe e pertence à entidade.
func (r *Repository) UnidadeDaEntidade(ctx context.Context, db database.DBTX, unidadeID, entidadeID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM unidades WHERE id = $1 AND entidade_id = $2)`, unidadeID, entidadeID).Scan(&ok)
	return ok, mapErr(err)
}

// DepreciacaoNoMes informa se o bem já tem quota de depreciação lançada no
// mês de dataMov. O chamador mantém o bem travado (FOR UPDATE).
func (r *Repository) DepreciacaoNoMes(ctx context.Context, db database.DBTX, bemID uuid.UUID, dataMov string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM patrimonio_movimentacoes
			WHERE bem_id = $1 AND tipo = 'depreciacao'
			  AND date_trunc('month', data_movimento) = date_trunc('month', $2::date)
		)`, bemID, dataMov).Scan(&ok)
	return ok, err
}
