package app

import (
	"context"
	"errors"
	"testing"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/importador"
)

// TestImportadorSesmt cobre os executores de ASO, treinamento e risco ambiental
// do SESMT: resolução de vínculo por CPF, validações, idempotência e
// propagação de falhas de banco.
func TestImportadorSesmt(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()
	v := dbtest.Vinculo(t, pool)
	var cpf string
	if err := pool.QueryRow(ctx, `SELECT documento FROM pessoas WHERE id=$1`, v.PessoaID).Scan(&cpf); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	com := func(base, extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, val := range base {
			out[k] = val
		}
		for k, val := range extra {
			out[k] = val
		}
		return out
	}
	cpfInexistente := dbtest.CPF()

	// ---------- ASO ----------
	aso := map[string]any{"cpf": cpf, "tipo": "periodico", "resultado": "apto",
		"data_exame": "2021-02-10", "validade": "2022-02-10", "medico_crm": "CRM-MT 1234", "observacao": "ok"}
	idA, err := ex["sesmt_asos"](ctx, tx, "sesmt_asos", aso)
	if err != nil {
		t.Fatalf("ASO feliz: %v", err)
	}
	if idA2, err := ex["sesmt_asos"](ctx, tx, "sesmt_asos", aso); err != nil || idA2 != idA {
		t.Fatalf("ASO idempotente: %s vs %s err=%v", idA, idA2, err)
	}
	// Sem validade (ramo ausente) e com outro tipo/data.
	if _, err := ex["sesmt_asos"](ctx, tx, "sesmt_asos", com(aso, map[string]any{"tipo": "admissional", "data_exame": "2020-01-02", "validade": nil})); err != nil {
		t.Fatalf("ASO sem validade: %v", err)
	}

	// ---------- Treinamento ----------
	trein := map[string]any{"cpf": cpf, "nr_codigo": "NR-35", "titulo": "NR 35",
		"carga_horaria": 24.0, "data_realizacao": "2019-10-21", "ministrante": "Fulano"}
	idT, err := ex["sesmt_treinamentos"](ctx, tx, "sesmt_treinamentos", trein)
	if err != nil {
		t.Fatalf("treino feliz: %v", err)
	}
	if idT2, err := ex["sesmt_treinamentos"](ctx, tx, "sesmt_treinamentos", trein); err != nil || idT2 != idT {
		t.Fatalf("treino idempotente: %s vs %s err=%v", idT, idT2, err)
	}
	// Com validade válida (ramo presente e >= realização).
	if _, err := ex["sesmt_treinamentos"](ctx, tx, "sesmt_treinamentos", com(trein, map[string]any{"titulo": "NR 10", "data_realizacao": "2019-10-26", "validade": "2021-10-26"})); err != nil {
		t.Fatalf("treino com validade: %v", err)
	}

	// ---------- Risco ambiental ----------
	risco := map[string]any{"agente_codigo": "1", "agente_descricao": "FISICO", "vigencia_inicio": "2019-05-21", "intensidade": "moderada"}
	idR, err := ex["sesmt_riscos"](ctx, tx, "sesmt_riscos", risco)
	if err != nil {
		t.Fatalf("risco feliz: %v", err)
	}
	if idR2, err := ex["sesmt_riscos"](ctx, tx, "sesmt_riscos", risco); err != nil || idR2 != idR {
		t.Fatalf("risco idempotente: %s vs %s err=%v", idR, idR2, err)
	}
	// Com vigência fim válida.
	if _, err := ex["sesmt_riscos"](ctx, tx, "sesmt_riscos", com(risco, map[string]any{"agente_codigo": "2", "vigencia_fim": "2025-05-21"})); err != nil {
		t.Fatalf("risco com fim: %v", err)
	}

	// ---------- Validações ----------
	invalidos := map[string][2]any{
		"ASO cpf curto":            {"sesmt_asos", com(aso, map[string]any{"cpf": "123"})},
		"ASO vínculo ausente":      {"sesmt_asos", com(aso, map[string]any{"cpf": cpfInexistente})},
		"ASO tipo inválido":        {"sesmt_asos", com(aso, map[string]any{"tipo": "x"})},
		"ASO resultado inválido":   {"sesmt_asos", com(aso, map[string]any{"resultado": "x"})},
		"ASO sem data":             {"sesmt_asos", com(aso, map[string]any{"data_exame": nil})},
		"ASO data inválida":        {"sesmt_asos", com(aso, map[string]any{"data_exame": "2021-13-40"})},
		"ASO validade inválida":    {"sesmt_asos", com(aso, map[string]any{"validade": "2022-13-40"})},
		"treino vínculo ausente":   {"sesmt_treinamentos", com(trein, map[string]any{"cpf": cpfInexistente})},
		"treino sem titulo":        {"sesmt_treinamentos", com(trein, map[string]any{"titulo": nil})},
		"treino carga zero":        {"sesmt_treinamentos", com(trein, map[string]any{"carga_horaria": 0.0})},
		"treino data inválida":     {"sesmt_treinamentos", com(trein, map[string]any{"data_realizacao": "2019-99-99"})},
		"treino validade inválida": {"sesmt_treinamentos", com(trein, map[string]any{"validade": "2019-99-99"})},
		"treino validade antes":    {"sesmt_treinamentos", com(trein, map[string]any{"validade": "2000-01-01"})},
		"risco sem codigo":         {"sesmt_riscos", com(risco, map[string]any{"agente_codigo": nil})},
		"risco inicio inválido":    {"sesmt_riscos", com(risco, map[string]any{"vigencia_inicio": "2019-99-99"})},
		"risco fim inválido":       {"sesmt_riscos", com(risco, map[string]any{"agente_codigo": "9", "vigencia_fim": "2019-99-99"})},
	}
	for nome, c := range invalidos {
		if _, err := ex[c[0].(string)](ctx, tx, c[0].(string), c[1].(map[string]any)); !errors.Is(err, importador.ErrInvalido) {
			t.Errorf("%s: esperava ErrInvalido, obteve %v", nome, err)
		}
	}

	// ---------- Falhas de banco ----------
	falhas := []struct {
		nome, executor, alvo string
		linha                map[string]any
	}{
		{"vínculo: erro de banco", "sesmt_asos", "FROM public.rh_vinculos", aso},
		{"ASO: inserção", "sesmt_asos", "INSERT INTO public.sesmt_asos", com(aso, map[string]any{"data_exame": "2023-03-03"})},
		{"ASO: idempotência fallback", "sesmt_asos", "SELECT id FROM public.sesmt_asos", aso},
		{"treino: inserção", "sesmt_treinamentos", "INSERT INTO public.sesmt_treinamentos", com(trein, map[string]any{"data_realizacao": "2023-03-03"})},
		{"treino: idempotência fallback", "sesmt_treinamentos", "SELECT id FROM public.sesmt_treinamentos", trein},
		{"risco: inserção", "sesmt_riscos", "INSERT INTO public.sesmt_ambientes_riscos", com(risco, map[string]any{"agente_codigo": "7"})},
		{"risco: idempotência fallback", "sesmt_riscos", "SELECT id FROM public.sesmt_ambientes_riscos", risco},
	}
	for _, f := range falhas {
		if _, err := ex[f.executor](ctx, txFalha{Tx: tx, alvo: f.alvo}, f.executor, f.linha); !errors.Is(err, errInjetado) {
			t.Errorf("%s: falha de banco não propagada: %v", f.nome, err)
		}
	}
}
