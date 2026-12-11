package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/frequencia/domain"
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

func (fr *faultRepo) CreateMarcacao(ctx context.Context, db database.DBTX, m domain.Marcacao) (domain.Marcacao, error) {
	if err := fr.hook("CreateMarcacao"); err != nil {
		var z0 domain.Marcacao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateMarcacao(ctx, db, m)
}

func (fr *faultRepo) ListMarcacoes(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.Marcacao, error) {
	if err := fr.hook("ListMarcacoes"); err != nil {
		var z0 []domain.Marcacao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListMarcacoes(ctx, db, vinculoID)
}

func (fr *faultRepo) CreateAbono(ctx context.Context, db database.DBTX, a domain.Abono) (domain.Abono, error) {
	if err := fr.hook("CreateAbono"); err != nil {
		var z0 domain.Abono
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateAbono(ctx, db, a)
}

func (fr *faultRepo) ListAbonos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.Abono, error) {
	if err := fr.hook("ListAbonos"); err != nil {
		var z0 []domain.Abono
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListAbonos(ctx, db, vinculoID)
}

func (fr *faultRepo) DecidirAbono(ctx context.Context, db database.DBTX, id uuid.UUID, status string, obs string) (domain.Abono, error) {
	if err := fr.hook("DecidirAbono"); err != nil {
		var z0 domain.Abono
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.DecidirAbono(ctx, db, id, status, obs)
}

func (fr *faultRepo) CompetenciaHomologada(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) (bool, error) {
	if err := fr.hook("CompetenciaHomologada"); err != nil {
		var z0 bool
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CompetenciaHomologada(ctx, db, vinculoID, competencia)
}

func (fr *faultRepo) ListMarcacoesCompetencia(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) ([]domain.Marcacao, error) {
	if err := fr.hook("ListMarcacoesCompetencia"); err != nil {
		var z0 []domain.Marcacao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListMarcacoesCompetencia(ctx, db, vinculoID, competencia)
}

func (fr *faultRepo) ListAbonosAprovadosPorDia(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) (map[string]int, error) {
	if err := fr.hook("ListAbonosAprovadosPorDia"); err != nil {
		var z0 map[string]int
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListAbonosAprovadosPorDia(ctx, db, vinculoID, competencia)
}

func (fr *faultRepo) GetJornadaDiariaVinculo(ctx context.Context, db database.DBTX, vinculoID uuid.UUID) (float64, error) {
	if err := fr.hook("GetJornadaDiariaVinculo"); err != nil {
		var z0 float64
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetJornadaDiariaVinculo(ctx, db, vinculoID)
}

func (fr *faultRepo) CreateEspelho(ctx context.Context, db database.DBTX, e domain.Espelho) (domain.Espelho, error) {
	if err := fr.hook("CreateEspelho"); err != nil {
		var z0 domain.Espelho
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateEspelho(ctx, db, e)
}

func (fr *faultRepo) ListEspelhos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.Espelho, error) {
	if err := fr.hook("ListEspelhos"); err != nil {
		var z0 []domain.Espelho
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListEspelhos(ctx, db, vinculoID)
}

func (fr *faultRepo) HomologarEspelho(ctx context.Context, db database.DBTX, id uuid.UUID, actor string) (domain.Espelho, error) {
	if err := fr.hook("HomologarEspelho"); err != nil {
		var z0 domain.Espelho
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.HomologarEspelho(ctx, db, id, actor)
}

func (fr *faultRepo) GetEspelhoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Espelho, error) {
	if err := fr.hook("GetEspelhoForUpdate"); err != nil {
		var z0 domain.Espelho
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetEspelhoForUpdate(ctx, db, id)
}

func (fr *faultRepo) AtualizarHorasEspelho(ctx context.Context, db database.DBTX, e domain.Espelho) error {
	if err := fr.hook("AtualizarHorasEspelho"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.AtualizarHorasEspelho(ctx, db, e)
}
