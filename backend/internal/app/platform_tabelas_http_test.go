package app

import (
	"net/http"
	"strings"
	"testing"
)

func TestTabelasNacionaisHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")

	// Leitura aberta a qualquer autenticado.
	resumos := h.expect(http.StatusOK, http.MethodGet, "/api/v1/tabelas", plain, "").Body.String()
	if !strings.Contains(resumos, `"tabela":"uf"`) || !strings.Contains(resumos, `"tabela":"pcasp"`) {
		t.Fatalf("resumos deveria conter uf e pcasp: %s", resumos)
	}
	mt := h.expect(http.StatusOK, http.MethodGet, "/api/v1/tabelas/uf/MT", plain, "").Body.String()
	if !strings.Contains(mt, "Mato Grosso") {
		t.Fatalf("deveria retornar Mato Grosso: %s", mt)
	}
	busca := h.expect(http.StatusOK, http.MethodGet, "/api/v1/tabelas/pcasp?exercicio=2026&q=Ativo", plain, "").Body.String()
	if !strings.Contains(busca, `"codigo":"1"`) {
		t.Fatalf("busca PCASP 2026 deveria conter classe 1: %s", busca)
	}

	// Carga em lote exige parametros:manage (403 para usuário comum).
	payload := `{"exercicio":0,"versao":"2026.2","itens":[{"codigo":"4313400","descricao":"Obras de terraplenagem"}]}`
	h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/tabelas/cnae/lote", plain, payload)

	resp := h.expect(http.StatusOK, http.MethodPost, "/api/v1/tabelas/cnae/lote", admin, payload).Body.String()
	if !strings.Contains(resp, `"gravados":1`) {
		t.Fatalf("esperava gravados:1, veio %s", resp)
	}
	cnae := h.expect(http.StatusOK, http.MethodGet, "/api/v1/tabelas/cnae/4313400", plain, "").Body.String()
	if !strings.Contains(cnae, "terraplenagem") {
		t.Fatalf("CNAE carregado deveria ser consultável: %s", cnae)
	}

	// Erros 404/400/422.
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/tabelas/nao_existe", plain, "")
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/tabelas/uf/ZZ", plain, "")
	h.expect(http.StatusBadRequest, http.MethodGet, "/api/v1/tabelas/uf?exercicio=abc", plain, "")
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/tabelas/cbo/lote", admin, `{"exercicio":0,"versao":"","itens":[]}`)
}
