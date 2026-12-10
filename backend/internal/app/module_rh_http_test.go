package app

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/fuso"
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

	// CLT + RPPS deve ser recusado (RPPS exclusivo de estatutário).
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/rh/vinculos", admin,
		`{"pessoa_id":"`+pes.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"MERR`+sfx+`","regime_trabalho":"clt","regime_previdencia":"rpps","carga_horaria_semanal":44,"salario_mensal":2100.50,"data_admissao":"2026-01-10"}`)

	// Vínculo CLT / RGPS (pronto para folha Fase 3 e eSocial).
	vinc := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/vinculos", admin,
		`{"pessoa_id":"`+pes.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"M`+sfx+`","regime_trabalho":"clt","regime_previdencia":"rgps","carga_horaria_semanal":44,"salario_mensal":2100.50,"data_admissao":"2026-01-10","ctps_numero":"12345","ctps_serie":"001","nit_pis":"12838788401"}`))
	det := h.expect(http.StatusOK, http.MethodGet, "/api/v1/rh/vinculos/"+vinc.ID, admin, "").Body.String()
	if !strings.Contains(det, `"regime_trabalho":"clt"`) || !strings.Contains(det, `"regime_previdencia":"rgps"`) {
		t.Fatalf("vínculo inesperado: %s", det)
	}

	// Férias: solicitação + bloqueio de sobreposição + aprovação + bloqueio de redecisão.
	// Férias em curso (incluem hoje no fuso da instalação).
	hoje := fuso.Hoje(time.Now())
	ini, fim := hoje.AddDate(0, 0, -2).Format("2006-01-02"), hoje.AddDate(0, 0, 27).Format("2006-01-02")
	af := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/afastamentos", admin,
		`{"vinculo_id":"`+vinc.ID+`","tipo":"ferias","inicio":"`+ini+`","fim":"`+fim+`","observacao":"Férias regulares"}`))
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/rh/afastamentos", admin,
		`{"vinculo_id":"`+vinc.ID+`","tipo":"ferias","inicio":"`+hoje.AddDate(0, 0, 10).Format("2006-01-02")+`","fim":"`+hoje.AddDate(0, 0, 40).Format("2006-01-02")+`"}`)
	dec := h.expect(http.StatusOK, http.MethodPost, "/api/v1/rh/afastamentos/"+af.ID+"/decidir", admin,
		`{"status":"aprovado","observacao":"Deferido"}`).Body.String()
	if !strings.Contains(dec, `"status":"aprovado"`) {
		t.Fatalf("afastamento deveria ficar aprovado: %s", dec)
	}
	// Máquina de estados: reaprovar ou recusar afastamento já decidido -> 409.
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/rh/afastamentos/"+af.ID+"/decidir", admin,
		`{"status":"aprovado","observacao":"Duplicado"}`)
	// Aprovação de férias em curso atualiza situação do vínculo para ferias.
	vincPos := h.expect(http.StatusOK, http.MethodGet, "/api/v1/rh/vinculos/"+vinc.ID, admin, "").Body.String()
	if !strings.Contains(vincPos, `"situacao":"ferias"`) {
		t.Fatalf("vínculo deveria estar em férias após aprovação: %s", vincPos)
	}
	// Afastamento futuro aprovado não muda a situação agora (2ª auditoria, B1).
	pes2 := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Futuro `+sfx+`"}`))
	vinc2 := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/vinculos", admin,
		`{"pessoa_id":"`+pes2.ID+`","entidade_id":"`+ent.ID+`","cargo_id":"`+cargo.ID+`","matricula":"F`+sfx+`","regime_trabalho":"clt","regime_previdencia":"rgps","data_admissao":"2026-01-10"}`))
	afFut := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/rh/afastamentos", admin,
		`{"vinculo_id":"`+vinc2.ID+`","tipo":"licenca_medica","inicio":"`+hoje.AddDate(0, 3, 0).Format("2006-01-02")+`","fim":"`+hoje.AddDate(0, 3, 2).Format("2006-01-02")+`"}`))
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/rh/afastamentos/"+afFut.ID+"/decidir", admin, `{"status":"aprovado"}`)
	if v2 := h.expect(http.StatusOK, http.MethodGet, "/api/v1/rh/vinculos/"+vinc2.ID, admin, "").Body.String(); !strings.Contains(v2, `"situacao":"ativo"`) {
		t.Fatalf("afastamento futuro não deveria mudar a situação: %s", v2)
	}
	// Integração RH -> Documentos (0.6) via platform/numeracao: portaria numerada e identificando matrícula.
	var qtdPortarias int
	if err := h.d.DB.QueryRow(context.Background(), `SELECT count(*) FROM documentos_emitidos WHERE tipo = 'portaria' AND numero LIKE 'PORT-%' AND corpo_renderizado LIKE $1`, "%M"+sfx+"%").Scan(&qtdPortarias); err != nil || qtdPortarias != 1 {
		t.Fatalf("portaria automática esperada=1, obtida=%d (err=%v)", qtdPortarias, err)
	}

	// Microkernel: desligar o plug-in rh (e seus dependentes) faz rotas responderem 404 MODULE_DISABLED.
	h.setModule(admin, "rh", false)
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/rh/cargos", admin, "")
	h.setModule(admin, "rh", true)
}
