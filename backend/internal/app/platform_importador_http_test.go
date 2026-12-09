package app

import (
	"net/http"
	"strings"
	"testing"
)

func TestImportadorHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")

	payload := `{"origem":"legado","entidade_destino":"pessoas","itens":[{"chave_origem":"1","dados":{"nome":"Ana","documento":"529.982.247-25","nascimento":"1990-05-01"}},{"chave_origem":"2","dados":{"nome":"Ruim","documento":"11111111111","dt_movto":"3332-03-31"}}]}`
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

	ef := h.expect(http.StatusOK, http.MethodPost, "/api/v1/importador/lotes/"+lote.ID+"/efetivar", admin, "").Body.String()
	if !strings.Contains(ef, `"total_efetivadas":1`) {
		t.Fatalf("efetivação deveria carregar 1 válido: %s", ef)
	}
	lotes := h.expect(http.StatusOK, http.MethodGet, "/api/v1/importador/lotes", admin, "").Body.String()
	if !strings.Contains(lotes, lote.ID) {
		t.Fatalf("listagem deveria conter lote %s", lote.ID)
	}
}
