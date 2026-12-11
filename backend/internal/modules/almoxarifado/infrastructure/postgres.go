package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/almoxarifado/domain"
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

const itemCols = `id, codigo, descricao, unidade_medida, categoria, estoque_minimo, saldo_atual, custo_medio, eh_epi, ca_numero,
	to_char(ca_validade, 'YYYY-MM-DD'), vida_util_dias, codigo_barras, ncm, grupo, ativo, created_at, updated_at`

func itemDest(it *domain.Item) []any {
	return []any{&it.ID, &it.Codigo, &it.Descricao, &it.UnidadeMedida, &it.Categoria, &it.EstoqueMinimo, &it.SaldoAtual, &it.CustoMedio,
		&it.EhEPI, &it.CANumero, &it.CAValidade, &it.VidaUtilDias, &it.CodigoBarras, &it.NCM, &it.Grupo, &it.Ativo, &it.CreatedAt, &it.UpdatedAt}
}

// UpdateItem altera o cadastro do item (nunca saldo nem custo médio, que só
// mudam por movimentação).
func (r *Repository) UpdateItem(ctx context.Context, db database.DBTX, it domain.Item) (domain.Item, error) {
	err := db.QueryRow(ctx, `
		UPDATE almox_itens SET codigo = $2, descricao = $3, unidade_medida = $4, categoria = $5, estoque_minimo = $6, eh_epi = $7,
			ca_numero = $8, ca_validade = $9::date, vida_util_dias = $10, ativo = $11, codigo_barras = $12, ncm = $13, grupo = $14, updated_at = now()
		WHERE id = $1
		RETURNING `+itemCols,
		it.ID, it.Codigo, it.Descricao, it.UnidadeMedida, it.Categoria, it.EstoqueMinimo, it.EhEPI, it.CANumero, it.CAValidade, it.VidaUtilDias, it.Ativo,
		it.CodigoBarras, it.NCM, it.Grupo,
	).Scan(itemDest(&it)...)
	return it, mapErr(err)
}

func (r *Repository) CreateItem(ctx context.Context, db database.DBTX, it domain.Item) (domain.Item, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO almox_itens (codigo, descricao, unidade_medida, categoria, estoque_minimo, eh_epi, ca_numero, ca_validade, vida_util_dias, ativo,
			codigo_barras, ncm, grupo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9, $10, $11, $12, $13)
		RETURNING `+itemCols,
		it.Codigo, it.Descricao, it.UnidadeMedida, it.Categoria, it.EstoqueMinimo, it.EhEPI, it.CANumero, it.CAValidade, it.VidaUtilDias, it.Ativo,
		it.CodigoBarras, it.NCM, it.Grupo,
	).Scan(itemDest(&it)...)
	return it, mapErr(err)
}

func (r *Repository) GetItemForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Item, error) {
	var it domain.Item
	err := db.QueryRow(ctx, `
		SELECT `+itemCols+`
		FROM almox_itens WHERE id = $1 FOR UPDATE`, id,
	).Scan(itemDest(&it)...)
	return it, mapErr(err)
}

func (r *Repository) UpdateSaldoCusto(ctx context.Context, db database.DBTX, id uuid.UUID, saldo, custoMedio float64) error {
	_, err := db.Exec(ctx, `UPDATE almox_itens SET saldo_atual = $2, custo_medio = $3, updated_at = now() WHERE id = $1`, id, saldo, custoMedio)
	return mapErr(err)
}

// ListItens lista o catálogo com busca e filtros, paginado: ativos primeiro,
// por descrição.
func (r *Repository) ListItens(ctx context.Context, db database.DBTX, f domain.FiltroItens, p pagination.Params) ([]domain.Item, int64, error) {
	like, _ := database.PadraoBusca(f.Texto)
	rows, err := db.Query(ctx, `
		SELECT `+itemCols+`, count(*) OVER ()
		FROM almox_itens
		WHERE ($1 = '' OR codigo ILIKE $1 OR descricao ILIKE $1 OR codigo_barras ILIKE $1 OR grupo ILIKE $1)
		  AND ($2 = '' OR categoria = $2)
		  AND ($3::boolean IS NULL OR eh_epi = $3)
		  AND ($4::boolean IS NULL OR ativo = $4)
		  AND (NOT $5 OR saldo_atual < estoque_minimo)
		ORDER BY ativo DESC, lower(descricao), id
		LIMIT $6 OFFSET $7`, like, f.Categoria, f.EhEPI, f.Ativo, f.AbaixoMinimo, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Item{}
	var total int64
	for rows.Next() {
		var it domain.Item
		if err := rows.Scan(append(itemDest(&it), &total)...); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, it)
	}
	return out, total, mapErr(rows.Err())
}

func (r *Repository) CreateMovimentacao(ctx context.Context, db database.DBTX, m domain.Movimentacao) (domain.Movimentacao, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO almox_movimentacoes (item_id, tipo, quantidade, valor_unitario, documento_ref, chave_nfe, unidade_destino_id, observacao)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, item_id, tipo, quantidade, valor_unitario, documento_ref, chave_nfe, unidade_destino_id, observacao, data_movimento::text, created_at`,
		m.ItemID, m.Tipo, m.Quantidade, m.ValorUnitario, m.DocumentoRef, m.ChaveNFe, m.UnidadeDestinoID, m.Observacao,
	).Scan(&m.ID, &m.ItemID, &m.Tipo, &m.Quantidade, &m.ValorUnitario, &m.DocumentoRef, &m.ChaveNFe, &m.UnidadeDestinoID, &m.Observacao, &m.DataMovimento, &m.CreatedAt)
	return m, mapErr(err)
}

