package app

import (
	"context"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/fuso"
)

// Regressão da 2ª auditoria de regras de negócio (achados A2–A3, B1–B8,
// C1–C3). Cada bloco cita o achado; se um falhar, a regra voltou a quebrar.

// A2/B1/B2/B3/B4 — folha 2026 (tabelas vigentes, proporcional, licença futura)
// e títulos a pagar da folha sem pessoa fictícia, um por recolhimento.
func TestAuditoria2FolhaFinanceiroHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	sfx := uuid.NewString()[:6]
	hoje := fuso.Hoje(time.Now())

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Orgao Aud2 `+sfx+`","sigla":"A2`+sfx+`","regime":"administracao_direta"}`))
	cargo := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/cargos", admin,
		`{"codigo":"A2-`+sfx+`","nome":"Agente","cbo":"4110-10","salario_base":4000}`))
	vinculo := func(mat, regTrab, regPrev string, salario, admissao string) string {
		p := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
			`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Servidor `+mat+`"}`))
		return data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/vinculos", admin,
			`{"pessoa_id":"`+p.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"`+mat+`","regime_trabalho":"`+regTrab+`","regime_previdencia":"`+regPrev+`","salario_mensal":`+salario+`,"data_admissao":"`+admissao+`"}`)).ID
	}
	vinculo("A2CLT-"+sfx, "clt", "rgps", "4000", "2026-01-01")
	vinculo("A2NOV-"+sfx, "clt", "rgps", "4000", "2026-12-20")
	vinculo("A2EST-"+sfx, "estatutario", "rpps", "6000", "2026-01-01")
	vLic := vinculo("A2LIC-"+sfx, "clt", "rgps", "3000", "2026-01-01")

	// B1: licença médica futura aprovada não tira o servidor da folha atual.
	af := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/afastamentos", admin,
		`{"vinculo_id":"`+vLic+`","tipo":"licenca_medica","inicio":"`+hoje.AddDate(0, 2, 0).Format("2006-01-02")+`","fim":"`+hoje.AddDate(0, 2, 5).Format("2006-01-02")+`"}`))
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/rh/afastamentos/"+af.ID+"/decidir", admin, `{"status":"aprovado"}`)

	// Mensal e 13º são calculados; rescisão e complementar ainda são recusadas (422).
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/folha/competencias/"+
		data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/folha/competencias", admin,
			`{"entidade_id":"`+ent.ID+`","ano":2026,"mes":12,"tipo":"rescisao"}`)).ID+"/calcular", admin, "")

	comp := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/folha/competencias", admin,
		`{"entidade_id":"`+ent.ID+`","ano":2026,"mes":12,"tipo":"mensal"}`))
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/calcular", admin, "")

	type cc struct {
		Matricula      string  `json:"matricula"`
		TotalProventos float64 `json:"total_proventos"`
		ValorINSS      float64 `json:"valor_inss"`
		ValorIRRF      float64 `json:"valor_irrf"`
		ValorFGTS      float64 `json:"valor_fgts"`
	}
	ccs := data[[]cc](t, h.expect(http.StatusOK, http.MethodGet, "/api/v1/folha/competencias/"+comp.ID+"/contracheques", admin, ""))
	por := map[string]cc{}
	for _, c := range ccs {
		por[strings.SplitN(c.Matricula, "-", 2)[0]] = c
	}
	if len(ccs) != 4 {
		t.Fatalf("esperados 4 contracheques (inclui quem tem licença futura): %+v", ccs)
	}
	confere := func(rotulo string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.005 {
			t.Errorf("%s = %.2f, esperado %.2f", rotulo, got, want)
		}
	}
	// A2: CLT R$ 4.000 em dez/2026 -> INSS 368,60 (Portaria MPS/MF 13/2026) e IRRF 0 (Lei 15.270/2025).
	confere("INSS CLT 4000", por["A2CLT"].ValorINSS, 368.60)
	confere("IRRF CLT 4000", por["A2CLT"].ValorIRRF, 0)
	// B2: admitido em 20/12 -> 11/30 do salário = 1.466,67 (mês comercial).
	confere("proventos admitido 20/12", por["A2NOV"].TotalProventos, 1466.67)
	confere("INSS admitido 20/12", por["A2NOV"].ValorINSS, 110.00)
	confere("RPPS estatutário 6000", por["A2EST"].ValorINSS, 840)
	confere("INSS CLT 3000", por["A2LIC"].ValorINSS, 248.60)

	h.expect(http.StatusOK, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/fechar", admin, "")
	// Entrega duas vezes: a geração de títulos é idempotente.
	h.deliver("folha.competencia.fechada", comp.ID)
	h.deliver("folha.competencia.fechada", comp.ID)

	var somaRGPS, somaRPPS, somaIRRF, somaFGTS, somaLiq float64
	for _, c := range ccs {
		if strings.HasPrefix(c.Matricula, "A2EST") {
			somaRPPS += c.ValorINSS
		} else {
			somaRGPS += c.ValorINSS
		}
		somaIRRF += c.ValorIRRF
		somaFGTS += c.ValorFGTS
	}
	ctx := context.Background()
	var somaINSSPat, somaRPPSPat float64
	if err := h.d.DB.QueryRow(ctx, `SELECT total_liquido, total_inss_patronal::float8, total_rpps_patronal::float8 FROM folha_competencias WHERE id = $1`, comp.ID).Scan(&somaLiq, &somaINSSPat, &somaRPPSPat); err != nil {
		t.Fatal(err)
	}
	rows, err := h.d.DB.Query(ctx, `SELECT origem, pessoa_id IS NULL, valor_original::float8, data_vencimento::text
		FROM fin_titulos WHERE referencia_externa_id = $1`, comp.ID)
	if err != nil {
		t.Fatal(err)
	}
	titulos := map[string]float64{}
	vencs := map[string]string{}
	for rows.Next() {
		var origem, venc string
		var semPessoa bool
		var valor float64
		if err := rows.Scan(&origem, &semPessoa, &valor, &venc); err != nil {
			t.Fatal(err)
		}
		if !semPessoa {
			t.Errorf("título %s da folha não deve ter pessoa (credor fictício removido)", origem)
		}
		if _, dup := titulos[origem]; dup {
			t.Errorf("título %s duplicado na reentrega do evento", origem)
		}
		titulos[origem] = valor
		vencs[origem] = venc
	}
	rows.Close()
	confere("título líquido", titulos["folha_liquido"], somaLiq)
	confere("título INSS retido", titulos["folha_prev_rgps"], math.Round(somaRGPS*100)/100)
	confere("título RPPS retido", titulos["folha_prev_rpps"], somaRPPS)
	confere("título FGTS", titulos["folha_fgts"], math.Round(somaFGTS*100)/100)
	confere("título INSS patronal", titulos["folha_inss_patronal"], somaINSSPat)
	confere("título RPPS patronal", titulos["folha_rpps_patronal"], somaRPPSPat)
	if somaIRRF > 0 {
		confere("título IRRF", titulos["folha_irrf"], math.Round(somaIRRF*100)/100)
	}
	if len(titulos) != 7 {
		t.Errorf("esperados 7 títulos (líquido, INSS, RPPS, IRRF, FGTS, INSS patronal, RPPS patronal): %v", titulos)
	}
	// Recolhimentos vencem no dia 20 do mês seguinte (nunca antes da emissão).
	if v := vencs["folha_fgts"]; v != "2027-01-20" && v < hoje.Format("2006-01-02") {
		t.Errorf("vencimento do FGTS inesperado: %s", v)
	}

	// Título manual continua exigindo credor.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/financeiro/titulos", admin,
		`{"entidade_id":"`+ent.ID+`","tipo":"pagar","numero_documento":"X","descricao":"sem credor","valor_original":10,"data_emissao":"2026-12-01","data_vencimento":"2026-12-30"}`)
}

// A3 — ordem de fornecimento amarrada à cotação vencedora e ao valor aprovado.
func TestAuditoria2ComprasHTTP(t *testing.T) {
	h := newHarness(t)
	solicitante := h.admin()
	_, aprovador := h.user("nova-admin")
	sfx := uuid.NewString()[:6]

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", solicitante,
		`{"nome":"Estatal A3 `+sfx+`","sigla":"A3`+sfx+`","regime":"empresa_estatal"}`))
	forn := func(n string) string {
		return data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", solicitante,
			`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Fornecedor `+n+` `+sfx+`"}`)).ID
	}
	fA, fB := forn("A"), forn("B")
	req := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/requisicoes", solicitante,
		`{"entidade_id":"`+ent.ID+`","perfil_contratacao":"lei_13303","objeto":"Peças","valor_estimado":5000}`))
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/compras/requisicoes/"+req.ID+"/decidir", aprovador, `{"status":"aprovada"}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/cotacoes", solicitante,
		`{"requisicao_id":"`+req.ID+`","fornecedor_pessoa_id":"`+fA+`","valor_total":4800,"prazo_entrega_dias":10}`)

	ordem := func(want int, fornecedor string, valor string) {
		t.Helper()
		h.expect(want, http.MethodPost, "/api/v1/compras/ordens", solicitante,
			`{"requisicao_id":"`+req.ID+`","fornecedor_pessoa_id":"`+fornecedor+`","valor_total":`+valor+`}`)
	}
	ordem(http.StatusUnprocessableEntity, fB, "100")  // fornecedor sem cotação
	ordem(http.StatusUnprocessableEntity, fA, "4900") // acima da cotação
	ordem(http.StatusCreated, fA, "4800")
	ordem(http.StatusUnprocessableEntity, fA, "300") // soma 5100 > valor aprovado 5000
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/cotacoes", solicitante,
		`{"requisicao_id":"`+req.ID+`","fornecedor_pessoa_id":"`+fB+`","valor_total":100,"prazo_entrega_dias":5}`)
	ordem(http.StatusConflict, fB, "100") // a vencedora já é a cotação de A
}

