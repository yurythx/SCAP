package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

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

func (r *Repository) CreateItem(ctx context.Context, db database.DBTX, it domain.Item) (domain.Item, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO almox_itens (codigo, descricao, unidade_medida, categoria, estoque_minimo, eh_epi, ca_numero, ca_validade, vida_util_dias, ativo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9, $10)
		RETURNING id, codigo, descricao, unidade_medida, categoria, estoque_minimo, saldo_atual, custo_medio, eh_epi, ca_numero, to_char(ca_validade, 'YYYY-MM-DD'), vida_util_dias, ativo, created_at, updated_at`,
		it.Codigo, it.Descricao, it.UnidadeMedida, it.Categoria, it.EstoqueMinimo, it.EhEPI, it.CANumero, it.CAValidade, it.VidaUtilDias, it.Ativo,
	).Scan(&it.ID, &it.Codigo, &it.Descricao, &it.UnidadeMedida, &it.Categoria, &it.EstoqueMinimo, &it.SaldoAtual, &it.CustoMedio, &it.EhEPI, &it.CANumero, &it.CAValidade, &it.VidaUtilDias, &it.Ativo, &it.CreatedAt, &it.UpdatedAt)
	return it, mapErr(err)
}

func (r *Repository) GetItemForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Item, error) {
	var it domain.Item
	err := db.QueryRow(ctx, `
		SELECT id, codigo, descricao, unidade_medida, categoria, estoque_minimo, saldo_atual, custo_medio, eh_epi, ca_numero, to_char(ca_validade, 'YYYY-MM-DD'), vida_util_dias, ativo, created_at, updated_at
		FROM almox_itens WHERE id = $1 FOR UPDATE`, id,
	).Scan(&it.ID, &it.Codigo, &it.Descricao, &it.UnidadeMedida, &it.Categoria, &it.EstoqueMinimo, &it.SaldoAtual, &it.CustoMedio, &it.EhEPI, &it.CANumero, &it.CAValidade, &it.VidaUtilDias, &it.Ativo, &it.CreatedAt, &it.UpdatedAt)
	return it, mapErr(err)
}

func (r *Repository) UpdateSaldoCusto(ctx context.Context, db database.DBTX, id uuid.UUID, saldo, custoMedio float64) error {
	_, err := db.Exec(ctx, `UPDATE almox_itens SET saldo_atual = $2, custo_medio = $3, updated_at = now() WHERE id = $1`, id, saldo, custoMedio)
	return mapErr(err)
}

func (r *Repository) ListItens(ctx context.Context, db database.DBTX) ([]domain.Item, error) {
	rows, err := db.Query(ctx, `
		SELECT id, codigo, descricao, unidade_medida, categoria, estoque_minimo, saldo_atual, custo_medio, eh_epi, ca_numero, to_char(ca_validade, 'YYYY-MM-DD'), vida_util_dias, ativo, created_at, updated_at
		FROM almox_itens ORDER BY descricao LIMIT 300`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Item{}
	for rows.Next() {
		var it domain.Item
		if err := rows.Scan(&it.ID, &it.Codigo, &it.Descricao, &it.UnidadeMedida, &it.Categoria, &it.EstoqueMinimo, &it.SaldoAtual, &it.CustoMedio, &it.EhEPI, &it.CANumero, &it.CAValidade, &it.VidaUtilDias, &it.Ativo, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, it)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) CreateMovimentacao(ctx context.Context, db database.DBTX, m domain.Movimentacao) (domain.Movimentacao, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO almox_movimentacoes (item_id, tipo, quantidade, valor_unitario, documento_ref, chave_nfe, unidade_destino_id, observacao)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, item_id, tipo, quantidade, valor_unitario, documento_ref, chave_nfe, unidade_destino_id, observacao, created_at`,
		m.ItemID, m.Tipo, m.Quantidade, m.ValorUnitario, m.DocumentoRef, m.ChaveNFe, m.UnidadeDestinoID, m.Observacao,
	).Scan(&m.ID, &m.ItemID, &m.Tipo, &m.Quantidade, &m.ValorUnitario, &m.DocumentoRef, &m.ChaveNFe, &m.UnidadeDestinoID, &m.Observacao, &m.CreatedAt)
	return m, mapErr(err)
}

func (r *Repository) ListMovimentacoes(ctx context.Context, db database.DBTX, itemID *uuid.UUID) ([]domain.Movimentacao, error) {
	rows, err := db.Query(ctx, `
		SELECT id, item_id, tipo, quantidade, valor_unitario, documento_ref, chave_nfe, unidade_destino_id, observacao, created_at
		FROM almox_movimentacoes
		WHERE ($1::uuid IS NULL OR item_id = $1)
		ORDER BY created_at DESC LIMIT 200`, itemID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Movimentacao{}
	for rows.Next() {
		var m domain.Movimentacao
		if err := rows.Scan(&m.ID, &m.ItemID, &m.Tipo, &m.Quantidade, &m.ValorUnitario, &m.DocumentoRef, &m.ChaveNFe, &m.UnidadeDestinoID, &m.Observacao, &m.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, m)
	}
	return out, mapErr(rows.Err())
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

func (r *Repository) ListEPIEntregas(ctx context.Context, db database.DBTX) ([]domain.EPIEntrega, error) {
	rows, err := db.Query(ctx, `
		SELECT id, item_id, pessoa_id, quantidade, to_char(data_entrega, 'YYYY-MM-DD'), ca_numero, to_char(ca_validade, 'YYYY-MM-DD'), tamanho, termo_assinado, created_at
		FROM almox_epi_entregas ORDER BY data_entrega DESC LIMIT 200`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.EPIEntrega{}
	for rows.Next() {
		var e domain.EPIEntrega
		if err := rows.Scan(&e.ID, &e.ItemID, &e.PessoaID, &e.Quantidade, &e.DataEntrega, &e.CANumero, &e.CAValidade, &e.Tamanho, &e.TermoAssinado, &e.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, e)
	}
	return out, mapErr(rows.Err())
}
