package tabelas_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/tabelas"
)

func TestTabelasNacionais(t *testing.T) {
	pool := dbtest.Pool(t)
	store := tabelas.NewStore(pool)
	ctx := context.Background()

	if !tabelas.TabelaValida(tabelas.TabelaMunicipioIBGE) || tabelas.TabelaValida("inexistente") {
		t.Fatal("TabelaValida falhou")
	}

	// Carga base da migração 000093 deve trazer as 27 UFs e o PCASP 2026.
	resumos, err := store.Resumos(ctx)
	if err != nil {
		t.Fatalf("Resumos: %v", err)
	}
	if len(resumos) < 3 {
		t.Fatalf("esperava ao menos 3 tabelas base carregadas, veio %d", len(resumos))
	}

	ufs, err := store.Buscar(ctx, tabelas.TabelaUF, tabelas.Filtro{Query: "Mato"})
	if err != nil {
		t.Fatalf("Buscar UF: %v", err)
	}
	if len(ufs) < 2 {
		t.Fatalf("esperava Mato Grosso e Mato Grosso do Sul, veio %d", len(ufs))
	}

	mt, err := store.Obter(ctx, tabelas.TabelaUF, 0, "MT")
	if err != nil || mt.Descricao != "Mato Grosso" {
		t.Fatalf("Obter MT falhou: %+v err=%v", mt, err)
	}

	// Carga versionada em lote (idempotente).
	n, err := store.CarregarLote(ctx, tabelas.TabelaMunicipioIBGE, 0, "2026.2", []tabelas.ItemEntrada{
		{Codigo: "5107602", Descricao: "Rondonópolis", UF: "MT", Metadados: json.RawMessage(`{"regiao":"Centro-Oeste"}`)},
		{Codigo: "5103403", Descricao: "Cuiabá", UF: "MT"},
	})
	if err != nil || n != 2 {
		t.Fatalf("CarregarLote: n=%d err=%v", n, err)
	}
	// Reexecução idempotente atualiza versão sem duplicar.
	n, err = store.CarregarLote(ctx, tabelas.TabelaMunicipioIBGE, 0, "2026.3", []tabelas.ItemEntrada{
		{Codigo: "5107602", Descricao: "Rondonópolis", UF: "MT"},
	})
	if err != nil || n != 1 {
		t.Fatalf("CarregarLote idempotente: n=%d err=%v", n, err)
	}
	roo, err := store.Obter(ctx, tabelas.TabelaMunicipioIBGE, 0, "5107602")
	if err != nil || roo.Versao != "2026.3" || roo.UF != "MT" {
		t.Fatalf("Obter 5107602: %+v err=%v", roo, err)
	}

	// Erros esperados.
	if _, err := store.Buscar(ctx, "invalida", tabelas.Filtro{}); !errors.Is(err, tabelas.ErrTabelaInvalida) {
		t.Fatalf("esperava ErrTabelaInvalida, veio %v", err)
	}
	if _, err := store.Obter(ctx, tabelas.TabelaUF, 0, "ZZ"); !errors.Is(err, tabelas.ErrNaoEncontrado) {
		t.Fatalf("esperava ErrNaoEncontrado, veio %v", err)
	}
	if _, err := store.CarregarLote(ctx, tabelas.TabelaCBO, 0, "", []tabelas.ItemEntrada{{Codigo: "1", Descricao: "X"}}); !errors.Is(err, tabelas.ErrItemInvalido) {
		t.Fatalf("esperava ErrItemInvalido sem versão, veio %v", err)
	}
}
