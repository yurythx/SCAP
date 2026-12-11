package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestFase4GestaoBensHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")
	sfx := uuid.NewString()[:6]

	// Sem permissão -> 403.
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/almoxarifado/itens", plain, "")
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/patrimonio/bens", plain, "")
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/frota/veiculos", plain, "")
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/oficina/os", plain, "")

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin,
		`{"nome":"Estatal `+sfx+`","sigla":"E`+sfx+`","regime":"empresa_estatal"}`))
	pes := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Marcos `+sfx+`"}`))

	// --- Almoxarifado + EPIs ---
	// EPI sem CA deve ser recusado (NR-6).
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/almoxarifado/itens", admin,
		`{"codigo":"EPIERR-`+sfx+`","descricao":"Sem CA","categoria":"epi"}`)
	epiItem := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/almoxarifado/itens", admin,
		`{"codigo":"EPI-`+sfx+`","descricao":"Capacete aba frontal","unidade_medida":"UN","categoria":"epi","estoque_minimo":5,"ca_numero":"31469","ca_validade":"2028-12-31","vida_util_dias":365}`))
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/almoxarifado/movimentacoes", admin,
		`{"item_id":"`+epiItem.ID+`","tipo":"entrada","quantidade":10,"valor_unitario":45.50,"documento_ref":"NF-1001"}`)
	// Entrega de EPI com CA vencido -> 422.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/almoxarifado/epis-entregas", admin,
		`{"item_id":"`+epiItem.ID+`","pessoa_id":"`+pes.ID+`","quantidade":1,"data_entrega":"2026-12-09","ca_validade":"2025-01-01"}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/almoxarifado/epis-entregas", admin,
		`{"item_id":"`+epiItem.ID+`","pessoa_id":"`+pes.ID+`","quantidade":1,"data_entrega":"2026-12-09","tamanho":"U","termo_assinado":true}`)
	// Edição do cadastro com dados fiscais; saldo não muda por aqui.
	h.expect(http.StatusUnprocessableEntity, http.MethodPut, "/api/v1/almoxarifado/itens/nao-uuid", admin, `{"codigo":"x","descricao":"y"}`)
	h.expect(http.StatusBadRequest, http.MethodPut, "/api/v1/almoxarifado/itens/"+epiItem.ID, admin, `{`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPut, "/api/v1/almoxarifado/itens/"+epiItem.ID, admin,
		`{"codigo":"EPI-`+sfx+`","descricao":"Capacete","categoria":"epi","ca_numero":"31469","ncm":"12"}`)
	editado := h.expect(http.StatusOK, http.MethodPut, "/api/v1/almoxarifado/itens/"+epiItem.ID, admin,
		`{"codigo":"EPI-`+sfx+`","descricao":"Capacete aba frontal","categoria":"epi","ca_numero":"31469","ca_validade":"2028-12-31","vida_util_dias":365,"codigo_barras":"7891234567895","ncm":"6506.10.00","grupo":"EPI"}`).Body.String()
	if !strings.Contains(editado, `"ncm":"65061000"`) || !strings.Contains(editado, `"grupo":"EPI"`) {
		t.Fatalf("edição do item: %s", editado)
	}
	itensBody := h.expect(http.StatusOK, http.MethodGet, "/api/v1/almoxarifado/itens", admin, "").Body.String()
	if !strings.Contains(itensBody, `"saldo_atual":9`) {
		t.Fatalf("saldo esperado 9 após entrega de EPI: %s", itensBody)
	}

	// --- Patrimônio (CPC) ---
	bem := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/patrimonio/bens", admin,
		`{"entidade_id":"`+ent.ID+`","responsavel_pessoa_id":"`+pes.ID+`","tombamento":"PAT-`+sfx+`","descricao":"Compactador de solo","padrao_contabil":"cpc","data_aquisicao":"2026-01-15","valor_aquisicao":15000,"taxa_depreciacao_anual":10}`))
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/patrimonio/movimentacoes", admin,
		`{"bem_id":"`+bem.ID+`","tipo":"depreciacao","valor_ajuste":125,"motivo":"Quota mensal","data_movimento":"2026-12-09"}`)
	bemDet := h.expect(http.StatusOK, http.MethodGet, "/api/v1/patrimonio/bens/"+bem.ID, admin, "").Body.String()
	if !strings.Contains(bemDet, `"valor_atual":14875`) {
		t.Fatalf("valor atual esperado 14875 após depreciação: %s", bemDet)
	}
	// Baixa registra valor baixado e impede movimentações futuras (409).
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/patrimonio/movimentacoes", admin,
		`{"bem_id":"`+bem.ID+`","tipo":"baixa","motivo":"Inservível","data_movimento":"2026-12-09"}`)
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/patrimonio/movimentacoes", admin,
		`{"bem_id":"`+bem.ID+`","tipo":"reavaliacao","valor_ajuste":1000,"data_movimento":"2026-12-09"}`)

	// --- Frota (maquinário pesado com horímetro) ---
	veic := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frota/veiculos", admin,
		`{"entidade_id":"`+ent.ID+`","codigo_frota":"MAQ-`+sfx+`","tipo":"maquina_pesada","marca_modelo":"Motoniveladora 120K","ano_fabricacao":2022,"medidor_tipo":"horimetro","medidor_atual":1200}`))
	// Motorista com CNH vencida -> 422.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/frota/motoristas", admin,
		`{"pessoa_id":"`+pes.ID+`","cnh_numero":"CNHV`+sfx+`","cnh_categoria":"D","cnh_validade":"2020-01-01"}`)
	mot := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frota/motoristas", admin,
		`{"pessoa_id":"`+pes.ID+`","cnh_numero":"CNH`+sfx+`","cnh_categoria":"D","cnh_validade":"2029-05-01"}`))
	// Horímetro regressivo -> 422.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/frota/abastecimentos", admin,
		`{"veiculo_id":"`+veic.ID+`","motorista_id":"`+mot.ID+`","data_hora":"2026-12-09T09:00:00Z","combustivel":"diesel_s10","litros":120,"valor_total":744,"medidor_leitura":1100}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/frota/abastecimentos", admin,
		`{"veiculo_id":"`+veic.ID+`","motorista_id":"`+mot.ID+`","data_hora":"2026-12-09T09:00:00Z","combustivel":"diesel_s10","litros":120,"valor_total":744,"medidor_leitura":1215.5}`)

	// --- Oficina (OS + peça + mão de obra + conclusão + pneu) ---
	osResp := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/oficina/os", admin,
		`{"veiculo_id":"`+veic.ID+`","numero":"OS-`+sfx+`","tipo":"preventiva","medidor_abertura":1215.5,"descricao_problema":"Troca de filtro hidráulico"}`))
	// Peça vinculada ao almoxarifado usa o custo médio (45.50 * 2 = 91).
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/oficina/os/"+osResp.ID+"/itens", admin,
		`{"tipo":"peca","almox_item_id":"`+epiItem.ID+`","descricao":"Filtro hidráulico","quantidade":2,"valor_unitario":180}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/oficina/os/"+osResp.ID+"/itens", admin,
		`{"tipo":"mao_obra","descricao":"Mecânico interno","quantidade":3,"valor_unitario":90}`)
	osConc := h.expect(http.StatusOK, http.MethodPost, "/api/v1/oficina/os/"+osResp.ID+"/concluir", admin, "").Body.String()
	if !strings.Contains(osConc, `"status":"concluida"`) || !strings.Contains(osConc, `"custo_pecas":91`) || !strings.Contains(osConc, `"custo_mao_obra":270`) {
		t.Fatalf("OS concluída inesperada: %s", osConc)
	}
	// OS concluída não aceita novo item nem nova conclusão (409).
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/oficina/os/"+osResp.ID+"/concluir", admin, "")
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/oficina/os/"+osResp.ID+"/itens", admin,
		`{"tipo":"mao_obra","descricao":"Extra","quantidade":1,"valor_unitario":50}`)
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/oficina/pneus", admin,
		`{"numero_fogo":"FG-`+sfx+`","marca_modelo":"Pirelli 14.00-24","medida":"14.00-24","veiculo_id":"`+veic.ID+`","posicao":"TD1","sulco_mm":18.5}`)

	// Microkernel: desligar oficina -> 404 MODULE_DISABLED.
	h.expect(http.StatusOK, http.MethodPatch, "/api/v1/admin/modules/oficina", admin, `{"enabled":false}`)
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/oficina/os", admin, "")
	h.expect(http.StatusOK, http.MethodPatch, "/api/v1/admin/modules/oficina", admin, `{"enabled":true}`)
}
