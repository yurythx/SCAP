package relatorios_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/relatorios"
)

func TestEngineRelatoriosCSVJSONEHistorico(t *testing.T) {
	pool := dbtest.Pool(t)
	eng := relatorios.NewEngine(pool)
	ctx := context.Background()
	ator := dbtest.User(t, pool)

	eng.Registrar(relatorios.Definicao{
		Chave:     "teste.resumo",
		Modulo:    "plataforma",
		Titulo:    "Resumo de teste",
		Descricao: "Valida exportação CSV e JSON",
		Permissao: "teste:read",
		Colunas: []relatorios.Coluna{
			{Chave: "codigo", Rotulo: "Código"},
			{Chave: "nome", Rotulo: "Nome"},
		},
	}, func(_ context.Context, _ map[string]string) ([]map[string]any, error) {
		return []map[string]any{
			{"codigo": "01", "nome": "Item A"},
			{"codigo": "02", "nome": "Item B"},
		}, nil
	})

	if len(eng.Catalogo()) != 1 {
		t.Fatalf("esperava 1 relatório registrado, veio %d", len(eng.Catalogo()))
	}

	csvRes, err := eng.Gerar(ctx, "teste.resumo", relatorios.FormatoCSV, map[string]string{"ano": "2026"}, &ator)
	if err != nil || csvRes.TotalLinhas != 2 || !strings.Contains(string(csvRes.Dados), "Código;Nome") {
		t.Fatalf("CSV inesperado: %+v err=%v", csvRes, err)
	}

	jsonRes, err := eng.Gerar(ctx, "teste.resumo", relatorios.FormatoJSON, nil, &ator)
	if err != nil || !strings.Contains(string(jsonRes.Dados), `"Item A"`) {
		t.Fatalf("JSON inesperado: %+v err=%v", jsonRes, err)
	}

	hist, err := eng.Historico(ctx)
	if err != nil || len(hist) < 2 {
		t.Fatalf("esperava ao menos 2 execuções no histórico, veio %d err=%v", len(hist), err)
	}

	if _, err := eng.Gerar(ctx, "inexistente", relatorios.FormatoCSV, nil, nil); !errors.Is(err, relatorios.ErrNaoEncontrado) {
		t.Fatalf("esperava ErrNaoEncontrado, veio %v", err)
	}
	if _, err := eng.Gerar(ctx, "teste.resumo", "xml", nil, nil); !errors.Is(err, relatorios.ErrFormatoInvalido) {
		t.Fatalf("esperava ErrFormatoInvalido, veio %v", err)
	}
}
