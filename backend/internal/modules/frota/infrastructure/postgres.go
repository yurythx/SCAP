package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/frota/domain"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/fuso"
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

func (r *Repository) CreateVeiculo(ctx context.Context, db database.DBTX, v domain.Veiculo) (domain.Veiculo, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frota_veiculos (entidade_id, codigo_frota, placa, tipo, marca_modelo, ano_fabricacao, medidor_tipo, medidor_atual)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, entidade_id, codigo_frota, placa, tipo, marca_modelo, ano_fabricacao, medidor_tipo, medidor_atual, situacao, created_at, updated_at`,
		v.EntidadeID, v.CodigoFrota, v.Placa, v.Tipo, v.MarcaModelo, v.AnoFabricacao, v.MedidorTipo, v.MedidorAtual,
	).Scan(&v.ID, &v.EntidadeID, &v.CodigoFrota, &v.Placa, &v.Tipo, &v.MarcaModelo, &v.AnoFabricacao, &v.MedidorTipo, &v.MedidorAtual, &v.Situacao, &v.CreatedAt, &v.UpdatedAt)
	return v, mapErr(err)
}

func (r *Repository) ListVeiculos(ctx context.Context, db database.DBTX, f domain.FiltroVeiculos, p pagination.Params) ([]domain.Veiculo, int64, error) {
	like, _ := database.PadraoBusca(f.Texto)
	placa := database.PlacaBusca(f.Texto)
	rows, err := db.Query(ctx, `
		SELECT id, entidade_id, codigo_frota, placa, tipo, marca_modelo, ano_fabricacao, medidor_tipo, medidor_atual, situacao, created_at, updated_at, count(*) OVER ()
		FROM frota_veiculos
		WHERE ($1 OR entidade_id = ANY($2))
		  AND ($3 = '' OR codigo_frota ILIKE $3 OR marca_modelo ILIKE $3 OR ($4 <> '' AND upper(regexp_replace(placa, '[^A-Za-z0-9]', '', 'g')) LIKE $4))
		  AND ($5 = '' OR situacao = $5)
		  AND ($6 = '' OR tipo = $6)
		  AND ($7::uuid IS NULL OR entidade_id = $7)
		ORDER BY codigo_frota, id
		LIMIT $8 OFFSET $9`, f.Escopo.Todos, f.Escopo.Entidades, like, placa, f.Situacao, f.Tipo, f.EntidadeID, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Veiculo{}
	var total int64
	for rows.Next() {
		var v domain.Veiculo
		if err := rows.Scan(&v.ID, &v.EntidadeID, &v.CodigoFrota, &v.Placa, &v.Tipo, &v.MarcaModelo, &v.AnoFabricacao, &v.MedidorTipo, &v.MedidorAtual, &v.Situacao, &v.CreatedAt, &v.UpdatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, v)
	}
	return out, total, mapErr(rows.Err())
}

func (r *Repository) CreateMotorista(ctx context.Context, db database.DBTX, m domain.Motorista) (domain.Motorista, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frota_motoristas (pessoa_id, cnh_numero, cnh_categoria, cnh_validade, ativo)
		VALUES ($1, $2, $3, $4::date, $5)
		RETURNING id, pessoa_id, cnh_numero, cnh_categoria, to_char(cnh_validade, 'YYYY-MM-DD'), ativo, created_at`,
		m.PessoaID, m.CNHNumero, m.CNHCategoria, m.CNHValidade, m.Ativo,
	).Scan(&m.ID, &m.PessoaID, &m.CNHNumero, &m.CNHCategoria, &m.CNHValidade, &m.Ativo, &m.CreatedAt)
	return m, mapErr(err)
}

