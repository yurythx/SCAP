package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestImportadorHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")
	sfx := uuid.NewString()[:6]
	cpf := gerarCPFValido()

	// 1. Lote de pessoas: 1 válido + 1 em quarentena (CPF inválido + data 3332-03-31).
	payload := `{"origem":"legado","entidade_destino":"pessoas","itens":[{"chave_origem":"1","dados":{"nome":"Ana Importada ` + sfx + `","documento":"` + cpf + `","nascimento":"1990-05-01"}},{"chave_origem":"2","dados":{"nome":"Ruim","documento":"11111111111","dt_movto":"3332-03-31"}}]}`
	h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/importador/lotes", plain, payload)

	lote := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/importador/lotes", admin, payload))
	det := h.expect(http.StatusOK, http.MethodGet, "/api/v1/importador/lotes/"+lote.ID, admin, "").Body.String()
	if !strings.Contains(det, `"total_validas":1`) || !strings.Contains(det, `"total_quarentena":1`) {
		t.Fatalf("totais inesperados: %s", det)
	}
	quar := h.expect(http.StatusOK, http.MethodGet, "/api/v1/importador/lotes/"+lote.ID+"/itens?status=quarentena", admin, "").Body.String()
	if !strings.Contains(quar, "fora da faixa plausível") {
		t.Fatalf("quarentena deveria detalhar data inválida: %s", quar)
	}

	// Efetivação real de pessoas via executor registrado -> 200 e idempotente na reexecução.
	ef1 := h.expect(http.StatusOK, http.MethodPost, "/api/v1/importador/lotes/"+lote.ID+"/efetivar", admin, "").Body.String()
	if !strings.Contains(ef1, `"total_efetivadas":1`) {
		t.Fatalf("esperado total_efetivadas=1: %s", ef1)
	}
	ef2 := h.expect(http.StatusOK, http.MethodPost, "/api/v1/importador/lotes/"+lote.ID+"/efetivar", admin, "").Body.String()
	if !strings.Contains(ef2, `"total_efetivadas":1`) {
		t.Fatalf("reexecução deve ser idempotente (total_efetivadas=1): %s", ef2)
	}
	pesList := h.expect(http.StatusOK, http.MethodGet, "/api/v1/pessoas?q=Ana+Importada+"+sfx, admin, "").Body.String()
	if !strings.Contains(pesList, cpf) {
		t.Fatalf("pessoa efetivada deveria aparecer em /api/v1/pessoas: %s", pesList)
	}

	// 2. Efetivação real de rh_cargos e rh_vinculos (resolvendo pessoa por CPF e cargo por codigo_cargo).
	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Orgao Imp `+sfx+`","sigla":"IM`+sfx+`","regime":"empresa_estatal"}`))
	cargoPayload := `{"origem":"legado","entidade_destino":"rh_cargos","itens":[{"chave_origem":"CG-` + sfx + `","dados":{"codigo":"CGIMP-` + sfx + `","nome":"Operador de Máquinas","cbo":"7151-25","salario_base":3200}}]}`
	loteCargo := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/importador/lotes", admin, cargoPayload))
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/importador/lotes/"+loteCargo.ID+"/efetivar", admin, "")

	vincPayload := `{"origem":"legado","entidade_destino":"rh_vinculos","itens":[{"chave_origem":"V-` + sfx + `","dados":{"entidade_id":"` + ent.ID + `","cpf":"` + cpf + `","codigo_cargo":"CGIMP-` + sfx + `","matricula":"MATIMP-` + sfx + `","regime_trabalho":"clt","regime_previdencia":"rgps","salario_mensal":3200,"data_admissao":"2024-03-01"}}]}`
	loteVinc := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/importador/lotes", admin, vincPayload))
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/importador/lotes/"+loteVinc.ID+"/efetivar", admin, "")
	vincBody := h.expect(http.StatusOK, http.MethodGet, "/api/v1/rh/vinculos?q=MATIMP-"+sfx, admin, "").Body.String()
	if !strings.Contains(vincBody, "MATIMP-"+sfx) {
		t.Fatalf("vínculo efetivado deveria aparecer em /api/v1/rh/vinculos: %s", vincBody)
	}

	// 3. Efetivação real de almox_itens via executor registrado.
	almoxPayload := `{"origem":"legado","entidade_destino":"almox_itens","itens":[{"chave_origem":"IT-` + sfx + `","dados":{"codigo":"IMP-` + sfx + `","descricao":"Luva Nitrílica","categoria":"epi","eh_epi":true,"ca_numero":"12345"}}]}`
	loteAlmox := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/importador/lotes", admin, almoxPayload))
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/importador/lotes/"+loteAlmox.ID+"/efetivar", admin, "")
	itensBody := h.expect(http.StatusOK, http.MethodGet, "/api/v1/almoxarifado/itens?q=IMP-"+sfx, admin, "").Body.String()
	if !strings.Contains(itensBody, "IMP-"+sfx) {
		t.Fatalf("item efetivado deveria aparecer em /api/v1/almoxarifado/itens: %s", itensBody)
	}

	// 3. Entidade sem executor registrado continua falhando fechado (422).
	semExecPayload := `{"origem":"legado","entidade_destino":"entidade_sem_executor","itens":[{"chave_origem":"1","dados":{"nome":"Teste"}}]}`
	loteSem := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/importador/lotes", admin, semExecPayload))
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/importador/lotes/"+loteSem.ID+"/efetivar", admin, "")

	lotes := h.expect(http.StatusOK, http.MethodGet, "/api/v1/importador/lotes", admin, "").Body.String()
	if !strings.Contains(lotes, lote.ID) {
		t.Fatalf("listagem deveria conter lote %s", lote.ID)
	}
}
