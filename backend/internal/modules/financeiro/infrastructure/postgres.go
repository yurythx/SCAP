package infrastructure

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/modules/financeiro/domain"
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

func (r *Repository) CreateContaBancaria(ctx context.Context, db database.DBTX, c domain.ContaBancaria) (domain.ContaBancaria, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO fin_contas_bancarias (entidade_id, codigo, nome, banco_codigo, agencia, conta, saldo_atual, ativo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, entidade_id, codigo, nome, banco_codigo, agencia, conta, saldo_atual, ativo, created_at, updated_at`,
		c.EntidadeID, c.Codigo, c.Nome, c.BancoCodigo, c.Agencia, c.Conta, c.SaldoAtual, c.Ativo,
	).Scan(&c.ID, &c.EntidadeID, &c.Codigo, &c.Nome, &c.BancoCodigo, &c.Agencia, &c.Conta, &c.SaldoAtual, &c.Ativo, &c.CreatedAt, &c.UpdatedAt)
	return c, mapErr(err)
}

func (r *Repository) GetContaBancariaForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.ContaBancaria, error) {
	var c domain.ContaBancaria
	err := db.QueryRow(ctx, `
		SELECT id, entidade_id, codigo, nome, banco_codigo, agencia, conta, saldo_atual, ativo, created_at, updated_at
		FROM fin_contas_bancarias WHERE id = $1 FOR UPDATE`, id,
	).Scan(&c.ID, &c.EntidadeID, &c.Codigo, &c.Nome, &c.BancoCodigo, &c.Agencia, &c.Conta, &c.SaldoAtual, &c.Ativo, &c.CreatedAt, &c.UpdatedAt)
	return c, mapErr(err)
}

func (r *Repository) UpdateSaldoConta(ctx context.Context, db database.DBTX, id uuid.UUID, saldo float64) error {
	_, err := db.Exec(ctx, `UPDATE fin_contas_bancarias SET saldo_atual = $2, updated_at = now() WHERE id = $1`, id, saldo)
	return mapErr(err)
}

func (r *Repository) ListContasBancarias(ctx context.Context, db database.DBTX) ([]domain.ContaBancaria, error) {
	rows, err := db.Query(ctx, `
		SELECT id, entidade_id, codigo, nome, banco_codigo, agencia, conta, saldo_atual, ativo, created_at, updated_at
		FROM fin_contas_bancarias ORDER BY nome LIMIT 200`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.ContaBancaria{}
	for rows.Next() {
		var c domain.ContaBancaria
		if err := rows.Scan(&c.ID, &c.EntidadeID, &c.Codigo, &c.Nome, &c.BancoCodigo, &c.Agencia, &c.Conta, &c.SaldoAtual, &c.Ativo, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) CreateContaContabil(ctx context.Context, db database.DBTX, c domain.ContaContabil) (domain.ContaContabil, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO fin_plano_contas (padrao, codigo, nome, tipo, natureza, aceita_lancamento)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, padrao, codigo, nome, tipo, natureza, aceita_lancamento, created_at`,
		c.Padrao, c.Codigo, c.Nome, c.Tipo, c.Natureza, c.AceitaLancamento,
	).Scan(&c.ID, &c.Padrao, &c.Codigo, &c.Nome, &c.Tipo, &c.Natureza, &c.AceitaLancamento, &c.CreatedAt)
	return c, mapErr(err)
}

