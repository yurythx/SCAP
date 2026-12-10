package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/modules/compras/domain"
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
		case "22P02", "23503", "23514":
			return domain.ErrInvalid
		}
	}
	return err
}

func (r *Repository) CreateRequisicao(ctx context.Context, db database.DBTX, req domain.Requisicao) (domain.Requisicao, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO compras_requisicoes (entidade_id, unidade_id, perfil_contratacao, objeto, justificativa, valor_estimado, status, solicitante_id)
		VALUES ($1, $2, $3, $4, $5, $6, 'em_aprovacao', $7)
		RETURNING id, entidade_id, unidade_id, perfil_contratacao, objeto, justificativa, valor_estimado, status, solicitante_id, aprovador_id, fluxo_instancia_id, created_at, updated_at`,
		req.EntidadeID, req.UnidadeID, req.PerfilContratacao, req.Objeto, req.Justificativa, req.ValorEstimado, req.SolicitanteID,
	).Scan(&req.ID, &req.EntidadeID, &req.UnidadeID, &req.PerfilContratacao, &req.Objeto, &req.Justificativa, &req.ValorEstimado, &req.Status, &req.SolicitanteID, &req.AprovadorID, &req.FluxoInstanciaID, &req.CreatedAt, &req.UpdatedAt)
	return req, mapErr(err)
}

func (r *Repository) GetRequisicaoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Requisicao, error) {
	var req domain.Requisicao
	err := db.QueryRow(ctx, `
		SELECT id, entidade_id, unidade_id, perfil_contratacao, objeto, justificativa, valor_estimado, status, solicitante_id, aprovador_id, fluxo_instancia_id, created_at, updated_at
		FROM compras_requisicoes WHERE id = $1 FOR UPDATE`, id,
	).Scan(&req.ID, &req.EntidadeID, &req.UnidadeID, &req.PerfilContratacao, &req.Objeto, &req.Justificativa, &req.ValorEstimado, &req.Status, &req.SolicitanteID, &req.AprovadorID, &req.FluxoInstanciaID, &req.CreatedAt, &req.UpdatedAt)
	return req, mapErr(err)
}

func (r *Repository) ListRequisicoes(ctx context.Context, db database.DBTX) ([]domain.Requisicao, error) {
	rows, err := db.Query(ctx, `
		SELECT id, entidade_id, unidade_id, perfil_contratacao, objeto, justificativa, valor_estimado, status, solicitante_id, aprovador_id, fluxo_instancia_id, created_at, updated_at
		FROM compras_requisicoes ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Requisicao{}
	for rows.Next() {
		var req domain.Requisicao
		if err := rows.Scan(&req.ID, &req.EntidadeID, &req.UnidadeID, &req.PerfilContratacao, &req.Objeto, &req.Justificativa, &req.ValorEstimado, &req.Status, &req.SolicitanteID, &req.AprovadorID, &req.FluxoInstanciaID, &req.CreatedAt, &req.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, req)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) DecidirRequisicao(ctx context.Context, db database.DBTX, id uuid.UUID, status string, aprovadorID uuid.UUID) (domain.Requisicao, error) {
	var req domain.Requisicao
	err := db.QueryRow(ctx, `
		UPDATE compras_requisicoes
		SET status = $2, aprovador_id = $3, updated_at = now()
		WHERE id = $1 AND status IN ('rascunho', 'em_aprovacao')
		RETURNING id, entidade_id, unidade_id, perfil_contratacao, objeto, justificativa, valor_estimado, status, solicitante_id, aprovador_id, fluxo_instancia_id, created_at, updated_at`,
		id, status, aprovadorID,
	).Scan(&req.ID, &req.EntidadeID, &req.UnidadeID, &req.PerfilContratacao, &req.Objeto, &req.Justificativa, &req.ValorEstimado, &req.Status, &req.SolicitanteID, &req.AprovadorID, &req.FluxoInstanciaID, &req.CreatedAt, &req.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Requisicao{}, domain.ErrConflict
	}
	return req, mapErr(err)
}

func (r *Repository) CreateCotacao(ctx context.Context, db database.DBTX, c domain.Cotacao) (domain.Cotacao, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO compras_cotacoes (requisicao_id, fornecedor_pessoa_id, valor_total, prazo_entrega_dias, vencedora, observacao)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, requisicao_id, fornecedor_pessoa_id, valor_total, prazo_entrega_dias, vencedora, observacao, created_at`,
		c.RequisicaoID, c.FornecedorPessoaID, c.ValorTotal, c.PrazoEntregaDias, c.Vencedora, c.Observacao,
	).Scan(&c.ID, &c.RequisicaoID, &c.FornecedorPessoaID, &c.ValorTotal, &c.PrazoEntregaDias, &c.Vencedora, &c.Observacao, &c.CreatedAt)
	return c, mapErr(err)
}

func (r *Repository) ListCotacoes(ctx context.Context, db database.DBTX, reqID *uuid.UUID) ([]domain.Cotacao, error) {
	rows, err := db.Query(ctx, `
		SELECT id, requisicao_id, fornecedor_pessoa_id, valor_total, prazo_entrega_dias, vencedora, observacao, created_at
		FROM compras_cotacoes
		WHERE ($1::uuid IS NULL OR requisicao_id = $1)
		ORDER BY valor_total ASC LIMIT 200`, reqID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Cotacao{}
	for rows.Next() {
		var c domain.Cotacao
		if err := rows.Scan(&c.ID, &c.RequisicaoID, &c.FornecedorPessoaID, &c.ValorTotal, &c.PrazoEntregaDias, &c.Vencedora, &c.Observacao, &c.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) CreateOrdem(ctx context.Context, db database.DBTX, o domain.OrdemFornecimento) (domain.OrdemFornecimento, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO compras_ordens (requisicao_id, fornecedor_pessoa_id, numero, valor_total)
		VALUES ($1, $2, $3, $4)
		RETURNING id, requisicao_id, fornecedor_pessoa_id, numero, valor_total, valor_medido, status, emitida_em, concluida_em, created_at, updated_at`,
		o.RequisicaoID, o.FornecedorPessoaID, o.Numero, o.ValorTotal,
	).Scan(&o.ID, &o.RequisicaoID, &o.FornecedorPessoaID, &o.Numero, &o.ValorTotal, &o.ValorMedido, &o.Status, &o.EmitidaEm, &o.ConcluidaEm, &o.CreatedAt, &o.UpdatedAt)
	return o, mapErr(err)
}

