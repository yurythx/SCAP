package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/oficina/domain"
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

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) CreateOS(ctx context.Context, db database.DBTX, os domain.OrdemServico) (domain.OrdemServico, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO oficina_ordens_servico (veiculo_id, numero, tipo, medidor_abertura, descricao_problema)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, veiculo_id, numero, tipo, status, medidor_abertura, descricao_problema, custo_pecas, custo_mao_obra, aberta_em, concluida_em, created_at, updated_at`,
		os.VeiculoID, os.Numero, os.Tipo, os.MedidorAbertura, os.DescricaoProblema,
	).Scan(&os.ID, &os.VeiculoID, &os.Numero, &os.Tipo, &os.Status, &os.MedidorAbertura, &os.DescricaoProblema, &os.CustoPecas, &os.CustoMaoObra, &os.AbertaEm, &os.ConcluidaEm, &os.CreatedAt, &os.UpdatedAt)
	return os, mapErr(err)
}

// ListOS lista as OS com busca e filtros, mais recentes primeiro, paginado.
func (r *Repository) ListOS(ctx context.Context, db database.DBTX, f domain.FiltroOS, p pagination.Params) ([]domain.OrdemServico, int64, error) {
	like, _ := database.PadraoBusca(f.Texto)
	placa := database.PlacaBusca(f.Texto)
	rows, err := db.Query(ctx, `
		SELECT o.id, o.veiculo_id, o.numero, o.tipo, o.status, o.medidor_abertura, o.descricao_problema, o.custo_pecas, o.custo_mao_obra,
			o.aberta_em, o.concluida_em, COALESCE(v.placa, ''), COALESCE(v.codigo_frota, ''), o.created_at, o.updated_at, count(*) OVER ()
		FROM oficina_ordens_servico o
		LEFT JOIN frota_veiculos v ON v.id = o.veiculo_id
		WHERE ($1 = '' OR o.numero ILIKE $1 OR v.codigo_frota ILIKE $1 OR o.descricao_problema ILIKE $1
		       OR ($2 <> '' AND upper(regexp_replace(v.placa, '[^A-Za-z0-9]', '', 'g')) LIKE $2))
		  AND ($3 = '' OR o.status = $3)
		  AND ($4 = '' OR o.tipo = $4)
		  AND ($5::uuid IS NULL OR o.veiculo_id = $5)
		ORDER BY o.aberta_em DESC, o.id
		LIMIT $6 OFFSET $7`, like, placa, f.Status, f.Tipo, f.VeiculoID, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.OrdemServico{}
	var total int64
	for rows.Next() {
		var os domain.OrdemServico
		if err := rows.Scan(&os.ID, &os.VeiculoID, &os.Numero, &os.Tipo, &os.Status, &os.MedidorAbertura, &os.DescricaoProblema, &os.CustoPecas, &os.CustoMaoObra,
			&os.AbertaEm, &os.ConcluidaEm, &os.VeiculoPlaca, &os.VeiculoCodigo, &os.CreatedAt, &os.UpdatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, os)
	}
	return out, total, mapErr(rows.Err())
}

// SituacaoVeiculo devolve a situação do veículo da frota (a OS não é aberta
// para veículo baixado).
func (r *Repository) SituacaoVeiculo(ctx context.Context, db database.DBTX, veiculoID uuid.UUID) (string, error) {
	var sit string
	err := db.QueryRow(ctx, `SELECT situacao FROM frota_veiculos WHERE id = $1`, veiculoID).Scan(&sit)
	return sit, mapErr(err)
}

func (r *Repository) GetOSForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.OrdemServico, error) {
	var os domain.OrdemServico
	err := db.QueryRow(ctx, `
		SELECT id, veiculo_id, numero, tipo, status, medidor_abertura, descricao_problema, custo_pecas, custo_mao_obra, aberta_em, concluida_em, created_at, updated_at
		FROM oficina_ordens_servico WHERE id = $1 FOR UPDATE`, id,
	).Scan(&os.ID, &os.VeiculoID, &os.Numero, &os.Tipo, &os.Status, &os.MedidorAbertura, &os.DescricaoProblema, &os.CustoPecas, &os.CustoMaoObra, &os.AbertaEm, &os.ConcluidaEm, &os.CreatedAt, &os.UpdatedAt)
	return os, mapErr(err)
}

func (r *Repository) LookupAlmoxCustoMedio(ctx context.Context, db database.DBTX, itemID uuid.UUID) (float64, error) {
	var custo float64
	err := db.QueryRow(ctx, `SELECT custo_medio FROM public.almox_itens WHERE id = $1`, itemID).Scan(&custo)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrInvalid
	}
	return custo, mapErr(err)
}

func (r *Repository) AddOSItem(ctx context.Context, db database.DBTX, it domain.OSItem) (domain.OSItem, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO oficina_os_itens (os_id, tipo, almox_item_id, descricao, quantidade, valor_unitario)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, os_id, tipo, almox_item_id, descricao, quantidade, valor_unitario, created_at`,
		it.OSID, it.Tipo, it.AlmoxItemID, it.Descricao, it.Quantidade, it.ValorUnitario,
	).Scan(&it.ID, &it.OSID, &it.Tipo, &it.AlmoxItemID, &it.Descricao, &it.Quantidade, &it.ValorUnitario, &it.CreatedAt)
	if err != nil {
		return it, mapErr(err)
	}
	total := it.Quantidade * it.ValorUnitario
	if it.Tipo == "peca" {
		_, err = db.Exec(ctx, `UPDATE oficina_ordens_servico SET custo_pecas = custo_pecas + $2, status = 'em_execucao', updated_at = now() WHERE id = $1`, it.OSID, total)
	} else {
		_, err = db.Exec(ctx, `UPDATE oficina_ordens_servico SET custo_mao_obra = custo_mao_obra + $2, status = 'em_execucao', updated_at = now() WHERE id = $1`, it.OSID, total)
	}
	return it, mapErr(err)
}

