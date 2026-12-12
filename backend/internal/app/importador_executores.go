package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	almoxdomain "github.com/yurythx/scap/internal/modules/almoxarifado/domain"
	pessoasdomain "github.com/yurythx/scap/internal/modules/pessoas/domain"
	rhdomain "github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/platform/fuso"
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
			if err != nil {
				return "", err
			}
			return id.String(), complementarPessoa(ctx, tx, id, m, time.Now())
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
			vida := int(numField(m, 0, "vida_util_dias"))
			fiscal := almoxdomain.Item{CodigoBarras: strField(m, "codigo_barras"), NCM: strField(m, "ncm"), Grupo: strField(m, "grupo")}
			if err := almoxdomain.NormalizarDadosFiscais(&fiscal); err != nil || vida < 0 {
				return "", fmt.Errorf("%w: código de barras (GTIN), NCM (8 dígitos), grupo (até 80) ou vida útil inválidos", importador.ErrInvalido)
			}
			// A reimportação nunca apaga o que já se sabe do EPI (marca, CA,
			// validade, vida útil) nem os dados fiscais preenchidos à mão.
			var id uuid.UUID
			err := tx.QueryRow(ctx, `
			INSERT INTO public.almox_itens (codigo, descricao, unidade_medida, categoria, estoque_minimo, eh_epi, ca_numero, ca_validade,
				vida_util_dias, codigo_barras, ncm, grupo)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (cliente_id, codigo) DO UPDATE SET
				descricao = EXCLUDED.descricao,
				unidade_medida = EXCLUDED.unidade_medida,
				categoria = CASE WHEN public.almox_itens.eh_epi AND NOT EXCLUDED.eh_epi THEN public.almox_itens.categoria ELSE EXCLUDED.categoria END,
				estoque_minimo = EXCLUDED.estoque_minimo,
				eh_epi = public.almox_itens.eh_epi OR EXCLUDED.eh_epi,
				ca_numero = COALESCE(NULLIF(EXCLUDED.ca_numero, ''), public.almox_itens.ca_numero),
				ca_validade = COALESCE(EXCLUDED.ca_validade, public.almox_itens.ca_validade),
				vida_util_dias = GREATEST(EXCLUDED.vida_util_dias, public.almox_itens.vida_util_dias),
				codigo_barras = COALESCE(NULLIF(EXCLUDED.codigo_barras, ''), public.almox_itens.codigo_barras),
				ncm = COALESCE(NULLIF(EXCLUDED.ncm, ''), public.almox_itens.ncm),
				grupo = COALESCE(NULLIF(EXCLUDED.grupo, ''), public.almox_itens.grupo),
				updated_at = now()
			RETURNING id`, cod, desc, unid, cat, min, ehEPI, ca, caVal, vida, fiscal.CodigoBarras, fiscal.NCM, fiscal.Grupo).Scan(&id)
			return id.String(), err
		},

		"patrimonio_bens": importarBemPatrimonial,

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
			comp, err := complementoVinculo(m, v.DataAdmissao, time.Now())
			if err != nil {
				return "", err
			}
			if comp.departamentoID != nil {
				var existe bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM public.departamentos WHERE id = $1)`, comp.departamentoID).Scan(&existe); err != nil {
					return "", err
				}
				if !existe {
					return "", fmt.Errorf("%w: departamento não encontrado", importador.ErrInvalido)
				}
			}
			regTrab, regPrev, carga, sal := v.RegimeTrabalho, v.RegimePrevidencia, v.CargaHorariaSemanal, v.SalarioMensal
			// Na reimportação o sistema de origem é a fonte da verdade para a vida
			// funcional (admissão, desligamento, documentos); o regime não muda
			// aqui porque altera a previdência na folha e exige decisão humana.
			var id uuid.UUID
			err = tx.QueryRow(ctx, `
			INSERT INTO public.rh_vinculos (pessoa_id, entidade_id, cargo_id, matricula, regime_trabalho, regime_previdencia, carga_horaria_semanal, salario_mensal, data_admissao,
				data_desligamento, situacao, ctps_numero, ctps_serie, nit_pis, departamento_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
			ON CONFLICT (cliente_id, entidade_id, matricula) DO UPDATE SET
				cargo_id = EXCLUDED.cargo_id,
				salario_mensal = EXCLUDED.salario_mensal,
				carga_horaria_semanal = EXCLUDED.carga_horaria_semanal,
				data_admissao = EXCLUDED.data_admissao,
				data_desligamento = EXCLUDED.data_desligamento,
				situacao = CASE
					WHEN EXCLUDED.situacao = 'desligado' OR public.rh_vinculos.situacao = 'desligado' THEN EXCLUDED.situacao
					ELSE public.rh_vinculos.situacao END,
				ctps_numero = COALESCE(NULLIF(EXCLUDED.ctps_numero, ''), public.rh_vinculos.ctps_numero),
				ctps_serie = COALESCE(NULLIF(EXCLUDED.ctps_serie, ''), public.rh_vinculos.ctps_serie),
				nit_pis = COALESCE(NULLIF(EXCLUDED.nit_pis, ''), public.rh_vinculos.nit_pis),
				departamento_id = COALESCE(EXCLUDED.departamento_id, public.rh_vinculos.departamento_id),
				updated_at = now()
			WHERE public.rh_vinculos.pessoa_id = EXCLUDED.pessoa_id
			RETURNING id`, pessoaID, entID, cargoID, mat, regTrab, regPrev, carga, sal, dtAdm[:10],
				comp.desligamento, comp.situacao, comp.ctpsNumero, comp.ctpsSerie, comp.nitPIS, comp.departamentoID).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				// A matrícula já pertence a outra pessoa: nunca sobrescrever.
				return "", fmt.Errorf("%w: matrícula %s já pertence a outra pessoa", importador.ErrInvalido, mat)
			}
			return id.String(), err
		},
		"rh_dependentes":       importarDependente,
		"rh_afastamentos":      importarAfastamento,
		"folha_rubricas":       importarRubricaFolha,
		"folha_competencias":   importarCompetenciaFolha,
		"folha_contracheques":  importarContrachequeFolha,
		"folha_itens":          importarItemFolha,
		"oficina_os":           importarOS,
		"almox_movimentacoes":  importarMovimentacao,
		"fin_contas_bancarias": importarContaBancaria,
		"fin_titulos":          importarTitulo,
		"frota_abastecimentos": importarAbastecimento,
		"frota_multas":         importarMultaFrota,
		"frota_taxas":          importarTaxaFrota,
		"frota_diarios":        importarDiarioBordo,
		"sesmt_asos":           importarASOSesmt,
		"sesmt_treinamentos":   importarTreinamentoSesmt,
		"sesmt_riscos":         importarRiscoAmbienteSesmt,
		"oficina_pneus":        importarPneu,
	}
}

// importarDependente liga um dependente (criado no cadastro único pelo CPF,
// sem sobrescrever nome nem nascimento já cadastrados) ao servidor, com as
// mesmas regras do cadastro manual (rhdomain.ValidarDependente). O
// parentesco chega já no vocabulário do SCAP: o de-para dos códigos do
// sistema de origem é responsabilidade do ETL.
func importarDependente(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	servCPF := importador.ApenasDigitos(strField(m, "servidor_cpf"))
	depCPF := importador.ApenasDigitos(strField(m, "cpf", "dependente_cpf"))
	nome := strField(m, "nome", "dependente_nome")
	if len(servCPF) != 11 || len(depCPF) != 11 || nome == "" {
		return "", fmt.Errorf("%w: dependente exige servidor_cpf, cpf e nome", importador.ErrInvalido)
	}
	if _, ok := importador.ValidarCPFOuCNPJ(depCPF); !ok {
		return "", fmt.Errorf("%w: CPF do dependente inválido", importador.ErrInvalido)
	}
	var servidorID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.pessoas WHERE documento_tipo = 'cpf' AND documento = $1`, servCPF).Scan(&servidorID); err != nil {
		return "", fmt.Errorf("%w: servidor não encontrado para o CPF informado", importador.ErrInvalido)
	}
	var nascInformado any
	if s := strField(m, "nascimento", "data_nascimento"); s != "" {
		if len(s) > 10 {
			s = s[:10]
		}
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return "", fmt.Errorf("%w: nascimento inválido (use AAAA-MM-DD)", importador.ErrInvalido)
		}
		nascInformado = s
	}
	var depID uuid.UUID
	var nasc *time.Time
	if err := tx.QueryRow(ctx, `
		INSERT INTO public.pessoas (tipo, documento_tipo, documento, nome, nascimento)
		VALUES ('fisica', 'cpf', $1, $2, $3)
		ON CONFLICT (cliente_id, documento_tipo, documento) DO UPDATE SET
			nascimento = COALESCE(public.pessoas.nascimento, EXCLUDED.nascimento)
		RETURNING id, nascimento`, depCPF, nome, nascInformado).Scan(&depID, &nasc); err != nil {
		return "", err
	}
	d := rhdomain.Dependente{
		ServidorPessoaID: servidorID, DependentePessoaID: depID,
		Parentesco: strField(m, "parentesco"), DeduzIRRF: boolField(m, "deduz_irrf"),
		Universitario: boolField(m, "universitario"), Incapaz: boolField(m, "incapaz"),
		Inicio: strField(m, "inicio"),
	}
	if len(d.Inicio) > 10 {
		d.Inicio = d.Inicio[:10]
	}
	if f := strField(m, "fim"); f != "" {
		if len(f) > 10 {
			f = f[:10]
		}
		d.Fim = &f
	}
	if err := rhdomain.ValidarDependente(&d, nasc); err != nil {
		return "", fmt.Errorf("%w: %v", importador.ErrInvalido, err)
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO public.rh_dependentes (servidor_pessoa_id, dependente_pessoa_id, parentesco, deduz_irrf, universitario, incapaz, inicio, fim)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (cliente_id, servidor_pessoa_id, dependente_pessoa_id) DO UPDATE SET
			parentesco = EXCLUDED.parentesco,
			deduz_irrf = EXCLUDED.deduz_irrf,
			universitario = EXCLUDED.universitario,
			incapaz = EXCLUDED.incapaz,
			inicio = EXCLUDED.inicio,
			fim = EXCLUDED.fim,
			updated_at = now()
		RETURNING id`, d.ServidorPessoaID, d.DependentePessoaID, d.Parentesco, d.DeduzIRRF, d.Universitario, d.Incapaz, d.Inicio, d.Fim).Scan(&id)
	return id.String(), err
}

// importarAfastamento carrega um afastamento/férias histórico, ligando-o ao
// vínculo pela matrícula dentro da entidade. O tipo chega já no vocabulário
// do SCAP (o de-para dos códigos de origem é do ETL) e passa pelas mesmas
// regras do cadastro manual (rhdomain.ValidarAfastamento). Históricos entram
// como 'aprovado'. Idempotente por (vínculo, tipo, início).
func importarAfastamento(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	entID, err := uuid.Parse(strField(m, "entidade_id"))
	mat := strField(m, "matricula")
	inicio := strField(m, "inicio")
	if err != nil || mat == "" || len(inicio) < 10 {
		return "", fmt.Errorf("%w: afastamento exige entidade_id, matricula e inicio", importador.ErrInvalido)
	}
	var vincID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.rh_vinculos WHERE entidade_id = $1 AND matricula = $2`, entID, mat).Scan(&vincID); err != nil {
		return "", fmt.Errorf("%w: vínculo não encontrado para matrícula %s", importador.ErrInvalido, mat)
	}
	fim := strField(m, "fim")
	if len(fim) < 10 {
		fim = inicio
	}
	a := rhdomain.Afastamento{
		VinculoID:  vincID,
		Tipo:       strField(m, "tipo"),
		Inicio:     inicio[:10],
		Fim:        fim[:10],
		Status:     rhdomain.AfastamentoAprovado,
		Observacao: strField(m, "observacao"),
	}
	if err := rhdomain.ValidarAfastamento(&a); err != nil {
		return "", fmt.Errorf("%w: %v", importador.ErrInvalido, err)
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.rh_afastamentos (vinculo_id, tipo, inicio, fim, status, observacao)
		SELECT $1, $2, $3::date, $4::date, $5, $6
		WHERE NOT EXISTS (SELECT 1 FROM public.rh_afastamentos WHERE vinculo_id = $1 AND tipo = $2 AND inicio = $3::date)
		RETURNING id`, vincID, a.Tipo, a.Inicio, a.Fim, a.Status, a.Observacao).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if e := tx.QueryRow(ctx, `SELECT id FROM public.rh_afastamentos WHERE vinculo_id = $1 AND tipo = $2 AND inicio = $3::date`,
			vincID, a.Tipo, a.Inicio).Scan(&id); e != nil {
			return "", e
		}
		return id.String(), nil
	}
	return id.String(), err
}

// importarRubricaFolha carrega uma rubrica (evento) de folha vinda do sistema
// legado. Idempotente por (cliente_id, codigo): recarregar atualiza os campos.
func importarRubricaFolha(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	codigo := strField(m, "codigo")
	nome := strField(m, "nome")
	natureza := strField(m, "natureza")
	if codigo == "" || nome == "" {
		return "", fmt.Errorf("%w: rubrica de folha exige codigo e nome", importador.ErrInvalido)
	}
	switch natureza {
	case "provento", "desconto", "informativo":
	default:
		return "", fmt.Errorf("%w: natureza de rubrica inválida %q", importador.ErrInvalido, natureza)
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO public.folha_rubricas (codigo, nome, natureza, codigo_esocial, incide_inss, incide_irrf, incide_fgts, automatica)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (cliente_id, codigo) DO UPDATE SET
			nome = EXCLUDED.nome, natureza = EXCLUDED.natureza, codigo_esocial = EXCLUDED.codigo_esocial,
			incide_inss = EXCLUDED.incide_inss, incide_irrf = EXCLUDED.incide_irrf, incide_fgts = EXCLUDED.incide_fgts,
			automatica = EXCLUDED.automatica, updated_at = now()
		RETURNING id`,
		codigo, nome, natureza, strField(m, "codigo_esocial"),
		boolField(m, "incide_inss"), boolField(m, "incide_irrf"), boolField(m, "incide_fgts"), boolField(m, "automatica")).Scan(&id)
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// tipoCompetenciaValido informa se o tipo é aceito pelo SCAP (inclui 'ferias',
// que o Domínio mantém como processo próprio — ver migração 000118).
func tipoCompetenciaValido(t string) bool {
	switch t {
	case "mensal", "complementar", "decimo_terceiro", "rescisao", "ferias":
		return true
	}
	return false
}

