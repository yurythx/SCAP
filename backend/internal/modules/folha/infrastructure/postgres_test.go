package infrastructure_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/modules/folha/infrastructure"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	id := uuid.New()
	agora := time.Now()
	for nome, db := range map[string]database.DBTX{"fail": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		erros := map[string]error{}
		_, erros["ListRubricas"] = r.ListRubricas(ctx, db)
		_, erros["CriarRubrica"] = r.CriarRubrica(ctx, db, domain.Rubrica{})
		_, erros["EnsureRubricaSistema"] = r.EnsureRubricaSistema(ctx, db, "1", "x", "provento", "", true, true, true)
		_, erros["ListCompetencias"] = r.ListCompetencias(ctx, db, auth.EscopoSQL{Todos: true})
		_, erros["GetCompetencia"] = r.GetCompetencia(ctx, db, id)
		_, erros["CriarCompetencia"] = r.CriarCompetencia(ctx, db, domain.Competencia{})
		_, erros["GetCompetenciaForUpdate"] = r.GetCompetenciaForUpdate(ctx, db, id)
		_, erros["ListVinculosAtivos"] = r.ListVinculosAtivos(ctx, db, id, agora, agora)
		_, erros["ListLancamentosManuais"] = r.ListLancamentosManuais(ctx, db, id)
		_, erros["ListDependentesIRRF"] = r.ListDependentesIRRF(ctx, db, id, agora, agora)
		_, erros["ListFeriasAprovadas"] = r.ListFeriasAprovadas(ctx, db, id, agora, agora)
		_, erros["ListLicencasMedicasAprovadas"] = r.ListLicencasMedicasAprovadas(ctx, db, id, agora, agora)
		_, erros["ListHorasFaltaHomologadas"] = r.ListHorasFaltaHomologadas(ctx, db, id, "2026-06")
		_, erros["ListOutras13DoAno"] = r.ListOutras13DoAno(ctx, db, id, 2026, id)
		_, erros["Adiantamentos13Pagos"] = r.Adiantamentos13Pagos(ctx, db, id, 2026)
		_, erros["UpsertContracheque"] = r.UpsertContracheque(ctx, db, domain.Contracheque{})
		_, erros["InserirItem"] = r.InserirItem(ctx, db, domain.ItemFolha{})
		_, erros["AtualizarTotaisCompetencia"] = r.AtualizarTotaisCompetencia(ctx, db, id, 0, 0, 0, 0, 0, 0)
		_, erros["FecharCompetencia"] = r.FecharCompetencia(ctx, db, id, "x")
		_, erros["ListContrachequesTx"] = r.ListContrachequesTx(ctx, db, id)
		_, erros["ListContracheques"] = r.ListContracheques(ctx, db, id)
		_, erros["GetVinculo"] = r.GetVinculo(ctx, db, id)
		_, erros["InserirEventoESocial"] = r.InserirEventoESocial(ctx, db, domain.EventoESocial{})
		_, erros["ListEventosESocial"] = r.ListEventosESocial(ctx, db, id)
		_, erros["GetParametrosEntidade"] = r.GetParametrosEntidade(ctx, db, id)
		_, erros["UpsertParametrosEntidade"] = r.UpsertParametrosEntidade(ctx, db, domain.ParametrosPadrao(id))
		if nome == "fail" {
			erros["ReabrirCompetencia"] = r.ReabrirCompetencia(ctx, db, id)
			erros["LimparItensAutomaticos"] = r.LimparItensAutomaticos(ctx, db, id)
			erros["RemoverContrachequesFora"] = r.RemoverContrachequesFora(ctx, db, id, nil)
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
	if _, err := r.GetVinculo(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("vínculo inexistente: %v", err)
	}
	if _, err := r.CriarCompetencia(ctx, pool, domain.Competencia{EntidadeID: uuid.New(), Ano: 2025, Mes: 1, Tipo: "mensal"}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("entidade inexistente: %v", err)
	}
	if _, err := r.InserirItem(ctx, pool, domain.ItemFolha{ContrachequeID: uuid.New(), RubricaID: uuid.New(), Origem: "manual"}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("rubrica inexistente: %v", err)
	}
	if _, err := r.UpsertParametrosEntidade(ctx, pool, domain.ParametrosPadrao(uuid.New())); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("entidade inexistente em parâmetros: %v", err)
	}
}
