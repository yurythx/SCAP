package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/platform/database"
)

type Repository struct{}

func NewRepository() *Repository { return &Repository{} }

var _ domain.Repository = (*Repository)(nil)

func wrap(op string, err error) error {
	switch {
	case err == nil:
		return nil
	case database.IsNoRows(err):
		return domain.ErrNaoEncontrado
	case database.IsUniqueViolation(err):
		return domain.ErrConflito
	case database.IsForeignKeyViolation(err), database.IsCheckViolation(err):
		return fmt.Errorf("%w: %v", domain.ErrInvalido, err)
	default:
		return fmt.Errorf("rh: %s: %w", op, err)
	}
}

func (r *Repository) ListCargos(ctx context.Context, db database.DBTX) ([]domain.Cargo, error) {
	rows, err := db.Query(ctx, `SELECT id, codigo, nome, cbo, salario_base, ativo, created_at, updated_at FROM public.rh_cargos ORDER BY nome`)
	if err != nil {
		return nil, wrap("list cargos", err)
	}
	defer rows.Close()
	out := []domain.Cargo{}
	for rows.Next() {
		var c domain.Cargo
		if err := rows.Scan(&c.ID, &c.Codigo, &c.Nome, &c.CBO, &c.SalarioBase, &c.Ativo, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, wrap("scan cargo", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repository) CreateCargo(ctx context.Context, db database.DBTX, c domain.Cargo) (domain.Cargo, error) {
	var out domain.Cargo
	err := db.QueryRow(ctx, `
		INSERT INTO public.rh_cargos (codigo, nome, cbo, salario_base, ativo)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, codigo, nome, cbo, salario_base, ativo, created_at, updated_at`,
		c.Codigo, c.Nome, c.CBO, c.SalarioBase, c.Ativo).
		Scan(&out.ID, &out.Codigo, &out.Nome, &out.CBO, &out.SalarioBase, &out.Ativo, &out.CreatedAt, &out.UpdatedAt)
	return out, wrap("create cargo", err)
}

const vinculoCols = `id, pessoa_id, entidade_id, unidade_id, departamento_id, cargo_id, matricula,
	regime_trabalho, regime_previdencia, carga_horaria_semanal, salario_mensal, data_admissao,
	data_desligamento, situacao, ctps_numero, ctps_serie, nit_pis, created_at, updated_at`

func scanVinculo(row interface{ Scan(...any) error }) (domain.Vinculo, error) {
	var v domain.Vinculo
	var adm time.Time
	var desl *time.Time
	err := row.Scan(&v.ID, &v.PessoaID, &v.EntidadeID, &v.UnidadeID, &v.DepartamentoID, &v.CargoID, &v.Matricula,
		&v.RegimeTrabalho, &v.RegimePrevidencia, &v.CargaHorariaSemanal, &v.SalarioMensal, &adm,
		&desl, &v.Situacao, &v.CTPSNumero, &v.CTPSSerie, &v.NITPIS, &v.CreatedAt, &v.UpdatedAt)
	if err == nil {
		v.DataAdmissao = adm.Format("2006-01-02")
		if desl != nil {
			s := desl.Format("2006-01-02")
			v.DataDesligamento = &s
		}
	}
	return v, err
}

// ListVinculos lista os vínculos no escopo da identidade, com busca por nome,
// matrícula ou CPF do servidor, filtro de situação e entidade, paginado.
func (r *Repository) ListVinculos(ctx context.Context, db database.DBTX, f domain.FiltroVinculos, p pagination.Params) ([]domain.Vinculo, int64, error) {
	like, doc := database.PadraoBusca(f.Texto)
	rows, err := db.Query(ctx, `
		SELECT v.id, v.pessoa_id, v.entidade_id, v.unidade_id, v.departamento_id, v.cargo_id, v.matricula,
			v.regime_trabalho, v.regime_previdencia, v.carga_horaria_semanal, v.salario_mensal, v.data_admissao,
			v.data_desligamento, v.situacao, v.ctps_numero, v.ctps_serie, v.nit_pis, v.created_at, v.updated_at,
			COALESCE(p.nome, ''), COALESCE(p.documento, ''), count(*) OVER ()
		FROM public.rh_vinculos v
		LEFT JOIN public.pessoas p ON p.id = v.pessoa_id
		WHERE ($1 OR v.entidade_id = ANY($2) OR v.unidade_id = ANY($3))
		  AND ($4::uuid IS NULL OR v.entidade_id = $4)
		  AND ($5 = '' OR v.situacao = $5)
		  AND ($6 = '' OR p.nome ILIKE $6 OR v.matricula ILIKE $6 OR ($7 <> '' AND p.documento = $7))
		ORDER BY lower(p.nome), v.matricula, v.id
		LIMIT $8 OFFSET $9`,
		f.Escopo.Todos, f.Escopo.Entidades, f.Escopo.Unidades, f.EntidadeID, f.Situacao, like, doc, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, wrap("list vinculos", err)
	}
	defer rows.Close()
	out := []domain.Vinculo{}
	var total int64
	for rows.Next() {
		var v domain.Vinculo
		var adm time.Time
		var desl *time.Time
		if err := rows.Scan(&v.ID, &v.PessoaID, &v.EntidadeID, &v.UnidadeID, &v.DepartamentoID, &v.CargoID, &v.Matricula,
			&v.RegimeTrabalho, &v.RegimePrevidencia, &v.CargaHorariaSemanal, &v.SalarioMensal, &adm,
			&desl, &v.Situacao, &v.CTPSNumero, &v.CTPSSerie, &v.NITPIS, &v.CreatedAt, &v.UpdatedAt,
			&v.PessoaNome, &v.PessoaDocumento, &total); err != nil {
			return nil, 0, wrap("scan vinculo", err)
		}
		v.DataAdmissao = adm.Format("2006-01-02")
		if desl != nil {
			d := desl.Format("2006-01-02")
			v.DataDesligamento = &d
		}
		out = append(out, v)
	}
	return out, total, wrap("list vinculos", rows.Err())
}

// ListVinculosDaPessoa devolve todos os vínculos de uma pessoa (o escopo de
// operações por servidor, como dependentes, é decidido sobre eles).
func (r *Repository) ListVinculosDaPessoa(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) ([]domain.Vinculo, error) {
	rows, err := db.Query(ctx, `SELECT `+vinculoCols+` FROM public.rh_vinculos WHERE pessoa_id = $1 ORDER BY data_admissao, id`, pessoaID)
	if err != nil {
		return nil, wrap("list vinculos da pessoa", err)
	}
	defer rows.Close()
	out := []domain.Vinculo{}
	for rows.Next() {
		v, err := scanVinculo(rows)
		if err != nil {
			return nil, wrap("scan vinculo", err)
		}
		out = append(out, v)
	}
	return out, wrap("list vinculos da pessoa", rows.Err())
}

func (r *Repository) GetVinculo(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Vinculo, error) {
	v, err := scanVinculo(db.QueryRow(ctx, `SELECT `+vinculoCols+` FROM public.rh_vinculos WHERE id = $1`, id))
	return v, wrap("get vinculo", err)
}

func (r *Repository) CreateVinculo(ctx context.Context, db database.DBTX, v domain.Vinculo) (domain.Vinculo, error) {
	adm, _ := time.Parse("2006-01-02", v.DataAdmissao)
	out, err := scanVinculo(db.QueryRow(ctx, `
		INSERT INTO public.rh_vinculos
			(pessoa_id, entidade_id, unidade_id, departamento_id, cargo_id, matricula, regime_trabalho,
			 regime_previdencia, carga_horaria_semanal, salario_mensal, data_admissao, situacao, ctps_numero, ctps_serie, nit_pis)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		RETURNING `+vinculoCols,
		v.PessoaID, v.EntidadeID, v.UnidadeID, v.DepartamentoID, v.CargoID, v.Matricula, v.RegimeTrabalho,
		v.RegimePrevidencia, v.CargaHorariaSemanal, v.SalarioMensal, adm, v.Situacao, v.CTPSNumero, v.CTPSSerie, v.NITPIS))
	return out, wrap("create vinculo", err)
}

func scanAfastamento(row interface{ Scan(...any) error }) (domain.Afastamento, error) {
	var a domain.Afastamento
	var ini, fim time.Time
	err := row.Scan(&a.ID, &a.VinculoID, &a.Tipo, &ini, &fim, &a.Status, &a.Observacao, &a.FluxoInstanciaID, &a.CreatedAt, &a.UpdatedAt)
	if err == nil {
		a.Inicio = ini.Format("2006-01-02")
		a.Fim = fim.Format("2006-01-02")
	}
	return a, err
}

// ListAfastamentos lista os afastamentos cujo vínculo está no escopo da
// identidade, mais recentes primeiro, paginado.
func (r *Repository) ListAfastamentos(ctx context.Context, db database.DBTX, f domain.FiltroAfastamentos, p pagination.Params) ([]domain.Afastamento, int64, error) {
	rows, err := db.Query(ctx, `
		SELECT a.id, a.vinculo_id, a.tipo, a.inicio, a.fim, a.status, a.observacao, a.fluxo_instancia_id, a.created_at, a.updated_at,
			v.matricula, COALESCE(p.nome, ''), count(*) OVER ()
		FROM public.rh_afastamentos a
		JOIN public.rh_vinculos v ON v.id = a.vinculo_id
		LEFT JOIN public.pessoas p ON p.id = v.pessoa_id
		WHERE ($1 OR v.entidade_id = ANY($2) OR v.unidade_id = ANY($3))
		  AND ($4::uuid IS NULL OR a.vinculo_id = $4)
		  AND ($5 = '' OR a.status = $5)
		ORDER BY a.inicio DESC, a.id
		LIMIT $6 OFFSET $7`,
		f.Escopo.Todos, f.Escopo.Entidades, f.Escopo.Unidades, f.VinculoID, f.Status, p.Limit(), p.Offset())
	if err != nil {
		return nil, 0, wrap("list afastamentos", err)
	}
	defer rows.Close()
	out := []domain.Afastamento{}
	var total int64
	for rows.Next() {
		var a domain.Afastamento
		var ini, fim time.Time
		if err := rows.Scan(&a.ID, &a.VinculoID, &a.Tipo, &ini, &fim, &a.Status, &a.Observacao, &a.FluxoInstanciaID, &a.CreatedAt, &a.UpdatedAt,
			&a.VinculoMatricula, &a.PessoaNome, &total); err != nil {
			return nil, 0, wrap("scan afastamento", err)
		}
		a.Inicio = ini.Format("2006-01-02")
		a.Fim = fim.Format("2006-01-02")
		out = append(out, a)
	}
	return out, total, wrap("list afastamentos", rows.Err())
}

// GetAfastamento lê um afastamento pelo id.
func (r *Repository) GetAfastamento(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Afastamento, error) {
	a, err := scanAfastamento(db.QueryRow(ctx, `
		SELECT id, vinculo_id, tipo, inicio, fim, status, observacao, fluxo_instancia_id, created_at, updated_at
		FROM public.rh_afastamentos WHERE id = $1`, id))
	return a, wrap("get afastamento", err)
}

func (r *Repository) CreateAfastamento(ctx context.Context, db database.DBTX, a domain.Afastamento) (domain.Afastamento, error) {
	ini, _ := time.Parse("2006-01-02", a.Inicio)
	fim, _ := time.Parse("2006-01-02", a.Fim)
	out, err := scanAfastamento(db.QueryRow(ctx, `
		INSERT INTO public.rh_afastamentos (vinculo_id, tipo, inicio, fim, status, observacao, fluxo_instancia_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING id, vinculo_id, tipo, inicio, fim, status, observacao, fluxo_instancia_id, created_at, updated_at`,
		a.VinculoID, a.Tipo, ini, fim, domain.AfastamentoSolicitado, a.Observacao, a.FluxoInstanciaID))
	return out, wrap("create afastamento", err)
}

func (r *Repository) HasAfastamentoSobreposto(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, inicio, fim string) (bool, error) {
	ini, _ := time.Parse("2006-01-02", inicio)
	f, _ := time.Parse("2006-01-02", fim)
	var exists bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM public.rh_afastamentos
			WHERE vinculo_id = $1
			  AND status IN ('solicitado', 'aprovado')
			  AND inicio <= $3 AND fim >= $2
		)`, vinculoID, ini, f).Scan(&exists)
	return exists, wrap("overlap afastamento", err)
}

func (r *Repository) DecidirAfastamento(ctx context.Context, db database.DBTX, id uuid.UUID, status, obs string) (domain.Afastamento, error) {
	out, err := scanAfastamento(db.QueryRow(ctx, `
		UPDATE public.rh_afastamentos
		SET status = $2, observacao = CASE WHEN $3 <> '' THEN $3 ELSE observacao END, updated_at = now()
		WHERE id = $1 AND status = 'solicitado'
		RETURNING id, vinculo_id, tipo, inicio, fim, status, observacao, fluxo_instancia_id, created_at, updated_at`,
		id, status, obs))
	if database.IsNoRows(err) {
		var atual string
		if qerr := db.QueryRow(ctx, `SELECT status FROM public.rh_afastamentos WHERE id = $1`, id).Scan(&atual); qerr == nil {
			return domain.Afastamento{}, fmt.Errorf("%w: afastamento já se encontra %s", domain.ErrConflito, atual)
		}
		return domain.Afastamento{}, domain.ErrNaoEncontrado
	}
	return out, wrap("decidir afastamento", err)
}

func (r *Repository) UpdateVinculoSituacao(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, situacao string) error {
	_, err := db.Exec(ctx, `UPDATE public.rh_vinculos SET situacao = $2, updated_at = now() WHERE id = $1`, vinculoID, situacao)
	return wrap("update vinculo situacao", err)
}

// SincronizarSituacaoAfastamentos atualiza os vínculos não desligados para
// refletir afastamentos aprovados em curso na data informada (AAAA-MM-DD) e
// retorna a 'ativo' os vínculos cujo afastamento já se encerrou.
func (r *Repository) SincronizarSituacaoAfastamentos(ctx context.Context, db database.DBTX, hoje string) (int, error) {
	t1, err := db.Exec(ctx, `
		UPDATE public.rh_vinculos v
		SET situacao = CASE WHEN a.tipo = 'ferias' THEN 'ferias' ELSE 'afastado' END,
		    updated_at = now()
		FROM public.rh_afastamentos a
		WHERE a.vinculo_id = v.id
		  AND a.status = 'aprovado'
		  AND $1::date BETWEEN a.inicio AND a.fim
		  AND v.situacao <> 'desligado'
		  AND v.situacao <> CASE WHEN a.tipo = 'ferias' THEN 'ferias' ELSE 'afastado' END`, hoje)
	if err != nil {
		return 0, wrap("sincronizar inicio afastamentos", err)
	}
	t2, err := db.Exec(ctx, `
		UPDATE public.rh_vinculos v
		SET situacao = 'ativo', updated_at = now()
		WHERE v.situacao IN ('ferias', 'afastado')
		  AND NOT EXISTS (
		      SELECT 1 FROM public.rh_afastamentos a
		      WHERE a.vinculo_id = v.id
		        AND a.status = 'aprovado'
		        AND $1::date BETWEEN a.inicio AND a.fim
		  )`, hoje)
	if err != nil {
		return 0, wrap("sincronizar fim afastamentos", err)
	}
	return int(t1.RowsAffected() + t2.RowsAffected()), nil
}

func (r *Repository) GetPessoaNome(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (string, error) {
	var nome string
	err := db.QueryRow(ctx, `SELECT nome FROM public.pessoas WHERE id = $1`, pessoaID).Scan(&nome)
	return nome, wrap("get pessoa nome", err)
}

func (r *Repository) GetPessoaNascimento(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (*time.Time, error) {
	var nasc *time.Time
	err := db.QueryRow(ctx, `SELECT nascimento FROM public.pessoas WHERE id = $1`, pessoaID).Scan(&nasc)
	return nasc, wrap("get pessoa nascimento", err)
}

const dependenteCols = `d.id, d.servidor_pessoa_id, d.dependente_pessoa_id, p.nome, d.parentesco, d.deduz_irrf,
	d.universitario, d.incapaz, d.inicio, d.fim, d.created_at, d.updated_at`

func scanDependente(row interface{ Scan(...any) error }) (domain.Dependente, error) {
	var d domain.Dependente
	var ini time.Time
	var fim *time.Time
	err := row.Scan(&d.ID, &d.ServidorPessoaID, &d.DependentePessoaID, &d.DependenteNome, &d.Parentesco, &d.DeduzIRRF,
		&d.Universitario, &d.Incapaz, &ini, &fim, &d.CreatedAt, &d.UpdatedAt)
	if err == nil {
		d.Inicio = ini.Format(time.DateOnly)
		if fim != nil {
			f := fim.Format(time.DateOnly)
			d.Fim = &f
		}
	}
	return d, err
}

func (r *Repository) ListDependentes(ctx context.Context, db database.DBTX, servidorPessoaID uuid.UUID) ([]domain.Dependente, error) {
	rows, err := db.Query(ctx, `SELECT `+dependenteCols+`
		FROM public.rh_dependentes d JOIN public.pessoas p ON p.id = d.dependente_pessoa_id
		WHERE d.servidor_pessoa_id = $1 ORDER BY d.inicio, p.nome`, servidorPessoaID)
	if err != nil {
		return nil, wrap("list dependentes", err)
	}
	defer rows.Close()
	out := []domain.Dependente{}
	for rows.Next() {
		d, err := scanDependente(rows)
		if err != nil {
			return nil, wrap("scan dependente", err)
		}
		out = append(out, d)
	}
	return out, wrap("list dependentes", rows.Err())
}

func (r *Repository) GetDependente(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Dependente, error) {
	d, err := scanDependente(db.QueryRow(ctx, `SELECT `+dependenteCols+`
		FROM public.rh_dependentes d JOIN public.pessoas p ON p.id = d.dependente_pessoa_id WHERE d.id = $1`, id))
	return d, wrap("get dependente", err)
}

func (r *Repository) CreateDependente(ctx context.Context, db database.DBTX, d domain.Dependente) (domain.Dependente, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO public.rh_dependentes (servidor_pessoa_id, dependente_pessoa_id, parentesco, deduz_irrf, universitario, incapaz, inicio, fim)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		d.ServidorPessoaID, d.DependentePessoaID, d.Parentesco, d.DeduzIRRF, d.Universitario, d.Incapaz, d.Inicio, d.Fim).Scan(&id)
	if err != nil {
		return domain.Dependente{}, wrap("create dependente", err)
	}
	return r.GetDependente(ctx, db, id)
}

func (r *Repository) EncerrarDependente(ctx context.Context, db database.DBTX, id uuid.UUID, fim string) (domain.Dependente, error) {
	tag, err := db.Exec(ctx, `UPDATE public.rh_dependentes SET fim = $2, updated_at = now() WHERE id = $1`, id, fim)
	if err != nil {
		return domain.Dependente{}, wrap("encerrar dependente", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.Dependente{}, domain.ErrNaoEncontrado
	}
	return r.GetDependente(ctx, db, id)
}
