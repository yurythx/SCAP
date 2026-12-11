package application_test

// Código gerado por scripts/genfault.py a partir da interface Repository do
// domínio. Não edite à mão: regenere se a interface mudar.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/compras/domain"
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

func (fr *faultRepo) CreateRequisicao(ctx context.Context, db database.DBTX, req domain.Requisicao) (domain.Requisicao, error) {
	if err := fr.hook("CreateRequisicao"); err != nil {
		var z0 domain.Requisicao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateRequisicao(ctx, db, req)
}

func (fr *faultRepo) GetRequisicaoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Requisicao, error) {
	if err := fr.hook("GetRequisicaoForUpdate"); err != nil {
		var z0 domain.Requisicao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetRequisicaoForUpdate(ctx, db, id)
}

func (fr *faultRepo) ListRequisicoes(ctx context.Context, db database.DBTX, f domain.FiltroRequisicoes, p pagination.Params) ([]domain.Requisicao, int64, error) {
	if err := fr.hook("ListRequisicoes"); err != nil {
		var z0 []domain.Requisicao
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListRequisicoes(ctx, db, f, p)
}

func (fr *faultRepo) VincularFluxoRequisicao(ctx context.Context, db database.DBTX, id uuid.UUID, instanciaID uuid.UUID) error {
	if err := fr.hook("VincularFluxoRequisicao"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.VincularFluxoRequisicao(ctx, db, id, instanciaID)
}

func (fr *faultRepo) DecidirRequisicao(ctx context.Context, db database.DBTX, id uuid.UUID, status string, aprovadorID uuid.UUID) (domain.Requisicao, error) {
	if err := fr.hook("DecidirRequisicao"); err != nil {
		var z0 domain.Requisicao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.DecidirRequisicao(ctx, db, id, status, aprovadorID)
}

func (fr *faultRepo) CreateCotacao(ctx context.Context, db database.DBTX, c domain.Cotacao) (domain.Cotacao, error) {
	if err := fr.hook("CreateCotacao"); err != nil {
		var z0 domain.Cotacao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateCotacao(ctx, db, c)
}

func (fr *faultRepo) ListCotacoes(ctx context.Context, db database.DBTX, f domain.FiltroCompras, p pagination.Params) ([]domain.Cotacao, int64, error) {
	if err := fr.hook("ListCotacoes"); err != nil {
		var z0 []domain.Cotacao
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListCotacoes(ctx, db, f, p)
}

func (fr *faultRepo) CreateOrdem(ctx context.Context, db database.DBTX, o domain.OrdemFornecimento) (domain.OrdemFornecimento, error) {
	if err := fr.hook("CreateOrdem"); err != nil {
		var z0 domain.OrdemFornecimento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateOrdem(ctx, db, o)
}

func (fr *faultRepo) GetOrdemForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.OrdemFornecimento, error) {
	if err := fr.hook("GetOrdemForUpdate"); err != nil {
		var z0 domain.OrdemFornecimento
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetOrdemForUpdate(ctx, db, id)
}

func (fr *faultRepo) ListOrdens(ctx context.Context, db database.DBTX, f domain.FiltroCompras, p pagination.Params) ([]domain.OrdemFornecimento, int64, error) {
	if err := fr.hook("ListOrdens"); err != nil {
		var z0 []domain.OrdemFornecimento
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListOrdens(ctx, db, f, p)
}

func (fr *faultRepo) NextNumeroMedicao(ctx context.Context, db database.DBTX, ordemID uuid.UUID) (int, error) {
	if err := fr.hook("NextNumeroMedicao"); err != nil {
		var z0 int
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.NextNumeroMedicao(ctx, db, ordemID)
}

func (fr *faultRepo) CreateMedicao(ctx context.Context, db database.DBTX, m domain.Medicao) (domain.Medicao, error) {
	if err := fr.hook("CreateMedicao"); err != nil {
		var z0 domain.Medicao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CreateMedicao(ctx, db, m)
}

func (fr *faultRepo) GetMedicaoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (domain.Medicao, error) {
	if err := fr.hook("GetMedicaoForUpdate"); err != nil {
		var z0 domain.Medicao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.GetMedicaoForUpdate(ctx, db, id)
}

func (fr *faultRepo) AtestarMedicao(ctx context.Context, db database.DBTX, id uuid.UUID, status string, atestadorID uuid.UUID, ordemID uuid.UUID, novoStatusOrdem string, novoValorMedido float64) (domain.Medicao, error) {
	if err := fr.hook("AtestarMedicao"); err != nil {
		var z0 domain.Medicao
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.AtestarMedicao(ctx, db, id, status, atestadorID, ordemID, novoStatusOrdem, novoValorMedido)
}

func (fr *faultRepo) ListMedicoes(ctx context.Context, db database.DBTX, f domain.FiltroCompras, p pagination.Params) ([]domain.Medicao, int64, error) {
	if err := fr.hook("ListMedicoes"); err != nil {
		var z0 []domain.Medicao
		var z1 int64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.ListMedicoes(ctx, db, f, p)
}

func (fr *faultRepo) AlvoDaOrdem(ctx context.Context, db database.DBTX, ordemID uuid.UUID) (uuid.UUID, *uuid.UUID, error) {
	if err := fr.hook("AlvoDaOrdem"); err != nil {
		var z0 uuid.UUID
		var z1 *uuid.UUID
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.AlvoDaOrdem(ctx, db, ordemID)
}

func (fr *faultRepo) CountCotacoes(ctx context.Context, db database.DBTX, reqID uuid.UUID) (int, error) {
	if err := fr.hook("CountCotacoes"); err != nil {
		var z0 int
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CountCotacoes(ctx, db, reqID)
}

func (fr *faultRepo) CotacaoDoFornecedor(ctx context.Context, db database.DBTX, reqID uuid.UUID, fornID uuid.UUID) (uuid.UUID, float64, error) {
	if err := fr.hook("CotacaoDoFornecedor"); err != nil {
		var z0 uuid.UUID
		var z1 float64
		return z0, z1, err
	}
	defer fr.post(ctx, db)
	return fr.inner.CotacaoDoFornecedor(ctx, db, reqID, fornID)
}

func (fr *faultRepo) OutraVencedora(ctx context.Context, db database.DBTX, reqID uuid.UUID, fornID uuid.UUID) (bool, error) {
	if err := fr.hook("OutraVencedora"); err != nil {
		var z0 bool
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.OutraVencedora(ctx, db, reqID, fornID)
}

func (fr *faultRepo) MarcarVencedora(ctx context.Context, db database.DBTX, cotacaoID uuid.UUID) error {
	if err := fr.hook("MarcarVencedora"); err != nil {
		return err
	}
	defer fr.post(ctx, db)
	return fr.inner.MarcarVencedora(ctx, db, cotacaoID)
}

func (fr *faultRepo) SomaOrdensAtivas(ctx context.Context, db database.DBTX, reqID uuid.UUID) (float64, error) {
	if err := fr.hook("SomaOrdensAtivas"); err != nil {
		var z0 float64
		return z0, err
	}
	defer fr.post(ctx, db)
	return fr.inner.SomaOrdensAtivas(ctx, db, reqID)
}
