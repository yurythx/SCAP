package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/modules/frequencia/domain"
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

func (r *Repository) CreateMarcacao(ctx context.Context, db database.DBTX, m domain.Marcacao) (domain.Marcacao, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frequencia_marcacoes (vinculo_id, data_hora, tipo, origem, nsr, justificativa)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, vinculo_id, data_hora, tipo, origem, nsr, justificativa, created_at`,
		m.VinculoID, m.DataHora, m.Tipo, m.Origem, m.NSR, m.Justificativa,
	).Scan(&m.ID, &m.VinculoID, &m.DataHora, &m.Tipo, &m.Origem, &m.NSR, &m.Justificativa, &m.CreatedAt)
	return m, mapErr(err)
}

func (r *Repository) ListMarcacoes(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.Marcacao, error) {
	rows, err := db.Query(ctx, `
		SELECT id, vinculo_id, data_hora, tipo, origem, nsr, justificativa, created_at
		FROM frequencia_marcacoes
		WHERE ($1::uuid IS NULL OR vinculo_id = $1)
		ORDER BY data_hora DESC
		LIMIT 200`, vinculoID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Marcacao{}
	for rows.Next() {
		var m domain.Marcacao
		if err := rows.Scan(&m.ID, &m.VinculoID, &m.DataHora, &m.Tipo, &m.Origem, &m.NSR, &m.Justificativa, &m.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, m)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) CreateAbono(ctx context.Context, db database.DBTX, a domain.Abono) (domain.Abono, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frequencia_abonos (vinculo_id, data_referencia, minutos_abonados, motivo)
		VALUES ($1, $2::date, $3, $4)
		RETURNING id, vinculo_id, to_char(data_referencia, 'YYYY-MM-DD'), minutos_abonados, motivo, status, observacao_decisao, created_at, updated_at`,
		a.VinculoID, a.DataReferencia, a.MinutosAbonados, a.Motivo,
	).Scan(&a.ID, &a.VinculoID, &a.DataReferencia, &a.MinutosAbonados, &a.Motivo, &a.Status, &a.ObservacaoDecisao, &a.CreatedAt, &a.UpdatedAt)
	return a, mapErr(err)
}

func (r *Repository) ListAbonos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.Abono, error) {
	rows, err := db.Query(ctx, `
		SELECT id, vinculo_id, to_char(data_referencia, 'YYYY-MM-DD'), minutos_abonados, motivo, status, observacao_decisao, created_at, updated_at
		FROM frequencia_abonos
		WHERE ($1::uuid IS NULL OR vinculo_id = $1)
		ORDER BY data_referencia DESC
		LIMIT 200`, vinculoID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Abono{}
	for rows.Next() {
		var a domain.Abono
		if err := rows.Scan(&a.ID, &a.VinculoID, &a.DataReferencia, &a.MinutosAbonados, &a.Motivo, &a.Status, &a.ObservacaoDecisao, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, a)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) DecidirAbono(ctx context.Context, db database.DBTX, id uuid.UUID, status, obs string) (domain.Abono, error) {
	var a domain.Abono
	err := db.QueryRow(ctx, `
		UPDATE frequencia_abonos
		SET status = $2, observacao_decisao = $3, updated_at = now()
		WHERE id = $1 AND status = 'solicitado'
		RETURNING id, vinculo_id, to_char(data_referencia, 'YYYY-MM-DD'), minutos_abonados, motivo, status, observacao_decisao, created_at, updated_at`,
		id, status, obs,
	).Scan(&a.ID, &a.VinculoID, &a.DataReferencia, &a.MinutosAbonados, &a.Motivo, &a.Status, &a.ObservacaoDecisao, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var atual string
		if qerr := db.QueryRow(ctx, `SELECT status FROM frequencia_abonos WHERE id = $1`, id).Scan(&atual); qerr == nil {
			return domain.Abono{}, domain.ErrConflict
		}
		return domain.Abono{}, domain.ErrNotFound
	}
	return a, mapErr(err)
}

func (r *Repository) CompetenciaHomologada(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM frequencia_espelhos
			WHERE vinculo_id = $1 AND competencia = $2 AND status = 'homologado'
		)`, vinculoID, competencia).Scan(&ok)
	return ok, mapErr(err)
}

func (r *Repository) ListMarcacoesCompetencia(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) ([]domain.Marcacao, error) {
	rows, err := db.Query(ctx, `
		SELECT id, vinculo_id, data_hora, tipo, origem, nsr, justificativa, created_at
		FROM frequencia_marcacoes
		WHERE vinculo_id = $1 AND to_char(data_hora AT TIME ZONE $3, 'YYYY-MM') = $2
		ORDER BY data_hora ASC`, vinculoID, competencia, fuso.Nome())
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Marcacao{}
	for rows.Next() {
		var m domain.Marcacao
		if err := rows.Scan(&m.ID, &m.VinculoID, &m.DataHora, &m.Tipo, &m.Origem, &m.NSR, &m.Justificativa, &m.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, m)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) ListAbonosAprovadosPorDia(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) (map[string]int, error) {
	rows, err := db.Query(ctx, `
		SELECT to_char(data_referencia, 'YYYY-MM-DD'), COALESCE(SUM(minutos_abonados), 0)::int
		FROM frequencia_abonos
		WHERE vinculo_id = $1 AND to_char(data_referencia, 'YYYY-MM') = $2 AND status = 'aprovado'
		GROUP BY data_referencia`, vinculoID, competencia)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var dia string
		var mins int
		if err := rows.Scan(&dia, &mins); err != nil {
			return nil, mapErr(err)
		}
		out[dia] = mins
	}
	return out, mapErr(rows.Err())
}

// GetJornadaDiariaVinculo calcula a jornada diária (carga semanal / 5 dias úteis).
func (r *Repository) GetJornadaDiariaVinculo(ctx context.Context, db database.DBTX, vinculoID uuid.UUID) (float64, error) {
	var carga int
	err := db.QueryRow(ctx, `SELECT carga_horaria_semanal FROM rh_vinculos WHERE id = $1`, vinculoID).Scan(&carga)
	if errors.Is(err, pgx.ErrNoRows) {
		return 8, nil
	}
	if err != nil {
		return 0, mapErr(err)
	}
	return float64(carga) / 5.0, nil
}

func (r *Repository) CreateEspelho(ctx context.Context, db database.DBTX, e domain.Espelho) (domain.Espelho, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO frequencia_espelhos (vinculo_id, competencia, horas_previstas, horas_trabalhadas, horas_extras, horas_falta)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, vinculo_id, competencia, horas_previstas, horas_trabalhadas, horas_extras, horas_falta, status, homologado_por, homologado_em, created_at, updated_at`,
		e.VinculoID, e.Competencia, e.HorasPrevistas, e.HorasTrabalhadas, e.HorasExtras, e.HorasFalta,
	).Scan(&e.ID, &e.VinculoID, &e.Competencia, &e.HorasPrevistas, &e.HorasTrabalhadas, &e.HorasExtras, &e.HorasFalta, &e.Status, &e.HomologadoPor, &e.HomologadoEm, &e.CreatedAt, &e.UpdatedAt)
	return e, mapErr(err)
}

