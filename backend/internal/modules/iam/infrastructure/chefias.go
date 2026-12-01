package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/iam/domain"
	"github.com/yurythx/scap/internal/platform/database"
)

// ------------------------------------------------------------ chefias (ADR 090)

// wrapChefia: a vigência que cruza outra designação é conflito de negócio.
func wrapChefia(op string, err error) error {
	if err != nil && database.IsExclusionViolation(err) {
		return domain.ErrChefiaSobreposta
	}
	return wrap(op, err)
}

const chefiaSelect = `
	SELECT c.id, c.unidade_id, c.departamento_id, c.user_id, COALESCE(NULLIF(u.display_name, ''), u.username),
	       c.papel, c.ordem, c.inicio, c.fim, c.ato, c.created_at, c.created_by, c.encerrada_por
	FROM chefias c JOIN users u ON u.id = c.user_id`

// posicaoSQL filtra pela posição: $1 é a unidade, $2 o departamento.
const posicaoSQL = ` WHERE c.unidade_id IS NOT DISTINCT FROM $1 AND c.departamento_id IS NOT DISTINCT FROM $2`

func scanChefia(row pgx.Row) (domain.Chefia, error) {
	var c domain.Chefia
	var ordem int16
	err := row.Scan(&c.ID, &c.UnidadeID, &c.DepartamentoID, &c.UserID, &c.Nome,
		&c.Papel, &ordem, &c.Inicio, &c.Fim, &c.Ato, &c.CreatedAt, &c.CreatedBy, &c.EncerradaPor)
	c.Ordem = int(ordem)
	return c, err
}

func (r *Repository) listarChefias(ctx context.Context, db database.DBTX, op, sql string, args ...any) ([]domain.Chefia, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, wrap(op, err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Chefia, error) { return scanChefia(row) })
	if err != nil {
		return nil, wrap(op, err)
	}
	return out, nil
}

func (r *Repository) ListChefias(ctx context.Context, db database.DBTX, p domain.Posicao) ([]domain.Chefia, error) {
	return r.listarChefias(ctx, db, "list chefias",
		chefiaSelect+posicaoSQL+` ORDER BY c.inicio DESC, c.papel DESC, c.ordem, c.created_at DESC`,
		p.UnidadeID, p.DepartamentoID)
}

func (r *Repository) GetChefia(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Chefia, error) {
	c, err := scanChefia(db.QueryRow(ctx, chefiaSelect+` WHERE c.id = $1`, id))
	return c, wrap("get chefia", err)
}

func (r *Repository) CreateChefia(ctx context.Context, db database.DBTX, c domain.Chefia) (domain.Chefia, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO chefias (unidade_id, departamento_id, user_id, papel, ordem, inicio, fim, ato, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		c.UnidadeID, c.DepartamentoID, c.UserID, c.Papel, c.Ordem, c.Inicio, c.Fim, c.Ato, c.CreatedBy).Scan(&id)
	if err != nil {
		return domain.Chefia{}, wrapChefia("create chefia", err)
	}
	return r.GetChefia(ctx, db, id)
}

func (r *Repository) EncerrarChefia(ctx context.Context, db database.DBTX, id uuid.UUID, fim time.Time, por string) (domain.Chefia, error) {
	// Só antecipa o fim (o serviço confere): não cria sobreposição.
	if _, err := db.Exec(ctx, `UPDATE chefias SET fim = $2, encerrada_por = $3 WHERE id = $1`, id, fim, por); err != nil {
		return domain.Chefia{}, wrap("encerrar chefia", err)
	}
	return r.GetChefia(ctx, db, id)
}

func (r *Repository) DeleteChefia(ctx context.Context, db database.DBTX, id uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM chefias WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return wrap("delete chefia", err)
}

func (r *Repository) ChefiasVigentes(ctx context.Context, db database.DBTX, p domain.Posicao, dia time.Time) ([]domain.Chefia, error) {
	return r.listarChefias(ctx, db, "chefias vigentes",
		chefiaSelect+posicaoSQL+` AND c.inicio <= $3 AND (c.fim IS NULL OR c.fim >= $3) AND u.active
		ORDER BY c.papel DESC, c.ordem, c.inicio`,
		p.UnidadeID, p.DepartamentoID, dia)
}

// LotacaoPrincipal: a lotação marcada como principal; sem unidade (só na
// entidade ou global), não há chefia a resolver.
func (r *Repository) LotacaoPrincipal(ctx context.Context, db database.DBTX, userID uuid.UUID) (domain.Scope, bool, error) {
	var s domain.Scope
	err := db.QueryRow(ctx, `
		SELECT entidade_id, unidade_id, departamento_id FROM user_scopes
		WHERE user_id = $1 AND principal AND unidade_id IS NOT NULL
		ORDER BY created_at LIMIT 1`, userID).Scan(&s.EntidadeID, &s.UnidadeID, &s.DepartamentoID)
	if database.IsNoRows(err) {
		return s, false, nil
	}
	if err != nil {
		return s, false, fmt.Errorf("iam: lotação principal: %w", err)
	}
	return s, true, nil
}

func (r *Repository) UnidadeAcima(ctx context.Context, db database.DBTX, unidadeID uuid.UUID) (*uuid.UUID, error) {
	var mae *uuid.UUID
	err := db.QueryRow(ctx, `SELECT parent_id FROM unidades WHERE id = $1`, unidadeID).Scan(&mae)
	return mae, wrap("unidade acima", err)
}
