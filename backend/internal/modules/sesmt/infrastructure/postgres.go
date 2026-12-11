package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/modules/sesmt/domain"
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
		case "22P02", "22007", "22008", "23503", "23514":
			return domain.ErrInvalid
		}
	}
	return err
}

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) CreateASO(ctx context.Context, db database.DBTX, a domain.ASO) (domain.ASO, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO sesmt_asos (vinculo_id, tipo, data_exame, validade, resultado, medico_crm, observacao)
		VALUES ($1, $2, $3::date, $4::date, $5, $6, $7)
		RETURNING id, vinculo_id, tipo, to_char(data_exame, 'YYYY-MM-DD'), to_char(validade, 'YYYY-MM-DD'), resultado, medico_crm, observacao, created_at`,
		a.VinculoID, a.Tipo, a.DataExame, a.Validade, a.Resultado, a.MedicoCRM, a.Observacao,
	).Scan(&a.ID, &a.VinculoID, &a.Tipo, &a.DataExame, &a.Validade, &a.Resultado, &a.MedicoCRM, &a.Observacao, &a.CreatedAt)
	return a, mapErr(err)
}

func (r *Repository) ListASOs(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.ASO, error) {
	rows, err := db.Query(ctx, `
		SELECT id, vinculo_id, tipo, to_char(data_exame, 'YYYY-MM-DD'), to_char(validade, 'YYYY-MM-DD'), resultado, medico_crm, observacao, created_at
		FROM sesmt_asos
		WHERE ($1::uuid IS NULL OR vinculo_id = $1)
		ORDER BY data_exame DESC LIMIT 200`, vinculoID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.ASO{}
	for rows.Next() {
		var a domain.ASO
		if err := rows.Scan(&a.ID, &a.VinculoID, &a.Tipo, &a.DataExame, &a.Validade, &a.Resultado, &a.MedicoCRM, &a.Observacao, &a.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, a)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) CreateCAT(ctx context.Context, db database.DBTX, c domain.CAT) (domain.CAT, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO sesmt_cats (vinculo_id, data_ocorrencia, tipo, numero_cat, cid, descricao, houve_afastamento)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, vinculo_id, data_ocorrencia, tipo, numero_cat, cid, descricao, houve_afastamento, created_at`,
		c.VinculoID, c.DataOcorrencia, c.Tipo, c.NumeroCAT, c.CID, c.Descricao, c.HouveAfastamento,
	).Scan(&c.ID, &c.VinculoID, &c.DataOcorrencia, &c.Tipo, &c.NumeroCAT, &c.CID, &c.Descricao, &c.HouveAfastamento, &c.CreatedAt)
	return c, mapErr(err)
}