func (r *Repository) ListMotoristas(ctx context.Context, db database.DBTX, texto string, p pagination.Params) ([]domain.Motorista, int64, error) {
	like, doc := database.PadraoBusca(texto)
	rows, err := db.Query(ctx, `
		SELECT m.id, m.pessoa_id, m.cnh_numero, m.cnh_categoria, to_char(m.cnh_validade, 'YYYY-MM-DD'), m.ativo,
			COALESCE(p.nome, ''), COALESCE(p.documento, ''), m.created_at, count(*) OVER ()
		FROM frota_motoristas m
		LEFT JOIN pessoas p ON p.id = m.pessoa_id
		WHERE ($1 = '' OR p.nome ILIKE $1 OR m.cnh_numero ILIKE $1 OR ($2 <> '' AND p.documento = $2))
		ORDER BY m.ativo DESC, lower(p.nome), m.id
		LIMIT $3 OFFSET $4`, like, doc, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Motorista{}
	var total int64
	for rows.Next() {
		var m domain.Motorista
		if err := rows.Scan(&m.ID, &m.PessoaID, &m.CNHNumero, &m.CNHCategoria, &m.CNHValidade, &m.Ativo, &m.PessoaNome, &m.PessoaDocumento, &m.CreatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, m)
	}
	return out, total, mapErr(rows.Err())
}

func (r *Repository) GetVeiculoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Veiculo, error) {
	var v domain.Veiculo
	err := db.QueryRow(ctx, `
		SELECT id, entidade_id, codigo_frota, placa, tipo, marca_modelo, ano_fabricacao, medidor_tipo, medidor_atual, situacao, created_at, updated_at
		FROM frota_veiculos WHERE id = $1 FOR UPDATE`, id,
	).Scan(&v.ID, &v.EntidadeID, &v.CodigoFrota, &v.Placa, &v.Tipo, &v.MarcaModelo, &v.AnoFabricacao, &v.MedidorTipo, &v.MedidorAtual, &v.Situacao, &v.CreatedAt, &v.UpdatedAt)
	return v, mapErr(err)
}

func (r *Repository) GetMotorista(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Motorista, error) {
	var m domain.Motorista
	err := db.QueryRow(ctx, `
		SELECT id, pessoa_id, cnh_numero, cnh_categoria, to_char(cnh_validade, 'YYYY-MM-DD'), ativo, created_at
		FROM frota_motoristas WHERE id = $1`, id,
	).Scan(&m.ID, &m.PessoaID, &m.CNHNumero, &m.CNHCategoria, &m.CNHValidade, &m.Ativo, &m.CreatedAt)
	return m, mapErr(err)
}

func (r *Repository) CreateAbastecimento(ctx context.Context, db database.DBTX, a domain.Abastecimento) (domain.Abastecimento, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frota_abastecimentos (veiculo_id, motorista_id, data_hora, combustivel, litros, valor_total, medidor_leitura)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, veiculo_id, motorista_id, data_hora, combustivel, litros, valor_total, medidor_leitura, created_at`,
		a.VeiculoID, a.MotoristaID, a.DataHora, a.Combustivel, a.Litros, a.ValorTotal, a.MedidorLeitura,
	).Scan(&a.ID, &a.VeiculoID, &a.MotoristaID, &a.DataHora, &a.Combustivel, &a.Litros, &a.ValorTotal, &a.MedidorLeitura, &a.CreatedAt)
	if err != nil {
		return a, mapErr(err)
	}
	_, err = db.Exec(ctx, `
		UPDATE frota_veiculos SET medidor_atual = $2, updated_at = now() WHERE id = $1`,
		a.VeiculoID, a.MedidorLeitura)
	return a, mapErr(err)
}

func (r *Repository) ListAbastecimentos(ctx context.Context, db database.DBTX, f domain.FiltroRegistros, p pagination.Params) ([]domain.Abastecimento, int64, error) {
	rows, err := db.Query(ctx, `
		SELECT x.id, x.veiculo_id, x.motorista_id, x.data_hora, x.combustivel, x.litros, x.valor_total, x.medidor_leitura,
			COALESCE(v.placa, ''), v.codigo_frota, COALESCE(pm.nome, ''), x.created_at, count(*) OVER ()
		FROM frota_abastecimentos x
		JOIN frota_veiculos v ON v.id = x.veiculo_id
		LEFT JOIN frota_motoristas mo ON mo.id = x.motorista_id
		LEFT JOIN pessoas pm ON pm.id = mo.pessoa_id
		WHERE ($1 OR v.entidade_id = ANY($2))
		  AND ($3::uuid IS NULL OR x.veiculo_id = $3)
		  AND ($4 = '' OR (x.data_hora AT TIME ZONE $6)::date >= $4::date)
		  AND ($5 = '' OR (x.data_hora AT TIME ZONE $6)::date <= $5::date)
		ORDER BY x.data_hora DESC, x.id
		LIMIT $7 OFFSET $8`, f.Escopo.Todos, f.Escopo.Entidades, f.VeiculoID, f.De, f.Ate, fuso.Nome(), p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Abastecimento{}
	var total int64
	for rows.Next() {
		var a domain.Abastecimento
		if err := rows.Scan(&a.ID, &a.VeiculoID, &a.MotoristaID, &a.DataHora, &a.Combustivel, &a.Litros, &a.ValorTotal, &a.MedidorLeitura,
			&a.VeiculoPlaca, &a.VeiculoCodigo, &a.MotoristaNome, &a.CreatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, a)
	}
	return out, total, mapErr(rows.Err())
}

func (r *Repository) CreateMulta(ctx context.Context, db database.DBTX, m domain.Multa) (domain.Multa, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frota_multas (veiculo_id, motorista_id, auto_infracao, data_infracao, vencimento, descricao, local_infracao, pontos, valor, status)
		VALUES ($1, $2, $3, $4::date, $5::date, $6, $7, $8, $9, $10)
		RETURNING id, veiculo_id, motorista_id, auto_infracao, to_char(data_infracao, 'YYYY-MM-DD'), to_char(vencimento, 'YYYY-MM-DD'), descricao, local_infracao, pontos, valor, status, created_at`,
		m.VeiculoID, m.MotoristaID, m.AutoInfracao, m.DataInfracao, m.Vencimento, m.Descricao, m.LocalInfracao, m.Pontos, m.Valor, m.Status,
	).Scan(&m.ID, &m.VeiculoID, &m.MotoristaID, &m.AutoInfracao, &m.DataInfracao, &m.Vencimento, &m.Descricao, &m.LocalInfracao, &m.Pontos, &m.Valor, &m.Status, &m.CreatedAt)
	return m, mapErr(err)
}

