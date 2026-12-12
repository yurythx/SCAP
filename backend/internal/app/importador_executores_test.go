package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	rhDomain "github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/importador"
)

// TestExecutoresImportador exercita cada executor em transação descartada:
// regras de validação (ErrInvalido) e o caminho feliz contra o banco real.
func TestExecutoresImportador(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	registrarExecutoresImportador(nil) // guarda de store nulo
	ex := executoresImportador()
	if exportado := ExecutoresImportador(); len(exportado) != len(ex) {
		t.Fatalf("ExecutoresImportador() devolveu %d executores, esperava %d", len(exportado), len(ex))
	}

	ent := dbtest.Entidade(t, pool).String()
	vinc := dbtest.Vinculo(t, pool)
	var cpf, codCargo string
	if err := pool.QueryRow(ctx, `SELECT documento FROM pessoas WHERE id = $1`, vinc.PessoaID).Scan(&cpf); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT codigo FROM rh_cargos WHERE id = $1`, vinc.CargoID).Scan(&codCargo); err != nil {
		t.Fatal(err)
	}
	sufixo := uuid.NewString()[:8]

	rodar := func(destino string, m map[string]any) error {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = ex[destino](ctx, tx, destino, m)
		return err
	}

	casos := []struct {
		nome, destino string
		dados         map[string]any
		valido        bool
	}{
		{"pessoa sem nome", "pessoas", map[string]any{"cpf": dbtest.CPF()}, false},
		{"pessoa documento curto", "pessoas", map[string]any{"nome": "X", "cpf": "123"}, false},
		{"pessoa física", "pessoas", map[string]any{"nome": "Física", "cpf": dbtest.CPF(), "nascimento": "1990-05-04T00:00:00Z", "email": " "}, true},
		{"pessoa jurídica", "pessoas", map[string]any{"nome": "Jurídica", "cnpj": "12345678000199", "nome_ignorado": nil}, true},

		{"item sem código", "almox_itens", map[string]any{"descricao": "D"}, false},
		{"item EPI sem CA", "almox_itens", map[string]any{"codigo": "E-" + sufixo, "nome": "Luva", "categoria": "epi"}, false},
		{"item CA validade inválida", "almox_itens", map[string]any{"codigo": "E-" + sufixo, "descricao": "Luva", "eh_epi": true, "ca_numero": "123", "ca_validade": "31/12/2030"}, false},
		{"item EPI completo", "almox_itens", map[string]any{"codigo": "E-" + sufixo, "descricao": "Luva", "eh_epi": true, "ca_numero": "123", "ca_validade": "2030-12-31", "unidade": "PAR", "estoque_minimo": 5.0}, true},
		{"item padrão", "almox_itens", map[string]any{"codigo": "C-" + sufixo, "descricao": "Papel"}, true},

		{"bem sem entidade", "patrimonio_bens", map[string]any{"tombamento": "T", "descricao": "D", "data_aquisicao": "2024-01-01"}, false},
		{"bem valor atual acima", "patrimonio_bens", map[string]any{"entidade_id": ent, "tombamento": "T", "descricao": "D", "data_aquisicao": "2024-01-01", "valor_aquisicao": 10.0, "valor_atual": 11.0}, false},
		{"bem válido", "patrimonio_bens", map[string]any{"entidade_id": ent, "tombamento": "T-" + sufixo, "descricao": "Mesa", "data_aquisicao": "2024-01-01", "valor_aquisicao": 100.0, "padrao_contabil": "mcasp"}, true},

		{"veículo sem código", "frota_veiculos", map[string]any{"entidade_id": ent, "modelo": "M"}, false},
		{"veículo sem ano", "frota_veiculos", map[string]any{"entidade_id": ent, "codigo": "V", "modelo": "M"}, false},
		{"veículo válido", "frota_veiculos", map[string]any{"entidade_id": ent, "codigo_frota": "V-" + sufixo, "marca_modelo": "Utilitário", "ano_fabricacao": 2020.0, "medidor_atual": 1500.0, "tipo": "maquina_pesada", "medidor_tipo": "horimetro"}, true},

		{"cargo sem nome", "rh_cargos", map[string]any{"codigo": "C"}, false},
		{"cargo válido", "rh_cargos", map[string]any{"codigo": "K-" + sufixo, "descricao": "Analista", "cbo": "2521", "salario_base": 4000.0}, true},

		{"vínculo sem matrícula", "rh_vinculos", map[string]any{"entidade_id": ent, "data_admissao": "2024-01-01"}, false},
		{"vínculo pessoa_id inválido", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "1", "data_admissao": "2024-01-01", "pessoa_id": "x"}, false},
		{"vínculo CPF desconhecido", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "1", "data_admissao": "2024-01-01", "cpf": dbtest.CPF()}, false},
		{"vínculo sem pessoa", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "1", "data_admissao": "2024-01-01"}, false},
		{"vínculo cargo_id inválido", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "1", "data_admissao": "2024-01-01", "cpf": cpf, "cargo_id": "x"}, false},
		{"vínculo cargo desconhecido", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "1", "data_admissao": "2024-01-01", "cpf": cpf, "codigo_cargo": "inexistente-" + sufixo}, false},
		{"vínculo sem cargo", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "1", "data_admissao": "2024-01-01", "cpf": cpf}, false},
		{"vínculo sem regime", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "1", "data_admissao": "2024-01-01", "cpf": cpf, "codigo_cargo": codCargo, "salario_mensal": 3000.0}, false},
		{"vínculo estatutário por CPF", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "S-" + sufixo, "data_admissao": "2024-01-01", "cpf": cpf, "codigo_cargo": codCargo, "regime_trabalho": rhDomain.RegimeEstatutario, "salario_mensal": 3000.0}, true},
		{"vínculo CLT por ids", "rh_vinculos", map[string]any{"entidade_id": ent, "matricula": "L-" + sufixo, "data_admissao": "2024-01-01", "pessoa_id": vinc.PessoaID.String(), "cargo_id": vinc.CargoID.String(), "regime_trabalho": rhDomain.RegimeCLT, "salario_mensal": 3000.0}, true},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			err := rodar(c.destino, c.dados)
			if c.valido && err != nil {
				t.Fatalf("esperava sucesso: %v", err)
			}
			if !c.valido && !errors.Is(err, importador.ErrInvalido) {
				t.Fatalf("esperava ErrInvalido, obteve %v", err)
			}
		})
	}

	t.Run("bem baixado não é ressuscitado", func(t *testing.T) {
		tomb := "B-" + sufixo
		if _, err := pool.Exec(ctx, `INSERT INTO patrimonio_bens (entidade_id, tombamento, descricao, padrao_contabil, data_aquisicao, valor_aquisicao, valor_atual, situacao)
			VALUES ($1, $2, 'Velho', 'mcasp', '2010-01-01', 100, 0, 'baixado')`, ent, tomb); err != nil {
			t.Fatal(err)
		}
		err := rodar("patrimonio_bens", map[string]any{"entidade_id": ent, "tombamento": tomb, "descricao": "Velho", "data_aquisicao": "2010-01-01", "valor_aquisicao": 100.0})
		if !errors.Is(err, importador.ErrInvalido) {
			t.Fatalf("esperava ErrInvalido, obteve %v", err)
		}
	})
}

func TestPortariaRHFalhaNaNumeracao(t *testing.T) {
	err := portariaRH{}.EmitirPortariaAfastamento(context.Background(), dbtest.Fail{}, rhDomain.Vinculo{}, "", rhDomain.Afastamento{})
	if err == nil {
		t.Fatal("esperava erro da numeração")
	}
}
