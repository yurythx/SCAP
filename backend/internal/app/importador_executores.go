package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	rhdomain "github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/platform/importador"
)

func strField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok {
				if t := strings.TrimSpace(s); t != "" {
					return t
				}
			}
		}
	}
	return ""
}

func numField(m map[string]any, def float64, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if f, ok := v.(float64); ok {
				return f
			}
		}
	}
	return def
}

func boolField(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if b, ok := v.(bool); ok {
				return b
			}
		}
	}
	return false
}

// registrarExecutoresImportador conecta os executores idempotentes das entidades
// operacionais do SCAP ao serviço de plataforma platform/importador (entrega 0.8).
func registrarExecutoresImportador(store *importador.Store) {
	if store == nil {
		return
	}
	for destino, exec := range executoresImportador() {
		store.RegisterExecutor(destino, exec)
	}
}

// executoresImportador devolve os executores por entidade de destino.
func executoresImportador() map[string]importador.Executor {
	return map[string]importador.Executor{
		"pessoas": func(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
			doc := importador.ApenasDigitos(strField(m, "documento", "cpf", "cnpj"))
			nome := strField(m, "nome")
			if nome == "" || (len(doc) != 11 && len(doc) != 14) {
				return "", fmt.Errorf("%w: pessoa exige nome e CPF/CNPJ válido", importador.ErrInvalido)
			}
			tipo, docTipo := "fisica", "cpf"
			if len(doc) == 14 {
				tipo, docTipo = "juridica", "cnpj"
			}
			email := strField(m, "email")
			tel := strField(m, "telefone")
			var nasc any
			if s := strField(m, "nascimento", "data_nascimento"); len(s) >= 10 {
				nasc = s[:10]
			}
			var id uuid.UUID
			err := tx.QueryRow(ctx, `
			INSERT INTO public.pessoas (tipo, documento_tipo, documento, nome, nascimento, email, telefone)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (cliente_id, documento_tipo, documento) DO UPDATE SET
				nome = EXCLUDED.nome,
				email = COALESCE(NULLIF(EXCLUDED.email, ''), public.pessoas.email),
				telefone = COALESCE(NULLIF(EXCLUDED.telefone, ''), public.pessoas.telefone),
				updated_at = now()
			RETURNING id`, tipo, docTipo, doc, nome, nasc, email, tel).Scan(&id)
			return id.String(), err
		},

		"almox_itens": func(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
			cod := strField(m, "codigo")
			desc := strField(m, "descricao", "nome")
			if cod == "" || desc == "" {
				return "", fmt.Errorf("%w: item de almoxarifado exige codigo e descricao", importador.ErrInvalido)
			}
			unid := strField(m, "unidade_medida", "unidade")
			if unid == "" {
				unid = "UN"
			}
			cat := strField(m, "categoria")
			if cat == "" {
				cat = "consumo"
			}
			ehEPI := boolField(m, "eh_epi") || cat == "epi"
			ca := strField(m, "ca_numero")
			if ehEPI && ca == "" {
				return "", fmt.Errorf("%w: item EPI exige ca_numero (NR-6)", importador.ErrInvalido)
			}
			var caVal any
			if v := strField(m, "ca_validade"); v != "" {
				if _, err := time.Parse("2006-01-02", v); err != nil {
					return "", fmt.Errorf("%w: ca_validade inválida (use AAAA-MM-DD)", importador.ErrInvalido)
				}
				caVal = v
			}
			min := numField(m, 0, "estoque_minimo")
			var id uuid.UUID
			err := tx.QueryRow(ctx, `
			INSERT INTO public.almox_itens (codigo, descricao, unidade_medida, categoria, estoque_minimo, eh_epi, ca_numero, ca_validade)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (cliente_id, codigo) DO UPDATE SET
				descricao = EXCLUDED.descricao,
				unidade_medida = EXCLUDED.unidade_medida,
				categoria = EXCLUDED.categoria,
				estoque_minimo = EXCLUDED.estoque_minimo,
				eh_epi = EXCLUDED.eh_epi,
				ca_numero = EXCLUDED.ca_numero,
				ca_validade = COALESCE(EXCLUDED.ca_validade, public.almox_itens.ca_validade),
				updated_at = now()
			RETURNING id`, cod, desc, unid, cat, min, ehEPI, ca, caVal).Scan(&id)
			return id.String(), err
		},

		"patrimonio_bens": func(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
			entID, err := uuid.Parse(strField(m, "entidade_id"))
			tomb := strField(m, "tombamento")
			desc := strField(m, "descricao")
			dtAq := strField(m, "data_aquisicao")
			if err != nil || tomb == "" || desc == "" || len(dtAq) < 10 {
				return "", fmt.Errorf("%w: bem exige entidade_id, tombamento, descricao e data_aquisicao", importador.ErrInvalido)
			}
			padrao := strField(m, "padrao_contabil")
			if padrao == "" {
				padrao = "mcasp"
			}
			valAq := numField(m, 0, "valor_aquisicao")
			valAt := numField(m, valAq, "valor_atual")
			if valAq <= 0 || valAt < 0 || valAt > valAq {
				return "", fmt.Errorf("%w: bem exige valor_aquisicao > 0 e 0 <= valor_atual <= valor_aquisicao", importador.ErrInvalido)
			}
			var id uuid.UUID
			err = tx.QueryRow(ctx, `
			INSERT INTO public.patrimonio_bens (entidade_id, tombamento, descricao, padrao_contabil, data_aquisicao, valor_aquisicao, valor_atual)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (cliente_id, entidade_id, tombamento) DO UPDATE SET
				descricao = EXCLUDED.descricao,
				valor_atual = EXCLUDED.valor_atual,
				updated_at = now()
			WHERE public.patrimonio_bens.situacao <> 'baixado'
			RETURNING id`, entID, tomb, desc, padrao, dtAq[:10], valAq, valAt).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				// Bem já baixado: a reimportação não pode "ressuscitar" seu valor.
				return "", fmt.Errorf("%w: bem %s já está baixado e não pode ser alterado pela importação", importador.ErrInvalido, tomb)
			}
			return id.String(), err
		},

		"frota_veiculos": func(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
			entID, err := uuid.Parse(strField(m, "entidade_id"))
			cod := strField(m, "codigo_frota", "codigo")
			modelo := strField(m, "marca_modelo", "modelo")
			if err != nil || cod == "" || modelo == "" {
				return "", fmt.Errorf("%w: veículo exige entidade_id, codigo_frota e marca_modelo", importador.ErrInvalido)
			}
			placa := strField(m, "placa")
			tipo := strField(m, "tipo")
			if tipo == "" {
				tipo = "leve"
			}
			medTipo := strField(m, "medidor_tipo")
			if medTipo == "" {
				medTipo = "hodometro"
			}
			ano := int(numField(m, 0, "ano_fabricacao"))
			if ano < 1950 || ano > time.Now().Year()+1 {
				return "", fmt.Errorf("%w: veículo exige ano_fabricacao válido (sem valor padrão)", importador.ErrInvalido)
			}
			med := numField(m, 0, "medidor_atual")
			var id uuid.UUID
			err = tx.QueryRow(ctx, `
			INSERT INTO public.frota_veiculos (entidade_id, codigo_frota, placa, tipo, marca_modelo, ano_fabricacao, medidor_tipo, medidor_atual)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (cliente_id, entidade_id, codigo_frota) DO UPDATE SET
				placa = EXCLUDED.placa,
				marca_modelo = EXCLUDED.marca_modelo,
				medidor_atual = GREATEST(public.frota_veiculos.medidor_atual, EXCLUDED.medidor_atual),
				updated_at = now()
			RETURNING id`, entID, cod, placa, tipo, modelo, ano, medTipo, med).Scan(&id)
			return id.String(), err
		},

		"rh_cargos": func(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
			cod := strField(m, "codigo")
			nome := strField(m, "nome", "descricao")
			if cod == "" || nome == "" {
				return "", fmt.Errorf("%w: cargo exige codigo e nome", importador.ErrInvalido)
			}
			cbo := strField(m, "cbo")
			sal := numField(m, 0, "salario_base")
			var id uuid.UUID
			err := tx.QueryRow(ctx, `
			INSERT INTO public.rh_cargos (codigo, nome, cbo, salario_base)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (cliente_id, codigo) DO UPDATE SET
				nome = EXCLUDED.nome,
				cbo = COALESCE(NULLIF(EXCLUDED.cbo, ''), public.rh_cargos.cbo),
				salario_base = EXCLUDED.salario_base,
				updated_at = now()
			RETURNING id`, cod, nome, cbo, sal).Scan(&id)
			return id.String(), err
		},

		"rh_vinculos": func(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
			entID, err := uuid.Parse(strField(m, "entidade_id"))
			mat := strField(m, "matricula")
			dtAdm := strField(m, "data_admissao")
			if err != nil || mat == "" || len(dtAdm) < 10 {
				return "", fmt.Errorf("%w: vínculo exige entidade_id, matricula e data_admissao", importador.ErrInvalido)
			}
			// Resolve pessoa_id diretamente ou por CPF normalizado.
			var pessoaID uuid.UUID
			if pid := strField(m, "pessoa_id"); pid != "" {
				pessoaID, err = uuid.Parse(pid)
				if err != nil {
					return "", fmt.Errorf("%w: pessoa_id inválido", importador.ErrInvalido)
				}
			} else if cpf := importador.ApenasDigitos(strField(m, "cpf", "documento")); len(cpf) == 11 {
				if err := tx.QueryRow(ctx, `SELECT id FROM public.pessoas WHERE documento_tipo = 'cpf' AND documento = $1`, cpf).Scan(&pessoaID); err != nil {
					return "", fmt.Errorf("%w: pessoa não encontrada para o CPF informado", importador.ErrInvalido)
				}
			} else {
				return "", fmt.Errorf("%w: vínculo exige pessoa_id ou cpf", importador.ErrInvalido)
			}
			// Resolve cargo_id diretamente ou por codigo_cargo.
			var cargoID uuid.UUID
			if cid := strField(m, "cargo_id"); cid != "" {
				cargoID, err = uuid.Parse(cid)
				if err != nil {
					return "", fmt.Errorf("%w: cargo_id inválido", importador.ErrInvalido)
				}
			} else if ccod := strField(m, "codigo_cargo"); ccod != "" {
				if err := tx.QueryRow(ctx, `SELECT id FROM public.rh_cargos WHERE codigo = $1`, ccod).Scan(&cargoID); err != nil {
					return "", fmt.Errorf("%w: cargo não encontrado para codigo_cargo=%s", importador.ErrInvalido, ccod)
				}
			} else {
				return "", fmt.Errorf("%w: vínculo exige cargo_id ou codigo_cargo", importador.ErrInvalido)
			}
			// Mesmas regras do cadastro manual (rhdomain.ValidarVinculo): regime de
			// trabalho obrigatório e RPPS só para estatutário (2ª auditoria, C1).
			regPrev := strField(m, "regime_previdencia")
			regTrab := strField(m, "regime_trabalho")
			if regPrev == "" && regTrab == rhdomain.RegimeEstatutario {
				regPrev = rhdomain.PrevidenciaRPPS
			} else if regPrev == "" {
				regPrev = rhdomain.PrevidenciaRGPS
			}
			v := rhdomain.Vinculo{
				PessoaID: pessoaID, EntidadeID: entID, CargoID: cargoID, Matricula: mat,
				RegimeTrabalho: regTrab, RegimePrevidencia: regPrev,
				CargaHorariaSemanal: int(numField(m, 40, "carga_horaria_semanal")),
				SalarioMensal:       numField(m, 0, "salario_mensal"),
				DataAdmissao:        dtAdm[:10],
			}
			if err := rhdomain.ValidarVinculo(&v); err != nil {
				return "", fmt.Errorf("%w: %v", importador.ErrInvalido, err)
			}
			regTrab, regPrev, carga, sal := v.RegimeTrabalho, v.RegimePrevidencia, v.CargaHorariaSemanal, v.SalarioMensal
			var id uuid.UUID
			err = tx.QueryRow(ctx, `
			INSERT INTO public.rh_vinculos (pessoa_id, entidade_id, cargo_id, matricula, regime_trabalho, regime_previdencia, carga_horaria_semanal, salario_mensal, data_admissao)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (cliente_id, entidade_id, matricula) DO UPDATE SET
				cargo_id = EXCLUDED.cargo_id,
				salario_mensal = EXCLUDED.salario_mensal,
				updated_at = now()
			RETURNING id`, pessoaID, entID, cargoID, mat, regTrab, regPrev, carga, sal, dtAdm[:10]).Scan(&id)
			return id.String(), err
		},
	}
}
