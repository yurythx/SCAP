package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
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

func (fr *faultRepo) CreateBem(ctx context.Context, db database.DBTX, b domain.Bem) (domain.Bem, error) {
	if err := fr.hook("CreateBem"); err != nil {
		var z0 domain.Bem
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateBem(ctx, db, b)
}

func (fr *faultRepo) GetBem(ctx context.Context, db database.DBTX, id uuid.UUID, forUpdate bool) (domain.Bem, error) {
	if err := fr.hook("GetBem"); err != nil {
		var z0 domain.Bem
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetBem(ctx, db, id, forUpdate)
}

func (fr *faultRepo) ListBens(ctx context.Context, db database.DBTX, f domain.FiltroBens, p pagination.Params) ([]domain.Bem, int64, error) {
	if err := fr.hook("ListBens"); err != nil {
		var z0 []domain.Bem
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListBens(ctx, db, f, p)
}

func (fr *faultRepo) UpdateBemEstado(ctx context.Context, db database.DBTX, b domain.Bem) error {
	if err := fr.hook("UpdateBemEstado"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.UpdateBemEstado(ctx, db, b)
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

func (fr *faultRepo) UnidadeDaEntidade(ctx context.Context, db database.DBTX, unidadeID uuid.UUID, entidadeID uuid.UUID) (bool, error) {
	if err := fr.hook("UnidadeDaEntidade"); err != nil {
		var z0 bool
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.UnidadeDaEntidade(ctx, db, unidadeID, entidadeID)
}

func (fr *faultRepo) DepreciacaoNoMes(ctx context.Context, db database.DBTX, bemID uuid.UUID, dataMov string) (bool, error) {
	if err := fr.hook("DepreciacaoNoMes"); err != nil {
		var z0 bool
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.DepreciacaoNoMes(ctx, db, bemID, dataMov)
}
