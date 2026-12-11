package infrastructure

import (
	"github.com/yurythx/scap/internal/platform/database"
	"time"

	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/platform/auth"
)

type Repository struct{}

func NewRepository() *Repository { return &Repository{} }

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// isFKViolation indica referência a registro inexistente (rubrica, entidade):
// erro de dados do pedido (422), não falha do servidor.
func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) ListRubricas(ctx context.Context, pool database.DBTX) ([]domain.Rubrica, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, codigo, nome, natureza, codigo_esocial, incide_inss, incide_irrf, incide_fgts,
		       automatica, ativo, created_at, updated_at
		FROM folha_rubricas ORDER BY codigo`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Rubrica{}
	for rows.Next() {
		var x domain.Rubrica
		if err := rows.Scan(&x.ID, &x.Codigo, &x.Nome, &x.Natureza, &x.CodigoESocial,
			&x.IncideINSS, &x.IncideIRRF, &x.IncideFGTS, &x.Automatica, &x.Ativo, &x.CreatedAt, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) CriarRubrica(ctx context.Context, tx database.DBTX, x domain.Rubrica) (domain.Rubrica, error) {
	var out domain.Rubrica
	err := tx.QueryRow(ctx, `
		INSERT INTO folha_rubricas (codigo, nome, natureza, codigo_esocial, incide_inss, incide_irrf, incide_fgts, automatica, ativo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, codigo, nome, natureza, codigo_esocial, incide_inss, incide_irrf, incide_fgts, automatica, ativo, created_at, updated_at`,
		x.Codigo, x.Nome, x.Natureza, x.CodigoESocial, x.IncideINSS, x.IncideIRRF, x.IncideFGTS, x.Automatica, x.Ativo,
	).Scan(&out.ID, &out.Codigo, &out.Nome, &out.Natureza, &out.CodigoESocial,
		&out.IncideINSS, &out.IncideIRRF, &out.IncideFGTS, &out.Automatica, &out.Ativo, &out.CreatedAt, &out.UpdatedAt)
	if isUniqueViolation(err) {
		return out, domain.ErrDuplicate
	}
	return out, err
}

func (r *Repository) EnsureRubricaSistema(ctx context.Context, tx database.DBTX, codigo, nome, natureza, esocial string, inss, irrf, fgts bool) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO folha_rubricas (codigo, nome, natureza, codigo_esocial, incide_inss, incide_irrf, incide_fgts, automatica, ativo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, true, true)
		ON CONFLICT (cliente_id, codigo) DO UPDATE SET nome = EXCLUDED.nome
		RETURNING id`, codigo, nome, natureza, esocial, inss, irrf, fgts).Scan(&id)
	return id, err
}

