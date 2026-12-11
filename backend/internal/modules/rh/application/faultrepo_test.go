package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/rh/domain"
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

func (fr *faultRepo) ListCargos(ctx context.Context, db database.DBTX) ([]domain.Cargo, error) {
	if err := fr.hook("ListCargos"); err != nil {
		var z0 []domain.Cargo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListCargos(ctx, db)
}

func (fr *faultRepo) CreateCargo(ctx context.Context, db database.DBTX, c domain.Cargo) (domain.Cargo, error) {
	if err := fr.hook("CreateCargo"); err != nil {
		var z0 domain.Cargo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateCargo(ctx, db, c)
}

func (fr *faultRepo) ListVinculos(ctx context.Context, db database.DBTX, f domain.FiltroVinculos, p pagination.Params) ([]domain.Vinculo, int64, error) {
	if err := fr.hook("ListVinculos"); err != nil {
		var z0 []domain.Vinculo
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListVinculos(ctx, db, f, p)
}

func (fr *faultRepo) ListVinculosDaPessoa(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) ([]domain.Vinculo, error) {
	if err := fr.hook("ListVinculosDaPessoa"); err != nil {
		var z0 []domain.Vinculo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListVinculosDaPessoa(ctx, db, pessoaID)
}

func (fr *faultRepo) GetVinculo(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Vinculo, error) {
	if err := fr.hook("GetVinculo"); err != nil {
		var z0 domain.Vinculo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetVinculo(ctx, db, id)
}

func (fr *faultRepo) CreateVinculo(ctx context.Context, db database.DBTX, v domain.Vinculo) (domain.Vinculo, error) {
	if err := fr.hook("CreateVinculo"); err != nil {
		var z0 domain.Vinculo
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateVinculo(ctx, db, v)
}

func (fr *faultRepo) ListAfastamentos(ctx context.Context, db database.DBTX, f domain.FiltroAfastamentos, p pagination.Params) ([]domain.Afastamento, int64, error) {
	if err := fr.hook("ListAfastamentos"); err != nil {
		var z0 []domain.Afastamento
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListAfastamentos(ctx, db, f, p)
}

func (fr *faultRepo) GetAfastamento(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Afastamento, error) {
	if err := fr.hook("GetAfastamento"); err != nil {
		var z0 domain.Afastamento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetAfastamento(ctx, db, id)
}

func (fr *faultRepo) HasAfastamentoSobreposto(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, inicio string, fim string) (bool, error) {
	if err := fr.hook("HasAfastamentoSobreposto"); err != nil {
		var z0 bool
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.HasAfastamentoSobreposto(ctx, db, vinculoID, inicio, fim)
}

func (fr *faultRepo) CreateAfastamento(ctx context.Context, db database.DBTX, a domain.Afastamento) (domain.Afastamento, error) {
	if err := fr.hook("CreateAfastamento"); err != nil {
		var z0 domain.Afastamento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateAfastamento(ctx, db, a)
}

func (fr *faultRepo) DecidirAfastamento(ctx context.Context, db database.DBTX, id uuid.UUID, status string, obs string) (domain.Afastamento, error) {
	if err := fr.hook("DecidirAfastamento"); err != nil {
		var z0 domain.Afastamento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.DecidirAfastamento(ctx, db, id, status, obs)
}

func (fr *faultRepo) UpdateVinculoSituacao(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, situacao string) error {
	if err := fr.hook("UpdateVinculoSituacao"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.UpdateVinculoSituacao(ctx, db, vinculoID, situacao)
}

func (fr *faultRepo) SincronizarSituacaoAfastamentos(ctx context.Context, db database.DBTX, hoje string) (int, error) {
	if err := fr.hook("SincronizarSituacaoAfastamentos"); err != nil {
		var z0 int
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.SincronizarSituacaoAfastamentos(ctx, db, hoje)
}

func (fr *faultRepo) GetPessoaNome(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (string, error) {
	if err := fr.hook("GetPessoaNome"); err != nil {
		var z0 string
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetPessoaNome(ctx, db, pessoaID)
}

func (fr *faultRepo) GetPessoaNascimento(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (*time.Time, error) {
	if err := fr.hook("GetPessoaNascimento"); err != nil {
		var z0 *time.Time
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetPessoaNascimento(ctx, db, pessoaID)
}

func (fr *faultRepo) ListDependentes(ctx context.Context, db database.DBTX, servidorPessoaID uuid.UUID) ([]domain.Dependente, error) {
	if err := fr.hook("ListDependentes"); err != nil {
		var z0 []domain.Dependente
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListDependentes(ctx, db, servidorPessoaID)
}

func (fr *faultRepo) GetDependente(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Dependente, error) {
	if err := fr.hook("GetDependente"); err != nil {
		var z0 domain.Dependente
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetDependente(ctx, db, id)
}

func (fr *faultRepo) CreateDependente(ctx context.Context, db database.DBTX, d domain.Dependente) (domain.Dependente, error) {
	if err := fr.hook("CreateDependente"); err != nil {
		var z0 domain.Dependente
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateDependente(ctx, db, d)
}

func (fr *faultRepo) EncerrarDependente(ctx context.Context, db database.DBTX, id uuid.UUID, fim string) (domain.Dependente, error) {
	if err := fr.hook("EncerrarDependente"); err != nil {
		var z0 domain.Dependente
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.EncerrarDependente(ctx, db, id, fim)
}