// importarCompetenciaFolha carrega uma competência de folha histórica como
// 'fechada'. Idempotente por (cliente_id, entidade_id, ano, mes, tipo).
func importarCompetenciaFolha(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	entID, err := uuid.Parse(strField(m, "entidade_id"))
	ano := int(numField(m, 0, "ano"))
	mes := int(numField(m, 0, "mes"))
	tipo := strField(m, "tipo")
	if err != nil || ano < 2000 || mes < 1 || mes > 13 {
		return "", fmt.Errorf("%w: competência exige entidade_id, ano e mes válidos", importador.ErrInvalido)
	}
	if !tipoCompetenciaValido(tipo) {
		return "", fmt.Errorf("%w: tipo de competência inválido %q", importador.ErrInvalido, tipo)
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.folha_competencias
			(entidade_id, ano, mes, tipo, status, total_bruto, total_descontos, total_liquido, total_fgts, total_inss_patronal, total_rpps_patronal, fechada_em, fechada_por)
		VALUES ($1, $2, $3, $4, 'fechada', $5, $6, $7, $8, $9, $10, now(), 'migracao')
		ON CONFLICT (cliente_id, entidade_id, ano, mes, tipo) DO UPDATE SET
			total_bruto = EXCLUDED.total_bruto, total_descontos = EXCLUDED.total_descontos,
			total_liquido = EXCLUDED.total_liquido, total_fgts = EXCLUDED.total_fgts,
			total_inss_patronal = EXCLUDED.total_inss_patronal, total_rpps_patronal = EXCLUDED.total_rpps_patronal,
			status = 'fechada', updated_at = now()
		RETURNING id`,
		entID, ano, mes, tipo,
		numField(m, 0, "total_bruto"), numField(m, 0, "total_descontos"), numField(m, 0, "total_liquido"),
		numField(m, 0, "total_fgts"), numField(m, 0, "total_inss_patronal"), numField(m, 0, "total_rpps_patronal")).Scan(&id)
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// resolverVinculoCompetencia resolve a competência (por entidade/ano/mes/tipo)
// e o vínculo (por entidade/matrícula), erros compartilhados por contracheque e item.
func resolverCompetenciaFolha(ctx context.Context, tx pgx.Tx, entID uuid.UUID, ano, mes int, tipo string) (uuid.UUID, error) {
	var compID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.folha_competencias WHERE entidade_id = $1 AND ano = $2 AND mes = $3 AND tipo = $4`,
		entID, ano, mes, tipo).Scan(&compID); err != nil {
		return uuid.Nil, fmt.Errorf("%w: competência não encontrada (%02d/%d %s)", importador.ErrInvalido, mes, ano, tipo)
	}
	return compID, nil
}