func (r *Repository) ListCATs(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.CAT, error) {
	rows, err := db.Query(ctx, `
		SELECT id, vinculo_id, data_ocorrencia, tipo, numero_cat, cid, descricao, houve_afastamento, created_at
		FROM sesmt_cats
		WHERE ($1::uuid IS NULL OR vinculo_id = $1)
		ORDER BY data_ocorrencia DESC LIMIT 200`, vinculoID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.CAT{}
	for rows.Next() {
		var c domain.CAT
		if err := rows.Scan(&c.ID, &c.VinculoID, &c.DataOcorrencia, &c.Tipo, &c.NumeroCAT, &c.CID, &c.Descricao, &c.HouveAfastamento, &c.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) CreateRisco(ctx context.Context, db database.DBTX, ar domain.AmbienteRisco) (domain.AmbienteRisco, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO sesmt_ambientes_riscos (unidade_id, cargo_id, agente_codigo, agente_descricao, intensidade, epi_eficaz, epc_eficaz, vigencia_inicio, vigencia_fim)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9::date)
		RETURNING id, unidade_id, cargo_id, agente_codigo, agente_descricao, intensidade, epi_eficaz, epc_eficaz, to_char(vigencia_inicio, 'YYYY-MM-DD'), to_char(vigencia_fim, 'YYYY-MM-DD'), created_at`,
		ar.UnidadeID, ar.CargoID, ar.AgenteCodigo, ar.AgenteDescricao, ar.Intensidade, ar.EPIEficaz, ar.EPCEficaz, ar.VigenciaInicio, ar.VigenciaFim,
	).Scan(&ar.ID, &ar.UnidadeID, &ar.CargoID, &ar.AgenteCodigo, &ar.AgenteDescricao, &ar.Intensidade, &ar.EPIEficaz, &ar.EPCEficaz, &ar.VigenciaInicio, &ar.VigenciaFim, &ar.CreatedAt)
	return ar, mapErr(err)
}

func (r *Repository) ListRiscos(ctx context.Context, db database.DBTX) ([]domain.AmbienteRisco, error) {
	rows, err := db.Query(ctx, `
		SELECT id, unidade_id, cargo_id, agente_codigo, agente_descricao, intensidade, epi_eficaz, epc_eficaz, to_char(vigencia_inicio, 'YYYY-MM-DD'), to_char(vigencia_fim, 'YYYY-MM-DD'), created_at
		FROM sesmt_ambientes_riscos
		ORDER BY vigencia_inicio DESC LIMIT 200`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.AmbienteRisco{}
	for rows.Next() {
		var ar domain.AmbienteRisco
		if err := rows.Scan(&ar.ID, &ar.UnidadeID, &ar.CargoID, &ar.AgenteCodigo, &ar.AgenteDescricao, &ar.Intensidade, &ar.EPIEficaz, &ar.EPCEficaz, &ar.VigenciaInicio, &ar.VigenciaFim, &ar.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, ar)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) CreateEPIEntrega(ctx context.Context, db database.DBTX, e domain.EPIEntrega) (domain.EPIEntrega, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO sesmt_epis_entregas (vinculo_id, ca_numero, descricao_epi, quantidade, data_entrega, validade_ca, referencia_almoxarifado_id)
		VALUES ($1, $2, $3, $4, $5::date, $6::date, $7)
		RETURNING id, vinculo_id, ca_numero, descricao_epi, quantidade, to_char(data_entrega, 'YYYY-MM-DD'), to_char(validade_ca, 'YYYY-MM-DD'), referencia_almoxarifado_id, created_at`,
		e.VinculoID, e.CANumero, e.DescricaoEPI, e.Quantidade, e.DataEntrega, e.ValidadeCA, e.ReferenciaAlmoxarifadoID,
	).Scan(&e.ID, &e.VinculoID, &e.CANumero, &e.DescricaoEPI, &e.Quantidade, &e.DataEntrega, &e.ValidadeCA, &e.ReferenciaAlmoxarifadoID, &e.CreatedAt)
	return e, mapErr(err)
}

func (r *Repository) ListEPIEntregas(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.EPIEntrega, error) {
	rows, err := db.Query(ctx, `
		SELECT id, vinculo_id, ca_numero, descricao_epi, quantidade, to_char(data_entrega, 'YYYY-MM-DD'), to_char(validade_ca, 'YYYY-MM-DD'), referencia_almoxarifado_id, created_at
		FROM sesmt_epis_entregas
		WHERE ($1::uuid IS NULL OR vinculo_id = $1)
		ORDER BY data_entrega DESC LIMIT 200`, vinculoID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.EPIEntrega{}
	for rows.Next() {
		var e domain.EPIEntrega
		if err := rows.Scan(&e.ID, &e.VinculoID, &e.CANumero, &e.DescricaoEPI, &e.Quantidade, &e.DataEntrega, &e.ValidadeCA, &e.ReferenciaAlmoxarifadoID, &e.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, e)
	}
	return out, mapErr(rows.Err())
}

func (r *Repository) FindVinculoAtivoByPessoa(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT id FROM rh_vinculos
		WHERE pessoa_id = $1 AND situacao <> 'desligado'
		ORDER BY data_admissao DESC LIMIT 1`, pessoaID).Scan(&id)
	return id, mapErr(err)
}

func (r *Repository) ExistsEPIByReferencia(ctx context.Context, db database.DBTX, refID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sesmt_epis_entregas WHERE referencia_almoxarifado_id = $1)`, refID).Scan(&ok)
	return ok, mapErr(err)
}

func (r *Repository) CreateTreinamento(ctx context.Context, db database.DBTX, t domain.Treinamento) (domain.Treinamento, error) {
	err := db.QueryRow(ctx, `
		INSERT INTO sesmt_treinamentos (vinculo_id, nr_codigo, titulo, carga_horaria, data_realizacao, validade, ministrante, certificado_numero)
		VALUES ($1, $2, $3, $4, $5::date, $6::date, $7, $8)
		RETURNING id, vinculo_id, nr_codigo, titulo, carga_horaria, to_char(data_realizacao, 'YYYY-MM-DD'), to_char(validade, 'YYYY-MM-DD'), ministrante, certificado_numero, created_at`,
		t.VinculoID, t.NRCodigo, t.Titulo, t.CargaHoraria, t.DataRealizacao, t.Validade, t.Ministrante, t.CertificadoNumero,
	).Scan(&t.ID, &t.VinculoID, &t.NRCodigo, &t.Titulo, &t.CargaHoraria, &t.DataRealizacao, &t.Validade, &t.Ministrante, &t.CertificadoNumero, &t.CreatedAt)
	return t, mapErr(err)
}

func (r *Repository) ListTreinamentos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.Treinamento, error) {
	rows, err := db.Query(ctx, `
		SELECT id, vinculo_id, nr_codigo, titulo, carga_horaria, to_char(data_realizacao, 'YYYY-MM-DD'), to_char(validade, 'YYYY-MM-DD'), ministrante, certificado_numero, created_at
		FROM sesmt_treinamentos
		WHERE ($1::uuid IS NULL OR vinculo_id = $1)
		ORDER BY data_realizacao DESC LIMIT 200`, vinculoID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Treinamento{}
	for rows.Next() {
		var t domain.Treinamento
		if err := rows.Scan(&t.ID, &t.VinculoID, &t.NRCodigo, &t.Titulo, &t.CargaHoraria, &t.DataRealizacao, &t.Validade, &t.Ministrante, &t.CertificadoNumero, &t.CreatedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, t)
	}
	return out, mapErr(rows.Err())
}
