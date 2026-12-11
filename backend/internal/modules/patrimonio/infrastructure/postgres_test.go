package infrastructure_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
	"github.com/yurythx/scap/internal/modules/patrimonio/infrastructure"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	id := uuid.New()
	for nome, db := range map[string]database.DBTX{"fail": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		erros := map[string]error{}
		_, erros["CreateBem"] = r.CreateBem(ctx, db, domain.Bem{})
		_, erros["GetBem"] = r.GetBem(ctx, db, id, true)
		_, _, erros["ListBens"] = r.ListBens(ctx, db, domain.FiltroBens{}, pagination.New(1, 10, 0))
		_, erros["CreateMovimentacao"] = r.CreateMovimentacao(ctx, db, domain.Movimentacao{})
		_, _, erros["ListMovimentacoes"] = r.ListMovimentacoes(ctx, db, domain.FiltroMovimentacoes{BemID: &id}, pagination.New(1, 10, 0))
		_, erros["UnidadeDaEntidade"] = r.UnidadeDaEntidade(ctx, db, id, id)
		_, erros["DepreciacaoNoMes"] = r.DepreciacaoNoMes(ctx, db, id, "2026-01-01")
		if nome == "fail" {
			erros["UpdateBemEstado"] = r.UpdateBemEstado(ctx, db, domain.Bem{})
		}
		for op, err := range erros {
			if err == nil {
				t.Errorf("%s/%s: erro engolido", nome, op)
			}
		}
	}
}

func TestErrosTraduzidos(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := infrastructure.NewRepository()
	b := domain.Bem{EntidadeID: dbtest.Entidade(t, pool), Tombamento: "T-" + uuid.NewString()[:8], Descricao: "Mesa",
		Categoria: "moveis_equipamentos", PadraoContabil: "mcasp", DataAquisicao: "2026-01-01", ValorAquisicao: 100, ValorAtual: 100}
	if _, err := r.CreateBem(ctx, pool, b); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateBem(ctx, pool, b); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("único: %v", err)
	}
	fk := b
	fk.EntidadeID, fk.Tombamento = uuid.New(), "T-"+uuid.NewString()[:8]
	if _, err := r.CreateBem(ctx, pool, fk); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("FK: %v", err)
	}
	if _, err := r.GetBem(ctx, pool, uuid.New(), false); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("sem linha: %v", err)
	}
}