// importarContrachequeFolha carrega o contracheque de um vínculo numa
// competência. Idempotente por (competencia_id, vinculo_id).
func importarContrachequeFolha(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	entID, err := uuid.Parse(strField(m, "entidade_id"))
	ano := int(numField(m, 0, "ano"))
	mes := int(numField(m, 0, "mes"))
	tipo := strField(m, "tipo")
	mat := strField(m, "matricula")
	if err != nil || ano < 2000 || mes < 1 || mat == "" || !tipoCompetenciaValido(tipo) {
		return "", fmt.Errorf("%w: contracheque exige entidade_id, ano, mes, tipo e matricula", importador.ErrInvalido)
	}
	compID, err := resolverCompetenciaFolha(ctx, tx, entID, ano, mes, tipo)
	if err != nil {
		return "", err
	}
	var vincID, pessoaID uuid.UUID
	var regTrab, regPrev string
	if err := tx.QueryRow(ctx, `SELECT id, pessoa_id, regime_trabalho, regime_previdencia FROM public.rh_vinculos WHERE entidade_id = $1 AND matricula = $2`,
		entID, mat).Scan(&vincID, &pessoaID, &regTrab, &regPrev); err != nil {
		return "", fmt.Errorf("%w: vínculo não encontrado para matrícula %s", importador.ErrInvalido, mat)
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.folha_contracheques
			(competencia_id, vinculo_id, pessoa_id, regime_trabalho, regime_previdencia, salario_base, total_proventos, total_descontos, valor_liquido, base_inss, valor_inss, base_irrf, valor_irrf, base_fgts, valor_fgts, valor_inss_patronal, valor_rpps_patronal)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
		ON CONFLICT (competencia_id, vinculo_id) DO UPDATE SET
			salario_base = EXCLUDED.salario_base, total_proventos = EXCLUDED.total_proventos, total_descontos = EXCLUDED.total_descontos,
			valor_liquido = EXCLUDED.valor_liquido, base_inss = EXCLUDED.base_inss, valor_inss = EXCLUDED.valor_inss,
			base_irrf = EXCLUDED.base_irrf, valor_irrf = EXCLUDED.valor_irrf, base_fgts = EXCLUDED.base_fgts, valor_fgts = EXCLUDED.valor_fgts,
			valor_inss_patronal = EXCLUDED.valor_inss_patronal, valor_rpps_patronal = EXCLUDED.valor_rpps_patronal, updated_at = now()
		RETURNING id`,
		compID, vincID, pessoaID, regTrab, regPrev,
		numField(m, 0, "salario_base"), numField(m, 0, "total_proventos"), numField(m, 0, "total_descontos"), numField(m, 0, "valor_liquido"),
		numField(m, 0, "base_inss"), numField(m, 0, "valor_inss"), numField(m, 0, "base_irrf"), numField(m, 0, "valor_irrf"),
		numField(m, 0, "base_fgts"), numField(m, 0, "valor_fgts"), numField(m, 0, "valor_inss_patronal"), numField(m, 0, "valor_rpps_patronal")).Scan(&id)
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// importarItemFolha carrega um item (rubrica lançada) de um contracheque.
// Idempotente por (contracheque_id, rubrica_id); origem fixa 'importacao'.
func importarItemFolha(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	entID, err := uuid.Parse(strField(m, "entidade_id"))
	ano := int(numField(m, 0, "ano"))
	mes := int(numField(m, 0, "mes"))
	tipo := strField(m, "tipo")
	mat := strField(m, "matricula")
	rubCod := strField(m, "rubrica_codigo")
	if err != nil || ano < 2000 || mes < 1 || mat == "" || rubCod == "" || !tipoCompetenciaValido(tipo) {
		return "", fmt.Errorf("%w: item de folha exige entidade_id, ano, mes, tipo, matricula e rubrica_codigo", importador.ErrInvalido)
	}
	var ccID uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT cc.id FROM public.folha_contracheques cc
		JOIN public.folha_competencias co ON co.id = cc.competencia_id
		JOIN public.rh_vinculos v ON v.id = cc.vinculo_id
		WHERE co.entidade_id = $1 AND co.ano = $2 AND co.mes = $3 AND co.tipo = $4 AND v.matricula = $5`,
		entID, ano, mes, tipo, mat).Scan(&ccID); err != nil {
		return "", fmt.Errorf("%w: contracheque não encontrado (%s %02d/%d %s)", importador.ErrInvalido, mat, mes, ano, tipo)
	}
	var rubID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.folha_rubricas WHERE codigo = $1`, rubCod).Scan(&rubID); err != nil {
		return "", fmt.Errorf("%w: rubrica não encontrada (%s)", importador.ErrInvalido, rubCod)
	}
	valor := numField(m, 0, "valor")
	if valor < 0 {
		valor = -valor
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.folha_itens (contracheque_id, rubrica_id, referencia, valor, origem)
		SELECT $1, $2, $3, $4, 'importacao'
		WHERE NOT EXISTS (SELECT 1 FROM public.folha_itens WHERE contracheque_id = $1 AND rubrica_id = $2)
		RETURNING id`, ccID, rubID, numField(m, 0, "referencia"), valor).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if e := tx.QueryRow(ctx, `SELECT id FROM public.folha_itens WHERE contracheque_id = $1 AND rubrica_id = $2`, ccID, rubID).Scan(&id); e != nil {
			return "", e
		}
		return id.String(), nil
	}
	return id.String(), err
}

// complementoVinculo valida os campos opcionais da vida funcional de um
// vínculo importado. Sem situação explícita, um desligamento já ocorrido
// (até hoje) torna o vínculo "desligado"; um desligamento futuro mantém
// "ativo" até a data.
type vinculoComplemento struct {
	desligamento                  any
	situacao                      string
	ctpsNumero, ctpsSerie, nitPIS string
	departamentoID                any
}

func complementoVinculo(m map[string]any, admissao string, agora time.Time) (vinculoComplemento, error) {
	c := vinculoComplemento{
		situacao:   rhdomain.SituacaoAtivo,
		ctpsNumero: strField(m, "ctps_numero"),
		ctpsSerie:  strField(m, "ctps_serie"),
		nitPIS:     importador.ApenasDigitos(strField(m, "nit_pis", "pis")),
	}
	if c.nitPIS != "" && len(c.nitPIS) != 11 {
		return c, fmt.Errorf("%w: nit_pis deve ter 11 dígitos", importador.ErrInvalido)
	}
	if s := strField(m, "data_desligamento"); s != "" {
		if len(s) > 10 {
			s = s[:10]
		}
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			return c, fmt.Errorf("%w: data_desligamento inválida (use AAAA-MM-DD)", importador.ErrInvalido)
		}
		if s < admissao {
			return c, fmt.Errorf("%w: data_desligamento anterior à admissão", importador.ErrInvalido)
		}
		c.desligamento = s
		if !d.After(agora) {
			c.situacao = rhdomain.SituacaoDesligado
		}
	}
	if s := strField(m, "situacao"); s != "" {
		switch s {
		case rhdomain.SituacaoAtivo, rhdomain.SituacaoAfastado, rhdomain.SituacaoFerias, rhdomain.SituacaoDesligado:
		default:
			return c, fmt.Errorf("%w: situacao inválida", importador.ErrInvalido)
		}
		if (s == rhdomain.SituacaoDesligado) != (c.situacao == rhdomain.SituacaoDesligado) {
			return c, fmt.Errorf("%w: situacao incoerente com data_desligamento", importador.ErrInvalido)
		}
		c.situacao = s
	}
	if s := strField(m, "departamento_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return c, fmt.Errorf("%w: departamento_id inválido", importador.ErrInvalido)
		}
		c.departamentoID = id
	}
	return c, nil
}

// complementarPessoa grava o endereço (só se a pessoa ainda não tem nenhum:
// o que foi cadastrado à mão prevalece) e acrescenta os papéis informados,
// com as mesmas regras do cadastro de pessoas.
func complementarPessoa(ctx context.Context, tx pgx.Tx, id uuid.UUID, m map[string]any, agora time.Time) error {
	if strField(m, "cep", "logradouro") != "" {
		ends, err := pessoasdomain.ValidarEnderecos([]pessoasdomain.Endereco{{
			CEP: strField(m, "cep"), Logradouro: strField(m, "logradouro"), Numero: strField(m, "numero"),
			Complemento: strField(m, "complemento"), Bairro: strField(m, "bairro"),
			MunicipioIBGE: strField(m, "municipio_ibge"), UF: strField(m, "uf"),
		}})
		if err != nil {
			return fmt.Errorf("%w: %v", importador.ErrInvalido, err)
		}
		e := ends[0]
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.pessoas_enderecos (pessoa_id, ordem, cep, logradouro, numero, complemento, bairro, municipio_ibge, uf, principal)
			SELECT $1, 1, $2, $3, $4, $5, $6, $7, $8, true
			WHERE NOT EXISTS (SELECT 1 FROM public.pessoas_enderecos WHERE pessoa_id = $1)`,
			id, e.CEP, e.Logradouro, e.Numero, e.Complemento, e.Bairro, e.MunicipioIBGE, e.UF); err != nil {
			return err
		}
	}
	lista, _ := m["papeis"].([]any)
	for _, v := range lista {
		nome, _ := v.(string)
		papel, err := pessoasdomain.NovoPapel(strings.TrimSpace(nome), "importacao", agora)
		if err != nil {
			return fmt.Errorf("%w: %v", importador.ErrInvalido, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public.pessoas_papeis (pessoa_id, papel, origem, base_legal, desde)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (pessoa_id, papel) DO NOTHING`,
			id, papel.Papel, papel.Origem, papel.BaseLegal, papel.Desde); err != nil {
			return err
		}
	}
	return nil
}

