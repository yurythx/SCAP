package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestComprasHTTP(t *testing.T) {
	h := newHarness(t)
	solicitante := h.admin()
	_, aprovador := h.user("nova-admin")
	_, plain := h.user("nova-user")
	sfx := uuid.NewString()[:6]

	// Sem permissão -> 403.
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/compras/requisicoes", plain, "")

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", solicitante,
		`{"nome":"Estatal `+sfx+`","sigla":"C`+sfx+`","regime":"empresa_estatal"}`))
	forn := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", solicitante,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Fornecedor `+sfx+`"}`))

	// Requisição sob Lei 13.303.
	req := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/requisicoes", solicitante,
		`{"entidade_id":"`+ent.ID+`","perfil_contratacao":"lei_13303","objeto":"Aquisição de filtros hidráulicos","valor_estimado":5000}`))

	// Ordem antes de aprovar requisição -> 409.
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/compras/ordens", solicitante,
		`{"requisicao_id":"`+req.ID+`","fornecedor_pessoa_id":"`+forn.ID+`","valor_total":4800}`)

	// Segregação de funções: solicitante não pode aprovar a própria requisição -> 403.
	h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/compras/requisicoes/"+req.ID+"/decidir", solicitante,
		`{"status":"aprovada"}`)

	// Outro usuário com compras:aprovar aprova -> 200; reaprovar -> 409.
	aprov := h.expect(http.StatusOK, http.MethodPost, "/api/v1/compras/requisicoes/"+req.ID+"/decidir", aprovador,
		`{"status":"aprovada"}`).Body.String()
	if !strings.Contains(aprov, `"status":"aprovada"`) {
		t.Fatalf("requisição deveria estar aprovada: %s", aprov)
	}
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/compras/requisicoes/"+req.ID+"/decidir", aprovador,
		`{"status":"aprovada"}`)

	// Cotação do fornecedor.
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/cotacoes", solicitante,
		`{"requisicao_id":"`+req.ID+`","fornecedor_pessoa_id":"`+forn.ID+`","valor_total":4800,"prazo_entrega_dias":10,"vencedora":true}`)

	// Ordem de fornecimento numerada via platform/numeracao (OF-...).
	ordRec := h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/ordens", solicitante,
		`{"requisicao_id":"`+req.ID+`","fornecedor_pessoa_id":"`+forn.ID+`","valor_total":4800}`)
	if !strings.Contains(ordRec.Body.String(), `"numero":"OF-`) {
		t.Fatalf("ordem deveria receber número sequencial OF-: %s", ordRec.Body.String())
	}
	ord := data[idResp](t, ordRec)

	// Medição parcial (2000) aguarda atesto do fiscal (art. 117, Lei 14.133);
	// registrador não pode atestar a própria medição (403); fiscal atesta (200);
	// tentativa acima do saldo (3000 -> 422); medição final (2800) + atesto conclui ordem;
	// tentativa pós-conclusão -> 409.
	med1 := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/medicoes", solicitante,
		`{"ordem_id":"`+ord.ID+`","data_medicao":"2026-12-09","valor_medido":2000,"nota_fiscal":"NF-101"}`))
	h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/compras/medicoes/"+med1.ID+"/atestar", solicitante, `{"status":"aprovada"}`)
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/compras/medicoes/"+med1.ID+"/atestar", aprovador, `{"status":"aprovada"}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/compras/medicoes", solicitante,
		`{"ordem_id":"`+ord.ID+`","data_medicao":"2026-12-09","valor_medido":3000,"nota_fiscal":"NF-ERR"}`)
	med2 := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/medicoes", solicitante,
		`{"ordem_id":"`+ord.ID+`","data_medicao":"2026-12-09","valor_medido":2800,"nota_fiscal":"NF-102"}`))
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/compras/medicoes/"+med2.ID+"/atestar", aprovador, `{"status":"aprovada"}`)
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/compras/medicoes", solicitante,
		`{"ordem_id":"`+ord.ID+`","data_medicao":"2026-12-09","valor_medido":1,"nota_fiscal":"NF-EXTRA"}`)

	// Alçada de valor via platform/fluxo (HANDOFF §6.6.2 item 3): 2 etapas acima de R$ 10.000.
	h.expect(http.StatusOK, http.MethodPut, "/api/v1/fluxos/definicoes/compras.requisicao", solicitante,
		`{"nome":"Alçada Compras","ativo":true,"etapas":[{"nome":"Gestor","aprovador_tipo":"perfil_unidade","aprovador_ref":"compras:aprovar"},{"nome":"Diretoria","aprovador_tipo":"perfil_unidade","aprovador_ref":"compras:aprovar","alcada_valor_min":10000}]}`)
	t.Cleanup(func() {
		h.expect(http.StatusOK, http.MethodPut, "/api/v1/fluxos/definicoes/compras.requisicao", solicitante,
			`{"nome":"Alçada Compras","ativo":false,"etapas":[{"nome":"Gestor","aprovador_tipo":"perfil_unidade","aprovador_ref":"compras:aprovar"}]}`)
	})
	reqAlcada := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/compras/requisicoes", solicitante,
		`{"entidade_id":"`+ent.ID+`","perfil_contratacao":"privado","objeto":"Equipamento acima da alçada","valor_estimado":25000}`))
	et1 := h.expect(http.StatusOK, http.MethodPost, "/api/v1/compras/requisicoes/"+reqAlcada.ID+"/decidir", aprovador, `{"status":"aprovada"}`).Body.String()
	if !strings.Contains(et1, `"status":"em_aprovacao"`) {
		t.Fatalf("1ª etapa da alçada deveria manter em_aprovacao: %s", et1)
	}
	et2 := h.expect(http.StatusOK, http.MethodPost, "/api/v1/compras/requisicoes/"+reqAlcada.ID+"/decidir", aprovador, `{"status":"aprovada"}`).Body.String()
	if !strings.Contains(et2, `"status":"aprovada"`) {
		t.Fatalf("2ª etapa da alçada deveria concluir aprovação: %s", et2)
	}

	// Microkernel: desligar compras -> 404 MODULE_DISABLED.
	h.setModule(solicitante, "compras", false)
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/compras/requisicoes", solicitante, "")
	h.setModule(solicitante, "compras", true)
}
