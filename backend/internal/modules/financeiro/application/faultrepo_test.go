package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/financeiro/domain"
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

func (fr *faultRepo) CreateContaBancaria(ctx context.Context, db database.DBTX, c domain.ContaBancaria) (domain.ContaBancaria, error) {
	if err := fr.hook("CreateContaBancaria"); err != nil {
		var z0 domain.ContaBancaria
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateContaBancaria(ctx, db, c)
}

func (fr *faultRepo) GetContaBancariaForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.ContaBancaria, error) {
	if err := fr.hook("GetContaBancariaForUpdate"); err != nil {
		var z0 domain.ContaBancaria
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetContaBancariaForUpdate(ctx, db, id)
}

func (fr *faultRepo) UpdateSaldoConta(ctx context.Context, db database.DBTX, id uuid.UUID, saldo float64) error {
	if err := fr.hook("UpdateSaldoConta"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.UpdateSaldoConta(ctx, db, id, saldo)
}

func (fr *faultRepo) ListContasBancarias(ctx context.Context, db database.DBTX, escopo auth.EscopoSQL) ([]domain.ContaBancaria, error) {
	if err := fr.hook("ListContasBancarias"); err != nil {
		var z0 []domain.ContaBancaria
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListContasBancarias(ctx, db, escopo)
}

func (fr *faultRepo) CreateContaContabil(ctx context.Context, db database.DBTX, c domain.ContaContabil) (domain.ContaContabil, error) {
	if err := fr.hook("CreateContaContabil"); err != nil {
		var z0 domain.ContaContabil
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateContaContabil(ctx, db, c)
}

func (fr *faultRepo) ListPlanoContas(ctx context.Context, db database.DBTX) ([]domain.ContaContabil, error) {
	if err := fr.hook("ListPlanoContas"); err != nil {
		var z0 []domain.ContaContabil
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListPlanoContas(ctx, db)
}

func (fr *faultRepo) ContaAceitaLancamento(ctx context.Context, db database.DBTX, id uuid.UUID) (bool, error) {
	if err := fr.hook("ContaAceitaLancamento"); err != nil {
		var z0 bool
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ContaAceitaLancamento(ctx, db, id)
}

func (fr *faultRepo) CreateTitulo(ctx context.Context, db database.DBTX, t domain.Titulo) (domain.Titulo, error) {
	if err := fr.hook("CreateTitulo"); err != nil {
		var z0 domain.Titulo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateTitulo(ctx, db, t)
}

func (fr *faultRepo) GetTituloForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Titulo, error) {
	if err := fr.hook("GetTituloForUpdate"); err != nil {
		var z0 domain.Titulo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetTituloForUpdate(ctx, db, id)
}

func (fr *faultRepo) ListTitulos(ctx context.Context, db database.DBTX, f domain.FiltroTitulos, p pagination.Params) ([]domain.Titulo, int64, error) {
	if err := fr.hook("ListTitulos"); err != nil {
		var z0 []domain.Titulo
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListTitulos(ctx, db, f, p)
}

func (fr *faultRepo) CreateBaixa(ctx context.Context, db database.DBTX, b domain.Baixa, novoValorPago float64, novoStatus string) (domain.Baixa, error) {
	if err := fr.hook("CreateBaixa"); err != nil {
		var z0 domain.Baixa
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateBaixa(ctx, db, b, novoValorPago, novoStatus)
}

func (fr *faultRepo) CreateLancamento(ctx context.Context, db database.DBTX, l domain.Lancamento) (domain.Lancamento, error) {
	if err := fr.hook("CreateLancamento"); err != nil {
		var z0 domain.Lancamento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateLancamento(ctx, db, l)
}

func (fr *faultRepo) ListLancamentos(ctx context.Context, db database.DBTX, f domain.FiltroLancamentos, p pagination.Params) ([]domain.Lancamento, int64, error) {
	if err := fr.hook("ListLancamentos"); err != nil {
		var z0 []domain.Lancamento
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListLancamentos(ctx, db, f, p)
}

func (fr *faultRepo) LookupOrdemEntidade(ctx context.Context, db database.DBTX, ordemID uuid.UUID) (uuid.UUID, error) {
	if err := fr.hook("LookupOrdemEntidade"); err != nil {
		var z0 uuid.UUID
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.LookupOrdemEntidade(ctx, db, ordemID)
}

func (fr *faultRepo) LookupEntidadeRegime(ctx context.Context, db database.DBTX, entidadeID uuid.UUID) (string, error) {
	if err := fr.hook("LookupEntidadeRegime"); err != nil {
		var z0 string
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.LookupEntidadeRegime(ctx, db, entidadeID)
}