// importarOS carrega uma ordem de serviço de oficina com os seus itens. O
// veículo é achado pela placa (sem pontuação) ou pelo código de frota; a
// peça, pelo código do item de almoxarifado. Os itens só entram se a OS
// ainda não tem nenhum (a reimportação não duplica nem mexe no que foi
// lançado no SCAP) e o custo da OS passa a ser a soma deles, pelo preço da
// época. O status de uma OS que já existe não muda.
func importarOS(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	numero := strField(m, "numero")
	aberta := strField(m, "aberta_em")
	if numero == "" || len(aberta) < 10 {
		return "", fmt.Errorf("%w: OS exige numero e aberta_em", importador.ErrInvalido)
	}
	if _, err := time.Parse(time.DateOnly, aberta[:10]); err != nil {
		return "", fmt.Errorf("%w: aberta_em inválida (use AAAA-MM-DD)", importador.ErrInvalido)
	}
	tipo := strField(m, "tipo")
	if tipo == "" {
		tipo = "corretiva"
	}
	status := strField(m, "status")
	if status == "" {
		status = "aberta"
	}
	switch {
	case tipo != "preventiva" && tipo != "corretiva" && tipo != "revisao" && tipo != "lubrificacao":
		return "", fmt.Errorf("%w: tipo de OS inválido", importador.ErrInvalido)
	case status != "aberta" && status != "em_execucao" && status != "concluida" && status != "cancelada":
		return "", fmt.Errorf("%w: status de OS inválido", importador.ErrInvalido)
	}
	veiculoID, err := resolverVeiculoImportacao(ctx, tx, m)
	if err != nil {
		return "", err
	}
	desc := strField(m, "descricao_problema")
	if desc == "" {
		desc = "Sem descrição no sistema de origem"
	}
	var concluida any
	if c := strField(m, "concluida_em"); c != "" {
		if len(c) > 10 {
			c = c[:10]
		}
		if _, err := time.Parse(time.DateOnly, c); err != nil {
			return "", fmt.Errorf("%w: concluida_em inválida (use AAAA-MM-DD)", importador.ErrInvalido)
		}
		concluida = c
	}
	itens, err := itensOS(m)
	if err != nil {
		return "", err
	}
	var id uuid.UUID
	var temItens bool
	err = tx.QueryRow(ctx, `
		INSERT INTO public.oficina_ordens_servico (veiculo_id, numero, tipo, status, medidor_abertura, descricao_problema, aberta_em, concluida_em)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8::date)
		ON CONFLICT (cliente_id, numero) DO UPDATE SET
			descricao_problema = CASE WHEN public.oficina_ordens_servico.descricao_problema = '' THEN EXCLUDED.descricao_problema
				ELSE public.oficina_ordens_servico.descricao_problema END,
			updated_at = now()
		RETURNING id, EXISTS (SELECT 1 FROM public.oficina_os_itens i WHERE i.os_id = oficina_ordens_servico.id)`,
		veiculoID, numero, tipo, status, numField(m, 0, "medidor_abertura"), desc, aberta[:10], concluida).Scan(&id, &temItens)
	if err != nil || temItens || len(itens) == 0 {
		return id.String(), err
	}
	for _, it := range itens {
		var almoxID any
		if it.codigoProduto != "" {
			var aid uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT id FROM public.almox_itens WHERE codigo = $1`, it.codigoProduto).Scan(&aid); err != nil {
				return "", fmt.Errorf("%w: item de almoxarifado %s não encontrado", importador.ErrInvalido, it.codigoProduto)
			}
			almoxID = aid
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public.oficina_os_itens (os_id, tipo, almox_item_id, descricao, quantidade, valor_unitario)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, it.tipo, almoxID, it.descricao, it.quantidade, it.valorUnitario); err != nil {
			return "", err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE public.oficina_ordens_servico o SET
		custo_pecas = COALESCE((SELECT round(sum(quantidade * valor_unitario), 2) FROM public.oficina_os_itens WHERE os_id = o.id AND tipo = 'peca'), 0),
		custo_mao_obra = COALESCE((SELECT round(sum(quantidade * valor_unitario), 2) FROM public.oficina_os_itens WHERE os_id = o.id AND tipo = 'mao_obra'), 0),
		updated_at = now()
		WHERE o.id = $1`, id)
	return id.String(), err
}

type itemOS struct {
	tipo, codigoProduto, descricao string
	quantidade, valorUnitario      float64
}

func itensOS(m map[string]any) ([]itemOS, error) {
	brutos, _ := m["itens"].([]any)
	out := make([]itemOS, 0, len(brutos))
	for _, b := range brutos {
		d, _ := b.(map[string]any)
		it := itemOS{
			tipo: strField(d, "tipo"), codigoProduto: strField(d, "codigo_produto"), descricao: strField(d, "descricao"),
			quantidade: numField(d, 0, "quantidade"), valorUnitario: numField(d, 0, "valor_unitario"),
		}
		if (it.tipo != "peca" && it.tipo != "mao_obra") || it.descricao == "" || it.quantidade <= 0 || it.valorUnitario < 0 {
			return nil, fmt.Errorf("%w: item de OS exige tipo (peca ou mao_obra), descricao, quantidade > 0 e valor_unitario >= 0", importador.ErrInvalido)
		}
		out = append(out, it)
	}
	return out, nil
}

// placaNormalizada deixa só letras e dígitos, em maiúsculas.
func placaNormalizada(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// importarMovimentacao grava uma movimentação histórica de estoque com a data
// do fato. Não altera saldo nem custo médio do item: o saldo atual já foi
// carregado e conferido, e o histórico serve para consulta e relatórios.
// A referencia_externa torna a carga idempotente.
func importarMovimentacao(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	ref := strField(m, "referencia_externa")
	cod := strField(m, "codigo_item")
	tipo := strField(m, "tipo")
	data := strField(m, "data_movimento")
	qtd := numField(m, 0, "quantidade")
	vu := numField(m, 0, "valor_unitario")
	if ref == "" || cod == "" || len(data) < 10 || qtd <= 0 || vu < 0 {
		return "", fmt.Errorf("%w: movimentação exige referencia_externa, codigo_item, data_movimento, quantidade > 0 e valor_unitario >= 0", importador.ErrInvalido)
	}
	if _, err := time.Parse(time.DateOnly, data[:10]); err != nil {
		return "", fmt.Errorf("%w: data_movimento inválida (use AAAA-MM-DD)", importador.ErrInvalido)
	}
	switch tipo {
	case "entrada", "saida", "ajuste_entrada", "ajuste_saida", "baixa_oficina":
	default:
		return "", fmt.Errorf("%w: tipo de movimentação inválido", importador.ErrInvalido)
	}
	var itemID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.almox_itens WHERE codigo = $1`, cod).Scan(&itemID); err != nil {
		return "", fmt.Errorf("%w: item de almoxarifado %s não encontrado", importador.ErrInvalido, cod)
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO public.almox_movimentacoes (item_id, tipo, quantidade, valor_unitario, documento_ref, observacao, data_movimento, referencia_externa)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8)
		ON CONFLICT (cliente_id, referencia_externa) WHERE referencia_externa IS NOT NULL DO UPDATE SET
			quantidade = EXCLUDED.quantidade, valor_unitario = EXCLUDED.valor_unitario,
			documento_ref = EXCLUDED.documento_ref, observacao = EXCLUDED.observacao, data_movimento = EXCLUDED.data_movimento
		RETURNING id`, itemID, tipo, qtd, vu, strField(m, "documento_ref"), strField(m, "observacao"), data[:10], ref).Scan(&id)
	return id.String(), err
}

// importarContaBancaria cadastra a conta bancária da entidade (sem saldo: o
// saldo de abertura é lançado pelo financeiro com o extrato em mãos).
func importarContaBancaria(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	entID, err := uuid.Parse(strField(m, "entidade_id"))
	cod, nome := strField(m, "codigo"), strField(m, "nome")
	if err != nil || cod == "" || nome == "" {
		return "", fmt.Errorf("%w: conta exige entidade_id, codigo e nome", importador.ErrInvalido)
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.fin_contas_bancarias (entidade_id, codigo, nome, banco_codigo, agencia, conta)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (cliente_id, entidade_id, codigo) DO UPDATE SET
			nome = EXCLUDED.nome, banco_codigo = EXCLUDED.banco_codigo, agencia = EXCLUDED.agencia, conta = EXCLUDED.conta, updated_at = now()
		RETURNING id`, entID, cod, nome, strField(m, "banco_codigo"), strField(m, "agencia"), strField(m, "conta")).Scan(&id)
	return id.String(), err
}

// nsTituloImportado é o espaço de nomes dos ids externos (UUID v5) dos
// títulos importados: a mesma chave de origem gera sempre o mesmo id.
var nsTituloImportado = uuid.MustParse("6f1c2a9e-4b7d-5e3a-9c1f-2d8e7a6b5c40")

// importarTitulo traz um título histórico com as suas baixas. O status sai da
// soma das baixas (liquidado, parcial ou aberto). Não mexe no saldo das contas
// (o histórico não é movimento novo) e não duplica: a chave de origem vira um
// id externo determinístico, e um título já importado não é alterado.
func importarTitulo(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	entID, err := uuid.Parse(strField(m, "entidade_id"))
	chave := strField(m, "referencia_externa")
	tipo := strField(m, "tipo")
	doc := importador.ApenasDigitos(strField(m, "documento"))
	desc := strField(m, "descricao")
	emissao, venc := strField(m, "data_emissao"), strField(m, "data_vencimento")
	valor := numField(m, 0, "valor_original")
	if err != nil || chave == "" || (tipo != "pagar" && tipo != "receber") || desc == "" || valor <= 0 || (len(doc) != 11 && len(doc) != 14) {
		return "", fmt.Errorf("%w: título exige entidade_id, referencia_externa, tipo, documento, descricao e valor_original > 0", importador.ErrInvalido)
	}
	if len(emissao) < 10 || len(venc) < 10 {
		return "", fmt.Errorf("%w: título exige data_emissao e data_vencimento", importador.ErrInvalido)
	}
	emissao, venc = emissao[:10], venc[:10]
	de, err1 := time.Parse(time.DateOnly, emissao)
	dv, err2 := time.Parse(time.DateOnly, venc)
	if err1 != nil || err2 != nil || dv.Before(de) {
		return "", fmt.Errorf("%w: datas inválidas (AAAA-MM-DD, vencimento a partir da emissão)", importador.ErrInvalido)
	}
	baixas, pago, err := baixasTitulo(m, valor)
	if err != nil {
		return "", err
	}
	docTipo := "cpf"
	if len(doc) == 14 {
		docTipo = "cnpj"
	}
	var pessoaID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.pessoas WHERE documento_tipo = $1 AND documento = $2`, docTipo, doc).Scan(&pessoaID); err != nil {
		return "", fmt.Errorf("%w: pessoa não encontrada para o documento do título", importador.ErrInvalido)
	}
	status := "aberto"
	switch {
	case pago >= valor:
		status = "liquidado"
	case pago > 0:
		status = "parcial"
	}
	ref := uuid.NewSHA1(nsTituloImportado, []byte(chave))
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.fin_titulos (entidade_id, pessoa_id, tipo, numero_documento, descricao, valor_original, valor_pago,
			data_emissao, data_vencimento, status, referencia_externa_id, origem)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9::date, $10, $11, 'importacao')
		ON CONFLICT (cliente_id, referencia_externa_id, origem) WHERE referencia_externa_id IS NOT NULL DO NOTHING
		RETURNING id`, entID, pessoaID, tipo, strField(m, "numero_documento"), desc, valor, pago, emissao, venc, status, ref).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// Já importado: devolve o mesmo título, sem duplicar baixas.
		err = tx.QueryRow(ctx, `SELECT id FROM public.fin_titulos WHERE referencia_externa_id = $1 AND origem = 'importacao'`, ref).Scan(&id)
		return id.String(), err
	}
	if err != nil {
		return "", err
	}
	for _, b := range baixas {
		var contaID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM public.fin_contas_bancarias WHERE entidade_id = $1 AND codigo = $2`, entID, b.conta).Scan(&contaID); err != nil {
			return "", fmt.Errorf("%w: conta bancária %s não encontrada", importador.ErrInvalido, b.conta)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public.fin_baixas (titulo_id, conta_bancaria_id, data_baixa, valor, observacao)
			VALUES ($1, $2, $3::date, $4, 'Baixa importada do sistema anterior')`, id, contaID, b.data, b.valor); err != nil {
			return "", err
		}
	}
	return id.String(), nil
}

type baixaImportada struct {
	conta, data string
	valor       float64
}

func baixasTitulo(m map[string]any, valor float64) ([]baixaImportada, float64, error) {
	brutas, _ := m["baixas"].([]any)
	out := make([]baixaImportada, 0, len(brutas))
	var soma float64
	for _, x := range brutas {
		d, _ := x.(map[string]any)
		b := baixaImportada{conta: strField(d, "conta_codigo"), data: strField(d, "data"), valor: numField(d, 0, "valor")}
		if len(b.data) > 10 {
			b.data = b.data[:10]
		}
		if _, err := time.Parse(time.DateOnly, b.data); err != nil || b.conta == "" || b.valor <= 0 {
			return nil, 0, fmt.Errorf("%w: baixa exige conta_codigo, data (AAAA-MM-DD) e valor > 0", importador.ErrInvalido)
		}
		soma += b.valor
		out = append(out, b)
	}
	// Centavos: a soma em float não pode passar do valor por arredondamento.
	if soma > valor+0.005 {
		return nil, 0, fmt.Errorf("%w: baixas somam mais que o valor do título", importador.ErrInvalido)
	}
	if soma > valor {
		soma = valor
	}
	return out, soma, nil
}

// importarBemPatrimonial carrega um bem patrimonial com categoria, taxa de
// depreciação e baixa histórica opcional. Um bem já baixado nunca é
// "ressuscitado" por reimportação ativa; se a própria carga traz data_baixa,
// a baixa é gravada e a movimentação de baixa é registrada de forma idempotente.
func importarBemPatrimonial(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	entID, err := uuid.Parse(strField(m, "entidade_id"))
	tomb := strField(m, "tombamento")
	desc := strField(m, "descricao")
	dtAq := strField(m, "data_aquisicao")
	if err != nil || tomb == "" || desc == "" || len(dtAq) < 10 {
		return "", fmt.Errorf("%w: bem exige entidade_id, tombamento, descricao e data_aquisicao", importador.ErrInvalido)
	}
	dtAq = dtAq[:10]
	if _, err := time.Parse(time.DateOnly, dtAq); err != nil {
		return "", fmt.Errorf("%w: data_aquisicao inválida (use AAAA-MM-DD)", importador.ErrInvalido)
	}
	padrao := strField(m, "padrao_contabil")
	if padrao == "" {
		padrao = "mcasp"
	}
	if padrao != "mcasp" && padrao != "cpc" {
		return "", fmt.Errorf("%w: padrao_contabil deve ser mcasp ou cpc", importador.ErrInvalido)
	}
	cat := strField(m, "categoria")
	if cat == "" {
		cat = "moveis_equipamentos"
	}
	taxa := numField(m, 10, "taxa_depreciacao_anual")
	if taxa < 0 || taxa > 100 {
		return "", fmt.Errorf("%w: taxa_depreciacao_anual deve estar entre 0 e 100", importador.ErrInvalido)
	}
	valAq := numField(m, 0, "valor_aquisicao")
	valAt := numField(m, valAq, "valor_atual")
	if valAq <= 0 || valAt < 0 || valAt > valAq {
		return "", fmt.Errorf("%w: bem exige valor_aquisicao > 0 e 0 <= valor_atual <= valor_aquisicao", importador.ErrInvalido)
	}
	dtBaixa := strField(m, "data_baixa")
	if dtBaixa != "" {
		if len(dtBaixa) > 10 {
			dtBaixa = dtBaixa[:10]
		}
		if _, err := time.Parse(time.DateOnly, dtBaixa); err != nil || dtBaixa < dtAq {
			return "", fmt.Errorf("%w: data_baixa inválida (AAAA-MM-DD a partir da aquisição)", importador.ErrInvalido)
		}
		valBaixa := numField(m, valAt, "valor_baixa")
		if valBaixa < 0 {
			return "", fmt.Errorf("%w: valor_baixa não pode ser negativo", importador.ErrInvalido)
		}
		motivo := strField(m, "motivo_baixa", "motivo")
		if motivo == "" {
			motivo = "Baixa importada do sistema anterior"
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO public.patrimonio_bens (entidade_id, tombamento, descricao, categoria, padrao_contabil, data_aquisicao, valor_aquisicao, valor_atual, taxa_depreciacao_anual, situacao)
			VALUES ($1, $2, $3, $4, $5, $6::date, $7, 0, $8, 'baixado')
			ON CONFLICT (cliente_id, entidade_id, tombamento) DO UPDATE SET
				descricao = EXCLUDED.descricao,
				categoria = EXCLUDED.categoria,
				taxa_depreciacao_anual = EXCLUDED.taxa_depreciacao_anual,
				valor_atual = 0,
				situacao = 'baixado',
				updated_at = now()
			RETURNING id`, entID, tomb, desc, cat, padrao, dtAq, valAq, taxa).Scan(&id)
		if err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.patrimonio_movimentacoes (bem_id, tipo, valor_ajuste, motivo, data_movimento)
			SELECT $1, 'baixa', $2, $3, $4::date
			WHERE NOT EXISTS (SELECT 1 FROM public.patrimonio_movimentacoes WHERE bem_id = $1 AND tipo = 'baixa')`,
			id, valBaixa, motivo, dtBaixa); err != nil {
			return "", err
		}
		return id.String(), nil
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.patrimonio_bens (entidade_id, tombamento, descricao, categoria, padrao_contabil, data_aquisicao, valor_aquisicao, valor_atual, taxa_depreciacao_anual)
		VALUES ($1, $2, $3, $4, $5, $6::date, $7, $8, $9)
		ON CONFLICT (cliente_id, entidade_id, tombamento) DO UPDATE SET
			descricao = EXCLUDED.descricao,
			categoria = EXCLUDED.categoria,
			taxa_depreciacao_anual = EXCLUDED.taxa_depreciacao_anual,
			valor_atual = EXCLUDED.valor_atual,
			updated_at = now()
		WHERE public.patrimonio_bens.situacao <> 'baixado'
		RETURNING id`, entID, tomb, desc, cat, padrao, dtAq, valAq, valAt, taxa).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: bem %s já está baixado e não pode ser alterado pela importação", importador.ErrInvalido, tomb)
	}
	return id.String(), err
}