func (r *Repository) GetOrdemForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.OrdemFornecimento, error) {
	var o domain.OrdemFornecimento
	err := db.QueryRow(ctx, `
		SELECT id, requisicao_id, fornecedor_pessoa_id, numero, valor_total, valor_medido, status, emitida_em, concluida_em, created_at, updated_at
		FROM compras_ordens WHERE id = $1 FOR UPDATE`, id,
	).Scan(&o.ID, &o.RequisicaoID, &o.FornecedorPessoaID, &o.Numero, &o.ValorTotal, &o.ValorMedido, &o.Status, &o.EmitidaEm, &o.ConcluidaEm, &o.CreatedAt, &o.UpdatedAt)
	return o, mapErr(err)
}

func (r *Repository) ListOrdens(ctx context.Context, db database.DBTX) ([]domain.OrdemFornecimento, error) {
	rows, err := db.Query(ctx, `
		SELECT id, requisicao_id, fornecedor_pessoa_id, numero, valor_total, valor_medido, status, emitida_em, concluida_em, created_at, updated_at
		FROM compras_ordens ORDER BY emitida_em DESC LIMIT 200`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.OrdemFornecimento{}
	for rows.Next() {
		var o domain.OrdemFornecimento
		if err := rows.Scan(&o.ID, &o.RequisicaoID, &o.FornecedorPessoaID, &o.Numero, &o.ValorTotal, &o.ValorMedido, &o.Status, &o.EmitidaEm, &o.ConcluidaEm, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, o)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) NextNumeroMedicao(ctx context.Context, db database.DBTX, ordemID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT COALESCE(MAX(numero_medicao), 0) + 1 FROM compras_medicoes WHERE ordem_id = $1`, ordemID).Scan(&n)
	return n, mapErr(err)
}

func (r *Repository) CreateMedicao(ctx context.Context, db database.DBTX, m domain.Medicao, novoStatusOrdem string, novoValorMedido float64) (domain.Medicao, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO compras_medicoes (ordem_id, numero_medicao, data_medicao, valor_medido, nota_fiscal, observacao)
		VALUES ($1, $2, $3::date, $4, $5, $6)
		RETURNING id, ordem_id, numero_medicao, to_char(data_medicao, 'YYYY-MM-DD'), valor_medido, nota_fiscal, observacao, created_at`,
		m.OrdemID, m.NumeroMedicao, m.DataMedicao, m.ValorMedido, m.NotaFiscal, m.Observacao,
	).Scan(&m.ID, &m.OrdemID, &m.NumeroMedicao, &m.DataMedicao, &m.ValorMedido, &m.NotaFiscal, &m.Observacao, &m.CreatedAt)
	if err != nil {
		return m, mapErr(err)
	}
	if novoStatusOrdem == "concluida" {
		_, err = db.Exec(ctx, `UPDATE compras_ordens SET valor_medido = $2, status = 'concluida', concluida_em = now(), updated_at = now() WHERE id = $1`, m.OrdemID, novoValorMedido)
	} else {
		_, err = db.Exec(ctx, `UPDATE compras_ordens SET valor_medido = $2, status = 'em_execucao', updated_at = now() WHERE id = $1`, m.OrdemID, novoValorMedido)
	}
	return m, mapErr(err)
}

func (r *Repository) ListMedicoes(ctx context.Context, db database.DBTX, ordemID *uuid.UUID) ([]domain.Medicao, error) {
	rows, err := db.Query(ctx, `
		SELECT id, ordem_id, numero_medicao, to_char(data_medicao, 'YYYY-MM-DD'), valor_medido, nota_fiscal, observacao, created_at
		FROM compras_medicoes
		WHERE ($1::uuid IS NULL OR ordem_id = $1)
		ORDER BY created_at DESC LIMIT 200`, ordemID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Medicao{}
	for rows.Next() {
		var m domain.Medicao
		if err := rows.Scan(&m.ID, &m.OrdemID, &m.NumeroMedicao, &m.DataMedicao, &m.ValorMedido, &m.NotaFiscal, &m.Observacao, &m.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, m)
	}
	return out, mapErr(rows.Err())
}