func (r *Repository) ListMultas(ctx context.Context, db database.DBTX, f domain.FiltroRegistros, p pagination.Params) ([]domain.Multa, int64, error) {
	rows, err := db.Query(ctx, `
		SELECT x.id, x.veiculo_id, x.motorista_id, x.auto_infracao, to_char(x.data_infracao, 'YYYY-MM-DD'), to_char(x.vencimento, 'YYYY-MM-DD'), x.descricao, x.local_infracao, x.pontos, x.valor, x.status,
			COALESCE(v.placa, ''), v.codigo_frota, COALESCE(pm.nome, ''), x.created_at, count(*) OVER ()
		FROM frota_multas x
		JOIN frota_veiculos v ON v.id = x.veiculo_id
		LEFT JOIN frota_motoristas mo ON mo.id = x.motorista_id
		LEFT JOIN pessoas pm ON pm.id = mo.pessoa_id
		WHERE ($1 OR v.entidade_id = ANY($2))
		  AND ($3::uuid IS NULL OR x.veiculo_id = $3)
		  AND ($4 = '' OR x.data_infracao >= $4::date)
		  AND ($5 = '' OR x.data_infracao <= $5::date)
		  AND ($6 = '' OR x.status = $6)
		ORDER BY x.data_infracao DESC, x.id
		LIMIT $7 OFFSET $8`, f.Escopo.Todos, f.Escopo.Entidades, f.VeiculoID, f.De, f.Ate, f.Status, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Multa{}
	var total int64
	for rows.Next() {
		var m domain.Multa
		if err := rows.Scan(&m.ID, &m.VeiculoID, &m.MotoristaID, &m.AutoInfracao, &m.DataInfracao, &m.Vencimento, &m.Descricao, &m.LocalInfracao, &m.Pontos, &m.Valor, &m.Status,
			&m.VeiculoPlaca, &m.VeiculoCodigo, &m.MotoristaNome, &m.CreatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, m)
	}
	return out, total, mapErr(rows.Err())
}

func (r *Repository) CreateTaxa(ctx context.Context, db database.DBTX, t domain.Taxa) (domain.Taxa, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frota_taxas (veiculo_id, tipo, exercicio, vencimento, valor, status, observacao)
		VALUES ($1, $2, $3, $4::date, $5, $6, $7)
		RETURNING id, veiculo_id, tipo, exercicio, to_char(vencimento, 'YYYY-MM-DD'), valor, status, observacao, created_at`,
		t.VeiculoID, t.Tipo, t.Exercicio, t.Vencimento, t.Valor, t.Status, t.Observacao,
	).Scan(&t.ID, &t.VeiculoID, &t.Tipo, &t.Exercicio, &t.Vencimento, &t.Valor, &t.Status, &t.Observacao, &t.CreatedAt)
	return t, mapErr(err)
}

func (r *Repository) ListTaxas(ctx context.Context, db database.DBTX, f domain.FiltroRegistros, p pagination.Params) ([]domain.Taxa, int64, error) {
	rows, err := db.Query(ctx, `
		SELECT x.id, x.veiculo_id, x.tipo, x.exercicio, to_char(x.vencimento, 'YYYY-MM-DD'), x.valor, x.status, x.observacao,
			COALESCE(v.placa, ''), v.codigo_frota, x.created_at, count(*) OVER ()
		FROM frota_taxas x
		JOIN frota_veiculos v ON v.id = x.veiculo_id
		WHERE ($1 OR v.entidade_id = ANY($2))
		  AND ($3::uuid IS NULL OR x.veiculo_id = $3)
		  AND ($4 = '' OR x.vencimento >= $4::date)
		  AND ($5 = '' OR x.vencimento <= $5::date)
		  AND ($6 = '' OR x.status = $6)
		ORDER BY x.vencimento DESC, x.id
		LIMIT $7 OFFSET $8`, f.Escopo.Todos, f.Escopo.Entidades, f.VeiculoID, f.De, f.Ate, f.Status, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Taxa{}
	var total int64
	for rows.Next() {
		var t domain.Taxa
		if err := rows.Scan(&t.ID, &t.VeiculoID, &t.Tipo, &t.Exercicio, &t.Vencimento, &t.Valor, &t.Status, &t.Observacao,
			&t.VeiculoPlaca, &t.VeiculoCodigo, &t.CreatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, t)
	}
	return out, total, mapErr(rows.Err())
}

func (r *Repository) CreateDiario(ctx context.Context, db database.DBTX, d domain.DiarioBordo) (domain.DiarioBordo, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frota_diarios (veiculo_id, motorista_id, saida_em, chegada_em, medidor_inicial, medidor_final, origem, destino, observacao)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, veiculo_id, motorista_id, saida_em, chegada_em, medidor_inicial, medidor_final, origem, destino, observacao, created_at`,
		d.VeiculoID, d.MotoristaID, d.SaidaEm, d.ChegadaEm, d.MedidorInicial, d.MedidorFinal, d.Origem, d.Destino, d.Observacao,
	).Scan(&d.ID, &d.VeiculoID, &d.MotoristaID, &d.SaidaEm, &d.ChegadaEm, &d.MedidorInicial, &d.MedidorFinal, &d.Origem, &d.Destino, &d.Observacao, &d.CreatedAt)
	if err != nil {
		return d, mapErr(err)
	}
	leitura := d.MedidorInicial
	if d.MedidorFinal != nil && *d.MedidorFinal > leitura {
		leitura = *d.MedidorFinal
	}
	_, err = db.Exec(ctx, `UPDATE frota_veiculos SET medidor_atual = GREATEST(medidor_atual, $2), updated_at = now() WHERE id = $1`, d.VeiculoID, leitura)
	return d, mapErr(err)
}