// importarAbastecimento carrega um abastecimento histórico de frota de forma
// idempotente, associando o veículo pela placa ou código de frota, o motorista
// opcionalmente pela CNH e atualizando o medidor_atual do veículo quando maior.
func importarAbastecimento(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	placa := placaNormalizada(strField(m, "placa"))
	codFrota := strField(m, "codigo_frota")
	comb := strField(m, "combustivel")
	litros := numField(m, 0, "litros")
	valor := numField(m, 0, "valor_total")
	medidor := numField(m, 0, "medidor_leitura")
	if (placa == "" && codFrota == "") || comb == "" || litros <= 0 || valor < 0 || medidor < 0 {
		return "", fmt.Errorf("%w: abastecimento exige placa ou codigo_frota, combustivel, litros > 0, valor_total >= 0 e medidor_leitura >= 0", importador.ErrInvalido)
	}
	dtHora, err := parseDataHoraImportacao(strField(m, "data_hora"))
	if err != nil {
		return "", fmt.Errorf("%w: data_hora inválida", importador.ErrInvalido)
	}
	veiculoID, err := veiculoDaImportacao(ctx, tx, placa, codFrota)
	if err != nil {
		return "", err
	}
	var existingID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.frota_abastecimentos
		WHERE veiculo_id = $1 AND data_hora = $2 AND combustivel = $3 AND litros = $4 AND valor_total = $5 LIMIT 1`,
		veiculoID, dtHora, comb, litros, valor).Scan(&existingID); err == nil {
		return existingID.String(), nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var motoristaID any
	if cnh := strField(m, "cnh_numero"); cnh != "" {
		var mid uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM public.frota_motoristas WHERE cnh_numero = $1 LIMIT 1`, cnh).Scan(&mid); err == nil {
			motoristaID = mid
		}
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO public.frota_abastecimentos (veiculo_id, motorista_id, data_hora, combustivel, litros, valor_total, medidor_leitura)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		veiculoID, motoristaID, dtHora, comb, litros, valor, medidor).Scan(&id); err != nil {
		return "", err
	}
	if medidor > 0 {
		if _, err := tx.Exec(ctx, `UPDATE public.frota_veiculos SET medidor_atual = GREATEST(medidor_atual, $2), updated_at = now() WHERE id = $1`, veiculoID, medidor); err != nil {
			return "", err
		}
	}
	return id.String(), nil
}

