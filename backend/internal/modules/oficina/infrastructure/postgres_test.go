package infrastructure_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/oficina/domain"
	"github.com/yurythx/scap/internal/modules/oficina/infrastructure"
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
		_, erros["CreateOS"] = r.CreateOS(ctx, db, domain.OrdemServico{})
		_, _, erros["ListOS"] = r.ListOS(ctx, db, domain.FiltroOS{}, pagination.New(1, 20, 0))
		_, erros["SituacaoVeiculo"] = r.SituacaoVeiculo(ctx, db, uuid.New())
		_, erros["GetOSForUpdate"] = r.GetOSForUpdate(ctx, db, id)
		_, erros["LookupAlmoxCustoMedio"] = r.LookupAlmoxCustoMedio(ctx, db, id)
		_, erros["AddOSItem"] = r.AddOSItem(ctx, db, domain.OSItem{})
		_, erros["ConcluirOS"] = r.ConcluirOS(ctx, db, id)
		_, erros["CreatePneu"] = r.CreatePneu(ctx, db, domain.Pneu{})
		_, _, erros["ListPneus"] = r.ListPneus(ctx, db, domain.FiltroPneus{}, pagination.New(1, 20, 0))
		for op, err := range erros {
			if err == nil {
				t.Errorf("%s/%s: erro engolido", nome, op)
			}
		}
	}
	for _, tipo := range []string{"peca", "mao_obra"} {
		if _, err := r.AddOSItem(ctx, &dbtest.Seq{Row: linhaOK{}}, domain.OSItem{Tipo: tipo}); err == nil {
			t.Errorf("%s: falha ao somar o custo foi engolida", tipo)
		}
	}
}

func TestErrosTraduzidos(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := infrastructure.NewRepository()
	if _, err := r.LookupAlmoxCustoMedio(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("item inexistente: %v", err)
	}
	if _, err := r.ConcluirOS(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("OS inexistente: %v", err)
	}
	if _, err := r.CreateOS(ctx, pool, domain.OrdemServico{VeiculoID: uuid.New(), Numero: "1", Tipo: "corretiva", DescricaoProblema: "x"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("FK: %v", err)
	}
	p := domain.Pneu{NumeroFogo: "F-" + uuid.NewString()[:8], MarcaModelo: "x", Medida: "x", Situacao: "estoque"}
	if _, err := r.CreatePneu(ctx, pool, p); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreatePneu(ctx, pool, p); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("único: %v", err)
	}
}