func (r *Repository) ListDiarios(ctx context.Context, db database.DBTX, f domain.FiltroRegistros, p pagination.Params) ([]domain.DiarioBordo, int64, error) {
	rows, err := db.Query(ctx, `
		SELECT x.id, x.veiculo_id, x.motorista_id, x.saida_em, x.chegada_em, x.medidor_inicial, x.medidor_final, x.origem, x.destino, x.observacao,
			COALESCE(v.placa, ''), v.codigo_frota, COALESCE(pm.nome, ''), x.created_at, count(*) OVER ()
		FROM frota_diarios x
		JOIN frota_veiculos v ON v.id = x.veiculo_id
		LEFT JOIN frota_motoristas mo ON mo.id = x.motorista_id
		LEFT JOIN pessoas pm ON pm.id = mo.pessoa_id
		WHERE ($1 OR v.entidade_id = ANY($2))
		  AND ($3::uuid IS NULL OR x.veiculo_id = $3)
		  AND ($4 = '' OR (x.saida_em AT TIME ZONE $6)::date >= $4::date)
		  AND ($5 = '' OR (x.saida_em AT TIME ZONE $6)::date <= $5::date)
		ORDER BY x.saida_em DESC, x.id
		LIMIT $7 OFFSET $8`, f.Escopo.Todos, f.Escopo.Entidades, f.VeiculoID, f.De, f.Ate, fuso.Nome(), p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer rows.Close()
	out := []domain.DiarioBordo{}
	var total int64
	for rows.Next() {
		var d domain.DiarioBordo
		if err := rows.Scan(&d.ID, &d.VeiculoID, &d.MotoristaID, &d.SaidaEm, &d.ChegadaEm, &d.MedidorInicial, &d.MedidorFinal, &d.Origem, &d.Destino, &d.Observacao,
			&d.VeiculoPlaca, &d.VeiculoCodigo, &d.MotoristaNome, &d.CreatedAt, &total); err != nil {
			return nil, 0, mapErr(err)
		}
		out = append(out, d)
	}
	return out, total, mapErr(rows.Err())
}