// ListCompetencias lista as competências das entidades no escopo (ADR 013).
func (r *Repository) ListCompetencias(ctx context.Context, pool database.DBTX, escopo auth.EscopoSQL) ([]domain.Competencia, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, entidade_id, ano, mes, tipo, status, total_bruto::float8, total_descontos::float8,
		       total_liquido::float8, total_fgts::float8, total_inss_patronal::float8, total_rpps_patronal::float8,
		       fechada_em, fechada_por, created_at, updated_at
		FROM folha_competencias
		WHERE ($1 OR entidade_id = ANY($2))
		ORDER BY ano DESC, mes DESC, created_at DESC`, escopo.Todos, escopo.Entidades)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Competencia{}
	for rows.Next() {
		var x domain.Competencia
		if err := rows.Scan(&x.ID, &x.EntidadeID, &x.Ano, &x.Mes, &x.Tipo, &x.Status,
			&x.TotalBruto, &x.TotalDescontos, &x.TotalLiquido, &x.TotalFGTS,
			&x.TotalINSSPatronal, &x.TotalRPPSPatronal,
			&x.FechadaEm, &x.FechadaPor, &x.CreatedAt, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) CriarCompetencia(ctx context.Context, tx database.DBTX, x domain.Competencia) (domain.Competencia, error) {
	var out domain.Competencia
	err := tx.QueryRow(ctx, `
		INSERT INTO folha_competencias (entidade_id, ano, mes, tipo)
		VALUES ($1, $2, $3, $4)
		RETURNING id, entidade_id, ano, mes, tipo, status, total_bruto::float8, total_descontos::float8,
		          total_liquido::float8, total_fgts::float8, total_inss_patronal::float8, total_rpps_patronal::float8,
		          fechada_em, fechada_por, created_at, updated_at`,
		x.EntidadeID, x.Ano, x.Mes, x.Tipo,
	).Scan(&out.ID, &out.EntidadeID, &out.Ano, &out.Mes, &out.Tipo, &out.Status,
		&out.TotalBruto, &out.TotalDescontos, &out.TotalLiquido, &out.TotalFGTS,
		&out.TotalINSSPatronal, &out.TotalRPPSPatronal,
		&out.FechadaEm, &out.FechadaPor, &out.CreatedAt, &out.UpdatedAt)
	if isUniqueViolation(err) {
		return out, domain.ErrDuplicate
	}
	if isFKViolation(err) {
		return out, fmt.Errorf("%w: entidade inexistente", domain.ErrValidation)
	}
	return out, err
}

// GetCompetencia lê a competência sem bloqueio (consultas).
func (r *Repository) GetCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Competencia, error) {
	var out domain.Competencia
	err := db.QueryRow(ctx, `
		SELECT id, entidade_id, ano, mes, tipo, status, total_bruto::float8, total_descontos::float8,
		       total_liquido::float8, total_fgts::float8, total_inss_patronal::float8, total_rpps_patronal::float8,
		       fechada_em, fechada_por, created_at, updated_at
		FROM folha_competencias WHERE id = $1`, id,
	).Scan(&out.ID, &out.EntidadeID, &out.Ano, &out.Mes, &out.Tipo, &out.Status,
		&out.TotalBruto, &out.TotalDescontos, &out.TotalLiquido, &out.TotalFGTS,
		&out.TotalINSSPatronal, &out.TotalRPPSPatronal,
		&out.FechadaEm, &out.FechadaPor, &out.CreatedAt, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.ErrNotFound
	}
	return out, err
}

// ReabrirCompetencia devolve a competência calculada a 'aberta': um
// lançamento manual depois do cálculo invalida os totais, e o fechamento
// passa a exigir novo cálculo.
func (r *Repository) ReabrirCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE folha_competencias SET status = 'aberta', updated_at = now() WHERE id = $1 AND status = 'calculada'`, id)
	return err
}

func (r *Repository) GetCompetenciaForUpdate(ctx context.Context, tx database.DBTX, id uuid.UUID) (domain.Competencia, error) {
	var out domain.Competencia
	err := tx.QueryRow(ctx, `
		SELECT id, entidade_id, ano, mes, tipo, status, total_bruto::float8, total_descontos::float8,
		       total_liquido::float8, total_fgts::float8, total_inss_patronal::float8, total_rpps_patronal::float8,
		       fechada_em, fechada_por, created_at, updated_at
		FROM folha_competencias WHERE id = $1 FOR UPDATE`, id,
	).Scan(&out.ID, &out.EntidadeID, &out.Ano, &out.Mes, &out.Tipo, &out.Status,
		&out.TotalBruto, &out.TotalDescontos, &out.TotalLiquido, &out.TotalFGTS,
		&out.TotalINSSPatronal, &out.TotalRPPSPatronal,
		&out.FechadaEm, &out.FechadaPor, &out.CreatedAt, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.ErrNotFound
	}
	return out, err
}