// parseDataHoraImportacao lê a data/hora do sistema de origem. Sem fuso
// explícito, a hora é a da instituição (fuso.Local), não UTC. Meia-noite em
// ponto é tratada como "só a data" (o sistema de origem guardava a data num
// campo datetime): vira 12:00 no fuso da instituição, que fica no mesmo dia
// em qualquer fuso brasileiro, em vez de 21h/22h do dia anterior.
func parseDataHoraImportacao(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", time.DateOnly} {
			if t, err = time.ParseInLocation(layout, raw, fuso.Local()); err == nil {
				break
			}
		}
	}
	if err != nil {
		return time.Time{}, errors.New("data_hora inválida")
	}
	if h, m, sec := t.Clock(); h == 0 && m == 0 && sec == 0 && t.Nanosecond() == 0 {
		t = time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, fuso.Local())
	}
	return t.UTC(), nil
}

// importarPneu carrega ou enriquece um pneu da oficina pelo número de fogo,
// vinculando veículo (por placa ou código de frota), posição, recapagens e situação.
func importarPneu(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	fogo := strField(m, "numero_fogo")
	marca := strField(m, "marca_modelo")
	medida := strField(m, "medida")
	if fogo == "" || marca == "" || medida == "" {
		return "", fmt.Errorf("%w: pneu exige numero_fogo, marca_modelo e medida", importador.ErrInvalido)
	}
	sit := strField(m, "situacao")
	if sit == "" {
		sit = "estoque"
	}
	if sit != "estoque" && sit != "montado" && sit != "recapagem" && sit != "sucateado" {
		return "", fmt.Errorf("%w: situacao de pneu inválida", importador.ErrInvalido)
	}
	sulco := numField(m, 0, "sulco_mm")
	recap := int(numField(m, 0, "recapagens"))
	if sulco < 0 || recap < 0 {
		return "", fmt.Errorf("%w: sulco_mm e recapagens não podem ser negativos", importador.ErrInvalido)
	}
	var veiculoID any
	placa := placaNormalizada(strField(m, "placa"))
	codFrota := strField(m, "codigo_frota")
	if placa != "" || codFrota != "" {
		vid, err := veiculoDaImportacao(ctx, tx, placa, codFrota)
		if err != nil {
			return "", err
		}
		veiculoID = vid
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO public.oficina_pneus (numero_fogo, marca_modelo, medida, dot, veiculo_id, posicao, sulco_mm, recapagens, situacao)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (cliente_id, numero_fogo) DO UPDATE SET
			marca_modelo = COALESCE(NULLIF(EXCLUDED.marca_modelo, ''), public.oficina_pneus.marca_modelo),
			medida = COALESCE(NULLIF(EXCLUDED.medida, ''), public.oficina_pneus.medida),
			dot = COALESCE(NULLIF(EXCLUDED.dot, ''), public.oficina_pneus.dot),
			veiculo_id = EXCLUDED.veiculo_id,
			posicao = EXCLUDED.posicao,
			sulco_mm = GREATEST(public.oficina_pneus.sulco_mm, EXCLUDED.sulco_mm),
			recapagens = GREATEST(public.oficina_pneus.recapagens, EXCLUDED.recapagens),
			situacao = EXCLUDED.situacao,
			updated_at = now()
		RETURNING id`, fogo, marca, medida, strField(m, "dot"), veiculoID, strField(m, "posicao"), sulco, recap, sit).Scan(&id)
	return id.String(), err
}

func resolverVeiculoImportacao(ctx context.Context, tx pgx.Tx, m map[string]any) (uuid.UUID, error) {
	return veiculoDaImportacao(ctx, tx, placaNormalizada(strField(m, "placa")), strField(m, "codigo_frota"))
}

// mercosulEquivalente devolve a outra grafia da mesma placa: a antiga
// LLLNNNN e a Mercosul LLLNLNN diferem só no 5º caractere (0..9 <-> A..J).
// Placa fora desses formatos devolve "".
func mercosulEquivalente(p string) string {
	if len(p) != 7 {
		return ""
	}
	letra := func(c byte) bool { return c >= 'A' && c <= 'Z' }
	digito := func(c byte) bool { return c >= '0' && c <= '9' }
	if !letra(p[0]) || !letra(p[1]) || !letra(p[2]) || !digito(p[3]) || !digito(p[5]) || !digito(p[6]) {
		return ""
	}
	b := []byte(p)
	switch c := p[4]; {
	case digito(c):
		b[4] = 'A' + (c - '0')
	case c >= 'A' && c <= 'J':
		b[4] = '0' + (c - 'A')
	default:
		return ""
	}
	return string(b)
}

// veiculoDaImportacao associa a linha importada a um veículo da frota. A
// placa (normalizada, aceitando a grafia Mercosul equivalente) tem
// prioridade; o código de frota só é usado quando a placa não foi informada
// ou não existe no SCAP, e desde que o veículo achado pelo código não tenha
// outra placa: códigos reaproveitados no sistema de origem não podem mandar
// o histórico para o veículo errado (vai para a quarentena).
//
// O veículo achado fica travado (pg_advisory_xact_lock) até o fim da
// transação: a idempotência por chave natural dos registros de frota
// (SELECT e depois INSERT) não duplica linhas com lotes concorrentes.
func veiculoDaImportacao(ctx context.Context, tx pgx.Tx, placa, codFrota string) (uuid.UUID, error) {
	if placa == "" && codFrota == "" {
		return uuid.Nil, fmt.Errorf("%w: exige placa ou codigo_frota", importador.ErrInvalido)
	}
	alt := mercosulEquivalente(placa)
	var n int
	var vid *uuid.UUID
	var placaAchada string
	err := tx.QueryRow(ctx, `
		WITH por_placa AS (
			SELECT id FROM public.frota_veiculos
			WHERE $1 <> '' AND (upper(regexp_replace(placa, '[^A-Za-z0-9]', '', 'g')) = $1
			                     OR ($2 <> '' AND upper(regexp_replace(placa, '[^A-Za-z0-9]', '', 'g')) = $2))
			ORDER BY (upper(regexp_replace(placa, '[^A-Za-z0-9]', '', 'g')) = $1) DESC, (situacao <> 'baixado') DESC, id
			LIMIT 1
		), candidatos AS (
			SELECT id, '' AS placa FROM por_placa
			UNION ALL
			SELECT id, upper(regexp_replace(placa, '[^A-Za-z0-9]', '', 'g')) FROM public.frota_veiculos
			WHERE $3 <> '' AND codigo_frota = $3 AND NOT EXISTS (SELECT 1 FROM por_placa)
		)
		SELECT count(*), (array_agg(c.id ORDER BY c.id))[1], COALESCE((array_agg(c.placa ORDER BY c.id))[1], '')
		FROM candidatos c
		CROSS JOIN LATERAL (SELECT pg_advisory_xact_lock(hashtextextended('importacao_frota:' || c.id::text, 0))) trava`,
		placa, alt, codFrota).Scan(&n, &vid, &placaAchada)
	switch {
	case err != nil:
		return uuid.Nil, err
	case n == 0:
		return uuid.Nil, fmt.Errorf("%w: veículo não encontrado pela placa ou código de frota", importador.ErrInvalido)
	case n > 1:
		return uuid.Nil, fmt.Errorf("%w: código de frota %s ambíguo (mais de uma entidade)", importador.ErrInvalido, codFrota)
	case placa != "" && placaAchada != "" && placaAchada != placa && placaAchada != alt:
		return uuid.Nil, fmt.Errorf("%w: código de frota %s pertence a veículo de outra placa", importador.ErrInvalido, codFrota)
	}
	return *vid, nil
}

func importarMultaFrota(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	veiculoID, err := resolverVeiculoImportacao(ctx, tx, m)
	if err != nil {
		return "", err
	}
	dt := strField(m, "data_infracao")
	desc := strField(m, "descricao")
	valor := numField(m, 0, "valor")
	pontos := int(numField(m, 0, "pontos"))
	if len(dt) < 10 || desc == "" || valor <= 0 || pontos < 0 {
		return "", fmt.Errorf("%w: multa exige data_infracao, descricao, pontos >= 0 e valor > 0", importador.ErrInvalido)
	}
	dt = dt[:10]
	if _, err := time.Parse(time.DateOnly, dt); err != nil {
		return "", fmt.Errorf("%w: data_infracao inválida", importador.ErrInvalido)
	}
	var venc any
	if v := strField(m, "vencimento"); v != "" {
		if len(v) > 10 {
			v = v[:10]
		}
		if _, err := time.Parse(time.DateOnly, v); err != nil {
			return "", fmt.Errorf("%w: vencimento inválido", importador.ErrInvalido)
		}
		venc = v
	}
	status := strField(m, "status")
	if status == "" {
		status = "aberta"
	}
	if status != "aberta" && status != "paga" && status != "recorrida" && status != "cancelada" {
		return "", fmt.Errorf("%w: status de multa inválido", importador.ErrInvalido)
	}
	auto := strField(m, "auto_infracao")
	var existingID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.frota_multas
		WHERE veiculo_id = $1 AND data_infracao = $2::date AND auto_infracao = $3 AND valor = $4 LIMIT 1`,
		veiculoID, dt, auto, valor).Scan(&existingID); err == nil {
		return existingID.String(), nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var motID any
	if cnh := strField(m, "cnh_numero"); cnh != "" {
		var mid uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM public.frota_motoristas WHERE cnh_numero = $1 LIMIT 1`, cnh).Scan(&mid); err == nil {
			motID = mid
		}
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO public.frota_multas (veiculo_id, motorista_id, auto_infracao, data_infracao, vencimento, descricao, local_infracao, pontos, valor, status)
		VALUES ($1, $2, $3, $4::date, $5::date, $6, $7, $8, $9, $10) RETURNING id`,
		veiculoID, motID, auto, dt, venc, desc, strField(m, "local_infracao"), pontos, valor, status).Scan(&id)
	return id.String(), err
}

func importarTaxaFrota(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	veiculoID, err := resolverVeiculoImportacao(ctx, tx, m)
	if err != nil {
		return "", err
	}
	tipo := strField(m, "tipo")
	if tipo == "" {
		tipo = "licenciamento"
	}
	if tipo != "ipva" && tipo != "licenciamento" && tipo != "dpvat" && tipo != "seguro" && tipo != "tacografo" && tipo != "outro" {
		return "", fmt.Errorf("%w: tipo de taxa inválido", importador.ErrInvalido)
	}
	ex := int(numField(m, 0, "exercicio"))
	venc := strField(m, "vencimento")
	valor := numField(m, 0, "valor")
	if ex < 1990 || ex > 2100 || len(venc) < 10 || valor < 0 {
		return "", fmt.Errorf("%w: taxa exige exercicio (1990..2100), vencimento e valor >= 0", importador.ErrInvalido)
	}
	venc = venc[:10]
	if _, err := time.Parse(time.DateOnly, venc); err != nil {
		return "", fmt.Errorf("%w: vencimento inválido", importador.ErrInvalido)
	}
	status := strField(m, "status")
	if status == "" {
		status = "aberta"
	}
	if status != "aberta" && status != "paga" && status != "isenta" {
		return "", fmt.Errorf("%w: status de taxa inválido", importador.ErrInvalido)
	}
	var existingID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.frota_taxas
		WHERE veiculo_id = $1 AND tipo = $2 AND exercicio = $3 AND vencimento = $4::date AND valor = $5 LIMIT 1`,
		veiculoID, tipo, ex, venc, valor).Scan(&existingID); err == nil {
		return existingID.String(), nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO public.frota_taxas (veiculo_id, tipo, exercicio, vencimento, valor, status, observacao)
		VALUES ($1, $2, $3, $4::date, $5, $6, $7) RETURNING id`,
		veiculoID, tipo, ex, venc, valor, status, strField(m, "observacao")).Scan(&id)
	return id.String(), err
}

