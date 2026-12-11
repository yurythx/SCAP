package infrastructure_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/frota/domain"
	"github.com/yurythx/scap/internal/modules/frota/infrastructure"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

// linhaOK lê sem erro (o INSERT "funcionou"); o Exec seguinte falha.
type linhaOK struct{}

func (linhaOK) Scan(...any) error { return nil }

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	id := uuid.New()
	for nome, db := range map[string]database.DBTX{"fail": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		erros := map[string]error{}
		_, erros["CreateVeiculo"] = r.CreateVeiculo(ctx, db, domain.Veiculo{})
		_, _, erros["ListVeiculos"] = r.ListVeiculos(ctx, db, domain.FiltroVeiculos{}, pagination.New(1, 10, 0))
		_, erros["CreateMotorista"] = r.CreateMotorista(ctx, db, domain.Motorista{})
		_, _, erros["ListMotoristas"] = r.ListMotoristas(ctx, db, "", pagination.New(1, 10, 0))
		_, erros["GetVeiculoForUpdate"] = r.GetVeiculoForUpdate(ctx, db, id)
		_, erros["GetMotorista"] = r.GetMotorista(ctx, db, id)
		_, erros["CreateAbastecimento"] = r.CreateAbastecimento(ctx, db, domain.Abastecimento{})
		_, _, erros["ListAbastecimentos"] = r.ListAbastecimentos(ctx, db, domain.FiltroRegistros{VeiculoID: &id}, pagination.New(1, 10, 0))
		_, erros["CreateMulta"] = r.CreateMulta(ctx, db, domain.Multa{})
		_, _, erros["ListMultas"] = r.ListMultas(ctx, db, domain.FiltroRegistros{VeiculoID: &id}, pagination.New(1, 10, 0))
		_, erros["CreateTaxa"] = r.CreateTaxa(ctx, db, domain.Taxa{})
		_, _, erros["ListTaxas"] = r.ListTaxas(ctx, db, domain.FiltroRegistros{VeiculoID: &id}, pagination.New(1, 10, 0))
		_, erros["CreateDiario"] = r.CreateDiario(ctx, db, domain.DiarioBordo{})
		_, _, erros["ListDiarios"] = r.ListDiarios(ctx, db, domain.FiltroRegistros{VeiculoID: &id}, pagination.New(1, 10, 0))
		for op, err := range erros {
			if err == nil {
				t.Errorf("%s/%s: erro engolido", nome, op)
			}
		}
	}
	if _, err := r.CreateAbastecimento(ctx, &dbtest.Seq{Row: linhaOK{}}, domain.Abastecimento{DataHora: time.Now()}); err == nil {
		t.Error("falha ao atualizar o medidor foi engolida")
	}
	if _, err := r.CreateDiario(ctx, &dbtest.Seq{Row: linhaOK{}}, domain.DiarioBordo{SaidaEm: time.Now()}); err == nil {
		t.Error("falha ao atualizar o medidor no diário foi engolida")
	}
}

func TestErrosTraduzidos(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := infrastructure.NewRepository()
	v := domain.Veiculo{EntidadeID: dbtest.Entidade(t, pool), CodigoFrota: "V-" + uuid.NewString()[:8], Tipo: "leve", MarcaModelo: "x", AnoFabricacao: 2020, MedidorTipo: "hodometro"}
	if _, err := r.CreateVeiculo(ctx, pool, v); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateVeiculo(ctx, pool, v); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("único: %v", err)
	}
	v.CodigoFrota, v.EntidadeID = "V-"+uuid.NewString()[:8], uuid.New()
	if _, err := r.CreateVeiculo(ctx, pool, v); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("FK: %v", err)
	}
	if _, err := r.GetMotorista(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("sem linha: %v", err)
	}
}
