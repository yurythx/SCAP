package infrastructure_test

import (
	"context"
	"errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/platform/auth"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/financeiro/domain"
	"github.com/yurythx/scap/internal/modules/financeiro/infrastructure"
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
		_, erros["CreateContaBancaria"] = r.CreateContaBancaria(ctx, db, domain.ContaBancaria{})
		_, erros["GetContaBancariaForUpdate"] = r.GetContaBancariaForUpdate(ctx, db, id)
		_, erros["ListContasBancarias"] = r.ListContasBancarias(ctx, db, auth.EscopoSQL{Todos: true})
		_, erros["CreateContaContabil"] = r.CreateContaContabil(ctx, db, domain.ContaContabil{})
		_, erros["ListPlanoContas"] = r.ListPlanoContas(ctx, db)
		_, erros["ContaAceitaLancamento"] = r.ContaAceitaLancamento(ctx, db, id)
		_, erros["CreateTitulo"] = r.CreateTitulo(ctx, db, domain.Titulo{})
		_, erros["GetTituloForUpdate"] = r.GetTituloForUpdate(ctx, db, id)
		_, _, erros["ListTitulos"] = r.ListTitulos(ctx, db, domain.FiltroTitulos{}, pagination.New(1, 10, 0))
		_, erros["CreateBaixa"] = r.CreateBaixa(ctx, db, domain.Baixa{}, 1, "parcial")
		_, erros["CreateLancamento"] = r.CreateLancamento(ctx, db, domain.Lancamento{})
		_, _, erros["ListLancamentos"] = r.ListLancamentos(ctx, db, domain.FiltroLancamentos{}, pagination.New(1, 10, 0))
		_, erros["LookupOrdemEntidade"] = r.LookupOrdemEntidade(ctx, db, id)
		_, erros["LookupEntidadeRegime"] = r.LookupEntidadeRegime(ctx, db, id)
		if nome == "fail" {
			erros["UpdateSaldoConta"] = r.UpdateSaldoConta(ctx, db, id, 1)
		}
		for op, err := range erros {
			if err == nil {
				t.Errorf("%s/%s: erro engolido", nome, op)
			}
		}
	}
	if _, err := r.CreateBaixa(ctx, &dbtest.Seq{Row: linhaOK{}}, domain.Baixa{}, 1, "parcial"); err == nil {
		t.Error("falha ao atualizar o título foi engolida")
	}
}

func TestErrosTraduzidos(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	r := infrastructure.NewRepository()
	if _, err := r.ContaAceitaLancamento(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("conta inexistente: %v", err)
	}
	if _, err := r.LookupOrdemEntidade(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ordem inexistente: %v", err)
	}
	if _, err := r.LookupEntidadeRegime(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("entidade inexistente: %v", err)
	}
	ent := dbtest.Entidade(t, pool)
	c := domain.ContaBancaria{EntidadeID: ent, Codigo: "CB-" + uuid.NewString()[:8], Nome: "x"}
	if _, err := r.CreateContaBancaria(ctx, pool, c); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateContaBancaria(ctx, pool, c); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("código repetido: %v", err)
	}
	if _, err := r.CreateContaContabil(ctx, pool, domain.ContaContabil{Padrao: "x", Codigo: "1", Nome: "x", Tipo: "ativo", Natureza: "devedora"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("padrão inválido: %v", err)
	}
	// item com conta inexistente falha depois de gravar o cabeçalho
	l := domain.Lancamento{EntidadeID: ent, DataLancamento: "2026-01-10", Historico: "x", ValorTotal: 1,
		Itens: []domain.LancamentoItem{{ContaID: uuid.New(), Tipo: "debito", Valor: 1}}}
	if _, err := r.CreateLancamento(ctx, pool, l); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("item sem conta: %v", err)
	}
}
