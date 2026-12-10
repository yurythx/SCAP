package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/pessoas/domain"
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

func (fr *faultRepo) Inserir(ctx context.Context, db database.DBTX, p domain.Pessoa) error {
	if err := fr.hook("Inserir"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.Inserir(ctx, db, p)
}

func (fr *faultRepo) Atualizar(ctx context.Context, db database.DBTX, p domain.Pessoa) error {
	if err := fr.hook("Atualizar"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.Atualizar(ctx, db, p)
}

func (fr *faultRepo) Obter(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Pessoa, error) {
	if err := fr.hook("Obter"); err != nil {
		var z0 domain.Pessoa
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.Obter(ctx, db, id)
}

func (fr *faultRepo) PorDocumento(ctx context.Context, db database.DBTX, tipo string, documento string) (domain.Pessoa, error) {
	if err := fr.hook("PorDocumento"); err != nil {
		var z0 domain.Pessoa
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.PorDocumento(ctx, db, tipo, documento)
}

func (fr *faultRepo) Buscar(ctx context.Context, db database.DBTX, f domain.Filtro, p pagination.Params) ([]domain.Pessoa, int64, error) {
	if err := fr.hook("Buscar"); err != nil {
		var z0 []domain.Pessoa
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.Buscar(ctx, db, f, p)
}

func (fr *faultRepo) AdicionarPapel(ctx context.Context, db database.DBTX, id uuid.UUID, papel domain.Papel) (bool, error) {
	if err := fr.hook("AdicionarPapel"); err != nil {
		var z0 bool
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.AdicionarPapel(ctx, db, id, papel)
}
