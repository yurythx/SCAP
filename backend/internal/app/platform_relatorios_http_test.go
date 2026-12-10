package app

import (
	"net/http"
	"strings"
	"testing"
)

func TestRelatoriosHTTP(t *testing.T) {
	h := newHarness(t)
	_, user := h.user("nova-user")

	cat := h.expect(http.StatusOK, http.MethodGet, "/api/v1/relatorios", user, "").Body.String()
	for _, k := range []string{
		`"plataforma.entidades"`,
		`"rh.vinculos_ativos"`,
		`"almox.posicao_estoque"`,
		`"frota.veiculos_ativos"`,
		`"oficina.ordens_servico"`,
		`"financeiro.titulos_abertos"`,
		`"folha.resumo_competencias"`,
	} {
		if !strings.Contains(cat, k) {
			t.Fatalf("catálogo deveria conter %s: %s", k, cat)
		}
	}
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/relatorios/almox.posicao_estoque/gerar", user, `{"formato":"csv"}`)
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/relatorios/financeiro.titulos_abertos/gerar", user, `{"formato":"json"}`)

	csvResp := h.expect(http.StatusOK, http.MethodPost, "/api/v1/relatorios/plataforma.entidades/gerar", user, `{"formato":"csv"}`)
	if !strings.Contains(csvResp.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("esperava Content-Type text/csv, veio %s", csvResp.Header().Get("Content-Type"))
	}
	if !strings.Contains(csvResp.Body.String(), "Nome;Sigla;Documento;Regime;Ativo") {
		t.Fatalf("cabeçalho CSV inesperado: %s", csvResp.Body.String())
	}

	hist := h.expect(http.StatusOK, http.MethodGet, "/api/v1/relatorios/historico", user, "").Body.String()
	if !strings.Contains(hist, `"plataforma.entidades"`) {
		t.Fatalf("histórico deveria registrar geração: %s", hist)
	}

	h.expect(http.StatusNotFound, http.MethodPost, "/api/v1/relatorios/nao_existe/gerar", user, `{"formato":"csv"}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/relatorios/plataforma.entidades/gerar", user, `{"formato":"xml"}`)
}
