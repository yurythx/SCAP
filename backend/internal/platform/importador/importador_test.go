package importador_test

import (
	"context"
	"strings"
	"testing"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/importador"
)

func TestImportadorStagingQuarentenaEIdempotencia(t *testing.T) {
	pool := dbtest.Pool(t)
	store := importador.NewStore(pool)
	ctx := context.Background()

	// Simula anomalias reais de ERPs legados: CPF válido mascarado, CNPJ válido,
	// data corrompida 1899-12-30 e 3332-03-31, CPF inválido e chave duplicada.
	lote, err := store.PrepararLote(ctx, importador.PrepararPedido{
		Origem:          "erp_legado",
		EntidadeDestino: "pessoas",
		Itens: []importador.ItemBruto{
			{ChaveOrigem: "1", Dados: map[string]any{"nome": "Maria", "documento": "529.982.247-25", "nascimento": "1985-04-10"}},
			{ChaveOrigem: "2", Dados: map[string]any{"nome": "Empresa", "documento": "11.222.333/0001-81", "dt_abertura": "2018-06-30"}},
			{ChaveOrigem: "3", Dados: map[string]any{"nome": "Data Zero Delphi", "documento": "52998224725", "dt_movto": "1899-12-30"}},
			{ChaveOrigem: "4", Dados: map[string]any{"nome": "Data Futura", "documento": "52998224725", "data_nota": "3332-03-31"}},
			{ChaveOrigem: "5", Dados: map[string]any{"nome": "Doc Invalido", "documento": "111.111.111-11"}},
			{ChaveOrigem: "1", Dados: map[string]any{"nome": "Duplicada", "documento": "52998224725"}},
		},
	})
	if err != nil {
		t.Fatalf("PrepararLote: %v", err)
	}
	if lote.TotalLinhas != 6 || lote.TotalValidas != 2 || lote.TotalQuarentena != 4 {
		t.Fatalf("totais inesperados: %+v", lote)
	}

	quar, err := store.ListarItens(ctx, lote.ID, importador.ItemQuarentena)
	if err != nil || len(quar) != 4 {
		t.Fatalf("esperava 4 itens em quarentena, veio %d err=%v", len(quar), err)
	}
	if !strings.Contains(quar[0].MotivoQuarentena, "fora da faixa plausível") {
		t.Fatalf("motivo esperado de data inválida, veio %q", quar[0].MotivoQuarentena)
	}

	// Efetivação 1: carrega apenas os 2 válidos.
	ef1, err := store.EfetivarLote(ctx, lote.ID, nil)
	if err != nil || ef1.Status != importador.StatusEfetivado || ef1.TotalEfetivadas != 2 {
		t.Fatalf("EfetivarLote 1: %+v err=%v", ef1, err)
	}
	// Efetivação 2 (reexecução idempotente): não duplica, mantém total_efetivadas = 2.
	ef2, err := store.EfetivarLote(ctx, lote.ID, nil)
	if err != nil || ef2.TotalEfetivadas != 2 {
		t.Fatalf("EfetivarLote idempotente: %+v err=%v", ef2, err)
	}
}
