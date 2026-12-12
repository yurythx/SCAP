package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	rhDomain "github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/importador"
)

// TestImportadorVidaFuncional cobre a reimportação da vida funcional do
// vínculo (admissão, desligamento, documentos, departamento) e a carga de
// dependentes do IRRF a partir de um sistema de folha legado.
func TestImportadorVidaFuncional(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()

	vinc := dbtest.Vinculo(t, pool)
	var cpf, codCargo, mat string
	if err := pool.QueryRow(ctx, `SELECT p.documento, c.codigo, v.matricula FROM rh_vinculos v
		JOIN pessoas p ON p.id = v.pessoa_id JOIN rh_cargos c ON c.id = v.cargo_id WHERE v.id = $1`, vinc.ID).Scan(&cpf, &codCargo, &mat); err != nil {
		t.Fatal(err)
	}
	outra := dbtest.Pessoa(t, pool)
	unidade := dbtest.Unidade(t, pool)
	var depto uuid.UUID
	slug := "d-" + uuid.NewString()[:10]
	if err := pool.QueryRow(ctx, `INSERT INTO departamentos (unidade_id, nome, slug) VALUES ($1, $2, $2) RETURNING id`, unidade, slug).Scan(&depto); err != nil {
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
	base := func(extra map[string]any) map[string]any {
		m := map[string]any{"entidade_id": vinc.EntidadeID.String(), "matricula": mat, "data_admissao": "2019-03-01",
			"cpf": cpf, "codigo_cargo": codCargo, "regime_trabalho": rhDomain.RegimeCLT, "salario_mensal": 4100.5}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	t.Run("reimportação traz desligamento e documentos", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			id, err := ex["rh_vinculos"](ctx, tx, "rh_vinculos", base(map[string]any{
				"data_desligamento": "2024-06-30T00:00:00", "ctps_numero": "12345", "ctps_serie": "0001",
				"nit_pis": "120.12345.67-8", "departamento_id": depto.String(), "carga_horaria_semanal": 30.0,
			}))
			if err != nil {
				t.Fatal(err)
			}
			if id != vinc.ID.String() {
				t.Fatalf("esperava atualizar o vínculo existente, criou %s", id)
			}
			var adm, desl, sit, ctps, serie, pis string
			var dep uuid.UUID
			var carga int
			var sal float64
			if err := tx.QueryRow(ctx, `SELECT data_admissao::text, data_desligamento::text, situacao, ctps_numero, ctps_serie, nit_pis, departamento_id, carga_horaria_semanal, salario_mensal::float8
				FROM rh_vinculos WHERE id = $1`, vinc.ID).Scan(&adm, &desl, &sit, &ctps, &serie, &pis, &dep, &carga, &sal); err != nil {
				t.Fatal(err)
			}
			if adm != "2019-03-01" || desl != "2024-06-30" || sit != rhDomain.SituacaoDesligado || ctps != "12345" || serie != "0001" ||
				pis != "12012345678" || dep != depto || carga != 30 || sal != 4100.5 {
				t.Fatalf("vida funcional não importada: %s %s %s %s %s %s %s %d %v", adm, desl, sit, ctps, serie, pis, dep, carga, sal)
			}
			// Reimportar sem documentos não apaga os já gravados; sem
			// desligamento, reintegra o vínculo.
			if _, err := ex["rh_vinculos"](ctx, tx, "rh_vinculos", base(nil)); err != nil {
				t.Fatal(err)
			}
			var deslNulo *string
			if err := tx.QueryRow(ctx, `SELECT data_desligamento::text, situacao, ctps_numero, departamento_id FROM rh_vinculos WHERE id = $1`, vinc.ID).
				Scan(&deslNulo, &sit, &ctps, &dep); err != nil {
				t.Fatal(err)
			}
			if deslNulo != nil || sit != rhDomain.SituacaoAtivo || ctps != "12345" || dep != depto {
				t.Fatalf("reintegração ou preservação falhou: %v %s %s %s", deslNulo, sit, ctps, dep)
			}
		})
	})

	t.Run("situação manual de férias é preservada", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			if _, err := tx.Exec(ctx, `UPDATE rh_vinculos SET situacao = 'ferias' WHERE id = $1`, vinc.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := ex["rh_vinculos"](ctx, tx, "rh_vinculos", base(nil)); err != nil {
				t.Fatal(err)
			}
			var sit string
			if err := tx.QueryRow(ctx, `SELECT situacao FROM rh_vinculos WHERE id = $1`, vinc.ID).Scan(&sit); err != nil {
				t.Fatal(err)
			}
			if sit != rhDomain.SituacaoFerias {
				t.Fatalf("situação manual sobrescrita: %s", sit)
			}
		})
	})

	invalidos := []struct {
		nome  string
		extra map[string]any
	}{
		{"PIS curto", map[string]any{"nit_pis": "123"}},
		{"desligamento inválido", map[string]any{"data_desligamento": "30/06/2024"}},
		{"desligamento antes da admissão", map[string]any{"data_desligamento": "2018-01-01"}},
		{"situação inválida", map[string]any{"situacao": "aposentado"}},
		{"desligado sem data", map[string]any{"situacao": rhDomain.SituacaoDesligado}},
		{"ativo com desligamento passado", map[string]any{"situacao": rhDomain.SituacaoAtivo, "data_desligamento": "2024-06-30"}},
		{"departamento malformado", map[string]any{"departamento_id": "x"}},
		{"departamento inexistente", map[string]any{"departamento_id": uuid.NewString()}},
		{"matrícula de outra pessoa", map[string]any{"cpf": nil, "pessoa_id": outra.String()}},
	}
	for _, c := range invalidos {
		t.Run(c.nome, func(t *testing.T) {
			emTx(t, func(tx pgx.Tx) {
				if _, err := ex["rh_vinculos"](ctx, tx, "rh_vinculos", base(c.extra)); !errors.Is(err, importador.ErrInvalido) {
					t.Fatalf("esperava ErrInvalido, obteve %v", err)
				}
			})
		})
	}

	t.Run("falha ao conferir departamento propaga", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			if _, err := tx.Exec(ctx, `SELECT 1/0`); err == nil {
				t.Fatal("esperava erro para abortar a transação")
			}
			// Com ids explícitos, a conferência do departamento é a primeira consulta.
			_, err := ex["rh_vinculos"](ctx, tx, "rh_vinculos", base(map[string]any{"cpf": nil, "codigo_cargo": nil,
				"pessoa_id": vinc.PessoaID.String(), "cargo_id": vinc.CargoID.String(), "departamento_id": depto.String()}))
			if err == nil || errors.Is(err, importador.ErrInvalido) {
				t.Fatalf("esperava erro de banco, obteve %v", err)
			}
		})
	})

	t.Run("dependentes", func(t *testing.T) {
		filho, conjuge := dbtest.CPF(), dbtest.CPF()
		casos := []struct {
			nome   string
			dados  map[string]any
			valido bool
		}{
			{"sem servidor", map[string]any{"cpf": filho, "nome": "Filho"}, false},
			{"CPF inválido", map[string]any{"servidor_cpf": cpf, "cpf": "11111111112", "nome": "Filho"}, false},
			{"servidor desconhecido", map[string]any{"servidor_cpf": dbtest.CPF(), "cpf": filho, "nome": "Filho"}, false},
			{"nascimento inválido", map[string]any{"servidor_cpf": cpf, "cpf": filho, "nome": "Filho", "nascimento": "01/02/2015"}, false},
			{"filho sem nascimento", map[string]any{"servidor_cpf": cpf, "cpf": filho, "nome": "Filho", "parentesco": rhDomain.ParentescoFilho, "inicio": "2015-02-01"}, false},
			{"parentesco desconhecido", map[string]any{"servidor_cpf": cpf, "cpf": conjuge, "nome": "Cônjuge", "parentesco": "primo", "inicio": "2015-02-01"}, false},
			{"cônjuge sem nascimento", map[string]any{"servidor_cpf": cpf, "cpf": conjuge, "nome": "Cônjuge", "parentesco": rhDomain.ParentescoConjuge, "deduz_irrf": true, "inicio": "2010-01-01T00:00:00"}, true},
			{"filho com fim", map[string]any{"servidor_cpf": cpf, "cpf": filho, "nome": "Filho", "nascimento": "2015-02-01T00:00:00", "parentesco": rhDomain.ParentescoFilho,
				"deduz_irrf": true, "universitario": true, "inicio": "2015-02-01", "fim": "2039-01-31T00:00:00"}, true},
		}
		for _, c := range casos {
			t.Run(c.nome, func(t *testing.T) {
				emTx(t, func(tx pgx.Tx) {
					_, err := ex["rh_dependentes"](ctx, tx, "rh_dependentes", c.dados)
					if c.valido && err != nil {
						t.Fatalf("esperava sucesso: %v", err)
					}
					if !c.valido && !errors.Is(err, importador.ErrInvalido) {
						t.Fatalf("esperava ErrInvalido, obteve %v", err)
					}
				})
			})
		}

		t.Run("reimportação atualiza sem duplicar nem apagar nascimento", func(t *testing.T) {
			emTx(t, func(tx pgx.Tx) {
				dados := map[string]any{"servidor_cpf": cpf, "cpf": filho, "nome": "Filho", "nascimento": "2015-02-01",
					"parentesco": rhDomain.ParentescoFilho, "deduz_irrf": true, "inicio": "2015-02-01"}
				id1, err := ex["rh_dependentes"](ctx, tx, "rh_dependentes", dados)
				if err != nil {
					t.Fatal(err)
				}
				delete(dados, "nascimento")
				dados["deduz_irrf"] = false
				dados["fim"] = "2036-02-01"
				id2, err := ex["rh_dependentes"](ctx, tx, "rh_dependentes", dados)
				if err != nil {
					t.Fatal(err)
				}
				var deduz bool
				var fim, nasc string
				if err := tx.QueryRow(ctx, `SELECT d.deduz_irrf, d.fim::text, p.nascimento::text FROM rh_dependentes d
					JOIN pessoas p ON p.id = d.dependente_pessoa_id WHERE d.id = $1`, id2).Scan(&deduz, &fim, &nasc); err != nil {
					t.Fatal(err)
				}
				if id1 != id2 || deduz || fim != "2036-02-01" || nasc != "2015-02-01" {
					t.Fatalf("upsert incorreto: %s %s %v %s %s", id1, id2, deduz, fim, nasc)
				}
			})
		})

		t.Run("falha ao gravar a pessoa propaga", func(t *testing.T) {
			emTx(t, func(tx pgx.Tx) {
				// Nome curto demais viola a CHECK do cadastro de pessoas.
				_, err := ex["rh_dependentes"](ctx, tx, "rh_dependentes", map[string]any{"servidor_cpf": cpf, "cpf": dbtest.CPF(), "nome": "X"})
				if err == nil || errors.Is(err, importador.ErrInvalido) {
					t.Fatalf("esperava erro de banco, obteve %v", err)
				}
			})
		})
	})
}

