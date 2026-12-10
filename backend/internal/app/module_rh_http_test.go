package app

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestRHHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")
	sfx := uuid.NewString()[:6]

	// Sem permissão -> 403.
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/rh/cargos", plain, "")

	// Cria entidade (regime empresa_estatal), pessoa e cargo com CBO.
	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Estatal `+sfx+`","sigla":"E`+sfx+`","regime":"empresa_estatal"}`))
	cpf := gerarCPFValido()
	pes := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+cpf+`","nome":"Carlos `+sfx+`"}`))
	cargo := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/cargos", admin,
		`{"codigo":"C`+sfx+`","nome":"Auxiliar Geral","cbo":"992225","salario_base":2100.50}`))

	// Vínculo CLT / RGPS (pronto para folha Fase 3 e eSocial).
	vinc := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/vinculos", admin,
		`{"pessoa_id":"`+pes.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"M`+sfx+`","regime_trabalho":"clt","regime_previdencia":"rgps","carga_horaria_semanal":44,"salario_mensal":2100.50,"data_admissao":"2026-01-10","ctps_numero":"12345","ctps_serie":"001","nit_pis":"12838788401"}`))
	det := h.expect(http.StatusOK, http.MethodGet, "/api/v1/rh/vinculos/"+vinc.ID, admin, "").Body.String()
	if !strings.Contains(det, `"regime_trabalho":"clt"`) || !strings.Contains(det, `"regime_previdencia":"rgps"`) {
		t.Fatalf("vínculo inesperado: %s", det)
	}

	// Férias: solicitação + aprovação.
	af := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/afastamentos", admin,
		`{"vinculo_id":"`+vinc.ID+`","tipo":"ferias","inicio":"2026-07-01","fim":"2026-07-30","observacao":"Férias regulares"}`))
	dec := h.expect(http.StatusOK, http.MethodPost, "/api/v1/rh/afastamentos/"+af.ID+"/decidir", admin,
		`{"status":"aprovado","observacao":"Deferido"}`).Body.String()
	if !strings.Contains(dec, `"status":"aprovado"`) {
		t.Fatalf("afastamento deveria ficar aprovado: %s", dec)
	}
	// Integração RH -> Documentos (0.6): aprovação emite portaria eletrônica automaticamente.
	var qtdPortarias int
	if err := h.d.DB.QueryRow(context.Background(), `SELECT count(*) FROM documentos_emitidos WHERE tipo = 'portaria' AND numero = $1`, "RH-"+af.ID[:8]).Scan(&qtdPortarias); err != nil || qtdPortarias != 1 {
		t.Fatalf("portaria automática esperada=1, obtida=%d (err=%v)", qtdPortarias, err)
	}

	// Microkernel: desligar o plug-in rh (e seus dependentes) faz rotas responderem 404 MODULE_DISABLED.
	h.setModule(admin, "rh", false)
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/rh/cargos", admin, "")
	h.setModule(admin, "rh", true)
}