func (r *Repository) ConcluirOS(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.OrdemServico, error) {
	var os domain.OrdemServico
	err := db.QueryRow(ctx, `
		UPDATE oficina_ordens_servico
		SET status = 'concluida', concluida_em = now(), updated_at = now()
		WHERE id = $1 AND status IN ('aberta', 'em_execucao')
		RETURNING id, veiculo_id, numero, tipo, status, medidor_abertura, descricao_problema, custo_pecas, custo_mao_obra, aberta_em, concluida_em, created_at, updated_at`, id,
	).Scan(&os.ID, &os.VeiculoID, &os.Numero, &os.Tipo, &os.Status, &os.MedidorAbertura, &os.DescricaoProblema, &os.CustoPecas, &os.CustoMaoObra, &os.AbertaEm, &os.ConcluidaEm, &os.CreatedAt, &os.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var atual string
		if qerr := db.QueryRow(ctx, `SELECT status FROM oficina_ordens_servico WHERE id = $1`, id).Scan(&atual); qerr == nil {
			return domain.OrdemServico{}, domain.ErrConflict
		}
		return domain.OrdemServico{}, domain.ErrNotFound
	}
	return os, mapErr(err)
}

func (r *Repository) CreatePneu(ctx context.Context, db database.DBTX, p domain.Pneu) (domain.Pneu, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO oficina_pneus (numero_fogo, marca_modelo, medida, dot, veiculo_id, posicao, sulco_mm, recapagens, situacao)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, numero_fogo, marca_modelo, medida, dot, veiculo_id, posicao, sulco_mm, recapagens, situacao, created_at, updated_at`,
		p.NumeroFogo, p.MarcaModelo, p.Medida, p.DOT, p.VeiculoID, p.Posicao, p.SulcoMM, p.Recapagens, p.Situacao,
	).Scan(&p.ID, &p.NumeroFogo, &p.MarcaModelo, &p.Medida, &p.DOT, &p.VeiculoID, &p.Posicao, &p.SulcoMM, &p.Recapagens, &p.Situacao, &p.CreatedAt, &p.UpdatedAt)
	return p, mapErr(err)
}

// ListPneus lista os pneus com busca e filtros, por número de fogo, paginado.
func (r *Repository) ListPneus(ctx context.Context, db database.DBTX, f domain.FiltroPneus, p pagination.Params) ([]domain.Pneu, int64, error) {
	like, _ := database.PadraoBusca(f.Texto)
	rows, err := db.Query(ctx, `
		SELECT id, numero_fogo, marca_modelo, medida, dot, veiculo_id, posicao, sulco_mm, recapagens, situacao, created_at, updated_at, count(*) OVER ()
		FROM oficina_pneus
		WHERE ($1 = '' OR numero_fogo ILIKE $1 OR marca_modelo ILIKE $1 OR medida ILIKE $1)
		  AND ($2 = '' OR situacao = $2)
		  AND ($3::uuid IS NULL OR veiculo_id = $3)
		ORDER BY numero_fogo, id
		LIMIT $4 OFFSET $5`, like, f.Situacao, f.VeiculoID, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Pneu{}
	var total int64
	for rows.Next() {
		var p domain.Pneu
		if err := rows.Scan(&p.ID, &p.NumeroFogo, &p.MarcaModelo, &p.Medida, &p.DOT, &p.VeiculoID, &p.Posicao, &p.SulcoMM, &p.Recapagens, &p.Situacao, &p.CreatedAt, &p.UpdatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, p)
	}
	return out, total, mapErr(rows.Err())
}
