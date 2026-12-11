package infrastructure_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/modules/rh/infrastructure"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	id := uuid.New()
	for nome, db := range map[string]database.DBTX{"fail": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		chamadas := map[string]error{}
		_, chamadas["ListCargos"] = r.ListCargos(ctx, db)
		_, chamadas["CreateCargo"] = r.CreateCargo(ctx, db, domain.Cargo{})
		_, _, chamadas["ListVinculos"] = r.ListVinculos(ctx, db, domain.FiltroVinculos{}, pagination.New(1, 20, 0))
		_, chamadas["ListVinculosDaPessoa"] = r.ListVinculosDaPessoa(ctx, db, id)
		_, chamadas["GetAfastamento"] = r.GetAfastamento(ctx, db, id)
		_, chamadas["GetVinculo"] = r.GetVinculo(ctx, db, id)
		_, chamadas["CreateVinculo"] = r.CreateVinculo(ctx, db, domain.Vinculo{})
		_, _, chamadas["ListAfastamentos"] = r.ListAfastamentos(ctx, db, domain.FiltroAfastamentos{}, pagination.New(1, 20, 0))
		_, chamadas["CreateAfastamento"] = r.CreateAfastamento(ctx, db, domain.Afastamento{})
		_, chamadas["HasAfastamentoSobreposto"] = r.HasAfastamentoSobreposto(ctx, db, id, "2026-01-01", "2026-01-02")
		_, chamadas["DecidirAfastamento"] = r.DecidirAfastamento(ctx, db, id, "aprovado", "")
		_, chamadas["GetPessoaNome"] = r.GetPessoaNome(ctx, db, id)
		_, chamadas["GetPessoaNascimento"] = r.GetPessoaNascimento(ctx, db, id)
		_, chamadas["ListDependentes"] = r.ListDependentes(ctx, db, id)
		_, chamadas["GetDependente"] = r.GetDependente(ctx, db, id)
		_, chamadas["CreateDependente"] = r.CreateDependente(ctx, db, domain.Dependente{})
		_, chamadas["EncerrarDependente"] = r.EncerrarDependente(ctx, db, id, "2026-01-01")
		if nome == "fail" {
			chamadas["UpdateVinculoSituacao"] = r.UpdateVinculoSituacao(ctx, db, id, "ativo")
			_, chamadas["SincronizarSituacaoAfastamentos"] = r.SincronizarSituacaoAfastamentos(ctx, db, "2026-06-01")
		}
		for op, err := range chamadas {
			if err == nil {
				t.Errorf("%s/%s: erro engolido", nome, op)
			}
		}
	}
	if _, err := r.SincronizarSituacaoAfastamentos(ctx, &dbtest.Seq{Execs: []dbtest.ExecResult{dbtest.OK, {Err: dbtest.ErrInjected}}}, "2026-06-01"); err == nil {
		t.Error("falha no segundo UPDATE de sincronização foi engolida")
	}
}

// primeiraLinhaOK: a 1ª QueryRow devolve uma linha válida; as seguintes falham
// (o INSERT funciona e a releitura do dependente falha).
type primeiraLinhaOK struct {
	dbtest.Fail
	n int
}

type linhaOK struct{}

func (linhaOK) Scan(...any) error { return nil }

func (p *primeiraLinhaOK) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	p.n++
	if p.n == 1 {
		return linhaOK{}
	}
	return p.Fail.QueryRow(ctx, sql, args...)
}

func TestDependentesReleituraFalha(t *testing.T) {
	ctx := context.Background()
	r := infrastructure.NewRepository()
	if _, err := r.CreateDependente(ctx, &primeiraLinhaOK{}, domain.Dependente{}); err == nil {
		t.Error("releitura após o INSERT falhou e o erro foi engolido")
	}
	if _, err := r.EncerrarDependente(ctx, &dbtest.Seq{Execs: []dbtest.ExecResult{dbtest.OK}}, uuid.New(), "2026-01-01"); err == nil {
		t.Error("releitura após o UPDATE falhou e o erro foi engolido")
	}
}

func TestErrosTraduzidosEDesligamento(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := infrastructure.NewRepository()
	c, err := r.CreateCargo(ctx, pool, domain.Cargo{Codigo: "RT-" + uuid.NewString()[:8], Nome: "Cargo", Ativo: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateCargo(ctx, pool, domain.Cargo{Codigo: c.Codigo, Nome: "Dup"}); !errors.Is(err, domain.ErrConflito) {
		t.Fatalf("único: %v", err)
	}
	ent, pes := dbtest.Entidade(t, pool), dbtest.Pessoa(t, pool)
	base := domain.Vinculo{PessoaID: pes, EntidadeID: ent, CargoID: c.ID, Matricula: "M-" + uuid.NewString()[:8],
		RegimeTrabalho: "clt", RegimePrevidencia: "rgps", CargaHorariaSemanal: 40, DataAdmissao: "2026-01-01", Situacao: "ativo"}
	fk := base
	fk.PessoaID = uuid.New()
	if _, err := r.CreateVinculo(ctx, pool, fk); !errors.Is(err, domain.ErrInvalido) {
		t.Fatalf("FK: %v", err)
	}
	v, err := r.CreateVinculo(ctx, pool, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE rh_vinculos SET data_desligamento = '2026-06-30', situacao = 'desligado' WHERE id = $1`, v.ID); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetVinculo(ctx, pool, v.ID)
	if err != nil || got.DataDesligamento == nil || *got.DataDesligamento != "2026-06-30" {
		t.Fatalf("desligamento: %+v %v", got, err)
	}
	lista, total, err := r.ListVinculos(ctx, pool, domain.FiltroVinculos{Escopo: auth.EscopoSQL{Todos: true}, Texto: base.Matricula, Situacao: "desligado"}, pagination.New(1, 20, 0))
	if err != nil || total != 1 || len(lista) != 1 || lista[0].DataDesligamento == nil || *lista[0].DataDesligamento != "2026-06-30" {
		t.Fatalf("listar desligado: %+v %d %v", lista, total, err)
	}
	if _, err := r.GetVinculo(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("sem linha: %v", err)
	}
	if _, err := r.DecidirAfastamento(ctx, pool, uuid.New(), "aprovado", ""); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("decidir inexistente: %v", err)
	}
	a, err := r.CreateAfastamento(ctx, pool, domain.Afastamento{VinculoID: v.ID, Tipo: "outro", Inicio: "2026-03-01", Fim: "2026-03-02"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecidirAfastamento(ctx, pool, a.ID, "recusado", "obs"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecidirAfastamento(ctx, pool, a.ID, "aprovado", ""); !errors.Is(err, domain.ErrConflito) {
		t.Fatalf("redecidir: %v", err)
	}
}