// importarDiarioBordo carrega um diário de bordo histórico (saída/chegada,
// medidor inicial/final e trajeto) do módulo Frota. O veículo é resolvido por
// placa ou código de frota e o motorista, quando informado, pelo CPF da pessoa
// vinculada. Dados inconsistentes no sistema de origem (chegada antes da saída
// ou medidor final menor que o inicial) entram sem o campo conflitante, em vez
// de barrar a linha, preservando o histórico dentro dos CHECK da tabela.
// Idempotente por (veiculo_id, saida_em, medidor_inicial).
func importarDiarioBordo(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	veiculoID, err := resolverVeiculoImportacao(ctx, tx, m)
	if err != nil {
		return "", err
	}
	saida, err := parseDataHoraImportacao(strField(m, "saida_em"))
	if err != nil {
		return "", fmt.Errorf("%w: diário exige saida_em válida", importador.ErrInvalido)
	}
	medIni := numField(m, -1, "medidor_inicial")
	if medIni < 0 {
		return "", fmt.Errorf("%w: diário exige medidor_inicial >= 0", importador.ErrInvalido)
	}
	var chegada any
	if s := strField(m, "chegada_em"); s != "" {
		if c, errc := parseDataHoraImportacao(s); errc == nil && !c.Before(saida) {
			chegada = c
		}
	}
	var medFim any
	if f := numField(m, 0, "medidor_final"); f > 0 && f >= medIni {
		medFim = f
	}
	var motoristaID any
	if cpf := strField(m, "cpf_motorista"); cpf != "" {
		var mid uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT fm.id FROM public.frota_motoristas fm
			JOIN public.pessoas p ON p.id = fm.pessoa_id WHERE p.documento = $1 LIMIT 1`, cpf).Scan(&mid); err == nil {
			motoristaID = mid
		}
	}
	var existingID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.frota_diarios
		WHERE veiculo_id = $1 AND saida_em = $2 AND medidor_inicial = $3 LIMIT 1`,
		veiculoID, saida, medIni).Scan(&existingID); err == nil {
		return existingID.String(), nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO public.frota_diarios (veiculo_id, motorista_id, saida_em, chegada_em, medidor_inicial, medidor_final, origem, destino, observacao)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		veiculoID, motoristaID, saida, chegada, medIni, medFim,
		strField(m, "origem"), strField(m, "destino"), strField(m, "observacao")).Scan(&id); err != nil {
		return "", err
	}
	if medFim != nil {
		if _, err := tx.Exec(ctx, `UPDATE public.frota_veiculos SET medidor_atual = GREATEST(medidor_atual, $2), updated_at = now() WHERE id = $1`, veiculoID, medFim); err != nil {
			return "", err
		}
	}
	return id.String(), nil
}

