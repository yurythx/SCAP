package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/relatorios"
)

// TestRelatoriosOperacionaisGeram gera cada relatório nativo contra dados reais
// e confere que título da folha (sem pessoa credora) aparece nos títulos abertos.
func TestRelatoriosOperacionaisGeram(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	registrarRelatoriosOperacionais(nil, nil) // guarda de dependências nulas

	vinc := dbtest.Vinculo(t, pool)
	suf := uuid.NewString()[:8]
	var veiculo uuid.UUID
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO almox_itens (codigo, descricao) VALUES ($1, 'Papel')`, "R-"+suf)
	if err := pool.QueryRow(ctx, `INSERT INTO frota_veiculos (entidade_id, codigo_frota, marca_modelo, ano_fabricacao) VALUES ($1, $2, 'Utilitário', 2020) RETURNING id`,
		vinc.EntidadeID, "R-"+suf).Scan(&veiculo); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO oficina_ordens_servico (veiculo_id, numero, descricao_problema) VALUES ($1, $2, 'Freio')`, veiculo, "OS-"+suf)
	exec(`INSERT INTO fin_titulos (entidade_id, pessoa_id, tipo, descricao, valor_original, data_emissao, data_vencimento)
		VALUES ($1, $2, 'pagar', 'Fornecedor', 10, '2026-01-01', '2026-01-10')`, vinc.EntidadeID, vinc.PessoaID)
	descFolha := "Folha líquida " + suf
	exec(`INSERT INTO fin_titulos (entidade_id, tipo, descricao, valor_original, data_emissao, data_vencimento, origem)
		VALUES ($1, 'pagar', $2, 20, '2026-01-01', '2026-01-05', 'folha_liquido')`, vinc.EntidadeID, descFolha)
	exec(`INSERT INTO folha_competencias (entidade_id, ano, mes) VALUES ($1, 2097, 1) ON CONFLICT DO NOTHING`, vinc.EntidadeID)

	eng := relatorios.NewEngine(pool)
	registrarRelatoriosOperacionais(eng, pool)
	registrarRelatoriosPlataforma(eng, pool)
	for _, def := range eng.Catalogo() {
		res, err := eng.Gerar(ctx, def.Chave, relatorios.FormatoJSON, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", def.Chave, err)
		}
		if res.TotalLinhas == 0 {
			t.Errorf("%s: esperava ao menos uma linha", def.Chave)
		}
		if def.Chave != "financeiro.titulos_abertos" {
			continue
		}
		var linhas []map[string]any
		if err := json.Unmarshal(res.Dados, &linhas); err != nil {
			t.Fatal(err)
		}
		achou := false
		for _, l := range linhas {
			achou = achou || l["pessoa"] == descFolha
		}
		if !achou {
			t.Errorf("título da folha sem pessoa sumiu do relatório: %s", res.Dados)
		}
	}
}

func TestGerarConsultaFalhas(t *testing.T) {
	linha := func() ([]any, func() map[string]any) {
		var s string
		return []any{&s}, func() map[string]any { return map[string]any{"s": s} }
	}
	for nome, db := range map[string]database.DBTX{"query": dbtest.Fail{}, "scan": dbtest.ScanFail{}, "rows": dbtest.RowsErr{}} {
		if _, err := gerarConsulta(db, "SELECT 1", linha)(context.Background(), nil); !errors.Is(err, dbtest.ErrInjected) {
			t.Errorf("%s: esperava erro injetado, obteve %v", nome, err)
		}
	}
}

func TestLigarRelatoriosAoKernel(t *testing.T) {
	ligarRelatoriosAoKernel(nil, nil) // guarda
	eng := relatorios.NewEngine(nil)
	eng.Registrar(relatorios.Definicao{Chave: "plat.x", Modulo: "modulo-de-plataforma", Permissao: "x:read"}, func(context.Context, map[string]string) ([]map[string]any, error) {
		return nil, nil
	})
	ligarRelatoriosAoKernel(eng, kernel.New(storeQueRecusa{}, slog.New(slog.NewTextHandler(io.Discard, nil))))
	if _, ok := eng.Disponivel("plat.x"); !ok {
		t.Fatal("relatório de módulo que não é plug-in deve continuar disponível")
	}
}
