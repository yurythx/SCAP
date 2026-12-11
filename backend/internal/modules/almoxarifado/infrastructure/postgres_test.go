package infrastructure_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/almoxarifado/domain"
	"github.com/yurythx/scap/internal/modules/almoxarifado/infrastructure"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	id := uuid.New()
	for nome, db := range map[string]database.DBTX{"fail": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		erros := map[string]error{}
		_, erros["CreateItem"] = r.CreateItem(ctx, db, domain.Item{})
		_, erros["GetItemForUpdate"] = r.GetItemForUpdate(ctx, db, id)
		_, _, erros["ListItens"] = r.ListItens(ctx, db, domain.FiltroItens{}, pagination.New(1, 20, 0))
		_, erros["CreateMovimentacao"] = r.CreateMovimentacao(ctx, db, domain.Movimentacao{})
		_, _, erros["ListMovimentacoes"] = r.ListMovimentacoes(ctx, db, domain.FiltroMovimentacoes{ItemID: &id}, pagination.New(1, 20, 0))
		_, erros["CreateEPIEntrega"] = r.CreateEPIEntrega(ctx, db, domain.EPIEntrega{})
		_, _, erros["ListEPIEntregas"] = r.ListEPIEntregas(ctx, db, domain.FiltroEPIEntregas{}, pagination.New(1, 20, 0))
		if nome == "fail" {
			erros["UpdateSaldoCusto"] = r.UpdateSaldoCusto(ctx, db, id, 1, 1)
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
	it := domain.Item{Codigo: "I-" + uuid.NewString()[:8], Descricao: "x", UnidadeMedida: "UN", Categoria: "consumo", Ativo: true}
	if _, err := r.CreateItem(ctx, pool, it); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateItem(ctx, pool, it); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("único: %v", err)
	}
	it.Codigo, it.Categoria = "I-"+uuid.NewString()[:8], "inexistente"
	if _, err := r.CreateItem(ctx, pool, it); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("check: %v", err)
	}
	if _, err := r.GetItemForUpdate(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("sem linha: %v", err)
	}
}