func TestComplementoVinculoDesligamentoFuturo(t *testing.T) {
	agora := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	c, err := complementoVinculo(map[string]any{"data_desligamento": "2026-02-01"}, "2020-01-01", agora)
	if err != nil || c.situacao != rhDomain.SituacaoAtivo || c.desligamento != "2026-02-01" {
		t.Fatalf("aviso prévio em curso deve manter ativo: %+v %v", c, err)
	}
	if _, err := complementoVinculo(map[string]any{"data_desligamento": "2026-02-01", "situacao": rhDomain.SituacaoDesligado}, "2020-01-01", agora); !errors.Is(err, importador.ErrInvalido) {
		t.Fatalf("desligado antes da data deve ser recusado: %v", err)
	}
	c, err = complementoVinculo(map[string]any{"situacao": rhDomain.SituacaoAfastado}, "2020-01-01", agora)
	if err != nil || c.situacao != rhDomain.SituacaoAfastado {
		t.Fatalf("situação explícita deve valer: %+v %v", c, err)
	}
}

func TestImportadorAfastamento(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	ex := executoresImportador()

	vinc := dbtest.Vinculo(t, pool)
	var mat string
	if err := pool.QueryRow(ctx, `SELECT matricula FROM rh_vinculos WHERE id = $1`, vinc.ID).Scan(&mat); err != nil {
		t.Fatal(err)
	}
	ent := vinc.EntidadeID.String()

	emTx := func(t *testing.T, f func(tx pgx.Tx)) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		f(tx)
	}

	t.Run("carrega e é idempotente", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			dados := map[string]any{"entidade_id": ent, "matricula": mat, "tipo": "licenca_medica",
				"inicio": "2023-05-10", "fim": "2023-06-20", "observacao": "CID X"}
			id1, err := ex["rh_afastamentos"](ctx, tx, "rh_afastamentos", dados)
			if err != nil {
				t.Fatalf("efetivar: %v", err)
			}
			var status, obs string
			if err := tx.QueryRow(ctx, `SELECT status, observacao FROM rh_afastamentos WHERE id = $1`, id1).Scan(&status, &obs); err != nil {
				t.Fatal(err)
			}
			if status != "aprovado" || obs != "CID X" {
				t.Fatalf("esperado aprovado/CID X, veio %s/%s", status, obs)
			}
			id2, err := ex["rh_afastamentos"](ctx, tx, "rh_afastamentos", dados)
			if err != nil || id2 != id1 {
				t.Fatalf("idempotência falhou: %s vs %s (%v)", id1, id2, err)
			}
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM rh_afastamentos WHERE vinculo_id = $1`, vinc.ID).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				t.Fatalf("esperado 1 afastamento, veio %d", n)
			}
			// férias sem fim: usa o início como fim
			if _, err := ex["rh_afastamentos"](ctx, tx, "rh_afastamentos", map[string]any{
				"entidade_id": ent, "matricula": mat, "tipo": "ferias", "inicio": "2024-01-02"}); err != nil {
				t.Fatalf("férias sem fim: %v", err)
			}
		})
	})

	t.Run("erros de validação", func(t *testing.T) {
		emTx(t, func(tx pgx.Tx) {
			casos := []map[string]any{
				{"matricula": mat, "tipo": "ferias", "inicio": "2023-01-01"},                                          // sem entidade_id
				{"entidade_id": ent, "tipo": "ferias", "inicio": "2023-01-01"},                                        // sem matrícula
				{"entidade_id": ent, "matricula": mat, "tipo": "ferias"},                                              // sem início
				{"entidade_id": ent, "matricula": "NAO-EXISTE-999", "tipo": "ferias", "inicio": "2023-01-01"},         // vínculo inexistente
				{"entidade_id": ent, "matricula": mat, "tipo": "coisa_errada", "inicio": "2023-01-01"},                // tipo inválido
				{"entidade_id": ent, "matricula": mat, "tipo": "ferias", "inicio": "2023-05-01", "fim": "2023-04-01"}, // fim antes do início
			}
			for i, c := range casos {
				if _, err := ex["rh_afastamentos"](ctx, tx, "rh_afastamentos", c); !errors.Is(err, importador.ErrInvalido) {
					t.Fatalf("caso %d: esperado ErrInvalido, veio %v", i, err)
				}
			}
		})
	})

	t.Run("falhas de banco propagadas", func(t *testing.T) {
		dados := map[string]any{"entidade_id": ent, "matricula": mat, "tipo": "outro", "inicio": "2022-02-02", "fim": "2022-03-03"}
		emTx(t, func(tx pgx.Tx) {
			// falha na inserção (após o vínculo ser encontrado)
			if _, err := ex["rh_afastamentos"](ctx, txFalha{Tx: tx, alvo: "INSERT INTO public.rh_afastamentos"}, "rh_afastamentos", dados); !errors.Is(err, errInjetado) {
				t.Fatalf("inserção: falha não propagada: %v", err)
			}
		})
		emTx(t, func(tx pgx.Tx) {
			// cria de verdade e, na 2ª vez, falha a releitura idempotente
			if _, err := ex["rh_afastamentos"](ctx, tx, "rh_afastamentos", dados); err != nil {
				t.Fatal(err)
			}
			if _, err := ex["rh_afastamentos"](ctx, txFalha{Tx: tx, alvo: "SELECT id FROM public.rh_afastamentos"}, "rh_afastamentos", dados); !errors.Is(err, errInjetado) {
				t.Fatalf("releitura idempotente: falha não propagada: %v", err)
			}
		})
	})
}
