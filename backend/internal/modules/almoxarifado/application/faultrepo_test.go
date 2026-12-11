package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/almoxarifado/domain"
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

func (fr *faultRepo) CreateItem(ctx context.Context, db database.DBTX, it domain.Item) (domain.Item, error) {
	if err := fr.hook("CreateItem"); err != nil {
		var z0 domain.Item
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateItem(ctx, db, it)
}

func (fr *faultRepo) GetItemForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Item, error) {
	if err := fr.hook("GetItemForUpdate"); err != nil {
		var z0 domain.Item
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetItemForUpdate(ctx, db, id)
}

func (fr *faultRepo) UpdateItem(ctx context.Context, db database.DBTX, it domain.Item) (domain.Item, error) {
	if err := fr.hook("UpdateItem"); err != nil {
		var z0 domain.Item
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.UpdateItem(ctx, db, it)
}

func (fr *faultRepo) UpdateSaldoCusto(ctx context.Context, db database.DBTX, id uuid.UUID, saldo float64, custoMedio float64) error {
	if err := fr.hook("UpdateSaldoCusto"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.UpdateSaldoCusto(ctx, db, id, saldo, custoMedio)
}

func (fr *faultRepo) ListItens(ctx context.Context, db database.DBTX, f domain.FiltroItens, p pagination.Params) ([]domain.Item, int64, error) {
	if err := fr.hook("ListItens"); err != nil {
		var z0 []domain.Item
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListItens(ctx, db, f, p)
}

func (fr *faultRepo) CreateMovimentacao(ctx context.Context, db database.DBTX, m domain.Movimentacao) (domain.Movimentacao, error) {
	if err := fr.hook("CreateMovimentacao"); err != nil {
		var z0 domain.Movimentacao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateMovimentacao(ctx, db, m)
}

func (fr *faultRepo) ListMovimentacoes(ctx context.Context, db database.DBTX, f domain.FiltroMovimentacoes, p pagination.Params) ([]domain.Movimentacao, int64, error) {
	if err := fr.hook("ListMovimentacoes"); err != nil {
		var z0 []domain.Movimentacao
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListMovimentacoes(ctx, db, f, p)
}

func (fr *faultRepo) CreateEPIEntrega(ctx context.Context, db database.DBTX, e domain.EPIEntrega) (domain.EPIEntrega, error) {
	if err := fr.hook("CreateEPIEntrega"); err != nil {
		var z0 domain.EPIEntrega
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateEPIEntrega(ctx, db, e)
}

func (fr *faultRepo) ListEPIEntregas(ctx context.Context, db database.DBTX, f domain.FiltroEPIEntregas, p pagination.Params) ([]domain.EPIEntrega, int64, error) {
	if err := fr.hook("ListEPIEntregas"); err != nil {
		var z0 []domain.EPIEntrega
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListEPIEntregas(ctx, db, f, p)
}
