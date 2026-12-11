package infrastructure_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/sesmt/domain"
	"github.com/yurythx/scap/internal/modules/sesmt/infrastructure"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	id := uuid.New()
	for nome, db := range map[string]database.DBTX{"fail": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		erros := map[string]error{}
		_, erros["CreateASO"] = r.CreateASO(ctx, db, domain.ASO{})
		_, erros["ListASOs"] = r.ListASOs(ctx, db, nil)
		_, erros["CreateCAT"] = r.CreateCAT(ctx, db, domain.CAT{})
		_, erros["ListCATs"] = r.ListCATs(ctx, db, nil)
		_, erros["CreateRisco"] = r.CreateRisco(ctx, db, domain.AmbienteRisco{})
		_, erros["ListRiscos"] = r.ListRiscos(ctx, db)
		_, erros["CreateEPIEntrega"] = r.CreateEPIEntrega(ctx, db, domain.EPIEntrega{})
		_, erros["ListEPIEntregas"] = r.ListEPIEntregas(ctx, db, nil)
		_, erros["CreateTreinamento"] = r.CreateTreinamento(ctx, db, domain.Treinamento{})
		_, erros["ListTreinamentos"] = r.ListTreinamentos(ctx, db, nil)
		_, erros["FindVinculoAtivoByPessoa"] = r.FindVinculoAtivoByPessoa(ctx, db, id)
		_, erros["ExistsEPIByReferencia"] = r.ExistsEPIByReferencia(ctx, db, id)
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
	if _, err := r.FindVinculoAtivoByPessoa(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("sem vínculo: %v", err)
	}
	if _, err := r.CreateCAT(ctx, pool, domain.CAT{VinculoID: uuid.New(), DataOcorrencia: time.Now(), Tipo: "tipico", Descricao: "x"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("FK: %v", err)
	}
	if _, err := r.CreateASO(ctx, pool, domain.ASO{VinculoID: uuid.New(), Tipo: "x", DataExame: "x"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("data inválida: %v", err)
	}
}