func (r *Repository) ListEspelhos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.Espelho, error) {
	rows, err := db.Query(ctx, `
		SELECT id, vinculo_id, competencia, horas_previstas, horas_trabalhadas, horas_extras, horas_falta, status, homologado_por, homologado_em, created_at, updated_at
		FROM frequencia_espelhos
		WHERE ($1::uuid IS NULL OR vinculo_id = $1)
		ORDER BY competencia DESC
		LIMIT 200`, vinculoID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Espelho{}
	for rows.Next() {
		var e domain.Espelho
		if err := rows.Scan(&e.ID, &e.VinculoID, &e.Competencia, &e.HorasPrevistas, &e.HorasTrabalhadas, &e.HorasExtras, &e.HorasFalta, &e.Status, &e.HomologadoPor, &e.HomologadoEm, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, e)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) HomologarEspelho(ctx context.Context, db database.DBTX, id uuid.UUID, actor string) (domain.Espelho, error) {
	var e domain.Espelho
	err := db.QueryRow(ctx, `
		UPDATE frequencia_espelhos
		SET status = 'homologado', homologado_por = $2, homologado_em = now(), updated_at = now()
		WHERE id = $1 AND status = 'aberto'
		RETURNING id, vinculo_id, competencia, horas_previstas, horas_trabalhadas, horas_extras, horas_falta, status, homologado_por, homologado_em, created_at, updated_at`,
		id, actor,
	).Scan(&e.ID, &e.VinculoID, &e.Competencia, &e.HorasPrevistas, &e.HorasTrabalhadas, &e.HorasExtras, &e.HorasFalta, &e.Status, &e.HomologadoPor, &e.HomologadoEm, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var atual string
		if qerr := db.QueryRow(ctx, `SELECT status FROM frequencia_espelhos WHERE id = $1`, id).Scan(&atual); qerr == nil {
			return domain.Espelho{}, domain.ErrConflict
		}
		return domain.Espelho{}, domain.ErrNotFound
	}
	return e, mapErr(err)
}

// GetEspelhoForUpdate trava o espelho para a homologação recalcular as horas.
func (r *Repository) GetEspelhoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Espelho, error) {
	var e domain.Espelho
	err := db.QueryRow(ctx, `
		SELECT id, vinculo_id, competencia, horas_previstas, horas_trabalhadas, horas_extras, horas_falta, status, homologado_por, homologado_em, created_at, updated_at
		FROM frequencia_espelhos WHERE id = $1 FOR UPDATE`, id,
	).Scan(&e.ID, &e.VinculoID, &e.Competencia, &e.HorasPrevistas, &e.HorasTrabalhadas, &e.HorasExtras, &e.HorasFalta, &e.Status, &e.HomologadoPor, &e.HomologadoEm, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Espelho{}, domain.ErrNotFound
	}
	return e, mapErr(err)
}

// AtualizarHorasEspelho grava a apuração refeita (marcações e abonos atuais).
func (r *Repository) AtualizarHorasEspelho(ctx context.Context, db database.DBTX, e domain.Espelho) error {
	_, err := db.Exec(ctx, `
		UPDATE frequencia_espelhos
		SET horas_trabalhadas = $2, horas_extras = $3, horas_falta = $4, updated_at = now()
		WHERE id = $1 AND status = 'aberto'`, e.ID, e.HorasTrabalhadas, e.HorasExtras, e.HorasFalta)
	return mapErr(err)
}
