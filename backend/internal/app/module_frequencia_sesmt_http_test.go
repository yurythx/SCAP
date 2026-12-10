package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestFrequenciaESesmtHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")
	sfx := uuid.NewString()[:6]

	// Sem permissão -> 403.
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/frequencia/marcacoes", plain, "")
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/sesmt/asos", plain, "")

	// Prepara entidade, pessoa, cargo e vínculo no RH.
	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Orgao `+sfx+`","sigla":"O`+sfx+`","regime":"empresa_estatal"}`))
	pes := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Ana `+sfx+`"}`))
	cargo := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/cargos", admin,
		`{"codigo":"OP`+sfx+`","nome":"Operador","cbo":"715125","salario_base":3200}`))
	vinc := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/vinculos", admin,
		`{"pessoa_id":"`+pes.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"F`+sfx+`","regime_trabalho":"clt","regime_previdencia":"rgps","carga_horaria_semanal":44,"salario_mensal":3200,"data_admissao":"2026-02-01"}`))

	// --- Frequência ---
	// Marcação fora da faixa (2020) deve ser recusada.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/frequencia/marcacoes", admin,
		`{"vinculo_id":"`+vinc.ID+`","data_hora":"2020-01-01T08:00:00Z","tipo":"entrada","origem":"rep_p"}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frequencia/marcacoes", admin,
		`{"vinculo_id":"`+vinc.ID+`","data_hora":"2026-12-09T08:00:00Z","tipo":"entrada","origem":"rep_p","nsr":"000123"}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frequencia/marcacoes", admin,
		`{"vinculo_id":"`+vinc.ID+`","data_hora":"2026-12-09T12:00:00Z","tipo":"saida","origem":"rep_p","nsr":"000124"}`)
	abono := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frequencia/abonos", admin,
		`{"vinculo_id":"`+vinc.ID+`","data_referencia":"2026-12-09","minutos_abonados":60,"motivo":"Consulta médica"}`))
	abDec := h.expect(http.StatusOK, http.MethodPost, "/api/v1/frequencia/abonos/"+abono.ID+"/decidir", admin,
		`{"status":"aprovado","observacao":"Atestado conferido"}`).Body.String()
	if !strings.Contains(abDec, `"status":"aprovado"`) {
		t.Fatalf("abono não aprovado: %s", abDec)
	}
	// Redecidir abono já decidido -> 409.
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/frequencia/abonos/"+abono.ID+"/decidir", admin,
		`{"status":"recusado","observacao":"Tentativa"}`)
	// Espelho calcula horas trabalhadas a partir das marcações (4h) + abono aprovado (1h) = 5h (ignora 999h digitadas).
	espRec := h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frequencia/espelhos", admin,
		`{"vinculo_id":"`+vinc.ID+`","competencia":"2026-12","horas_previstas":8,"horas_trabalhadas":999,"horas_extras":500,"horas_falta":0}`)
	if !strings.Contains(espRec.Body.String(), `"horas_trabalhadas":5`) {
		t.Fatalf("espelho deveria calcular 5h reais (4h ponto + 1h abono): %s", espRec.Body.String())
	}
	esp := data[idResp](t, espRec)
	espHom := h.expect(http.StatusOK, http.MethodPost, "/api/v1/frequencia/espelhos/"+esp.ID+"/homologar", admin, "").Body.String()
	if !strings.Contains(espHom, `"status":"homologado"`) {
		t.Fatalf("espelho não homologado: %s", espHom)
	}
	// Re-homologar espelho ou lançar marcação/abono em competência homologada -> 409.
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/frequencia/espelhos/"+esp.ID+"/homologar", admin, "")
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/frequencia/abonos", admin,
		`{"vinculo_id":"`+vinc.ID+`","data_referencia":"2026-12-10","minutos_abonados":30,"motivo":"Tardio"}`)

	// --- SESMT ---
	aso := h.expect(http.StatusCreated, http.MethodPost, "/api/v1/sesmt/asos", admin,
		`{"vinculo_id":"`+vinc.ID+`","tipo":"periodico","data_exame":"2026-12-01","validade":"2027-12-01","resultado":"apto","medico_crm":"CRM-MT 1234"}`).Body.String()
	if !strings.Contains(aso, `"resultado":"apto"`) {
		t.Fatalf("ASO inesperado: %s", aso)
	}
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/sesmt/cats", admin,
		`{"vinculo_id":"`+vinc.ID+`","data_ocorrencia":"2026-12-05T10:30:00Z","tipo":"tipico","numero_cat":"20260001","cid":"S61","descricao":"Corte leve na mão","houve_afastamento":false}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/sesmt/riscos", admin,
		`{"cargo_id":"`+cargo.ID+`","agente_codigo":"02.01.001","agente_descricao":"Ruído contínuo","intensidade":"87 dB(A)","epi_eficaz":true,"epc_eficaz":false,"vigencia_inicio":"2026-01-01"}`)
	epi := h.expect(http.StatusCreated, http.MethodPost, "/api/v1/sesmt/epis-entregas", admin,
		`{"vinculo_id":"`+vinc.ID+`","ca_numero":"14235","descricao_epi":"Protetor auricular tipo concha","quantidade":1,"data_entrega":"2026-12-01","validade_ca":"2028-06-30"}`).Body.String()
	if !strings.Contains(epi, `"ca_numero":"14235"`) {
		t.Fatalf("entrega de EPI inesperada: %s", epi)
	}

	// Microkernel: desligar sesmt -> 404 MODULE_DISABLED.
	h.expect(http.StatusOK, http.MethodPatch, "/api/v1/admin/modules/sesmt", admin, `{"enabled":false}`)
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/sesmt/asos", admin, "")
	h.expect(http.StatusOK, http.MethodPatch, "/api/v1/admin/modules/sesmt", admin, `{"enabled":true}`)
}