// ListMovimentacoes devolve o extrato filtrado, mais recentes primeiro.
func (r *Repository) ListMovimentacoes(ctx context.Context, db database.DBTX, f domain.FiltroMovimentacoes, p pagination.Params) ([]domain.Movimentacao, int64, error) {
	rows, err := db.Query(ctx, `
		SELECT m.id, m.item_id, m.tipo, m.quantidade, m.valor_unitario, m.documento_ref, m.chave_nfe, m.unidade_destino_id,
			m.observacao, m.data_movimento::text, i.codigo, i.descricao, m.created_at, count(*) OVER ()
		FROM almox_movimentacoes m
		JOIN almox_itens i ON i.id = m.item_id
		WHERE ($1::uuid IS NULL OR m.item_id = $1)
		  AND ($2 = '' OR m.tipo = $2)
		  AND ($3 = '' OR m.data_movimento >= $3::date)
		  AND ($4 = '' OR m.data_movimento <= $4::date)
		ORDER BY m.data_movimento DESC, m.created_at DESC, m.id
		LIMIT $5 OFFSET $6`, f.ItemID, f.Tipo, f.De, f.Ate, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Movimentacao{}
	var total int64
	for rows.Next() {
		var m domain.Movimentacao
		if err := rows.Scan(&m.ID, &m.ItemID, &m.Tipo, &m.Quantidade, &m.ValorUnitario, &m.DocumentoRef, &m.ChaveNFe, &m.UnidadeDestinoID,
			&m.Observacao, &m.DataMovimento, &m.ItemCodigo, &m.ItemDescricao, &m.CreatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, m)
	}
	return out, total, mapErr(rows.Err())
}

func (r *Repository) CreateEPIEntrega(ctx context.Context, db database.DBTX, e domain.EPIEntrega) (domain.EPIEntrega, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO almox_epi_entregas (item_id, pessoa_id, quantidade, data_entrega, ca_numero, ca_validade, tamanho, termo_assinado)
		VALUES ($1, $2, $3, $4::date, $5, $6::date, $7, $8)
		RETURNING id, item_id, pessoa_id, quantidade, to_char(data_entrega, 'YYYY-MM-DD'), ca_numero, to_char(ca_validade, 'YYYY-MM-DD'), tamanho, termo_assinado, created_at`,
		e.ItemID, e.PessoaID, e.Quantidade, e.DataEntrega, e.CANumero, e.CAValidade, e.Tamanho, e.TermoAssinado,
	).Scan(&e.ID, &e.ItemID, &e.PessoaID, &e.Quantidade, &e.DataEntrega, &e.CANumero, &e.CAValidade, &e.Tamanho, &e.TermoAssinado, &e.CreatedAt)
	return e, mapErr(err)
}

// ListEPIEntregas lista as entregas de EPI (por item e/ou pessoa), mais
// recentes primeiro.
func (r *Repository) ListEPIEntregas(ctx context.Context, db database.DBTX, f domain.FiltroEPIEntregas, p pagination.Params) ([]domain.EPIEntrega, int64, error) {
	rows, err := db.Query(ctx, `
		SELECT e.id, e.item_id, e.pessoa_id, e.quantidade, to_char(e.data_entrega, 'YYYY-MM-DD'), e.ca_numero,
			to_char(e.ca_validade, 'YYYY-MM-DD'), e.tamanho, e.termo_assinado, i.descricao, COALESCE(p.nome, ''), e.created_at, count(*) OVER ()
		FROM almox_epi_entregas e
		JOIN almox_itens i ON i.id = e.item_id
		LEFT JOIN pessoas p ON p.id = e.pessoa_id
		WHERE ($1::uuid IS NULL OR e.item_id = $1)
		  AND ($2::uuid IS NULL OR e.pessoa_id = $2)
		ORDER BY e.data_entrega DESC, e.created_at DESC, e.id
		LIMIT $3 OFFSET $4`, f.ItemID, f.PessoaID, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.EPIEntrega{}
	var total int64
	for rows.Next() {
		var e domain.EPIEntrega
		if err := rows.Scan(&e.ID, &e.ItemID, &e.PessoaID, &e.Quantidade, &e.DataEntrega, &e.CANumero,
			&e.CAValidade, &e.Tamanho, &e.TermoAssinado, &e.ItemDescricao, &e.PessoaNome, &e.CreatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, e)
	}
	return out, total, mapErr(rows.Err())
}
