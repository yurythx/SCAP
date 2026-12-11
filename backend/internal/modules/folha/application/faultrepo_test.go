package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
)

type innerRepo = domain.Repository

var errBoom = errors.New("falha simulada no repositório")

// faultRepo envolve o repositório real: na chamada failAt devolve erro; depois
// da chamada poisonAt "envenena" a transação (a instrução SQL seguinte — do
// repositório, do outbox ou da auditoria — falha). noTx marca veneno em
// leitura fora de transação, onde não há instrução seguinte na mesma conexão.
type faultRepo struct {
	inner                   innerRepo
	calls, failAt, poisonAt int
	trace                   []string
	noTx                    bool
}

func (fr *faultRepo) hook(name string) error {
	fr.calls++
	fr.trace = append(fr.trace, name)
	if fr.calls == fr.failAt {
		return errBoom
	}
	return nil
}

func (fr *faultRepo) post(ctx context.Context, db database.DBTX) {
	if fr.calls != fr.poisonAt {
		return
	}
	if _, inTx := db.(pgx.Tx); !inTx {
		fr.noTx = true
		return
	}
	_, _ = db.Exec(ctx, `SELECT 1/0`)
}

func (fr *faultRepo) ListRubricas(ctx context.Context, db database.DBTX) ([]domain.Rubrica, error) {
	if err := fr.hook("ListRubricas"); err != nil {
		var z0 []domain.Rubrica
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListRubricas(ctx, db)
}

func (fr *faultRepo) CriarRubrica(ctx context.Context, db database.DBTX, x domain.Rubrica) (domain.Rubrica, error) {
	if err := fr.hook("CriarRubrica"); err != nil {
		var z0 domain.Rubrica
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CriarRubrica(ctx, db, x)
}

func (fr *faultRepo) EnsureRubricaSistema(ctx context.Context, db database.DBTX, codigo string, nome string, natureza string, esocial string, inss bool, irrf bool, fgts bool) (uuid.UUID, error) {
	if err := fr.hook("EnsureRubricaSistema"); err != nil {
		var z0 uuid.UUID
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.EnsureRubricaSistema(ctx, db, codigo, nome, natureza, esocial, inss, irrf, fgts)
}

func (fr *faultRepo) ListCompetencias(ctx context.Context, db database.DBTX, escopo auth.EscopoSQL) ([]domain.Competencia, error) {
	if err := fr.hook("ListCompetencias"); err != nil {
		var z0 []domain.Competencia
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListCompetencias(ctx, db, escopo)
}

func (fr *faultRepo) GetCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Competencia, error) {
	if err := fr.hook("GetCompetencia"); err != nil {
		var z0 domain.Competencia
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetCompetencia(ctx, db, id)
}

func (fr *faultRepo) ReabrirCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID) error {
	if err := fr.hook("ReabrirCompetencia"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.ReabrirCompetencia(ctx, db, id)
}

func (fr *faultRepo) CriarCompetencia(ctx context.Context, db database.DBTX, x domain.Competencia) (domain.Competencia, error) {
	if err := fr.hook("CriarCompetencia"); err != nil {
		var z0 domain.Competencia
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CriarCompetencia(ctx, db, x)
}

func (fr *faultRepo) GetCompetenciaForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Competencia, error) {
	if err := fr.hook("GetCompetenciaForUpdate"); err != nil {
		var z0 domain.Competencia
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetCompetenciaForUpdate(ctx, db, id)
}

func (fr *faultRepo) ListVinculosAtivos(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, inicio time.Time, fim time.Time) ([]domain.VinculoAtivo, error) {
	if err := fr.hook("ListVinculosAtivos"); err != nil {
		var z0 []domain.VinculoAtivo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListVinculosAtivos(ctx, db, entidadeID, inicio, fim)
}

func (fr *faultRepo) ListDependentesIRRF(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, inicio time.Time, fim time.Time) (map[uuid.UUID][]domain.DependenteIRRF, error) {
	if err := fr.hook("ListDependentesIRRF"); err != nil {
		var z0 map[uuid.UUID][]domain.DependenteIRRF
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListDependentesIRRF(ctx, db, entidadeID, inicio, fim)
}

func (fr *faultRepo) ListFeriasAprovadas(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, inicio time.Time, fim time.Time) (map[uuid.UUID][]domain.PeriodoFerias, error) {
	if err := fr.hook("ListFeriasAprovadas"); err != nil {
		var z0 map[uuid.UUID][]domain.PeriodoFerias
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListFeriasAprovadas(ctx, db, entidadeID, inicio, fim)
}

func (fr *faultRepo) ListLicencasMedicasAprovadas(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, inicio time.Time, fim time.Time) (map[uuid.UUID][]domain.PeriodoFerias, error) {
	if err := fr.hook("ListLicencasMedicasAprovadas"); err != nil {
		var z0 map[uuid.UUID][]domain.PeriodoFerias
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListLicencasMedicasAprovadas(ctx, db, entidadeID, inicio, fim)
}

func (fr *faultRepo) ListHorasFaltaHomologadas(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, competencia string) (map[uuid.UUID]float64, error) {
	if err := fr.hook("ListHorasFaltaHomologadas"); err != nil {
		var z0 map[uuid.UUID]float64
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListHorasFaltaHomologadas(ctx, db, entidadeID, competencia)
}

func (fr *faultRepo) ListOutras13DoAno(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, ano int, exceto uuid.UUID) ([]domain.Competencia, error) {
	if err := fr.hook("ListOutras13DoAno"); err != nil {
		var z0 []domain.Competencia
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListOutras13DoAno(ctx, db, entidadeID, ano, exceto)
}

func (fr *faultRepo) Adiantamentos13Pagos(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, ano int) (map[uuid.UUID]float64, error) {
	if err := fr.hook("Adiantamentos13Pagos"); err != nil {
		var z0 map[uuid.UUID]float64
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.Adiantamentos13Pagos(ctx, db, entidadeID, ano)
}

func (fr *faultRepo) ListLancamentosManuais(ctx context.Context, db database.DBTX, compID uuid.UUID) (map[uuid.UUID][]domain.LancamentoManual, error) {
	if err := fr.hook("ListLancamentosManuais"); err != nil {
		var z0 map[uuid.UUID][]domain.LancamentoManual
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListLancamentosManuais(ctx, db, compID)
}

func (fr *faultRepo) UpsertContracheque(ctx context.Context, db database.DBTX, c domain.Contracheque) (domain.Contracheque, error) {
	if err := fr.hook("UpsertContracheque"); err != nil {
		var z0 domain.Contracheque
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.UpsertContracheque(ctx, db, c)
}

func (fr *faultRepo) LimparItensAutomaticos(ctx context.Context, db database.DBTX, ccID uuid.UUID) error {
	if err := fr.hook("LimparItensAutomaticos"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.LimparItensAutomaticos(ctx, db, ccID)
}

func (fr *faultRepo) InserirItem(ctx context.Context, db database.DBTX, item domain.ItemFolha) (domain.ItemFolha, error) {
	if err := fr.hook("InserirItem"); err != nil {
		var z0 domain.ItemFolha
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.InserirItem(ctx, db, item)
}

func (fr *faultRepo) AtualizarTotaisCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID, bruto float64, descontos float64, liquido float64, fgts float64, inssPat float64, rppsPat float64) (domain.Competencia, error) {
	if err := fr.hook("AtualizarTotaisCompetencia"); err != nil {
		var z0 domain.Competencia
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.AtualizarTotaisCompetencia(ctx, db, id, bruto, descontos, liquido, fgts, inssPat, rppsPat)
}

func (fr *faultRepo) FecharCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID, ator string) (domain.Competencia, error) {
	if err := fr.hook("FecharCompetencia"); err != nil {
		var z0 domain.Competencia
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.FecharCompetencia(ctx, db, id, ator)
}

func (fr *faultRepo) ListContrachequesTx(ctx context.Context, db database.DBTX, compID uuid.UUID) ([]domain.Contracheque, error) {
	if err := fr.hook("ListContrachequesTx"); err != nil {
		var z0 []domain.Contracheque
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListContrachequesTx(ctx, db, compID)
}

func (fr *faultRepo) ListContracheques(ctx context.Context, db database.DBTX, compID uuid.UUID) ([]domain.Contracheque, error) {
	if err := fr.hook("ListContracheques"); err != nil {
		var z0 []domain.Contracheque
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListContracheques(ctx, db, compID)
}

func (fr *faultRepo) GetVinculo(ctx context.Context, db database.DBTX, vinculoID uuid.UUID) (domain.VinculoAtivo, error) {
	if err := fr.hook("GetVinculo"); err != nil {
		var z0 domain.VinculoAtivo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetVinculo(ctx, db, vinculoID)
}

func (fr *faultRepo) InserirEventoESocial(ctx context.Context, db database.DBTX, ev domain.EventoESocial) (domain.EventoESocial, error) {
	if err := fr.hook("InserirEventoESocial"); err != nil {
		var z0 domain.EventoESocial
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.InserirEventoESocial(ctx, db, ev)
}

func (fr *faultRepo) ListEventosESocial(ctx context.Context, db database.DBTX, compID uuid.UUID) ([]domain.EventoESocial, error) {
	if err := fr.hook("ListEventosESocial"); err != nil {
		var z0 []domain.EventoESocial
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListEventosESocial(ctx, db, compID)
}

func (fr *faultRepo) RemoverContrachequesFora(ctx context.Context, db database.DBTX, compID uuid.UUID, manter []uuid.UUID) error {
	if err := fr.hook("RemoverContrachequesFora"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.RemoverContrachequesFora(ctx, db, compID, manter)
}

func (fr *faultRepo) GetParametrosEntidade(ctx context.Context, db database.DBTX, entidadeID uuid.UUID) (domain.ParametrosEntidade, error) {
	if err := fr.hook("GetParametrosEntidade"); err != nil {
		var z0 domain.ParametrosEntidade
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetParametrosEntidade(ctx, db, entidadeID)
}

func (fr *faultRepo) UpsertParametrosEntidade(ctx context.Context, db database.DBTX, p domain.ParametrosEntidade) (domain.ParametrosEntidade, error) {
	if err := fr.hook("UpsertParametrosEntidade"); err != nil {
		var z0 domain.ParametrosEntidade
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.UpsertParametrosEntidade(ctx, db, p)
}