// vinculoPorCPFImportacao resolve o vínculo de RH pelo CPF da pessoa,
// preferindo o vínculo ativo mais recente. As cargas do SESMT referenciam o
// colaborador apenas pelo CPF (o sistema de origem não guarda a matrícula).
func vinculoPorCPFImportacao(ctx context.Context, tx pgx.Tx, cpf string) (uuid.UUID, error) {
	cpf = importador.ApenasDigitos(cpf)
	if len(cpf) != 11 {
		return uuid.Nil, fmt.Errorf("%w: CPF inválido para resolução de vínculo", importador.ErrInvalido)
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT v.id FROM public.rh_vinculos v
		JOIN public.pessoas p ON p.id = v.pessoa_id
		WHERE p.documento = $1
		ORDER BY (v.situacao = 'ativo') DESC, v.data_admissao DESC, v.id
		LIMIT 1`, cpf).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("%w: vínculo não encontrado para o CPF informado", importador.ErrInvalido)
		}
		return uuid.Nil, err
	}
	return id, nil
}

// importarASOSesmt carrega um ASO/exame ocupacional histórico. O colaborador é
// resolvido pelo CPF; tipo e resultado já chegam no vocabulário do SCAP (o
// de-para dos códigos do sistema de origem é feito na geração do lote).
// Idempotente por (vinculo_id, tipo, data_exame).
func importarASOSesmt(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	vincID, err := vinculoPorCPFImportacao(ctx, tx, strField(m, "cpf"))
	if err != nil {
		return "", err
	}
	tipo := strField(m, "tipo")
	switch tipo {
	case "admissional", "periodico", "retorno_trabalho", "mudanca_risco", "demissional":
	default:
		return "", fmt.Errorf("%w: tipo de ASO inválido %q", importador.ErrInvalido, tipo)
	}
	resultado := strField(m, "resultado")
	switch resultado {
	case "apto", "inapto", "apto_com_restricao":
	default:
		return "", fmt.Errorf("%w: resultado de ASO inválido %q", importador.ErrInvalido, resultado)
	}
	data := strField(m, "data_exame")
	if len(data) < 10 {
		return "", fmt.Errorf("%w: ASO exige data_exame", importador.ErrInvalido)
	}
	data = data[:10]
	if _, err := time.Parse(time.DateOnly, data); err != nil {
		return "", fmt.Errorf("%w: data_exame inválida", importador.ErrInvalido)
	}
	var validade any
	if v := strField(m, "validade"); len(v) >= 10 {
		if _, err := time.Parse(time.DateOnly, v[:10]); err != nil {
			return "", fmt.Errorf("%w: validade inválida", importador.ErrInvalido)
		}
		validade = v[:10]
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.sesmt_asos (vinculo_id, tipo, data_exame, validade, resultado, medico_crm, observacao)
		SELECT $1, $2, $3::date, $4::date, $5, $6, $7
		WHERE NOT EXISTS (SELECT 1 FROM public.sesmt_asos WHERE vinculo_id = $1 AND tipo = $2 AND data_exame = $3::date)
		RETURNING id`, vincID, tipo, data, validade, resultado, strField(m, "medico_crm"), strField(m, "observacao")).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if e := tx.QueryRow(ctx, `SELECT id FROM public.sesmt_asos WHERE vinculo_id = $1 AND tipo = $2 AND data_exame = $3::date`,
			vincID, tipo, data).Scan(&id); e != nil {
			return "", e
		}
		return id.String(), nil
	}
	return id.String(), err
}

// importarTreinamentoSesmt carrega um treinamento/capacitação de NR histórico.
// A validade não é migrada quando o sistema de origem só guarda o período de
// realização. Idempotente por (vinculo_id, titulo, data_realizacao).
func importarTreinamentoSesmt(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	vincID, err := vinculoPorCPFImportacao(ctx, tx, strField(m, "cpf"))
	if err != nil {
		return "", err
	}
	titulo := strField(m, "titulo")
	carga := int(numField(m, 0, "carga_horaria"))
	data := strField(m, "data_realizacao")
	if titulo == "" || carga <= 0 || len(data) < 10 {
		return "", fmt.Errorf("%w: treinamento exige titulo, carga_horaria > 0 e data_realizacao", importador.ErrInvalido)
	}
	data = data[:10]
	if _, err := time.Parse(time.DateOnly, data); err != nil {
		return "", fmt.Errorf("%w: data_realizacao inválida", importador.ErrInvalido)
	}
	var validade any
	if v := strField(m, "validade"); len(v) >= 10 {
		if _, err := time.Parse(time.DateOnly, v[:10]); err != nil {
			return "", fmt.Errorf("%w: validade inválida", importador.ErrInvalido)
		}
		if v[:10] < data {
			return "", fmt.Errorf("%w: validade anterior à realização", importador.ErrInvalido)
		}
		validade = v[:10]
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO public.sesmt_treinamentos (vinculo_id, nr_codigo, titulo, carga_horaria, data_realizacao, validade, ministrante, certificado_numero)
		SELECT $1, $2, $3, $4, $5::date, $6::date, $7, $8
		WHERE NOT EXISTS (SELECT 1 FROM public.sesmt_treinamentos WHERE vinculo_id = $1 AND titulo = $3 AND data_realizacao = $5::date)
		RETURNING id`, vincID, strField(m, "nr_codigo"), titulo, carga, data, validade, strField(m, "ministrante"), strField(m, "certificado_numero")).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if e := tx.QueryRow(ctx, `SELECT id FROM public.sesmt_treinamentos WHERE vinculo_id = $1 AND titulo = $2 AND data_realizacao = $3::date`,
			vincID, titulo, data).Scan(&id); e != nil {
			return "", e
		}
		return id.String(), nil
	}
	return id.String(), err
}

// importarRiscoAmbienteSesmt carrega um agente de risco ambiental (catálogo de
// condições ambientais do PGR/eSocial). Idempotente por (agente_codigo, vigencia_inicio).
func importarRiscoAmbienteSesmt(ctx context.Context, tx pgx.Tx, _ string, m map[string]any) (string, error) {
	codigo := strField(m, "agente_codigo")
	desc := strField(m, "agente_descricao")
	inicio := strField(m, "vigencia_inicio")
	if codigo == "" || desc == "" || len(inicio) < 10 {
		return "", fmt.Errorf("%w: risco ambiental exige agente_codigo, agente_descricao e vigencia_inicio", importador.ErrInvalido)
	}
	inicio = inicio[:10]
	if _, err := time.Parse(time.DateOnly, inicio); err != nil {
		return "", fmt.Errorf("%w: vigencia_inicio inválida", importador.ErrInvalido)
	}
	var fim any
	if v := strField(m, "vigencia_fim"); len(v) >= 10 {
		if _, err := time.Parse(time.DateOnly, v[:10]); err != nil {
			return "", fmt.Errorf("%w: vigencia_fim inválida", importador.ErrInvalido)
		}
		fim = v[:10]
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO public.sesmt_ambientes_riscos (agente_codigo, agente_descricao, intensidade, epi_eficaz, epc_eficaz, vigencia_inicio, vigencia_fim)
		SELECT $1, $2, $3, $4, $5, $6::date, $7::date
		WHERE NOT EXISTS (SELECT 1 FROM public.sesmt_ambientes_riscos WHERE agente_codigo = $1 AND vigencia_inicio = $6::date)
		RETURNING id`, codigo, desc, strField(m, "intensidade"), boolField(m, "epi_eficaz"), boolField(m, "epc_eficaz"), inicio, fim).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if e := tx.QueryRow(ctx, `SELECT id FROM public.sesmt_ambientes_riscos WHERE agente_codigo = $1 AND vigencia_inicio = $2::date`,
			codigo, inicio).Scan(&id); e != nil {
			return "", e
		}
		return id.String(), nil
	}
	return id.String(), err
}

// ExecutoresImportador expõe o mapa de executores por entidade de destino
// para ferramentas de migração fora do processo HTTP (ver cmd/migrar).
func ExecutoresImportador() map[string]importador.Executor {
	return executoresImportador()
}
