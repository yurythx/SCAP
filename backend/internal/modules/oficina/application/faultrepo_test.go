package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/oficina/domain"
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

func (fr *faultRepo) CreateOS(ctx context.Context, db database.DBTX, os domain.OrdemServico) (domain.OrdemServico, error) {
	if err := fr.hook("CreateOS"); err != nil {
		var z0 domain.OrdemServico
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateOS(ctx, db, os)
}

func (fr *faultRepo) ListOS(ctx context.Context, db database.DBTX, f domain.FiltroOS, p pagination.Params) ([]domain.OrdemServico, int64, error) {
	if err := fr.hook("ListOS"); err != nil {
		var z0 []domain.OrdemServico
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListOS(ctx, db, f, p)
}

func (fr *faultRepo) SituacaoVeiculo(ctx context.Context, db database.DBTX, veiculoID uuid.UUID) (string, error) {
	if err := fr.hook("SituacaoVeiculo"); err != nil {
		var z0 string
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.SituacaoVeiculo(ctx, db, veiculoID)
}

func (fr *faultRepo) GetOSForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.OrdemServico, error) {
	if err := fr.hook("GetOSForUpdate"); err != nil {
		var z0 domain.OrdemServico
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetOSForUpdate(ctx, db, id)
}

func (fr *faultRepo) LookupAlmoxCustoMedio(ctx context.Context, db database.DBTX, itemID uuid.UUID) (float64, error) {
	if err := fr.hook("LookupAlmoxCustoMedio"); err != nil {
		var z0 float64
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.LookupAlmoxCustoMedio(ctx, db, itemID)
}

func (fr *faultRepo) AddOSItem(ctx context.Context, db database.DBTX, it domain.OSItem) (domain.OSItem, error) {
	if err := fr.hook("AddOSItem"); err != nil {
		var z0 domain.OSItem
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.AddOSItem(ctx, db, it)
}

func (fr *faultRepo) ConcluirOS(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.OrdemServico, error) {
	if err := fr.hook("ConcluirOS"); err != nil {
		var z0 domain.OrdemServico
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ConcluirOS(ctx, db, id)
}

func (fr *faultRepo) CreatePneu(ctx context.Context, db database.DBTX, p domain.Pneu) (domain.Pneu, error) {
	if err := fr.hook("CreatePneu"); err != nil {
		var z0 domain.Pneu
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreatePneu(ctx, db, p)
}

func (fr *faultRepo) ListPneus(ctx context.Context, db database.DBTX, f domain.FiltroPneus, p pagination.Params) ([]domain.Pneu, int64, error) {
	if err := fr.hook("ListPneus"); err != nil {
		var z0 []domain.Pneu
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListPneus(ctx, db, f, p)
}
