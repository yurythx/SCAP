package infrastructure_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/compras/domain"
	"github.com/yurythx/scap/internal/modules/compras/infrastructure"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

type linhaOK struct{}

func (linhaOK) Scan(...any) error { return nil }

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	id := uuid.New()
	for nome, db := range map[string]database.DBTX{"fail": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		erros := map[string]error{}
		_, erros["CreateRequisicao"] = r.CreateRequisicao(ctx, db, domain.Requisicao{})
		_, erros["GetRequisicaoForUpdate"] = r.GetRequisicaoForUpdate(ctx, db, id)
		_, _, erros["ListRequisicoes"] = r.ListRequisicoes(ctx, db, domain.FiltroRequisicoes{}, pagination.New(1, 10, 0))
		_, erros["DecidirRequisicao"] = r.DecidirRequisicao(ctx, db, id, "aprovada", id)
		_, erros["CreateCotacao"] = r.CreateCotacao(ctx, db, domain.Cotacao{})
		_, _, erros["ListCotacoes"] = r.ListCotacoes(ctx, db, domain.FiltroCompras{}, pagination.New(1, 10, 0))
		_, erros["CreateOrdem"] = r.CreateOrdem(ctx, db, domain.OrdemFornecimento{})
		_, erros["GetOrdemForUpdate"] = r.GetOrdemForUpdate(ctx, db, id)
		_, _, erros["ListOrdens"] = r.ListOrdens(ctx, db, domain.FiltroCompras{}, pagination.New(1, 10, 0))
		_, erros["NextNumeroMedicao"] = r.NextNumeroMedicao(ctx, db, id)
		_, erros["CreateMedicao"] = r.CreateMedicao(ctx, db, domain.Medicao{})
		_, erros["GetMedicaoForUpdate"] = r.GetMedicaoForUpdate(ctx, db, id)
		_, erros["AtestarMedicao"] = r.AtestarMedicao(ctx, db, id, "aprovada", id, id, "em_execucao", 1)
		_, _, erros["ListMedicoes"] = r.ListMedicoes(ctx, db, domain.FiltroCompras{}, pagination.New(1, 10, 0))
		_, _, erros["AlvoDaOrdem"] = r.AlvoDaOrdem(ctx, db, uuid.New())
		_, erros["CountCotacoes"] = r.CountCotacoes(ctx, db, id)
		_, _, erros["CotacaoDoFornecedor"] = r.CotacaoDoFornecedor(ctx, db, id, id)
		_, erros["OutraVencedora"] = r.OutraVencedora(ctx, db, id, id)
		_, erros["SomaOrdensAtivas"] = r.SomaOrdensAtivas(ctx, db, id)
		if nome == "fail" {
			erros["MarcarVencedora"] = r.MarcarVencedora(ctx, db, id)
			erros["VincularFluxoRequisicao"] = r.VincularFluxoRequisicao(ctx, db, id, id)
		}
		for op, err := range erros {
			if err == nil {
				t.Errorf("%s/%s: erro engolido", nome, op)
			}
		}
	}
	for _, st := range []string{"concluida", "em_execucao"} {
		if _, err := r.AtestarMedicao(ctx, &dbtest.Seq{Row: linhaOK{}}, id, "aprovada", id, id, st, 1); err == nil {
			t.Errorf("%s: falha ao atualizar a ordem foi engolida", st)
		}
	}
}

func TestErrosTraduzidos(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := infrastructure.NewRepository()
	if _, err := r.GetOrdemForUpdate(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ordem inexistente: %v", err)
	}
	if _, err := r.DecidirRequisicao(ctx, pool, uuid.New(), "aprovada", uuid.New()); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("requisição não pendente: %v", err)
	}
	if _, err := r.AtestarMedicao(ctx, pool, uuid.New(), "aprovada", uuid.New(), uuid.New(), "em_execucao", 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("medição não pendente: %v", err)
	}
	if _, err := r.CreateRequisicao(ctx, pool, domain.Requisicao{EntidadeID: uuid.New(), PerfilContratacao: "privado", Objeto: "x", ValorEstimado: 1, SolicitanteID: uuid.New()}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("FK: %v", err)
	}
	req, err := r.CreateRequisicao(ctx, pool, domain.Requisicao{EntidadeID: dbtest.Entidade(t, pool), PerfilContratacao: "privado", Objeto: "x", ValorEstimado: 10, SolicitanteID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	o := domain.OrdemFornecimento{RequisicaoID: req.ID, FornecedorPessoaID: dbtest.Pessoa(t, pool), Numero: "OF-T-" + uuid.NewString()[:8], ValorTotal: 5}
	if _, err := r.CreateOrdem(ctx, pool, o); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateOrdem(ctx, pool, o); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("número repetido: %v", err)
	}
}
