package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/frota/domain"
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

func (fr *faultRepo) CreateVeiculo(ctx context.Context, db database.DBTX, v domain.Veiculo) (domain.Veiculo, error) {
	if err := fr.hook("CreateVeiculo"); err != nil {
		var z0 domain.Veiculo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateVeiculo(ctx, db, v)
}

func (fr *faultRepo) ListVeiculos(ctx context.Context, db database.DBTX, f domain.FiltroVeiculos, p pagination.Params) ([]domain.Veiculo, int64, error) {
	if err := fr.hook("ListVeiculos"); err != nil {
		var z0 []domain.Veiculo
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListVeiculos(ctx, db, f, p)
}

func (fr *faultRepo) CreateMotorista(ctx context.Context, db database.DBTX, m domain.Motorista) (domain.Motorista, error) {
	if err := fr.hook("CreateMotorista"); err != nil {
		var z0 domain.Motorista
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateMotorista(ctx, db, m)
}

func (fr *faultRepo) ListMotoristas(ctx context.Context, db database.DBTX, texto string, p pagination.Params) ([]domain.Motorista, int64, error) {
	if err := fr.hook("ListMotoristas"); err != nil {
		var z0 []domain.Motorista
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListMotoristas(ctx, db, texto, p)
}

func (fr *faultRepo) GetVeiculoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Veiculo, error) {
	if err := fr.hook("GetVeiculoForUpdate"); err != nil {
		var z0 domain.Veiculo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetVeiculoForUpdate(ctx, db, id)
}

func (fr *faultRepo) GetMotorista(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Motorista, error) {
	if err := fr.hook("GetMotorista"); err != nil {
		var z0 domain.Motorista
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetMotorista(ctx, db, id)
}

func (fr *faultRepo) CreateAbastecimento(ctx context.Context, db database.DBTX, a domain.Abastecimento) (domain.Abastecimento, error) {
	if err := fr.hook("CreateAbastecimento"); err != nil {
		var z0 domain.Abastecimento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateAbastecimento(ctx, db, a)
}

func (fr *faultRepo) ListAbastecimentos(ctx context.Context, db database.DBTX, f domain.FiltroRegistros, p pagination.Params) ([]domain.Abastecimento, int64, error) {
	if err := fr.hook("ListAbastecimentos"); err != nil {
		var z0 []domain.Abastecimento
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListAbastecimentos(ctx, db, f, p)
}

func (fr *faultRepo) CreateMulta(ctx context.Context, db database.DBTX, m domain.Multa) (domain.Multa, error) {
	if err := fr.hook("CreateMulta"); err != nil {
		var z0 domain.Multa
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateMulta(ctx, db, m)
}

func (fr *faultRepo) ListMultas(ctx context.Context, db database.DBTX, f domain.FiltroRegistros, p pagination.Params) ([]domain.Multa, int64, error) {
	if err := fr.hook("ListMultas"); err != nil {
		var z0 []domain.Multa
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListMultas(ctx, db, f, p)
}

func (fr *faultRepo) CreateTaxa(ctx context.Context, db database.DBTX, t domain.Taxa) (domain.Taxa, error) {
	if err := fr.hook("CreateTaxa"); err != nil {
		var z0 domain.Taxa
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateTaxa(ctx, db, t)
}

func (fr *faultRepo) ListTaxas(ctx context.Context, db database.DBTX, f domain.FiltroRegistros, p pagination.Params) ([]domain.Taxa, int64, error) {
	if err := fr.hook("ListTaxas"); err != nil {
		var z0 []domain.Taxa
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListTaxas(ctx, db, f, p)
}

func (fr *faultRepo) CreateDiario(ctx context.Context, db database.DBTX, d domain.DiarioBordo) (domain.DiarioBordo, error) {
	if err := fr.hook("CreateDiario"); err != nil {
		var z0 domain.DiarioBordo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateDiario(ctx, db, d)
}

func (fr *faultRepo) ListDiarios(ctx context.Context, db database.DBTX, f domain.FiltroRegistros, p pagination.Params) ([]domain.DiarioBordo, int64, error) {
	if err := fr.hook("ListDiarios"); err != nil {
		var z0 []domain.DiarioBordo
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListDiarios(ctx, db, f, p)
}
