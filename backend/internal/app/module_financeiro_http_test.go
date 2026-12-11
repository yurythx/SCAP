package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestFinanceiroHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")
	sfx := uuid.NewString()[:6]

	// Sem permissão -> 403.
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/financeiro/titulos", plain, "")

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Estatal Fin `+sfx+`","sigla":"F`+sfx+`","regime":"empresa_estatal"}`))
	pes := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Credor `+sfx+`"}`))

	// Conta bancária com saldo inicial R$ 1.000,00.
	conta := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/contas", admin,
		`{"entidade_id":"`+ent.ID+`","codigo":"BB-`+sfx+`","nome":"Conta Movimento","banco_codigo":"001","saldo_atual":1000}`))

	// Plano de contas CPC: sintética (não aceita lançamento) + 2 analíticas.
	sint := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/plano-contas", admin,
		`{"padrao":"cpc","codigo":"1.`+sfx+`","nome":"Ativo","tipo":"ativo","natureza":"devedora","aceita_lancamento":false}`))
	cBanco := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/plano-contas", admin,
		`{"padrao":"cpc","codigo":"1.1.`+sfx+`","nome":"Bancos","tipo":"ativo","natureza":"devedora","aceita_lancamento":true}`))
	cDesp := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/plano-contas", admin,
		`{"padrao":"cpc","codigo":"4.1.`+sfx+`","nome":"Despesas Operacionais","tipo":"despesa","natureza":"devedora","aceita_lancamento":true}`))

	// Título a pagar de R$ 1.200,00.
	pag := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/titulos", admin,
		`{"entidade_id":"`+ent.ID+`","pessoa_id":"`+pes.ID+`","tipo":"pagar","numero_documento":"NF-1","descricao":"Serviço de manutenção","valor_original":1200,"data_emissao":"2026-12-01","data_vencimento":"2026-12-30"}`))
	// Baixa acima do saldo bancário (1200 > 1000) -> 422.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/financeiro/titulos/"+pag.ID+"/baixar", admin,
		`{"conta_bancaria_id":"`+conta.ID+`","data_baixa":"2026-12-09","valor":1200}`)
	// Baixa parcial R$ 400 -> saldo bancário cai para 600.
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/titulos/"+pag.ID+"/baixar", admin,
		`{"conta_bancaria_id":"`+conta.ID+`","data_baixa":"2026-12-09","valor":400}`)
	// Baixa acima do saldo em aberto do título (900 > 800) -> 422.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/financeiro/titulos/"+pag.ID+"/baixar", admin,
		`{"conta_bancaria_id":"`+conta.ID+`","data_baixa":"2026-12-09","valor":900}`)

	// Título a receber de R$ 500,00 -> liquidação integral eleva saldo bancário para 1100; re-baixar -> 409.
	rec := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/titulos", admin,
		`{"entidade_id":"`+ent.ID+`","pessoa_id":"`+pes.ID+`","tipo":"receber","numero_documento":"FAT-1","descricao":"Tarifa de serviço","valor_original":500,"data_emissao":"2026-12-01","data_vencimento":"2026-12-20"}`))
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/titulos/"+rec.ID+"/baixar", admin,
		`{"conta_bancaria_id":"`+conta.ID+`","data_baixa":"2026-12-09","valor":500}`)
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/financeiro/titulos/"+rec.ID+"/baixar", admin,
		`{"conta_bancaria_id":"`+conta.ID+`","data_baixa":"2026-12-09","valor":10}`)
	contasBody := h.expect(http.StatusOK, http.MethodGet, "/api/v1/financeiro/contas", admin, "").Body.String()
	if !strings.Contains(contasBody, `"saldo_atual":1100`) {
		t.Fatalf("saldo bancário esperado 1100: %s", contasBody)
	}

	// Partidas dobradas: desbalanceado -> 422; conta sintética -> 422; balanceado -> 201.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/financeiro/lancamentos", admin,
		`{"entidade_id":"`+ent.ID+`","data_lancamento":"2026-12-09","historico":"Erro","itens":[{"conta_id":"`+cDesp.ID+`","tipo":"debito","valor":500},{"conta_id":"`+cBanco.ID+`","tipo":"credito","valor":400}]}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/financeiro/lancamentos", admin,
		`{"entidade_id":"`+ent.ID+`","data_lancamento":"2026-12-09","historico":"Sintética","itens":[{"conta_id":"`+sint.ID+`","tipo":"debito","valor":400},{"conta_id":"`+cBanco.ID+`","tipo":"credito","valor":400}]}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/lancamentos", admin,
		`{"entidade_id":"`+ent.ID+`","data_lancamento":"2026-12-09","historico":"Pagamento manutenção","itens":[{"conta_id":"`+cDesp.ID+`","tipo":"debito","valor":400},{"conta_id":"`+cBanco.ID+`","tipo":"credito","valor":400}]}`)

	// B5 (Lei 4.320/64 arts. 60-64): entidade pública (administracao_direta) exige empenho prévio no pagamento.
	entPub := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Orgao Fin Pub `+sfx+`","sigla":"P`+sfx+`","regime":"administracao_direta"}`))
	contaPub := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/contas", admin,
		`{"entidade_id":"`+entPub.ID+`","codigo":"PUB-`+sfx+`","nome":"Conta Única","banco_codigo":"001","saldo_atual":1000}`))
	titSemNE := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/titulos", admin,
		`{"entidade_id":"`+entPub.ID+`","pessoa_id":"`+pes.ID+`","tipo":"pagar","numero_documento":"NF-PUB-1","descricao":"Despesa sem empenho","valor_original":100,"data_emissao":"2026-12-01","data_vencimento":"2026-12-30"}`))
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/financeiro/titulos/"+titSemNE.ID+"/baixar", admin,
		`{"conta_bancaria_id":"`+contaPub.ID+`","data_baixa":"2026-12-09","valor":100}`)
	titComNE := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/titulos", admin,
		`{"entidade_id":"`+entPub.ID+`","pessoa_id":"`+pes.ID+`","tipo":"pagar","numero_documento":"NF-PUB-2","numero_empenho":"2026NE00001","descricao":"Despesa empenhada","valor_original":100,"data_emissao":"2026-12-01","data_vencimento":"2026-12-30"}`))
	// A conta bancária precisa ser da entidade do título.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/financeiro/titulos/"+titComNE.ID+"/baixar", admin,
		`{"conta_bancaria_id":"`+conta.ID+`","data_baixa":"2026-12-09","valor":100}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/financeiro/titulos/"+titComNE.ID+"/baixar", admin,
		`{"conta_bancaria_id":"`+contaPub.ID+`","data_baixa":"2026-12-09","valor":100}`)

	// Microkernel: desligar financeiro -> 404 MODULE_DISABLED.
	h.setModule(admin, "financeiro", false)
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/financeiro/titulos", admin, "")
	h.setModule(admin, "financeiro", true)
}