// B6/B7 — competência do ponto no fuso da instalação e espelho recalculado
// na homologação.
func TestAuditoria2FrequenciaHTTP(t *testing.T) {
	fuso.ParaTeste(t, "America/Cuiaba") // UTC-4
	h := newHarness(t)
	admin := h.admin()
	sfx := uuid.NewString()[:6]

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Orgao B6 `+sfx+`","sigla":"B6`+sfx+`","regime":"empresa_estatal"}`))
	pes := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Ponto `+sfx+`"}`))
	cargo := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/cargos", admin,
		`{"codigo":"B6`+sfx+`","nome":"Operador","cbo":"715125","salario_base":3200}`))
	vinc := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/vinculos", admin,
		`{"pessoa_id":"`+pes.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"B6`+sfx+`","regime_trabalho":"clt","regime_previdencia":"rgps","salario_mensal":3200,"data_admissao":"2026-02-01"}`))
	nsr := 0
	marca := func(quando, tipo string) {
		t.Helper()
		nsr++
		h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frequencia/marcacoes", admin,
			`{"vinculo_id":"`+vinc.ID+`","data_hora":"`+quando+`","tipo":"`+tipo+`","origem":"rep_p","nsr":"B6`+sfx+string(rune('a'+nsr))+`"}`)
	}
	marca("2026-11-20T12:00:00Z", "entrada")
	marca("2026-11-20T16:00:00Z", "saida") // 4h
	// 01:00Z–02:00Z de 01/12 = 21h–22h de 30/11 em Cuiabá: competência 2026-11.
	marca("2026-12-01T01:00:00Z", "entrada")
	marca("2026-12-01T02:00:00Z", "saida") // 1h

	espRec := h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frequencia/espelhos", admin,
		`{"vinculo_id":"`+vinc.ID+`","competencia":"2026-11","horas_previstas":8}`)
	if !strings.Contains(espRec.Body.String(), `"horas_trabalhadas":5`) {
		t.Fatalf("B6: espelho de nov deveria ter 5h (inclui 30/11 22h local): %s", espRec.Body.String())
	}
	esp := data[idResp](t, espRec)

	// B7: marcação lançada depois da abertura entra na homologação.
	marca("2026-11-21T12:00:00Z", "entrada")
	marca("2026-11-21T14:00:00Z", "saida") // +2h
	hom := h.expect(http.StatusOK, http.MethodPost, "/api/v1/frequencia/espelhos/"+esp.ID+"/homologar", admin, "").Body.String()
	if !strings.Contains(hom, `"horas_trabalhadas":7`) || !strings.Contains(hom, `"status":"homologado"`) {
		t.Fatalf("B7: homologação deveria recalcular para 7h: %s", hom)
	}

	dez := h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frequencia/espelhos", admin,
		`{"vinculo_id":"`+vinc.ID+`","competencia":"2026-12","horas_previstas":8}`).Body.String()
	if !strings.Contains(dez, `"horas_trabalhadas":0`) {
		t.Fatalf("B6: a marcação de 30/11 local não pertence a dez: %s", dez)
	}
}

// B8/C2 — CA do EPI sempre do cadastro; uma depreciação por bem por mês.
func TestAuditoria2EPIPatrimonioHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	sfx := uuid.NewString()[:6]

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Orgao B8 `+sfx+`","sigla":"B8`+sfx+`","regime":"empresa_estatal"}`))
	pes := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"EPI `+sfx+`"}`))
	item := func(cod, extra string) string {
		id := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/almoxarifado/itens", admin,
			`{"codigo":"`+cod+sfx+`","descricao":"Luva","unidade_medida":"UN","categoria":"epi","ca_numero":"31469"`+extra+`}`)).ID
		h.expect(http.StatusCreated, http.MethodPost, "/api/v1/almoxarifado/movimentacoes", admin,
			`{"item_id":"`+id+`","tipo":"entrada","quantidade":10,"valor_unitario":5,"documento_ref":"NF-`+sfx+`"}`)
		return id
	}
	comVal := item("B8V", `,"ca_validade":"2026-12-31"`)
	semVal := item("B8S", "")
	entrega := func(want int, it, extra string) {
		t.Helper()
		h.expect(want, http.MethodPost, "/api/v1/almoxarifado/epis-entregas", admin,
			`{"item_id":"`+it+`","pessoa_id":"`+pes.ID+`","quantidade":1,"data_entrega":"2026-12-09"`+extra+`}`)
	}
	entrega(http.StatusUnprocessableEntity, comVal, `,"ca_numero":"99999"`)                                // CA diferente do cadastro
	entrega(http.StatusUnprocessableEntity, comVal, `,"ca_validade":"2030-12-31"`)                         // "renovar" CA na entrega
	entrega(http.StatusUnprocessableEntity, semVal, `,"ca_validade":"2030-12-31"`)                         // item sem validade cadastrada
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/almoxarifado/epis-entregas", admin, // CA vence antes da entrega
		`{"item_id":"`+comVal+`","pessoa_id":"`+pes.ID+`","quantidade":1,"data_entrega":"2027-01-05"}`)
	entrega(http.StatusCreated, comVal, "")

	bem := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/patrimonio/bens", admin,
		`{"entidade_id":"`+ent.ID+`","responsavel_pessoa_id":"`+pes.ID+`","tombamento":"C2-`+sfx+`","descricao":"Roçadeira","padrao_contabil":"cpc","data_aquisicao":"2026-01-15","valor_aquisicao":12000,"taxa_depreciacao_anual":10}`))
	dep := func(want int, dia string) {
		t.Helper()
		h.expect(want, http.MethodPost, "/api/v1/patrimonio/movimentacoes", admin,
			`{"bem_id":"`+bem.ID+`","tipo":"depreciacao","valor_ajuste":100,"motivo":"Quota mensal","data_movimento":"`+dia+`"}`)
	}
	dep(http.StatusCreated, "2026-11-30")
	dep(http.StatusCreated, "2026-12-01")
	dep(http.StatusConflict, "2026-12-09") // segunda quota no mesmo mês
}

// C1 — importador aplica as mesmas regras do cadastro manual.
func TestAuditoria2ImportadorHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	sfx := uuid.NewString()[:6]

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Orgao C1 `+sfx+`","sigla":"C1`+sfx+`","regime":"administracao_direta"}`))
	pes := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Import `+sfx+`"}`))
	cargo := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/cargos", admin,
		`{"codigo":"C1`+sfx+`","nome":"Assessor","cbo":"1114-15","salario_base":5000}`))
	recusa := func(destino, dados string) {
		t.Helper()
		lote := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/importador/lotes", admin,
			`{"origem":"legado","entidade_destino":"`+destino+`","itens":[{"chave_origem":"`+uuid.NewString()[:8]+`","dados":`+dados+`}]}`))
		h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/importador/lotes/"+lote.ID+"/efetivar", admin, "")
	}
	base := `"entidade_id":"` + ent.ID + `","pessoa_id":"` + pes.ID + `","cargo_id":"` + cargo.ID + `","salario_mensal":5000,"data_admissao":"2024-01-01"`
	recusa("rh_vinculos", `{`+base+`,"matricula":"C1A`+sfx+`","regime_trabalho":"comissionado","regime_previdencia":"rpps"}`) // RPPS só estatutário
	recusa("rh_vinculos", `{`+base+`,"matricula":"C1B`+sfx+`"}`)                                                              // regime_trabalho obrigatório
	recusa("frota_veiculos", `{"entidade_id":"`+ent.ID+`","codigo_frota":"C1`+sfx+`","marca_modelo":"Caminhão"}`)             // sem ano
	recusa("patrimonio_bens", `{"entidade_id":"`+ent.ID+`","tombamento":"C1`+sfx+`","descricao":"Mesa","data_aquisicao":"2024-01-01","valor_aquisicao":0}`)
	recusa("almox_itens", `{"codigo":"C1`+sfx+`","descricao":"Bota","categoria":"epi"}`) // EPI sem CA

	// Bem baixado não volta a ter valor por reimportação.
	bem := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/patrimonio/bens", admin,
		`{"entidade_id":"`+ent.ID+`","responsavel_pessoa_id":"`+pes.ID+`","tombamento":"C1BX-`+sfx+`","descricao":"Cadeira","padrao_contabil":"mcasp","data_aquisicao":"2024-01-01","valor_aquisicao":500}`))
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/patrimonio/movimentacoes", admin,
		`{"bem_id":"`+bem.ID+`","tipo":"baixa","motivo":"Inservível","data_movimento":"2026-12-01"}`)
	recusa("patrimonio_bens", `{"entidade_id":"`+ent.ID+`","tombamento":"C1BX-`+sfx+`","descricao":"Cadeira","data_aquisicao":"2024-01-01","valor_aquisicao":500}`)
}
