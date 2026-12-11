package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/sesmt/domain"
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

func (fr *faultRepo) CreateASO(ctx context.Context, db database.DBTX, a domain.ASO) (domain.ASO, error) {
	if err := fr.hook("CreateASO"); err != nil {
		var z0 domain.ASO
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateASO(ctx, db, a)
}

func (fr *faultRepo) ListASOs(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.ASO, error) {
	if err := fr.hook("ListASOs"); err != nil {
		var z0 []domain.ASO
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListASOs(ctx, db, vinculoID)
}

func (fr *faultRepo) CreateCAT(ctx context.Context, db database.DBTX, c domain.CAT) (domain.CAT, error) {
	if err := fr.hook("CreateCAT"); err != nil {
		var z0 domain.CAT
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateCAT(ctx, db, c)
}

func (fr *faultRepo) ListCATs(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.CAT, error) {
	if err := fr.hook("ListCATs"); err != nil {
		var z0 []domain.CAT
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListCATs(ctx, db, vinculoID)
}

func (fr *faultRepo) CreateRisco(ctx context.Context, db database.DBTX, ar domain.AmbienteRisco) (domain.AmbienteRisco, error) {
	if err := fr.hook("CreateRisco"); err != nil {
		var z0 domain.AmbienteRisco
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateRisco(ctx, db, ar)
}

func (fr *faultRepo) ListRiscos(ctx context.Context, db database.DBTX) ([]domain.AmbienteRisco, error) {
	if err := fr.hook("ListRiscos"); err != nil {
		var z0 []domain.AmbienteRisco
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListRiscos(ctx, db)
}

func (fr *faultRepo) CreateEPIEntrega(ctx context.Context, db database.DBTX, e domain.EPIEntrega) (domain.EPIEntrega, error) {
	if err := fr.hook("CreateEPIEntrega"); err != nil {
		var z0 domain.EPIEntrega
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateEPIEntrega(ctx, db, e)
}

func (fr *faultRepo) ListEPIEntregas(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.EPIEntrega, error) {
	if err := fr.hook("ListEPIEntregas"); err != nil {
		var z0 []domain.EPIEntrega
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListEPIEntregas(ctx, db, vinculoID)
}

func (fr *faultRepo) CreateTreinamento(ctx context.Context, db database.DBTX, t domain.Treinamento) (domain.Treinamento, error) {
	if err := fr.hook("CreateTreinamento"); err != nil {
		var z0 domain.Treinamento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateTreinamento(ctx, db, t)
}

func (fr *faultRepo) ListTreinamentos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]domain.Treinamento, error) {
	if err := fr.hook("ListTreinamentos"); err != nil {
		var z0 []domain.Treinamento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListTreinamentos(ctx, db, vinculoID)
}

func (fr *faultRepo) FindVinculoAtivoByPessoa(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (uuid.UUID, error) {
	if err := fr.hook("FindVinculoAtivoByPessoa"); err != nil {
		var z0 uuid.UUID
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.FindVinculoAtivoByPessoa(ctx, db, pessoaID)
}

func (fr *faultRepo) ExistsEPIByReferencia(ctx context.Context, db database.DBTX, refID uuid.UUID) (bool, error) {
	if err := fr.hook("ExistsEPIByReferencia"); err != nil {
		var z0 bool
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ExistsEPIByReferencia(ctx, db, refID)
}
