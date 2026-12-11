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
		case "22P02", "22007", "22008", "23503", "23514":
			return domain.ErrInvalid
		}
	}
	return err
}

var _ domain.Repository = (*Repository)(nil)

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

func (r *Repository) VincularFluxoRequisicao(ctx context.Context, db database.DBTX, id, instanciaID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE compras_requisicoes SET fluxo_instancia_id = $2, updated_at = now() WHERE id = $1`, id, instanciaID)
	return mapErr(err)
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

func (r *Repository) CreateMedicao(ctx context.Context, db database.DBTX, m domain.Medicao) (domain.Medicao, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO compras_medicoes (ordem_id, numero_medicao, data_medicao, valor_medido, nota_fiscal, observacao, status, registrador_id)
		VALUES ($1, $2, $3::date, $4, $5, $6, 'aguardando_atesto', $7)
		RETURNING id, ordem_id, numero_medicao, to_char(data_medicao, 'YYYY-MM-DD'), valor_medido, nota_fiscal, observacao, status, registrador_id, atestador_id, atestada_em, created_at`,
		m.OrdemID, m.NumeroMedicao, m.DataMedicao, m.ValorMedido, m.NotaFiscal, m.Observacao, m.RegistradorID,
	).Scan(&m.ID, &m.OrdemID, &m.NumeroMedicao, &m.DataMedicao, &m.ValorMedido, &m.NotaFiscal, &m.Observacao, &m.Status, &m.RegistradorID, &m.AtestadorID, &m.AtestadaEm, &m.CreatedAt)
	return m, mapErr(err)
}

func (r *Repository) GetMedicaoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Medicao, error) {
	var m domain.Medicao
	err := db.QueryRow(ctx, `
		SELECT id, ordem_id, numero_medicao, to_char(data_medicao, 'YYYY-MM-DD'), valor_medido, nota_fiscal, observacao, status, registrador_id, atestador_id, atestada_em, created_at
		FROM compras_medicoes WHERE id = $1 FOR UPDATE`, id,
	).Scan(&m.ID, &m.OrdemID, &m.NumeroMedicao, &m.DataMedicao, &m.ValorMedido, &m.NotaFiscal, &m.Observacao, &m.Status, &m.RegistradorID, &m.AtestadorID, &m.AtestadaEm, &m.CreatedAt)
	return m, mapErr(err)
}

func (r *Repository) AtestarMedicao(ctx context.Context, db database.DBTX, id uuid.UUID, status string, atestadorID uuid.UUID, ordemID uuid.UUID, novoStatusOrdem string, novoValorMedido float64) (domain.Medicao, error) {
	var m domain.Medicao
	err := db.QueryRow(ctx, `
		UPDATE compras_medicoes
		SET status = $2, atestador_id = $3, atestada_em = now()
		WHERE id = $1 AND status = 'aguardando_atesto'
		RETURNING id, ordem_id, numero_medicao, to_char(data_medicao, 'YYYY-MM-DD'), valor_medido, nota_fiscal, observacao, status, registrador_id, atestador_id, atestada_em, created_at`,
		id, status, atestadorID,
	).Scan(&m.ID, &m.OrdemID, &m.NumeroMedicao, &m.DataMedicao, &m.ValorMedido, &m.NotaFiscal, &m.Observacao, &m.Status, &m.RegistradorID, &m.AtestadorID, &m.AtestadaEm, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Medicao{}, domain.ErrConflict
	}
	if err != nil {
		return m, mapErr(err)
	}
	if status == "aprovada" {
		if novoStatusOrdem == "concluida" {
			_, err = db.Exec(ctx, `UPDATE compras_ordens SET valor_medido = $2, status = 'concluida', concluida_em = now(), updated_at = now() WHERE id = $1`, ordemID, novoValorMedido)
		} else {
			_, err = db.Exec(ctx, `UPDATE compras_ordens SET valor_medido = $2, status = 'em_execucao', updated_at = now() WHERE id = $1`, ordemID, novoValorMedido)
		}
	}
	return m, mapErr(err)
}

func (r *Repository) ListMedicoes(ctx context.Context, db database.DBTX, ordemID *uuid.UUID) ([]domain.Medicao, error) {
	rows, err := db.Query(ctx, `
		SELECT id, ordem_id, numero_medicao, to_char(data_medicao, 'YYYY-MM-DD'), valor_medido, nota_fiscal, observacao, status, registrador_id, atestador_id, atestada_em, created_at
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
		if err := rows.Scan(&m.ID, &m.OrdemID, &m.NumeroMedicao, &m.DataMedicao, &m.ValorMedido, &m.NotaFiscal, &m.Observacao, &m.Status, &m.RegistradorID, &m.AtestadorID, &m.AtestadaEm, &m.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, m)
	}
	return out, mapErr(rows.Err())
}

// CountCotacoes conta as cotações registradas para a requisição (pesquisa de preços).
func (r *Repository) CountCotacoes(ctx context.Context, db database.DBTX, reqID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT COUNT(*) FROM compras_cotacoes WHERE requisicao_id = $1`, reqID).Scan(&n)
	return n, mapErr(err)
}

// CotacaoDoFornecedor devolve a menor cotação do fornecedor na requisição
// e se ela já é a vencedora.
func (r *Repository) CotacaoDoFornecedor(ctx context.Context, db database.DBTX, reqID, fornID uuid.UUID) (uuid.UUID, float64, error) {
	var id uuid.UUID
	var valor float64
	err := db.QueryRow(ctx, `
		SELECT id, valor_total::float8 FROM compras_cotacoes
		WHERE requisicao_id = $1 AND fornecedor_pessoa_id = $2
		ORDER BY valor_total ASC, created_at ASC LIMIT 1`, reqID, fornID).Scan(&id, &valor)
	return id, valor, mapErr(err)
}

// OutraVencedora informa se outra cotação (de outro fornecedor) já venceu.
func (r *Repository) OutraVencedora(ctx context.Context, db database.DBTX, reqID, fornID uuid.UUID) (bool, error) {
	var existe bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM compras_cotacoes
		WHERE requisicao_id = $1 AND vencedora AND fornecedor_pessoa_id <> $2)`, reqID, fornID).Scan(&existe)
	return existe, mapErr(err)
}

// MarcarVencedora marca a cotação como vencedora da requisição.
func (r *Repository) MarcarVencedora(ctx context.Context, db database.DBTX, cotacaoID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE compras_cotacoes SET vencedora = true WHERE id = $1`, cotacaoID)
	return mapErr(err)
}

// SomaOrdensAtivas soma as ordens não canceladas da requisição.
func (r *Repository) SomaOrdensAtivas(ctx context.Context, db database.DBTX, reqID uuid.UUID) (float64, error) {
	var soma float64
	err := db.QueryRow(ctx, `
		SELECT COALESCE(SUM(valor_total), 0)::float8 FROM compras_ordens
		WHERE requisicao_id = $1 AND status <> 'cancelada'`, reqID).Scan(&soma)
	return soma, mapErr(err)
}
