package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestFolhaHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")
	sfx := uuid.NewString()[:6]

	// Sem permissão -> 403.
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/folha/competencias", plain, "")

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Orgao Folha `+sfx+`","sigla":"FL`+sfx+`","regime":"administracao_direta"}`))
	cargo := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/cargos", admin,
		`{"codigo":"CG-`+sfx+`","nome":"Analista de Folha","cbo":"2524-05","salario_base":5000}`))

	pCLT := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Empregado CLT `+sfx+`"}`))
	pEst := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Servidor RPPS `+sfx+`"}`))

	vCLT := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/vinculos", admin,
		`{"pessoa_id":"`+pCLT.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"CLT-`+sfx+`","regime_trabalho":"clt","regime_previdencia":"rgps","salario_mensal":5000,"data_admissao":"2026-01-01"}`))
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/vinculos", admin,
		`{"pessoa_id":"`+pEst.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"EST-`+sfx+`","regime_trabalho":"estatutario","regime_previdencia":"rpps","salario_mensal":6000,"data_admissao":"2026-01-01"}`)

	// Rubrica parametrizável de gratificação.
	rub := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/folha/rubricas", admin,
		`{"codigo":"GRAT-`+sfx+`","nome":"Gratificação Técnica","natureza":"provento","codigo_esocial":"1201","incide_inss":true,"incide_irrf":true,"incide_fgts":true}`))

	// Competência aberta.
	comp := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/folha/competencias", admin,
		`{"entidade_id":"`+ent.ID+`","ano":2026,"mes":12,"tipo":"mensal"}`))

	// Fechar antes de calcular -> 409.
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/fechar", admin, "")

	// Lançamento manual de R$ 500 para o vínculo CLT.
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/lancamentos", admin,
		`{"vinculo_id":"`+vCLT.ID+`","rubrica_id":"`+rub.ID+`","referencia":1,"valor":500}`)

	// Calcular competência -> 200 com totais positivos e FGTS > 0 (CLT = 8% de 5500 = 440).
	calcBody := h.expect(http.StatusOK, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/calcular", admin, "").Body.String()
	if !strings.Contains(calcBody, `"status":"calculada"`) || !strings.Contains(calcBody, `"total_fgts":440`) {
		t.Fatalf("cálculo da folha inesperado: %s", calcBody)
	}

	ccBody := h.expect(http.StatusOK, http.MethodGet, "/api/v1/folha/competencias/"+comp.ID+"/contracheques", admin, "").Body.String()
	if !strings.Contains(ccBody, `"valor_fgts":440`) || !strings.Contains(ccBody, `"valor_inss":840`) {
		t.Fatalf("contracheques esperados com FGTS 440 (CLT) e RPPS 840 (14%% de 6000): %s", ccBody)
	}

	// Fechar competência -> 200 e gera eventos eSocial S-1200, S-1202, S-1210 e S-1299.
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/fechar", admin, "")
	esBody := h.expect(http.StatusOK, http.MethodGet, "/api/v1/folha/competencias/"+comp.ID+"/esocial", admin, "").Body.String()
	for _, ev := range []string{"S-1200", "S-1202", "S-1210", "S-1299"} {
		if !strings.Contains(esBody, ev) {
			t.Fatalf("evento eSocial %s ausente: %s", ev, esBody)
		}
	}

	// Imutabilidade após fechamento: recalcular, lançar ou fechar novamente -> 409.
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/calcular", admin, "")
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/lancamentos", admin,
		`{"vinculo_id":"`+vCLT.ID+`","rubrica_id":"`+rub.ID+`","referencia":1,"valor":100}`)
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/folha/competencias/"+comp.ID+"/fechar", admin, "")

	// Microkernel: desligar folha -> 404 MODULE_DISABLED.
	h.setModule(admin, "folha", false)
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/folha/competencias", admin, "")
	h.setModule(admin, "folha", true)
}