// ListVinculosAtivos devolve os vínculos com dias a pagar na competência:
// admitidos até o último dia do mês e não desligados antes do 1º dia,
// qualquer que seja a situação momentânea (férias e afastamentos
// continuam na folha; 2ª auditoria, B1).
func (r *Repository) ListVinculosAtivos(ctx context.Context, tx database.DBTX, entidadeID uuid.UUID, inicio, fim time.Time) ([]domain.VinculoAtivo, error) {
	rows, err := tx.Query(ctx, `
		SELECT v.id, v.pessoa_id, v.matricula, p.nome, v.regime_trabalho, v.regime_previdencia,
		       v.carga_horaria_semanal, v.salario_mensal::float8,
		       v.data_admissao, v.data_desligamento
		FROM rh_vinculos v
		JOIN pessoas p ON p.id = v.pessoa_id
		WHERE v.entidade_id = $1
		  AND v.data_admissao <= $3
		  AND (v.data_desligamento IS NULL OR v.data_desligamento >= $2)
		  AND (v.situacao <> 'desligado' OR v.data_desligamento IS NOT NULL)
		ORDER BY v.matricula`, entidadeID, inicio, fim)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.VinculoAtivo{}
	for rows.Next() {
		var x domain.VinculoAtivo
		if err := rows.Scan(&x.VinculoID, &x.PessoaID, &x.Matricula, &x.PessoaNome,
			&x.RegimeTrabalho, &x.RegimePrevidencia, &x.CargaHorariaSemanal, &x.SalarioMensal, &x.DataAdmissao, &x.DataDesligamento); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) ListLancamentosManuais(ctx context.Context, tx database.DBTX, compID uuid.UUID) (map[uuid.UUID][]domain.LancamentoManual, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.vinculo_id, i.rubrica_id, r.natureza, r.incide_inss, r.incide_irrf, r.incide_fgts,
		       i.referencia::float8, i.valor::float8
		FROM folha_itens i
		JOIN folha_contracheques c ON c.id = i.contracheque_id
		JOIN folha_rubricas r ON r.id = i.rubrica_id
		WHERE c.competencia_id = $1 AND i.origem = 'manual'`, compID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := map[uuid.UUID][]domain.LancamentoManual{}
	for rows.Next() {
		var x domain.LancamentoManual
		if err := rows.Scan(&x.VinculoID, &x.RubricaID, &x.Natureza, &x.IncideINSS, &x.IncideIRRF, &x.IncideFGTS,
			&x.Referencia, &x.Valor); err != nil {
			return nil, err
		}
		res[x.VinculoID] = append(res[x.VinculoID], x)
	}
	return res, rows.Err()
}

func (r *Repository) UpsertContracheque(ctx context.Context, tx database.DBTX, c domain.Contracheque) (domain.Contracheque, error) {
	var out domain.Contracheque
	err := tx.QueryRow(ctx, `
		INSERT INTO folha_contracheques (
			competencia_id, vinculo_id, pessoa_id, regime_trabalho, regime_previdencia,
			salario_base, total_proventos, total_descontos, valor_liquido,
			base_inss, valor_inss, base_irrf, valor_irrf, base_fgts, valor_fgts,
			valor_inss_patronal, valor_rpps_patronal
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		ON CONFLICT (competencia_id, vinculo_id) DO UPDATE SET
			regime_trabalho = EXCLUDED.regime_trabalho,
			regime_previdencia = EXCLUDED.regime_previdencia,
			salario_base = EXCLUDED.salario_base,
			total_proventos = EXCLUDED.total_proventos,
			total_descontos = EXCLUDED.total_descontos,
			valor_liquido = EXCLUDED.valor_liquido,
			base_inss = EXCLUDED.base_inss,
			valor_inss = EXCLUDED.valor_inss,
			base_irrf = EXCLUDED.base_irrf,
			valor_irrf = EXCLUDED.valor_irrf,
			base_fgts = EXCLUDED.base_fgts,
			valor_fgts = EXCLUDED.valor_fgts,
			valor_inss_patronal = EXCLUDED.valor_inss_patronal,
			valor_rpps_patronal = EXCLUDED.valor_rpps_patronal,
			updated_at = now()
		RETURNING id, competencia_id, vinculo_id, pessoa_id, regime_trabalho, regime_previdencia,
		          salario_base::float8, total_proventos::float8, total_descontos::float8, valor_liquido::float8,
		          base_inss::float8, valor_inss::float8, base_irrf::float8, valor_irrf::float8,
		          base_fgts::float8, valor_fgts::float8, valor_inss_patronal::float8, valor_rpps_patronal::float8,
		          created_at, updated_at`,
		c.CompetenciaID, c.VinculoID, c.PessoaID, c.RegimeTrabalho, c.RegimePrevidencia,
		c.SalarioBase, c.TotalProventos, c.TotalDescontos, c.ValorLiquido,
		c.BaseINSS, c.ValorINSS, c.BaseIRRF, c.ValorIRRF, c.BaseFGTS, c.ValorFGTS,
		c.ValorINSSPatronal, c.ValorRPPSPatronal,
	).Scan(&out.ID, &out.CompetenciaID, &out.VinculoID, &out.PessoaID, &out.RegimeTrabalho, &out.RegimePrevidencia,
		&out.SalarioBase, &out.TotalProventos, &out.TotalDescontos, &out.ValorLiquido,
		&out.BaseINSS, &out.ValorINSS, &out.BaseIRRF, &out.ValorIRRF,
		&out.BaseFGTS, &out.ValorFGTS, &out.ValorINSSPatronal, &out.ValorRPPSPatronal,
		&out.CreatedAt, &out.UpdatedAt)
	return out, err
}

func (r *Repository) LimparItensAutomaticos(ctx context.Context, tx database.DBTX, ccID uuid.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM folha_itens WHERE contracheque_id = $1 AND origem = 'automatica'`, ccID)
	return err
}

func (r *Repository) InserirItem(ctx context.Context, tx database.DBTX, item domain.ItemFolha) (domain.ItemFolha, error) {
	var out domain.ItemFolha
	err := tx.QueryRow(ctx, `
		INSERT INTO folha_itens (contracheque_id, rubrica_id, referencia, valor, origem)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, contracheque_id, rubrica_id, referencia::float8, valor::float8, origem, created_at`,
		item.ContrachequeID, item.RubricaID, item.Referencia, item.Valor, item.Origem,
	).Scan(&out.ID, &out.ContrachequeID, &out.RubricaID, &out.Referencia, &out.Valor, &out.Origem, &out.CreatedAt)
	if isFKViolation(err) {
		return out, fmt.Errorf("%w: rubrica inexistente", domain.ErrValidation)
	}
	return out, err
}

func (r *Repository) AtualizarTotaisCompetencia(ctx context.Context, tx database.DBTX, id uuid.UUID, bruto, descontos, liquido, fgts, inssPat, rppsPat float64) (domain.Competencia, error) {
	var out domain.Competencia
	err := tx.QueryRow(ctx, `
		UPDATE folha_competencias
		SET status = 'calculada', total_bruto = $2, total_descontos = $3,
		    total_liquido = $4, total_fgts = $5, total_inss_patronal = $6, total_rpps_patronal = $7,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, entidade_id, ano, mes, tipo, status, total_bruto::float8, total_descontos::float8,
		          total_liquido::float8, total_fgts::float8, total_inss_patronal::float8, total_rpps_patronal::float8,
		          fechada_em, fechada_por, created_at, updated_at`,
		id, bruto, descontos, liquido, fgts, inssPat, rppsPat,
	).Scan(&out.ID, &out.EntidadeID, &out.Ano, &out.Mes, &out.Tipo, &out.Status,
		&out.TotalBruto, &out.TotalDescontos, &out.TotalLiquido, &out.TotalFGTS,
		&out.TotalINSSPatronal, &out.TotalRPPSPatronal,
		&out.FechadaEm, &out.FechadaPor, &out.CreatedAt, &out.UpdatedAt)
	return out, err
}

func (r *Repository) FecharCompetencia(ctx context.Context, tx database.DBTX, id uuid.UUID, ator string) (domain.Competencia, error) {
	var out domain.Competencia
	err := tx.QueryRow(ctx, `
		UPDATE folha_competencias
		SET status = 'fechada', fechada_em = now(), fechada_por = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, entidade_id, ano, mes, tipo, status, total_bruto::float8, total_descontos::float8,
		          total_liquido::float8, total_fgts::float8, total_inss_patronal::float8, total_rpps_patronal::float8,
		          fechada_em, fechada_por, created_at, updated_at`,
		id, ator,
	).Scan(&out.ID, &out.EntidadeID, &out.Ano, &out.Mes, &out.Tipo, &out.Status,
		&out.TotalBruto, &out.TotalDescontos, &out.TotalLiquido, &out.TotalFGTS,
		&out.TotalINSSPatronal, &out.TotalRPPSPatronal,
		&out.FechadaEm, &out.FechadaPor, &out.CreatedAt, &out.UpdatedAt)
	return out, err
}

func (r *Repository) ListContrachequesTx(ctx context.Context, tx database.DBTX, compID uuid.UUID) ([]domain.Contracheque, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.id, c.competencia_id, c.vinculo_id, c.pessoa_id, v.matricula, p.nome,
		       c.regime_trabalho, c.regime_previdencia, c.salario_base::float8,
		       c.total_proventos::float8, c.total_descontos::float8, c.valor_liquido::float8,
		       c.base_inss::float8, c.valor_inss::float8, c.base_irrf::float8, c.valor_irrf::float8,
		       c.base_fgts::float8, c.valor_fgts::float8,
		       c.valor_inss_patronal::float8, c.valor_rpps_patronal::float8,
		       c.created_at, c.updated_at
		FROM folha_contracheques c
		JOIN rh_vinculos v ON v.id = c.vinculo_id
		JOIN pessoas p ON p.id = c.pessoa_id
		WHERE c.competencia_id = $1
		ORDER BY v.matricula`, compID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Contracheque{}
	for rows.Next() {
		var x domain.Contracheque
		if err := rows.Scan(&x.ID, &x.CompetenciaID, &x.VinculoID, &x.PessoaID, &x.Matricula, &x.PessoaNome,
			&x.RegimeTrabalho, &x.RegimePrevidencia, &x.SalarioBase,
			&x.TotalProventos, &x.TotalDescontos, &x.ValorLiquido,
			&x.BaseINSS, &x.ValorINSS, &x.BaseIRRF, &x.ValorIRRF,
			&x.BaseFGTS, &x.ValorFGTS, &x.ValorINSSPatronal, &x.ValorRPPSPatronal,
			&x.CreatedAt, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) ListContracheques(ctx context.Context, pool database.DBTX, compID uuid.UUID) ([]domain.Contracheque, error) {
	rows, err := pool.Query(ctx, `
		SELECT c.id, c.competencia_id, c.vinculo_id, c.pessoa_id, v.matricula, p.nome,
		       c.regime_trabalho, c.regime_previdencia, c.salario_base::float8,
		       c.total_proventos::float8, c.total_descontos::float8, c.valor_liquido::float8,
		       c.base_inss::float8, c.valor_inss::float8, c.base_irrf::float8, c.valor_irrf::float8,
		       c.base_fgts::float8, c.valor_fgts::float8,
		       c.valor_inss_patronal::float8, c.valor_rpps_patronal::float8,
		       c.created_at, c.updated_at
		FROM folha_contracheques c
		JOIN rh_vinculos v ON v.id = c.vinculo_id
		JOIN pessoas p ON p.id = c.pessoa_id
		WHERE c.competencia_id = $1
		ORDER BY v.matricula`, compID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Contracheque{}
	for rows.Next() {
		var x domain.Contracheque
		if err := rows.Scan(&x.ID, &x.CompetenciaID, &x.VinculoID, &x.PessoaID, &x.Matricula, &x.PessoaNome,
			&x.RegimeTrabalho, &x.RegimePrevidencia, &x.SalarioBase,
			&x.TotalProventos, &x.TotalDescontos, &x.ValorLiquido,
			&x.BaseINSS, &x.ValorINSS, &x.BaseIRRF, &x.ValorIRRF,
			&x.BaseFGTS, &x.ValorFGTS, &x.ValorINSSPatronal, &x.ValorRPPSPatronal,
			&x.CreatedAt, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *Repository) GetVinculo(ctx context.Context, tx database.DBTX, vinculoID uuid.UUID) (domain.VinculoAtivo, error) {
	var x domain.VinculoAtivo
	err := tx.QueryRow(ctx, `
		SELECT v.id, v.pessoa_id, v.entidade_id, v.matricula, p.nome, v.regime_trabalho, v.regime_previdencia, v.salario_mensal::float8
		FROM rh_vinculos v JOIN pessoas p ON p.id = v.pessoa_id
		WHERE v.id = $1`, vinculoID,
	).Scan(&x.VinculoID, &x.PessoaID, &x.EntidadeID, &x.Matricula, &x.PessoaNome, &x.RegimeTrabalho, &x.RegimePrevidencia, &x.SalarioMensal)
	if errors.Is(err, pgx.ErrNoRows) {
		return x, domain.ErrNotFound
	}
	return x, err
}

func (r *Repository) InserirEventoESocial(ctx context.Context, tx database.DBTX, ev domain.EventoESocial) (domain.EventoESocial, error) {
	var out domain.EventoESocial
	err := tx.QueryRow(ctx, `
		INSERT INTO folha_eventos_esocial (competencia_id, contracheque_id, tipo_evento, status, protocolo, payload)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, competencia_id, contracheque_id, tipo_evento, status, protocolo, payload, created_at, updated_at`,
		ev.CompetenciaID, ev.ContrachequeID, ev.TipoEvento, ev.Status, ev.Protocolo, ev.Payload,
	).Scan(&out.ID, &out.CompetenciaID, &out.ContrachequeID, &out.TipoEvento, &out.Status,
		&out.Protocolo, &out.Payload, &out.CreatedAt, &out.UpdatedAt)
	return out, err
}

func (r *Repository) ListEventosESocial(ctx context.Context, pool database.DBTX, compID uuid.UUID) ([]domain.EventoESocial, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, competencia_id, contracheque_id, tipo_evento, status, protocolo, payload, created_at, updated_at
		FROM folha_eventos_esocial WHERE competencia_id = $1 ORDER BY tipo_evento, created_at`, compID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.EventoESocial{}
	for rows.Next() {
		var x domain.EventoESocial
		if err := rows.Scan(&x.ID, &x.CompetenciaID, &x.ContrachequeID, &x.TipoEvento, &x.Status,
			&x.Protocolo, &x.Payload, &x.CreatedAt, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// RemoverContrachequesFora apaga contracheques de um recálculo anterior
// cujos vínculos não têm mais dias a pagar na competência.
func (r *Repository) RemoverContrachequesFora(ctx context.Context, tx database.DBTX, compID uuid.UUID, manter []uuid.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM folha_contracheques WHERE competencia_id = $1 AND NOT (vinculo_id = ANY($2))`, compID, manter)
	return err
}

// ListDependentesIRRF devolve, por pessoa do servidor, os dependentes do RH
// marcados para deduzir IRRF e vigentes em algum dia da competência.
func (r *Repository) ListDependentesIRRF(ctx context.Context, tx database.DBTX, entidadeID uuid.UUID, inicio, fim time.Time) (map[uuid.UUID][]domain.DependenteIRRF, error) {
	rows, err := tx.Query(ctx, `
		SELECT d.servidor_pessoa_id, d.parentesco, p.nascimento, d.universitario, d.incapaz
		FROM rh_dependentes d
		JOIN pessoas p ON p.id = d.dependente_pessoa_id
		WHERE d.deduz_irrf
		  AND d.inicio <= $3 AND (d.fim IS NULL OR d.fim >= $2)
		  AND EXISTS (SELECT 1 FROM rh_vinculos v WHERE v.pessoa_id = d.servidor_pessoa_id AND v.entidade_id = $1)`,
		entidadeID, inicio, fim)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]domain.DependenteIRRF{}
	for rows.Next() {
		var pessoa uuid.UUID
		var d domain.DependenteIRRF
		if err := rows.Scan(&pessoa, &d.Parentesco, &d.Nascimento, &d.Universitario, &d.Incapaz); err != nil {
			return nil, err
		}
		out[pessoa] = append(out[pessoa], d)
	}
	return out, rows.Err()
}

// ListFeriasAprovadas devolve, por vínculo da entidade, os afastamentos de
// férias aprovados no RH que tocam algum dia do intervalo.
func (r *Repository) ListFeriasAprovadas(ctx context.Context, tx database.DBTX, entidadeID uuid.UUID, inicio, fim time.Time) (map[uuid.UUID][]domain.PeriodoFerias, error) {
	return r.listAfastamentosPorTipo(ctx, tx, entidadeID, "ferias", inicio, fim)
}

// ListLicencasMedicasAprovadas devolve, por vínculo da entidade, as licenças
// médicas aprovadas no RH que tocam o intervalo (para cálculo de benefício >15d).
func (r *Repository) ListLicencasMedicasAprovadas(ctx context.Context, tx database.DBTX, entidadeID uuid.UUID, inicio, fim time.Time) (map[uuid.UUID][]domain.PeriodoFerias, error) {
	return r.listAfastamentosPorTipo(ctx, tx, entidadeID, "licenca_medica", inicio, fim)
}

func (r *Repository) listAfastamentosPorTipo(ctx context.Context, tx database.DBTX, entidadeID uuid.UUID, tipo string, inicio, fim time.Time) (map[uuid.UUID][]domain.PeriodoFerias, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.vinculo_id, a.inicio, a.fim
		FROM rh_afastamentos a
		JOIN rh_vinculos v ON v.id = a.vinculo_id
		WHERE v.entidade_id = $1 AND a.tipo = $2 AND a.status = 'aprovado'
		  AND a.inicio <= $4 AND a.fim >= $3
		ORDER BY a.inicio`,
		entidadeID, tipo, inicio, fim)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]domain.PeriodoFerias{}
	for rows.Next() {
		var vinculo uuid.UUID
		var p domain.PeriodoFerias
		if err := rows.Scan(&vinculo, &p.Inicio, &p.Fim); err != nil {
			return nil, err
		}
		out[vinculo] = append(out[vinculo], p)
	}
	return out, rows.Err()
}

// ListHorasFaltaHomologadas devolve, por vínculo da entidade, as horas de falta
// de espelhos de frequência homologados na competência (AAAA-MM).
func (r *Repository) ListHorasFaltaHomologadas(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, competencia string) (map[uuid.UUID]float64, error) {
	rows, err := db.Query(ctx, `
		SELECT e.vinculo_id, e.horas_falta::float8
		FROM frequencia_espelhos e
		JOIN rh_vinculos v ON v.id = e.vinculo_id
		WHERE v.entidade_id = $1
		  AND e.competencia = $2
		  AND e.status = 'homologado'
		  AND e.horas_falta > 0`, entidadeID, competencia)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]float64{}
	for rows.Next() {
		var vid uuid.UUID
		var h float64
		if err := rows.Scan(&vid, &h); err != nil {
			return nil, err
		}
		out[vid] = h
	}
	return out, rows.Err()
}

// ListOutras13DoAno lista as outras competências de 13º da entidade no ano
// (para impedir 1ª parcela ou parcela final em dobro).
func (r *Repository) ListOutras13DoAno(ctx context.Context, tx database.DBTX, entidadeID uuid.UUID, ano int, exceto uuid.UUID) ([]domain.Competencia, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, mes, status FROM folha_competencias
		WHERE entidade_id = $1 AND ano = $2 AND tipo = 'decimo_terceiro' AND id <> $3
		ORDER BY mes`, entidadeID, ano, exceto)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Competencia{}
	for rows.Next() {
		var c domain.Competencia
		if err := rows.Scan(&c.ID, &c.Mes, &c.Status); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Adiantamentos13Pagos soma, por vínculo, a 1ª parcela do 13º já paga
// (competência de adiantamento fechada) da entidade no ano.
func (r *Repository) Adiantamentos13Pagos(ctx context.Context, tx database.DBTX, entidadeID uuid.UUID, ano int) (map[uuid.UUID]float64, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.vinculo_id, SUM(c.total_proventos)::float8
		FROM folha_contracheques c
		JOIN folha_competencias k ON k.id = c.competencia_id
		WHERE k.entidade_id = $1 AND k.ano = $2 AND k.tipo = 'decimo_terceiro' AND k.mes <= 11 AND k.status = 'fechada'
		GROUP BY c.vinculo_id`, entidadeID, ano)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]float64{}
	for rows.Next() {
		var v uuid.UUID
		var total float64
		if err := rows.Scan(&v, &total); err != nil {
			return nil, err
		}
		out[v] = total
	}
	return out, rows.Err()
}

