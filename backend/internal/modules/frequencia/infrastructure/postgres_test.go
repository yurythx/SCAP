package infrastructure_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/modules/frequencia/domain"
	"github.com/yurythx/scap/internal/modules/frequencia/infrastructure"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	id := uuid.New()
	for nome, db := range map[string]database.DBTX{"fail": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		erros := map[string]error{}
		_, erros["CreateMarcacao"] = r.CreateMarcacao(ctx, db, domain.Marcacao{})
		_, erros["ListMarcacoes"] = r.ListMarcacoes(ctx, db, nil)
		_, erros["CreateAbono"] = r.CreateAbono(ctx, db, domain.Abono{})
		_, erros["ListAbonos"] = r.ListAbonos(ctx, db, nil)
		_, erros["DecidirAbono"] = r.DecidirAbono(ctx, db, id, "aprovado", "")
		_, erros["CompetenciaHomologada"] = r.CompetenciaHomologada(ctx, db, id, "2026-01")
		_, erros["ListMarcacoesCompetencia"] = r.ListMarcacoesCompetencia(ctx, db, id, "2026-01")
		_, erros["ListAbonosAprovadosPorDia"] = r.ListAbonosAprovadosPorDia(ctx, db, id, "2026-01")
		_, erros["GetJornadaDiariaVinculo"] = r.GetJornadaDiariaVinculo(ctx, db, id)
		_, erros["CreateEspelho"] = r.CreateEspelho(ctx, db, domain.Espelho{})
		_, erros["ListEspelhos"] = r.ListEspelhos(ctx, db, nil)
		_, erros["HomologarEspelho"] = r.HomologarEspelho(ctx, db, id, "x")
		_, erros["GetEspelhoForUpdate"] = r.GetEspelhoForUpdate(ctx, db, id)
		if nome == "fail" {
			erros["AtualizarHorasEspelho"] = r.AtualizarHorasEspelho(ctx, db, domain.Espelho{})
		}
		for op, err := range erros {
			if err == nil {
				t.Errorf("%s/%s: erro engolido", nome, op)
			}
		}
	}
}

type semLinha struct{}

func (semLinha) Scan(...any) error { return pgx.ErrNoRows }

func TestSemLinhaViraNaoEncontrado(t *testing.T) {
	r := infrastructure.NewRepository()
	if _, err := r.CompetenciaHomologada(context.Background(), &dbtest.Seq{Row: semLinha{}}, uuid.New(), "2026-01"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if j, err := r.GetJornadaDiariaVinculo(context.Background(), &dbtest.Seq{Row: semLinha{}}, uuid.New()); err != nil || j != 8 {
		t.Fatalf("jornada padrão sem linha: %v %v", j, err)
	}
}

func TestErrosTraduzidos(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := infrastructure.NewRepository()
	v := dbtest.Vinculo(t, pool).ID
	if _, err := r.DecidirAbono(ctx, pool, uuid.New(), "aprovado", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("abono inexistente: %v", err)
	}
	a, err := r.CreateAbono(ctx, pool, domain.Abono{VinculoID: v, DataReferencia: "2026-01-10", MinutosAbonados: 30, Motivo: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecidirAbono(ctx, pool, a.ID, "aprovado", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecidirAbono(ctx, pool, a.ID, "recusado", ""); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("abono já decidido: %v", err)
	}
	if _, err := r.HomologarEspelho(ctx, pool, uuid.New(), "x"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("espelho inexistente: %v", err)
	}
	if _, err := r.GetEspelhoForUpdate(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("espelho inexistente: %v", err)
	}
	e, err := r.CreateEspelho(ctx, pool, domain.Espelho{VinculoID: v, Competencia: "2026-01"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateEspelho(ctx, pool, domain.Espelho{VinculoID: v, Competencia: "2026-01"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("espelho duplicado: %v", err)
	}
	if _, err := r.HomologarEspelho(ctx, pool, e.ID, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.HomologarEspelho(ctx, pool, e.ID, "x"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("espelho já homologado: %v", err)
	}
	if _, err := r.CreateMarcacao(ctx, pool, domain.Marcacao{VinculoID: v, DataHora: time.Now(), Tipo: "x", Origem: "web"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("tipo inválido: %v", err)
	}
}
