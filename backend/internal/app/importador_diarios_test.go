package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/importador"
)

// TestImportadorDiarioBordo cobre o executor de diário de bordo da frota:
// caminho feliz com motorista/medidor, idempotência, tolerância a dados
// inconsistentes do legado (chegada antes da saída, medidor final menor que o
// inicial), validações e propagação de falhas de banco.
func TestImportadorDiarioBordo(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()
	ent := dbtest.Entidade(t, pool)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := ex["frota_veiculos"](ctx, tx, "frota_veiculos", map[string]any{
		"entidade_id":    ent.String(),
		"codigo_frota":   "DB-" + uuid.NewString()[:8],
		"placa":          "DIA-1234",
		"marca_modelo":   "Caminhão",
		"ano_fabricacao": 2021.0,
		"medidor_atual":  1000.0,
	}); err != nil {
		t.Fatal(err)
	}
	cpf := dbtest.CPF()
	doc := importador.ApenasDigitos(cpf)
	pesID, err := ex["pessoas"](ctx, tx, "pessoas", map[string]any{"nome": "Motorista Diário", "cpf": cpf})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO frota_motoristas (pessoa_id, cnh_numero, cnh_categoria, cnh_validade)
		VALUES ($1, $2, 'D', '2030-01-01')`, pesID, "CNH-"+uuid.NewString()[:8]); err != nil {
		t.Fatal(err)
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
	base := map[string]any{
		"placa": "dia1234", "cpf_motorista": doc,
		"saida_em": "2024-03-10 08:00:00", "chegada_em": "2024-03-10 17:00:00",
		"medidor_inicial": 1000.0, "medidor_final": 1240.0,
		"origem": "Garagem", "destino": "Obra Norte", "observacao": "viagem ok",
	}

	// Caminho feliz: insere com motorista e medidor; reimportação é idempotente.
	id1, err := ex["frota_diarios"](ctx, tx, "frota_diarios", base)
	if err != nil {
		t.Fatalf("diário feliz: %v", err)
	}
	id2, err := ex["frota_diarios"](ctx, tx, "frota_diarios", base)
	if err != nil || id2 != id1 {
		t.Fatalf("idempotência: %s vs %s err=%v", id1, id2, err)
	}
	var med float64
	var chegadaNula bool
	var medFim *float64
	var motID *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT v.medidor_atual, d.chegada_em IS NULL, d.medidor_final, d.motorista_id
		FROM frota_diarios d JOIN frota_veiculos v ON v.id = d.veiculo_id WHERE d.id = $1`, id1).Scan(&med, &chegadaNula, &medFim, &motID); err != nil {
		t.Fatal(err)
	}
	if med != 1240.0 || chegadaNula || medFim == nil || *medFim != 1240.0 || motID == nil {
		t.Fatalf("feliz: med=%.1f chegadaNula=%v medFim=%v mot=%v", med, chegadaNula, medFim, motID)
	}

	// Dados inconsistentes do legado entram sem o campo conflitante: chegada
	// antes da saída vira NULL e medidor final menor que o inicial vira NULL
	// (sem mexer no medidor atual do veículo).
	inc := com(base, map[string]any{"saida_em": "2024-04-01 10:00:00", "chegada_em": "2024-04-01 06:00:00",
		"medidor_inicial": 2000.0, "medidor_final": 1500.0})
	idInc, err := ex["frota_diarios"](ctx, tx, "frota_diarios", inc)
	if err != nil {
		t.Fatalf("inconsistente: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT v.medidor_atual, d.chegada_em IS NULL, d.medidor_final
		FROM frota_diarios d JOIN frota_veiculos v ON v.id = d.veiculo_id WHERE d.id = $1`, idInc).Scan(&med, &chegadaNula, &medFim); err != nil {
		t.Fatal(err)
	}
	if med != 1240.0 || !chegadaNula || medFim != nil {
		t.Fatalf("inconsistente: med=%.1f chegadaNula=%v medFim=%v", med, chegadaNula, medFim)
	}

	// Chegada ilegível e medidor final zerado também são descartados; CPF que
	// não resolve motorista não impede a carga.
	semMot := com(base, map[string]any{"saida_em": "2024-05-01 09:00:00", "chegada_em": "ilegível",
		"medidor_inicial": 2500.0, "medidor_final": 0.0, "cpf_motorista": "00000000000"})
	idSM, err := ex["frota_diarios"](ctx, tx, "frota_diarios", semMot)
	if err != nil {
		t.Fatalf("sem motorista: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT chegada_em IS NULL, medidor_final, motorista_id
		FROM frota_diarios WHERE id = $1`, idSM).Scan(&chegadaNula, &medFim, &motID); err != nil {
		t.Fatal(err)
	}
	if !chegadaNula || medFim != nil || motID != nil {
		t.Fatalf("sem motorista: chegadaNula=%v medFim=%v mot=%v", chegadaNula, medFim, motID)
	}

	// Validações.
	invalidos := map[string]map[string]any{
		"sem veículo":      {"codigo_frota": "NAO-" + uuid.NewString()[:8], "saida_em": "2024-01-01", "medidor_inicial": 1.0},
		"saída inválida":   com(base, map[string]any{"saida_em": "xx", "medidor_inicial": 10.0}),
		"medidor negativo": com(base, map[string]any{"saida_em": "2024-01-02", "medidor_inicial": -5.0}),
		"medidor ausente":  {"placa": "dia1234", "saida_em": "2024-01-03"},
	}
	for nome, linha := range invalidos {
		if _, err := ex["frota_diarios"](ctx, tx, "frota_diarios", linha); !errors.Is(err, importador.ErrInvalido) {
			t.Errorf("%s: esperava ErrInvalido, obteve %v", nome, err)
		}
	}

	// Propagação de falhas de banco após consultas bem-sucedidas.
	falhas := []struct {
		nome, alvo string
		linha      map[string]any
	}{
		{"idempotência", "SELECT id FROM public.frota_diarios", com(base, map[string]any{"saida_em": "2024-07-01 08:00:00", "medidor_inicial": 3000.0})},
		{"inserção", "INSERT INTO public.frota_diarios", com(base, map[string]any{"saida_em": "2024-07-02 08:00:00", "medidor_inicial": 3100.0})},
		{"medidor", "SET medidor_atual = GREATEST", com(base, map[string]any{"saida_em": "2024-07-03 08:00:00", "medidor_inicial": 3200.0, "medidor_final": 3300.0})},
	}
	for _, f := range falhas {
		if _, err := ex["frota_diarios"](ctx, txFalha{Tx: tx, alvo: f.alvo}, "frota_diarios", f.linha); !errors.Is(err, errInjetado) {
			t.Errorf("%s: falha de banco não propagada: %v", f.nome, err)
		}
	}
}