func (r *Repository) GetParametrosEntidade(ctx context.Context, db database.DBTX, entidadeID uuid.UUID) (domain.ParametrosEntidade, error) {
	var out domain.ParametrosEntidade
	err := db.QueryRow(ctx, `
		SELECT entidade_id, aliquota_rpps_servidor::float8, aliquota_rpps_patronal::float8,
		       aliquota_inss_patronal::float8, aliquota_rat::float8, fap::float8, aliquota_terceiros::float8
		FROM folha_parametros_entidade WHERE entidade_id = $1`, entidadeID,
	).Scan(&out.EntidadeID, &out.AliquotaRPPSServidor, &out.AliquotaRPPSPatronal,
		&out.AliquotaINSSPatronal, &out.AliquotaRAT, &out.FAP, &out.AliquotaTerceiros)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.ErrNotFound
	}
	return out, err
}

func (r *Repository) UpsertParametrosEntidade(ctx context.Context, db database.DBTX, p domain.ParametrosEntidade) (domain.ParametrosEntidade, error) {
	var out domain.ParametrosEntidade
	err := db.QueryRow(ctx, `
		INSERT INTO folha_parametros_entidade (
			entidade_id, aliquota_rpps_servidor, aliquota_rpps_patronal,
			aliquota_inss_patronal, aliquota_rat, fap, aliquota_terceiros
		) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (cliente_id, entidade_id) DO UPDATE SET
			aliquota_rpps_servidor = EXCLUDED.aliquota_rpps_servidor,
			aliquota_rpps_patronal = EXCLUDED.aliquota_rpps_patronal,
			aliquota_inss_patronal = EXCLUDED.aliquota_inss_patronal,
			aliquota_rat = EXCLUDED.aliquota_rat,
			fap = EXCLUDED.fap,
			aliquota_terceiros = EXCLUDED.aliquota_terceiros,
			updated_at = now()
		RETURNING entidade_id, aliquota_rpps_servidor::float8, aliquota_rpps_patronal::float8,
		          aliquota_inss_patronal::float8, aliquota_rat::float8, fap::float8, aliquota_terceiros::float8`,
		p.EntidadeID, p.AliquotaRPPSServidor, p.AliquotaRPPSPatronal,
		p.AliquotaINSSPatronal, p.AliquotaRAT, p.FAP, p.AliquotaTerceiros,
	).Scan(&out.EntidadeID, &out.AliquotaRPPSServidor, &out.AliquotaRPPSPatronal,
		&out.AliquotaINSSPatronal, &out.AliquotaRAT, &out.FAP, &out.AliquotaTerceiros)
	if isFKViolation(err) {
		return out, fmt.Errorf("%w: entidade inexistente", domain.ErrValidation)
	}
	return out, err
}