func (r *Repository) ListPlanoContas(ctx context.Context, db database.DBTX) ([]domain.ContaContabil, error) {
	rows, err := db.Query(ctx, `
		SELECT id, padrao, codigo, nome, tipo, natureza, aceita_lancamento, created_at
		FROM fin_plano_contas ORDER BY padrao, codigo LIMIT 500`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.ContaContabil{}
	for rows.Next() {
		var c domain.ContaContabil
		if err := rows.Scan(&c.ID, &c.Padrao, &c.Codigo, &c.Nome, &c.Tipo, &c.Natureza, &c.AceitaLancamento, &c.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) ContaAceitaLancamento(ctx context.Context, db database.DBTX, id uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT aceita_lancamento FROM fin_plano_contas WHERE id = $1`, id).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, domain.ErrInvalid
	}
	return ok, mapErr(err)
}

func (r *Repository) CreateTitulo(ctx context.Context, db database.DBTX, t domain.Titulo) (domain.Titulo, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO fin_titulos (entidade_id, pessoa_id, tipo, numero_documento, descricao, valor_original, data_emissao, data_vencimento, referencia_externa_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8::date, $9)
		RETURNING id, entidade_id, pessoa_id, tipo, numero_documento, descricao, valor_original, valor_pago, to_char(data_emissao, 'YYYY-MM-DD'), to_char(data_vencimento, 'YYYY-MM-DD'), status, referencia_externa_id, created_at, updated_at`,
		t.EntidadeID, t.PessoaID, t.Tipo, t.NumeroDocumento, t.Descricao, t.ValorOriginal, t.DataEmissao, t.DataVencimento, t.ReferenciaExternaID,
	).Scan(&t.ID, &t.EntidadeID, &t.PessoaID, &t.Tipo, &t.NumeroDocumento, &t.Descricao, &t.ValorOriginal, &t.ValorPago, &t.DataEmissao, &t.DataVencimento, &t.Status, &t.ReferenciaExternaID, &t.CreatedAt, &t.UpdatedAt)
	return t, mapErr(err)
}

func (r *Repository) GetTituloForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Titulo, error) {
	var t domain.Titulo
	err := db.QueryRow(ctx, `
		SELECT id, entidade_id, pessoa_id, tipo, numero_documento, descricao, valor_original, valor_pago, to_char(data_emissao, 'YYYY-MM-DD'), to_char(data_vencimento, 'YYYY-MM-DD'), status, referencia_externa_id, created_at, updated_at
		FROM fin_titulos WHERE id = $1 FOR UPDATE`, id,
	).Scan(&t.ID, &t.EntidadeID, &t.PessoaID, &t.Tipo, &t.NumeroDocumento, &t.Descricao, &t.ValorOriginal, &t.ValorPago, &t.DataEmissao, &t.DataVencimento, &t.Status, &t.ReferenciaExternaID, &t.CreatedAt, &t.UpdatedAt)
	return t, mapErr(err)
}

func (r *Repository) ListTitulos(ctx context.Context, db database.DBTX) ([]domain.Titulo, error) {
	rows, err := db.Query(ctx, `
		SELECT id, entidade_id, pessoa_id, tipo, numero_documento, descricao, valor_original, valor_pago, to_char(data_emissao, 'YYYY-MM-DD'), to_char(data_vencimento, 'YYYY-MM-DD'), status, referencia_externa_id, created_at, updated_at
		FROM fin_titulos ORDER BY data_vencimento ASC LIMIT 200`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Titulo{}
	for rows.Next() {
		var t domain.Titulo
		if err := rows.Scan(&t.ID, &t.EntidadeID, &t.PessoaID, &t.Tipo, &t.NumeroDocumento, &t.Descricao, &t.ValorOriginal, &t.ValorPago, &t.DataEmissao, &t.DataVencimento, &t.Status, &t.ReferenciaExternaID, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, t)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) CreateBaixa(ctx context.Context, db database.DBTX, b domain.Baixa, novoValorPago float64, novoStatus string) (domain.Baixa, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO fin_baixas (titulo_id, conta_bancaria_id, data_baixa, valor, observacao)
		VALUES ($1, $2, $3::date, $4, $5)
		RETURNING id, titulo_id, conta_bancaria_id, to_char(data_baixa, 'YYYY-MM-DD'), valor, observacao, created_at`,
		b.TituloID, b.ContaBancariaID, b.DataBaixa, b.Valor, b.Observacao,
	).Scan(&b.ID, &b.TituloID, &b.ContaBancariaID, &b.DataBaixa, &b.Valor, &b.Observacao, &b.CreatedAt)
	if err != nil {
		return b, mapErr(err)
	}
	_, err = db.Exec(ctx, `UPDATE fin_titulos SET valor_pago = $2, status = $3, updated_at = now() WHERE id = $1`, b.TituloID, novoValorPago, novoStatus)
	return b, mapErr(err)
}

func (r *Repository) CreateLancamento(ctx context.Context, db database.DBTX, l domain.Lancamento) (domain.Lancamento, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO fin_lancamentos (entidade_id, data_lancamento, historico, valor_total)
		VALUES ($1, $2::date, $3, $4)
		RETURNING id, entidade_id, to_char(data_lancamento, 'YYYY-MM-DD'), historico, valor_total, created_at`,
		l.EntidadeID, l.DataLancamento, l.Historico, l.ValorTotal,
	).Scan(&l.ID, &l.EntidadeID, &l.DataLancamento, &l.Historico, &l.ValorTotal, &l.CreatedAt)
	if err != nil {
		return l, mapErr(err)
	}
	for i := range l.Itens {
		err = db.QueryRow(ctx, `
			INSERT INTO fin_lancamento_itens (lancamento_id, conta_id, tipo, valor)
			VALUES ($1, $2, $3, $4)
			RETURNING id`, l.ID, l.Itens[i].ContaID, l.Itens[i].Tipo, l.Itens[i].Valor).Scan(&l.Itens[i].ID)
		if err != nil {
			return l, mapErr(err)
		}
	}
	return l, nil
}

func (r *Repository) ListLancamentos(ctx context.Context, db database.DBTX) ([]domain.Lancamento, error) {
	rows, err := db.Query(ctx, `
		SELECT id, entidade_id, to_char(data_lancamento, 'YYYY-MM-DD'), historico, valor_total, created_at
		FROM fin_lancamentos ORDER BY data_lancamento DESC, created_at DESC LIMIT 200`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Lancamento{}
	for rows.Next() {
		var l domain.Lancamento
		if err := rows.Scan(&l.ID, &l.EntidadeID, &l.DataLancamento, &l.Historico, &l.ValorTotal, &l.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		l.Itens = []domain.LancamentoItem{}
		out = append(out, l)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) LookupOrdemEntidade(ctx context.Context, db database.DBTX, ordemID uuid.UUID) (uuid.UUID, error) {
	var entID uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT r.entidade_id
		FROM compras_ordens o
		JOIN compras_requisicoes r ON r.id = o.requisicao_id
		WHERE o.id = $1`, ordemID).Scan(&entID)
	return entID, mapErr(err)
}

func (r *Repository) EnsurePessoaFolha(ctx context.Context, db database.DBTX, entidadeID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	doc := "FOLHA" + strings.ToUpper(strings.ReplaceAll(entidadeID.String(), "-", ""))[:12]
	err := db.QueryRow(ctx, `
		INSERT INTO pessoas (tipo, documento_tipo, documento, nome)
		VALUES ('fisica', 'estrangeiro', $1, 'Folha de Pagamento (Crédito em Conta)')
		ON CONFLICT (cliente_id, documento_tipo, documento) DO UPDATE SET nome = EXCLUDED.nome
		RETURNING id`, doc).Scan(&id)
	return id, mapErr(err)
}
