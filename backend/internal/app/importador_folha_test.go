package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/importador"
)

// TestImportadorFolha cobre a carga do histórico de folha (rubricas,
// competências, contracheques e itens) a partir de um sistema legado:
// idempotência, validações e propagação de falhas de banco.
func TestImportadorFolha(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()

	vinc := dbtest.Vinculo(t, pool)
	var mat string
	if err := pool.QueryRow(ctx, `SELECT matricula FROM rh_vinculos WHERE id = $1`, vinc.ID).Scan(&mat); err != nil {
		t.Fatal(err)
	}
	ent := vinc.EntidadeID.String()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rodar := func(destino string, m map[string]any) (string, error) {
		return ex[destino](ctx, tx, destino, m)
	}
	com := func(base, extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range base {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	cod := "E-" + uuid.NewString()[:8]
	rubrica := map[string]any{"codigo": cod, "nome": "Salário", "natureza": "provento",
		"codigo_esocial": "1000", "incide_inss": true, "incide_irrf": true, "incide_fgts": true, "automatica": true}
	comp := map[string]any{"entidade_id": ent, "ano": 2024.0, "mes": 3.0, "tipo": "mensal",
		"total_bruto": 10000.0, "total_descontos": 2000.0, "total_liquido": 8000.0, "total_fgts": 800.0,
		"total_inss_patronal": 2000.0, "total_rpps_patronal": 0.0}
	cheque := map[string]any{"entidade_id": ent, "ano": 2024.0, "mes": 3.0, "tipo": "mensal", "matricula": mat,
		"salario_base": 3000.0, "total_proventos": 3200.0, "total_descontos": 640.0, "valor_liquido": 2560.0,
		"base_inss": 3200.0, "valor_inss": 320.0, "base_irrf": 2880.0, "valor_irrf": 100.0,
		"base_fgts": 3200.0, "valor_fgts": 256.0, "valor_inss_patronal": 640.0, "valor_rpps_patronal": 0.0}
	item := map[string]any{"entidade_id": ent, "ano": 2024.0, "mes": 3.0, "tipo": "mensal", "matricula": mat,
		"rubrica_codigo": cod, "referencia": 30.0, "valor": -3000.0} // valor negativo vira positivo

	t.Run("carrega hierarquia e é idempotente", func(t *testing.T) {
		rubID, err := rodar("folha_rubricas", rubrica)
		if err != nil {
			t.Fatalf("rubrica: %v", err)
		}
		if id2, err := rodar("folha_rubricas", rubrica); err != nil || id2 != rubID {
			t.Fatalf("rubrica idempotência: %s vs %s (%v)", rubID, id2, err)
		}
		compID, err := rodar("folha_competencias", comp)
		if err != nil {
			t.Fatalf("competência: %v", err)
		}
		if id2, err := rodar("folha_competencias", comp); err != nil || id2 != compID {
			t.Fatalf("competência idempotência: %s vs %s (%v)", compID, id2, err)
		}
		ccID, err := rodar("folha_contracheques", cheque)
		if err != nil {
			t.Fatalf("contracheque: %v", err)
		}
		if id2, err := rodar("folha_contracheques", cheque); err != nil || id2 != ccID {
			t.Fatalf("contracheque idempotência: %s vs %s (%v)", ccID, id2, err)
		}
		itID, err := rodar("folha_itens", item)
		if err != nil {
			t.Fatalf("item: %v", err)
		}
		if id2, err := rodar("folha_itens", item); err != nil || id2 != itID {
			t.Fatalf("item idempotência: %s vs %s (%v)", itID, id2, err)
		}
		var valor, status, origem string
		if err := tx.QueryRow(ctx, `SELECT fi.valor::text, fc.status, fi.origem FROM folha_itens fi
			JOIN folha_contracheques cc ON cc.id = fi.contracheque_id
			JOIN folha_competencias fc ON fc.id = cc.competencia_id
			WHERE fi.id = $1`, itID).Scan(&valor, &status, &origem); err != nil {
			t.Fatal(err)
		}
		if valor != "3000.00" || status != "fechada" || origem != "importacao" {
			t.Fatalf("esperado 3000.00/fechada/importacao, veio %s/%s/%s", valor, status, origem)
		}
	})

	t.Run("erros de validação", func(t *testing.T) {
		casos := map[string][2]any{
			"rubrica sem codigo":           {"folha_rubricas", com(rubrica, map[string]any{"codigo": ""})},
			"rubrica sem nome":             {"folha_rubricas", com(rubrica, map[string]any{"nome": ""})},
			"rubrica natureza inválida":    {"folha_rubricas", com(rubrica, map[string]any{"natureza": "x"})},
			"competência entidade ruim":    {"folha_competencias", com(comp, map[string]any{"entidade_id": "nao-uuid"})},
			"competência ano baixo":        {"folha_competencias", com(comp, map[string]any{"ano": 1999.0})},
			"competência mes zero":         {"folha_competencias", com(comp, map[string]any{"mes": 0.0})},
			"competência mes alto":         {"folha_competencias", com(comp, map[string]any{"mes": 14.0})},
			"competência tipo inválido":    {"folha_competencias", com(comp, map[string]any{"tipo": "x"})},
			"contracheque sem matrícula":   {"folha_contracheques", com(cheque, map[string]any{"matricula": ""})},
			"contracheque entidade ruim":   {"folha_contracheques", com(cheque, map[string]any{"entidade_id": "nao-uuid"})},
			"contracheque comp ausente":    {"folha_contracheques", com(cheque, map[string]any{"mes": 11.0})},
			"contracheque vínculo ausente": {"folha_contracheques", com(cheque, map[string]any{"matricula": "NAO-EXISTE"})},
			"item sem rubrica_codigo":      {"folha_itens", com(item, map[string]any{"rubrica_codigo": ""})},
			"item entidade ruim":           {"folha_itens", com(item, map[string]any{"entidade_id": "nao-uuid"})},
			"item contracheque ausente":    {"folha_itens", com(item, map[string]any{"mes": 12.0})},
			"item rubrica ausente":         {"folha_itens", com(item, map[string]any{"rubrica_codigo": "NAO-EXISTE"})},
		}
		for nome, c := range casos {
			if _, err := rodar(c[0].(string), c[1].(map[string]any)); !errors.Is(err, importador.ErrInvalido) {
				t.Errorf("%s: esperava ErrInvalido, obteve %v", nome, err)
			}
		}
	})

	t.Run("falhas de banco propagadas", func(t *testing.T) {
		falhas := []struct {
			nome, executor, alvo string
			linha                map[string]any
		}{
			{"rubrica: inserção", "folha_rubricas", "INSERT INTO public.folha_rubricas", rubrica},
			{"competência: inserção", "folha_competencias", "INSERT INTO public.folha_competencias", comp},
			{"contracheque: inserção", "folha_contracheques", "INSERT INTO public.folha_contracheques", cheque},
			{"item: inserção", "folha_itens", "INSERT INTO public.folha_itens", item},
			{"item: idempotência", "folha_itens", "SELECT id FROM public.folha_itens", item},
		}
		for _, f := range falhas {
			if _, err := ex[f.executor](ctx, txFalha{Tx: tx, alvo: f.alvo}, f.executor, f.linha); !errors.Is(err, errInjetado) {
				t.Errorf("%s: falha de banco não propagada: %v", f.nome, err)
			}
		}
	})
}
