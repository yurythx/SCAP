package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/importador"
)

// TestImportadorCadastrosComplementares cobre a carga de endereço e papéis
// de pessoas, dados fiscais de itens, ordens de serviço com itens e o
// histórico de movimentação de estoque vindos de um sistema legado.
func TestImportadorCadastrosComplementares(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()
	sfx := uuid.NewString()[:8]
	ent := dbtest.Entidade(t, pool)

	emTx := func(t *testing.T, f func(tx pgx.Tx)) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		f(tx)
	}
	esperaInvalido := func(t *testing.T, err error) {
		t.Helper()
		if !errors.Is(err, importador.ErrInvalido) {
			t.Fatalf("esperava ErrInvalido, obteve %v", err)
		}
	}
	esperaErroDeBanco := func(t *testing.T, err error) {
		t.Helper()
		if err == nil || errors.Is(err, importador.ErrInvalido) {
			t.Fatalf("esperava erro de banco, obteve %v", err)
		}
	}
	endereco := map[string]any{"cep": "70000-000", "logradouro": "Rua A", "numero": "10", "bairro": "Centro", "municipio_ibge": "5300108", "uf": "df"}
	com := func(base map[string]any, extra map[string]any) map[string]any {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	t.Run("pessoa com endereço e papéis", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			cpf := dbtest.CPF()
			dados := com(endereco, map[string]any{"nome": "Fornecedora", "cpf": cpf, "papeis": []any{"fornecedor", "cliente"}})
			id, err := ex["pessoas"](ctx, tx, "pessoas", dados)
			if err != nil {
				t.Fatal(err)
			}
			// Reimportar com outro endereço não sobrescreve o já gravado.
			if _, err := ex["pessoas"](ctx, tx, "pessoas", com(dados, map[string]any{"logradouro": "Rua B", "papeis": []any{"fornecedor"}})); err != nil {
				t.Fatal(err)
			}
			var ends, papeis int
			var logr, uf, cep string
			if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM pessoas_enderecos WHERE pessoa_id = $1),
				(SELECT count(*) FROM pessoas_papeis WHERE pessoa_id = $1 AND origem = 'importacao'),
				(SELECT logradouro || '|' || uf || '|' || cep FROM pessoas_enderecos WHERE pessoa_id = $1)`, id).Scan(&ends, &papeis, &logr); err != nil {
				t.Fatal(err)
			}
			_ = uf
			_ = cep
			if ends != 1 || papeis != 2 || logr != "Rua A|DF|70000000" {
				t.Fatalf("endereço ou papéis: %d %d %s", ends, papeis, logr)
			}
		})
	})
	t.Run("pessoa sem endereço continua válida", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			if _, err := ex["pessoas"](ctx, tx, "pessoas", map[string]any{"nome": "Sem endereço", "cpf": dbtest.CPF()}); err != nil {
				t.Fatal(err)
			}
		})
	})
	for nome, extra := range map[string]map[string]any{
		"CEP inválido":      {"cep": "123"},
		"papel inexistente": {"papeis": []any{"vizinho"}},
	} {
		t.Run(nome, func(t *testing.T) {
			emTx(t, func(tx pgx.Tx) {
				_, err := ex["pessoas"](ctx, tx, "pessoas", com(endereco, com(map[string]any{"nome": "X Y", "cpf": dbtest.CPF()}, extra)))
				esperaInvalido(t, err)
			})
		})
	}
	t.Run("falhas de banco no complemento propagam", func(t *testing.T) {
		for nome, m := range map[string]map[string]any{
			"endereço": endereco,
			"papel":    {"papeis": []any{"fornecedor"}},
		} {
			t.Run(nome, func(t *testing.T) {
				emTx(t, func(tx pgx.Tx) {
					if _, err := tx.Exec(ctx, `SELECT 1/0`); err == nil {
						t.Fatal("esperava abortar a transação")
					}
					esperaErroDeBanco(t, complementarPessoa(ctx, tx, uuid.New(), m, time.Now()))
				})
			})
		}
		t.Run("upsert da pessoa", func(t *testing.T) {
			emTx(t, func(tx pgx.Tx) {
				if _, err := tx.Exec(ctx, `SELECT 1/0`); err == nil {
					t.Fatal("esperava abortar a transação")
				}
				_, err := ex["pessoas"](ctx, tx, "pessoas", map[string]any{"nome": "X Y", "cpf": dbtest.CPF()})
				esperaErroDeBanco(t, err)
			})
		})
	})

	t.Run("item com dados fiscais e EPI preservado", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			cod := "F-" + sfx
			if _, err := ex["almox_itens"](ctx, tx, "almox_itens", map[string]any{"codigo": cod, "descricao": "Luva", "eh_epi": true,
				"ca_numero": "123", "ca_validade": "2030-12-31", "vida_util_dias": 90.0}); err != nil {
				t.Fatal(err)
			}
			// A carga do legado vem sem a marca de EPI: não pode apagá-la.
			if _, err := ex["almox_itens"](ctx, tx, "almox_itens", map[string]any{"codigo": cod, "descricao": "Luva nitrílica",
				"codigo_barras": "7891234567895", "ncm": "4015.19.00", "grupo": "EPI"}); err != nil {
				t.Fatal(err)
			}
			var epi bool
			var ca, barras, ncm, grupo, cat string
			var vida int
			if err := tx.QueryRow(ctx, `SELECT eh_epi, ca_numero, codigo_barras, ncm, grupo, categoria, vida_util_dias FROM almox_itens WHERE codigo = $1`, cod).
				Scan(&epi, &ca, &barras, &ncm, &grupo, &cat, &vida); err != nil {
				t.Fatal(err)
			}
			if !epi || ca != "123" || barras != "7891234567895" || ncm != "40151900" || grupo != "EPI" || vida != 90 {
				t.Fatalf("item: %v %s %s %s %s %s %d", epi, ca, barras, ncm, grupo, cat, vida)
			}
		})
	})
	t.Run("item com NCM inválido", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			_, err := ex["almox_itens"](ctx, tx, "almox_itens", map[string]any{"codigo": "G-" + sfx, "descricao": "x", "ncm": "1234567"})
			esperaInvalido(t, err)
		})
	})

	// Veículo e peça para as OS.
	placa := "TST" + sfx[:4]
	var veic uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO frota_veiculos (entidade_id, codigo_frota, placa, tipo, marca_modelo, ano_fabricacao, medidor_tipo)
		VALUES ($1, $2, $3, 'leve', 'Utilitário', 2020, 'hodometro') RETURNING id`, ent, "V-"+sfx, placa[:3]+"-"+placa[3:]).Scan(&veic); err != nil {
		t.Fatal(err)
	}
	peca := "P-" + sfx
	if _, err := pool.Exec(ctx, `INSERT INTO almox_itens (codigo, descricao) VALUES ($1, 'Filtro')`, peca); err != nil {
		t.Fatal(err)
	}
	os := func(extra map[string]any) map[string]any {
		return com(map[string]any{"numero": "OS-T-" + sfx, "aberta_em": "2021-03-04T00:00:00", "placa": placa, "descricao_problema": "Barulho no motor",
			"itens": []any{
				map[string]any{"tipo": "peca", "codigo_produto": peca, "descricao": "Filtro", "quantidade": 2.0, "valor_unitario": 35.5},
				map[string]any{"tipo": "mao_obra", "descricao": "Troca", "quantidade": 1.0, "valor_unitario": 80.0},
			}}, extra)
	}

	t.Run("OS com itens e custo pela soma", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			id, err := ex["oficina_os"](ctx, tx, "oficina_os", os(map[string]any{"status": "concluida", "tipo": "revisao", "concluida_em": "2021-03-05T10:00:00"}))
			if err != nil {
				t.Fatal(err)
			}
			// Reimportar não duplica os itens nem muda o status.
			if _, err := ex["oficina_os"](ctx, tx, "oficina_os", os(map[string]any{"status": "aberta"})); err != nil {
				t.Fatal(err)
			}
			var itens int
			var pecas, mao float64
			var status, v string
			if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM oficina_os_itens WHERE os_id = o.id), custo_pecas::float8, custo_mao_obra::float8, status, veiculo_id::text
				FROM oficina_ordens_servico o WHERE id = $1`, id).Scan(&itens, &pecas, &mao, &status, &v); err != nil {
				t.Fatal(err)
			}
			if itens != 2 || pecas != 71 || mao != 80 || status != "concluida" || v != veic.String() {
				t.Fatalf("OS: %d %v %v %s %s", itens, pecas, mao, status, v)
			}
		})
	})
	t.Run("OS sem itens e sem descrição, achada pelo código de frota", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			_, err := ex["oficina_os"](ctx, tx, "oficina_os", map[string]any{"numero": "OS-U-" + sfx, "aberta_em": "2022-01-01", "codigo_frota": "V-" + sfx})
			if err != nil {
				t.Fatal(err)
			}
		})
	})
	invalidasOS := map[string]map[string]any{
		"sem número":         {"numero": nil},
		"data inválida":      {"aberta_em": "04/03/2021"},
		"tipo inválido":      {"tipo": "funilaria"},
		"status inválido":    {"status": "parada"},
		"veículo ausente":    {"placa": "ZZZ9999"},
		"conclusão inválida": {"concluida_em": "05/03/2021"},
		"item sem tipo":      {"itens": []any{map[string]any{"descricao": "x", "quantidade": 1.0}}},
		"peça desconhecida":  {"itens": []any{map[string]any{"tipo": "peca", "codigo_produto": "nao-existe-" + sfx, "descricao": "x", "quantidade": 1.0}}},
	}
	for nome, extra := range invalidasOS {
		t.Run("OS "+nome, func(t *testing.T) {
			emTx(t, func(tx pgx.Tx) {
				_, err := ex["oficina_os"](ctx, tx, "oficina_os", os(extra))
				esperaInvalido(t, err)
			})
		})
	}
	t.Run("OS: falha de banco ao achar o veículo propaga", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			if _, err := tx.Exec(ctx, `SELECT 1/0`); err == nil {
				t.Fatal("esperava abortar a transação")
			}
			_, err := ex["oficina_os"](ctx, tx, "oficina_os", os(nil))
			esperaErroDeBanco(t, err)
		})
	})
	t.Run("OS: falha de banco ao gravar item propaga", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			// Valor fora da precisão da coluna estoura no INSERT do item.
			_, err := ex["oficina_os"](ctx, tx, "oficina_os", os(map[string]any{"numero": "OS-V-" + sfx,
				"itens": []any{map[string]any{"tipo": "mao_obra", "descricao": "x", "quantidade": 1.0, "valor_unitario": 1e15}}}))
			esperaErroDeBanco(t, err)
		})
	})

	mov := func(extra map[string]any) map[string]any {
		return com(map[string]any{"referencia_externa": "MOV-" + sfx, "codigo_item": peca, "tipo": "entrada", "quantidade": 3.0,
			"valor_unitario": 10.0, "data_movimento": "2019-05-06T00:00:00", "documento_ref": "NF 1"}, extra)
	}
	t.Run("movimentação histórica idempotente e sem mexer no saldo", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			id1, err := ex["almox_movimentacoes"](ctx, tx, "almox_movimentacoes", mov(nil))
			if err != nil {
				t.Fatal(err)
			}
			id2, err := ex["almox_movimentacoes"](ctx, tx, "almox_movimentacoes", mov(map[string]any{"quantidade": 4.0}))
			if err != nil {
				t.Fatal(err)
			}
			var qtd, saldo float64
			var data string
			if err := tx.QueryRow(ctx, `SELECT m.quantidade::float8, m.data_movimento::text, i.saldo_atual::float8 FROM almox_movimentacoes m
				JOIN almox_itens i ON i.id = m.item_id WHERE m.id = $1`, id2).Scan(&qtd, &data, &saldo); err != nil {
				t.Fatal(err)
			}
			if id1 != id2 || qtd != 4 || data != "2019-05-06" || saldo != 0 {
				t.Fatalf("movimentação: %s %s %v %s %v", id1, id2, qtd, data, saldo)
			}
		})
	})
	for nome, extra := range map[string]map[string]any{
		"sem referência":    {"referencia_externa": nil},
		"data inválida":     {"data_movimento": "06/05/2019"},
		"tipo inválido":     {"tipo": "doacao"},
		"item desconhecido": {"codigo_item": "nao-existe-" + sfx},
	} {
		t.Run("movimentação "+nome, func(t *testing.T) {
			emTx(t, func(tx pgx.Tx) {
				_, err := ex["almox_movimentacoes"](ctx, tx, "almox_movimentacoes", mov(extra))
				esperaInvalido(t, err)
			})
		})
	}
}

// TestImportadorFinanceiroHistorico cobre contas bancárias e títulos
// históricos com baixas (status pela soma, sem duplicar na reimportação).
func TestImportadorFinanceiroHistorico(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()
	sfx := uuid.NewString()[:8]
	ent := dbtest.Entidade(t, pool).String()
	pes := dbtest.Pessoa(t, pool)
	var doc string
	if err := pool.QueryRow(ctx, `SELECT documento FROM pessoas WHERE id = $1`, pes).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	emTx := func(t *testing.T, f func(tx pgx.Tx)) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		f(tx)
	}
	conta := func(tx pgx.Tx) {
		t.Helper()
		if _, err := ex["fin_contas_bancarias"](ctx, tx, "fin_contas_bancarias", map[string]any{"entidade_id": ent, "codigo": "BB-" + sfx,
			"nome": "Conta movimento", "banco_codigo": "001", "agencia": "0001", "conta": "1-9"}); err != nil {
			t.Fatal(err)
		}
	}
	titulo := func(extra map[string]any) map[string]any {
		m := map[string]any{"entidade_id": ent, "referencia_externa": "tit-" + sfx, "tipo": "pagar", "documento": doc,
			"numero_documento": "NF 10/1", "descricao": "Compra de peças", "valor_original": 100.0,
			"data_emissao": "2020-01-10T00:00:00", "data_vencimento": "2020-02-10",
			"baixas": []any{
				map[string]any{"conta_codigo": "BB-" + sfx, "data": "2020-02-09T00:00:00", "valor": 60.0},
				map[string]any{"conta_codigo": "BB-" + sfx, "data": "2020-02-10", "valor": 40.0},
			}}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	t.Run("conta inválida", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			_, err := ex["fin_contas_bancarias"](ctx, tx, "fin_contas_bancarias", map[string]any{"entidade_id": ent, "codigo": "X"})
			if !errors.Is(err, importador.ErrInvalido) {
				t.Fatalf("esperava ErrInvalido: %v", err)
			}
		})
	})
	t.Run("título liquidado, idempotente e sem mexer no saldo", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			conta(tx)
			id1, err := ex["fin_titulos"](ctx, tx, "fin_titulos", titulo(nil))
			if err != nil {
				t.Fatal(err)
			}
			id2, err := ex["fin_titulos"](ctx, tx, "fin_titulos", titulo(map[string]any{"valor_original": 999.0}))
			if err != nil {
				t.Fatal(err)
			}
			var status, origem string
			var pago, valor, saldo float64
			var baixas int
			if err := tx.QueryRow(ctx, `SELECT t.status, t.origem, t.valor_pago::float8, t.valor_original::float8,
				(SELECT count(*) FROM fin_baixas WHERE titulo_id = t.id),
				(SELECT saldo_atual::float8 FROM fin_contas_bancarias WHERE codigo = $2)
				FROM fin_titulos t WHERE t.id = $1`, id1, "BB-"+sfx).Scan(&status, &origem, &pago, &valor, &baixas, &saldo); err != nil {
				t.Fatal(err)
			}
			if id1 != id2 || status != "liquidado" || origem != "importacao" || pago != 100 || valor != 100 || baixas != 2 || saldo != 0 {
				t.Fatalf("título: %s %s %s %s %v %v %d %v", id1, id2, status, origem, pago, valor, baixas, saldo)
			}
		})
	})
	t.Run("parcial e aberto", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			conta(tx)
			for chave, caso := range map[string]struct {
				baixas []any
				status string
			}{
				"p": {[]any{map[string]any{"conta_codigo": "BB-" + sfx, "data": "2020-02-09", "valor": 30.0}}, "parcial"},
				"a": {nil, "aberto"},
			} {
				id, err := ex["fin_titulos"](ctx, tx, "fin_titulos", titulo(map[string]any{"referencia_externa": chave + sfx, "baixas": caso.baixas, "documento": nil, "cnpj": nil}))
				if err == nil {
					t.Fatalf("sem documento deveria falhar: %s", id)
				}
				id, err = ex["fin_titulos"](ctx, tx, "fin_titulos", titulo(map[string]any{"referencia_externa": chave + sfx, "baixas": caso.baixas}))
				if err != nil {
					t.Fatal(err)
				}
				var status string
				if err := tx.QueryRow(ctx, `SELECT status FROM fin_titulos WHERE id = $1`, id).Scan(&status); err != nil || status != caso.status {
					t.Fatalf("%s: %s %v", chave, status, err)
				}
			}
		})
	})
	invalidos := map[string]map[string]any{
		"sem referência":        {"referencia_externa": nil},
		"sem datas":             {"data_vencimento": nil},
		"vencimento antes":      {"data_vencimento": "2019-12-31"},
		"baixa sem conta":       {"baixas": []any{map[string]any{"data": "2020-02-09", "valor": 1.0}}},
		"baixas acima do valor": {"baixas": []any{map[string]any{"conta_codigo": "BB-" + sfx, "data": "2020-02-09", "valor": 100.01}}},
		"pessoa desconhecida":   {"documento": "00000000000191"},
		"conta desconhecida":    {"baixas": []any{map[string]any{"conta_codigo": "nao-existe", "data": "2020-02-09", "valor": 1.0}}},
	}
	for nome, extra := range invalidos {
		t.Run(nome, func(t *testing.T) {
			emTx(t, func(tx pgx.Tx) {
				conta(tx)
				if _, err := ex["fin_titulos"](ctx, tx, "fin_titulos", titulo(extra)); !errors.Is(err, importador.ErrInvalido) {
					t.Fatalf("esperava ErrInvalido: %v", err)
				}
			})
		})
	}
	t.Run("centavos de arredondamento não reprovam", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			conta(tx)
			_, err := ex["fin_titulos"](ctx, tx, "fin_titulos", titulo(map[string]any{"referencia_externa": "c" + sfx,
				"baixas": []any{map[string]any{"conta_codigo": "BB-" + sfx, "data": "2020-02-09", "valor": 100.004}}}))
			if err != nil {
				t.Fatal(err)
			}
		})
	})
	t.Run("falhas de banco propagam", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			conta(tx)
			_, err := ex["fin_titulos"](ctx, tx, "fin_titulos", titulo(map[string]any{"referencia_externa": "o" + sfx, "valor_original": 1e15, "baixas": nil}))
			if err == nil || errors.Is(err, importador.ErrInvalido) {
				t.Fatalf("esperava estouro numérico: %v", err)
			}
		})
		dbtest.ExigeDono(t) // cria gatilho (desfeito no rollback)
		emTx(t, func(tx pgx.Tx) {
			conta(tx)
			if _, err := tx.Exec(ctx, `CREATE FUNCTION teste_recusa_baixa() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'recusada'; END $$;
				CREATE TRIGGER teste_recusa_baixa BEFORE INSERT ON fin_baixas FOR EACH ROW EXECUTE FUNCTION teste_recusa_baixa()`); err != nil {
				t.Fatal(err)
			}
			_, err := ex["fin_titulos"](ctx, tx, "fin_titulos", titulo(map[string]any{"referencia_externa": "g" + sfx}))
			if err == nil || errors.Is(err, importador.ErrInvalido) {
				t.Fatalf("esperava falha do gatilho: %v", err)
			}
		})
	})
}

func TestPlacaNormalizada(t *testing.T) {
	if got := placaNormalizada(" abc-1d23 "); got != "ABC1D23" {
		t.Fatalf("placa: %s", got)
	}
}

func TestImportadorPatrimonioEFrotaAbastecimentos(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()
	sfx := uuid.NewString()[:8]
	ent := dbtest.Entidade(t, pool)

	emTx := func(t *testing.T, f func(tx pgx.Tx)) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		f(tx)
	}

	t.Run("patrimonio ativo, baixado, idempotente e bloqueio de ressurreicao", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			bemBase := map[string]any{
				"entidade_id":            ent.String(),
				"tombamento":             "TOMB-" + sfx,
				"descricao":              "Trator de esteira",
				"categoria":              "maquinas_equipamentos",
				"padrao_contabil":        "cpc",
				"taxa_depreciacao_anual": 10.0,
				"data_aquisicao":         "2020-05-10",
				"valor_aquisicao":        100000.0,
				"valor_atual":            60000.0,
			}
			id, err := ex["patrimonio_bens"](ctx, tx, "patrimonio_bens", bemBase)
			if err != nil {
				t.Fatal(err)
			}
			// Reimportar baixado grava situacao='baixado', valor_atual=0 e movimentacao 'baixa' idempotente.
			bemBaixado := map[string]any{
				"entidade_id":            ent.String(),
				"tombamento":             "TOMB-" + sfx,
				"descricao":              "Trator de esteira",
				"categoria":              "maquinas_equipamentos",
				"padrao_contabil":        "cpc",
				"taxa_depreciacao_anual": 10.0,
				"data_aquisicao":         "2020-05-10",
				"valor_aquisicao":        100000.0,
				"valor_atual":            60000.0,
				"data_baixa":             "2025-03-20T00:00:00Z",
				"valor_baixa":            50000.0,
			}
			id2, err := ex["patrimonio_bens"](ctx, tx, "patrimonio_bens", bemBaixado)
			if err != nil || id2 != id {
				t.Fatalf("baixa: id=%s id2=%s err=%v", id, id2, err)
			}
			// Reimportar a mesma baixa não duplica movimentação.
			if _, err := ex["patrimonio_bens"](ctx, tx, "patrimonio_bens", bemBaixado); err != nil {
				t.Fatal(err)
			}
			var sit string
			var valAt float64
			var movs int
			if err := tx.QueryRow(ctx, `SELECT b.situacao, b.valor_atual,
				(SELECT count(*) FROM patrimonio_movimentacoes m WHERE m.bem_id = b.id AND m.tipo = 'baixa')
				FROM patrimonio_bens b WHERE b.id = $1`, id).Scan(&sit, &valAt, &movs); err != nil {
				t.Fatal(err)
			}
			if sit != "baixado" || valAt != 0 || movs != 1 {
				t.Fatalf("estado baixado: sit=%s valAt=%.2f movs=%d", sit, valAt, movs)
			}
			// Reimportar ativo sobre bem já baixado é rejeitado.
			if _, err := ex["patrimonio_bens"](ctx, tx, "patrimonio_bens", bemBase); !errors.Is(err, importador.ErrInvalido) {
				t.Fatalf("esperava ErrInvalido ao ressuscitar bem baixado, obteve %v", err)
			}
		})
	})

	t.Run("patrimonio validacoes", func(t *testing.T) {
		casos := []map[string]any{
			{"entidade_id": ent.String(), "tombamento": "T1", "descricao": "X", "data_aquisicao": "2020-99-99", "valor_aquisicao": 100.0},
			{"entidade_id": ent.String(), "tombamento": "T1", "descricao": "X", "data_aquisicao": "2020-01-01", "padrao_contabil": "outro", "valor_aquisicao": 100.0},
			{"entidade_id": ent.String(), "tombamento": "T1", "descricao": "X", "data_aquisicao": "2020-01-01", "taxa_depreciacao_anual": 150.0, "valor_aquisicao": 100.0},
			{"entidade_id": ent.String(), "tombamento": "T1", "descricao": "X", "data_aquisicao": "2020-01-01", "valor_aquisicao": 100.0, "data_baixa": "2019-12-31"},
			{"entidade_id": ent.String(), "tombamento": "T1", "descricao": "X", "data_aquisicao": "2020-01-01", "valor_aquisicao": 100.0, "data_baixa": "2021-01-01", "valor_baixa": -1.0},
		}
		for _, c := range casos {
			emTx(t, func(tx pgx.Tx) {
				if _, err := ex["patrimonio_bens"](ctx, tx, "patrimonio_bens", c); !errors.Is(err, importador.ErrInvalido) {
					t.Fatalf("esperava ErrInvalido para %v, obteve %v", c, err)
				}
			})
		}
	})

	t.Run("frota abastecimentos idempotente e atualiza medidor", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			veicID, err := ex["frota_veiculos"](ctx, tx, "frota_veiculos", map[string]any{
				"entidade_id":    ent.String(),
				"codigo_frota":   "FR-" + sfx,
				"placa":          "ABC-9Z99",
				"marca_modelo":   "Caminhao Basculante",
				"ano_fabricacao": 2022.0,
				"medidor_atual":  1000.0,
			})
			if err != nil {
				t.Fatal(err)
			}
			pesID, err := ex["pessoas"](ctx, tx, "pessoas", map[string]any{"nome": "Motorista Teste", "cpf": dbtest.CPF()})
			if err != nil {
				t.Fatal(err)
			}
			cnh := "CNH" + sfx
			if _, err := tx.Exec(ctx, `INSERT INTO frota_motoristas (pessoa_id, cnh_numero, cnh_categoria, cnh_validade) VALUES ($1, $2, 'D', '2030-01-01')`, pesID, cnh); err != nil {
				t.Fatal(err)
			}
			abast := map[string]any{
				"placa":           "abc9z99",
				"cnh_numero":      cnh,
				"data_hora":       "2025-06-15 14:30:00",
				"combustivel":     "diesel_s10",
				"litros":          120.5,
				"valor_total":     723.0,
				"medidor_leitura": 1540.0,
			}
			id1, err := ex["frota_abastecimentos"](ctx, tx, "frota_abastecimentos", abast)
			if err != nil {
				t.Fatal(err)
			}
			// Reimportação idempotente retorna o mesmo ID sem duplicar.
			id2, err := ex["frota_abastecimentos"](ctx, tx, "frota_abastecimentos", abast)
			if err != nil || id2 != id1 {
				t.Fatalf("idempotencia abastecimento: %s vs %s err=%v", id1, id2, err)
			}
			var med float64
			var qtd int
			var motID *uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT v.medidor_atual,
				(SELECT count(*) FROM frota_abastecimentos a WHERE a.veiculo_id = v.id),
				(SELECT a.motorista_id FROM frota_abastecimentos a WHERE a.id = $2)
				FROM frota_veiculos v WHERE v.id = $1`, veicID, id1).Scan(&med, &qtd, &motID); err != nil {
				t.Fatal(err)
			}
			if med != 1540.0 || qtd != 1 || motID == nil {
				t.Fatalf("abastecimento: med=%.1f qtd=%d mot=%v", med, qtd, motID)
			}
			// Validações de erro.
			for _, inv := range []map[string]any{
				{"placa": "", "combustivel": "diesel", "litros": 10.0, "data_hora": "2025-01-01"},
				{"placa": "ABC9Z99", "combustivel": "diesel", "litros": 10.0, "data_hora": "invalida"},
				{"placa": "ZZZ0000", "combustivel": "diesel", "litros": 10.0, "data_hora": "2025-01-01"},
			} {
				if _, err := ex["frota_abastecimentos"](ctx, tx, "frota_abastecimentos", inv); !errors.Is(err, importador.ErrInvalido) {
					t.Fatalf("esperava ErrInvalido para %v, obteve %v", inv, err)
				}
			}

			// Oficina pneus: cria, enriquece com veículo/posição/recapagens e valida erros.
			pneu := map[string]any{
				"numero_fogo":  "FG-" + sfx,
				"marca_modelo": "Pirelli FR01",
				"medida":       "275/80R22.5",
				"placa":        "ABC-9Z99",
				"posicao":      "DD",
				"sulco_mm":     12.5,
				"recapagens":   2.0,
				"situacao":     "montado",
			}
			pid1, err := ex["oficina_pneus"](ctx, tx, "oficina_pneus", pneu)
			if err != nil {
				t.Fatal(err)
			}
			pid2, err := ex["oficina_pneus"](ctx, tx, "oficina_pneus", pneu)
			if err != nil || pid2 != pid1 {
				t.Fatalf("idempotencia pneu: %s vs %s err=%v", pid1, pid2, err)
			}
			var sit, pos string
			var recap int
			var vid *uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT situacao, posicao, recapagens, veiculo_id FROM oficina_pneus WHERE id = $1`, pid1).Scan(&sit, &pos, &recap, &vid); err != nil {
				t.Fatal(err)
			}
			if sit != "montado" || pos != "DD" || recap != 2 || vid == nil {
				t.Fatalf("pneu: sit=%s pos=%s recap=%d vid=%v", sit, pos, recap, vid)
			}
			for _, inv := range []map[string]any{
				{"numero_fogo": "", "marca_modelo": "X", "medida": "Y"},
				{"numero_fogo": "F1", "marca_modelo": "X", "medida": "Y", "situacao": "invalida"},
				{"numero_fogo": "F1", "marca_modelo": "X", "medida": "Y", "recapagens": -1.0},
				{"numero_fogo": "F1", "marca_modelo": "X", "medida": "Y", "placa": "ZZZ0000"},
			} {
				if _, err := ex["oficina_pneus"](ctx, tx, "oficina_pneus", inv); !errors.Is(err, importador.ErrInvalido) {
					t.Fatalf("esperava ErrInvalido para pneu %v, obteve %v", inv, err)
				}
			}

			// Multas e taxas de frota (idempotentes + validações).
			multa := map[string]any{
				"placa":          "ABC-9Z99",
				"cnh_numero":     cnh,
				"auto_infracao":  "AI-" + sfx,
				"data_infracao":  "2025-05-10",
				"vencimento":     "2025-06-10",
				"descricao":      "Excesso de velocidade",
				"local_infracao": "Av. Principal",
				"pontos":         4.0,
				"valor":          195.23,
				"status":         "paga",
			}
			mid1, err := ex["frota_multas"](ctx, tx, "frota_multas", multa)
			if err != nil {
				t.Fatal(err)
			}
			if mid2, err := ex["frota_multas"](ctx, tx, "frota_multas", multa); err != nil || mid2 != mid1 {
				t.Fatalf("idempotencia multa: %s vs %s err=%v", mid1, mid2, err)
			}
			taxa := map[string]any{
				"placa":      "ABC-9Z99",
				"tipo":       "licenciamento",
				"exercicio":  2025.0,
				"vencimento": "2025-07-30",
				"valor":      180.50,
				"status":     "paga",
			}
			tid1, err := ex["frota_taxas"](ctx, tx, "frota_taxas", taxa)
			if err != nil {
				t.Fatal(err)
			}
			if tid2, err := ex["frota_taxas"](ctx, tx, "frota_taxas", taxa); err != nil || tid2 != tid1 {
				t.Fatalf("idempotencia taxa: %s vs %s err=%v", tid1, tid2, err)
			}
			if _, err := ex["frota_multas"](ctx, tx, "frota_multas", map[string]any{"placa": "ABC9Z99", "data_infracao": "2025-01-01", "descricao": "X", "valor": 0.0}); !errors.Is(err, importador.ErrInvalido) {
				t.Fatalf("esperava ErrInvalido multa valor 0: %v", err)
			}
			if _, err := ex["frota_taxas"](ctx, tx, "frota_taxas", map[string]any{"placa": "ABC9Z99", "tipo": "invalido", "exercicio": 2025.0, "vencimento": "2025-01-01"}); !errors.Is(err, importador.ErrInvalido) {
				t.Fatalf("esperava ErrInvalido taxa tipo invalido: %v", err)
			}
		})
	})
}
