package app

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/fuso"
	"github.com/yurythx/scap/internal/platform/importador"
)

func TestMercosulEquivalente(t *testing.T) {
	for in, want := range map[string]string{
		"ABC1234": "ABC1C34", // antiga -> Mercosul
		"ABC1C34": "ABC1234", // Mercosul -> antiga
		"ABC1J34": "ABC1934",
		"ABC1K34": "", // K não tem equivalente numérico
		"ABC123":  "",
		"1BC1234": "",
		"ABCD234": "",
		"ABC12X4": "",
	} {
		if got := mercosulEquivalente(in); got != want {
			t.Errorf("mercosulEquivalente(%q) = %q, esperado %q", in, got, want)
		}
	}
}

// TestParseDataHoraImportacao: hora sem fuso é a da instituição; data sem
// hora (ou meia-noite em ponto) vira meio-dia local, no mesmo dia.
func TestParseDataHoraImportacao(t *testing.T) {
	fuso.ParaTeste(t, "America/Sao_Paulo")
	for raw, want := range map[string]string{
		"2025-06-15":                 "2025-06-15T15:00:00Z",
		"2025-06-15 00:00:00":        "2025-06-15T15:00:00Z",
		"2025-06-15T00:00:00Z":       "2025-06-15T15:00:00Z",
		"2025-06-15 14:30:00":        "2025-06-15T17:30:00Z",
		"2025-06-15T14:30:00":        "2025-06-15T17:30:00Z",
		" 2025-06-15T14:30:00-04:00": "2025-06-15T18:30:00Z",
	} {
		got, err := parseDataHoraImportacao(raw)
		if err != nil || got.Format(time.RFC3339) != want {
			t.Errorf("parseDataHoraImportacao(%q) = %s %v, esperado %s", raw, got.Format(time.RFC3339), err, want)
		}
		if local := got.In(fuso.Local()); local.Format(time.DateOnly) != "2025-06-15" {
			t.Errorf("%q mudou de dia no fuso local: %s", raw, local)
		}
	}
	if _, err := parseDataHoraImportacao("15/06/2025"); err == nil {
		t.Error("formato desconhecido aceito")
	}
}

// TestVeiculoDaImportacao: placa tem prioridade (inclusive na grafia
// Mercosul); código de frota só vale se o veículo não tiver outra placa.
func TestVeiculoDaImportacao(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ent, outraEnt := dbtest.Entidade(t, pool), dbtest.Entidade(t, pool)
	sfx := uuid.NewString()[:6]
	// Placas aleatórias: a base de teste é compartilhada e outros testes
	// deixam veículos com placas fixas.
	rnd := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 7))
	letras := func(n int) string {
		out := make([]byte, n)
		for i := range out {
			out[i] = byte('A' + rnd.IntN(26))
		}
		return string(out)
	}
	semDono := func() string { return letras(3) + "9" + letras(1) + "99" }
	antiga := letras(3) + "1234"
	semPlaca := "SP-" + sfx
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	novo := func(entidade uuid.UUID, codigo, placa string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO frota_veiculos (entidade_id, codigo_frota, placa, tipo, marca_modelo, ano_fabricacao, medidor_tipo)
			VALUES ($1, $2, $3, 'leve', 'x', 2020, 'hodometro') RETURNING id`, entidade, codigo, placa).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	comPlaca := novo(ent, "CP-"+sfx, antiga[:3]+"-"+antiga[3:])
	vazio := novo(ent, semPlaca, "")
	novo(ent, "AMB-"+sfx, "")
	novo(outraEnt, "AMB-"+sfx, "")

	casos := []struct {
		nome, placa, cod string
		want             uuid.UUID
	}{
		{"placa exata", antiga, "", comPlaca},
		{"placa na grafia Mercosul", mercosulEquivalente(antiga), "", comPlaca},
		{"placa vence código de outro veículo", antiga, semPlaca, comPlaca},
		{"código de veículo sem placa", semDono(), semPlaca, vazio},
		{"código sem placa informada", "", "CP-" + sfx, comPlaca},
		{"código com placa equivalente", mercosulEquivalente(antiga), "CP-" + sfx, comPlaca},
	}
	for _, c := range casos {
		got, err := veiculoDaImportacao(ctx, tx, c.placa, c.cod)
		if err != nil || got != c.want {
			t.Errorf("%s: %s %v (esperado %s)", c.nome, got, err, c.want)
		}
	}
	for nome, c := range map[string][2]string{
		"nada informado":            {"", ""},
		"placa inexistente":         {semDono(), ""},
		"código inexistente":        {"", "NAO-" + sfx},
		"código de outra placa":     {semDono(), "CP-" + sfx},
		"código ambíguo":            {"", "AMB-" + sfx},
		"placa e código inexistent": {semDono(), "NAO-" + sfx},
	} {
		if _, err := veiculoDaImportacao(ctx, tx, c[0], c[1]); !errors.Is(err, importador.ErrInvalido) {
			t.Errorf("%s: esperava ErrInvalido, obteve %v", nome, err)
		}
	}
}

// TestVeiculoDaImportacaoFalhaDoBanco: erro de banco (não "sem linha") é
// propagado, não vira quarentena.
func TestVeiculoDaImportacaoFalhaDoBanco(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	for _, c := range [][2]string{{"ABC1234", ""}, {"", "X"}} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `SELECT 1/0`); err == nil {
			t.Fatal("transação deveria abortar")
		}
		if _, err := veiculoDaImportacao(ctx, tx, c[0], c[1]); err == nil || errors.Is(err, importador.ErrInvalido) || errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%v: erro de banco engolido: %v", c, err)
		}
		_ = tx.Rollback(ctx)
	}
}
