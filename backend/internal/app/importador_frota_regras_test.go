package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/importador"
)

var errInjetado = errors.New("falha injetada")

// txFalha repassa tudo à transação real, menos o comando cujo SQL contém
// alvo, que falha: cobre os ramos de erro de banco que vêm depois de uma
// consulta bem-sucedida.
type txFalha struct {
	pgx.Tx
	alvo string
}

type linhaComErro struct{}

func (linhaComErro) Scan(...any) error { return errInjetado }

func (f txFalha) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, f.alvo) {
		return linhaComErro{}
	}
	return f.Tx.QueryRow(ctx, sql, args...)
}

func (f txFalha) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, f.alvo) {
		return pgconn.CommandTag{}, errInjetado
	}
	return f.Tx.Exec(ctx, sql, args...)
}

// TestImportadorFrotaValidacoesEFalhas: validações de multa e taxa e
// propagação de toda falha de banco (não vira quarentena nem é engolida).
func TestImportadorFrotaValidacoesEFalhas(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()
	ent := dbtest.Entidade(t, pool)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	cod := "VF-" + uuid.NewString()[:8]
	if _, err := tx.Exec(ctx, `INSERT INTO frota_veiculos (entidade_id, codigo_frota, tipo, marca_modelo, ano_fabricacao, medidor_tipo)
		VALUES ($1, $2, 'leve', 'x', 2020, 'hodometro')`, ent, cod); err != nil {
		t.Fatal(err)
	}
	semVeiculo := map[string]any{"codigo_frota": "NAO-" + uuid.NewString()[:8]}
	com := func(base map[string]any, extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range base {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	multa := map[string]any{"codigo_frota": cod, "data_infracao": "2025-05-10T08:00:00", "descricao": "Estacionamento", "valor": 88.38, "auto_infracao": "AI-" + cod}
	taxa := map[string]any{"codigo_frota": cod, "exercicio": 2025.0, "vencimento": "2025-03-31T00:00:00", "valor": 100.0}

	// Padrões aplicados (status 'aberta', tipo 'licenciamento', datas com hora).
	if _, err := ex["frota_multas"](ctx, tx, "frota_multas", com(multa, map[string]any{"vencimento": "2025-06-10T00:00:00"})); err != nil {
		t.Fatalf("multa com padrões: %v", err)
	}
	if _, err := ex["frota_taxas"](ctx, tx, "frota_taxas", taxa); err != nil {
		t.Fatalf("taxa com padrões: %v", err)
	}
	var stMulta, stTaxa, tipoTaxa string
	if err := tx.QueryRow(ctx, `SELECT m.status, t.status, t.tipo FROM frota_multas m, frota_taxas t, frota_veiculos v
		WHERE v.codigo_frota = $1 AND m.veiculo_id = v.id AND t.veiculo_id = v.id`, cod).Scan(&stMulta, &stTaxa, &tipoTaxa); err != nil {
		t.Fatal(err)
	}
	if stMulta != "aberta" || stTaxa != "aberta" || tipoTaxa != "licenciamento" {
		t.Fatalf("padrões: multa=%s taxa=%s tipo=%s", stMulta, stTaxa, tipoTaxa)
	}

	invalidos := map[string][2]any{
		"multa sem veículo":         {"frota_multas", com(multa, semVeiculo)},
		"multa data inválida":       {"frota_multas", com(multa, map[string]any{"data_infracao": "2025-13-40"})},
		"multa vencimento inválido": {"frota_multas", com(multa, map[string]any{"vencimento": "31/12/2025"})},
		"multa status inválido":     {"frota_multas", com(multa, map[string]any{"status": "x"})},
		"taxa sem veículo":          {"frota_taxas", com(taxa, semVeiculo)},
		"taxa exercício inválido":   {"frota_taxas", com(taxa, map[string]any{"exercicio": 1900.0})},
		"taxa vencimento inválido":  {"frota_taxas", com(taxa, map[string]any{"vencimento": "2025-02-30"})},
		"taxa status inválido":      {"frota_taxas", com(taxa, map[string]any{"status": "x"})},
	}
	for nome, c := range invalidos {
		if _, err := ex[c[0].(string)](ctx, tx, c[0].(string), c[1].(map[string]any)); !errors.Is(err, importador.ErrInvalido) {
			t.Errorf("%s: esperava ErrInvalido, obteve %v", nome, err)
		}
	}

	abast := map[string]any{"codigo_frota": cod, "combustivel": "diesel", "litros": 50.0, "valor_total": 300.0, "medidor_leitura": 999.0, "data_hora": "2025-04-01"}
	novoAbast := func() map[string]any {
		return com(abast, map[string]any{"valor_total": float64(len(uuid.NewString())) + float64(uuid.New().ID()%1000)})
	}
	bem := map[string]any{"entidade_id": ent.String(), "tombamento": "TB-" + uuid.NewString()[:8], "descricao": "Bem", "data_aquisicao": "2020-01-01",
		"valor_aquisicao": 100.0, "situacao": "baixado", "data_baixa": "2021-01-01"}
	falhas := []struct {
		nome, executor, alvo string
		linha                map[string]any
	}{
		{"abastecimento: idempotência", "frota_abastecimentos", "SELECT id FROM public.frota_abastecimentos", novoAbast()},
		{"abastecimento: inserção", "frota_abastecimentos", "INSERT INTO public.frota_abastecimentos", novoAbast()},
		{"abastecimento: medidor", "frota_abastecimentos", "SET medidor_atual = GREATEST", novoAbast()},
		{"multa: idempotência", "frota_multas", "SELECT id FROM public.frota_multas", com(multa, map[string]any{"auto_infracao": "F1"})},
		{"taxa: idempotência", "frota_taxas", "SELECT id FROM public.frota_taxas", com(taxa, map[string]any{"valor": 1.0})},
		{"bem baixado: inserção", "patrimonio_bens", "INSERT INTO public.patrimonio_bens", bem},
		{"bem baixado: movimentação", "patrimonio_bens", "INSERT INTO public.patrimonio_movimentacoes", bem},
	}
	for _, f := range falhas {
		if _, err := ex[f.executor](ctx, txFalha{Tx: tx, alvo: f.alvo}, f.executor, f.linha); !errors.Is(err, errInjetado) {
			t.Errorf("%s: falha de banco não propagada: %v", f.nome, err)
		}
	}
}
