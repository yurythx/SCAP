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
	if !strings.Contains(cat, `"plataforma.entidades"`) {
		t.Fatalf("catálogo deveria conter plataforma.entidades: %s", cat)
	}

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
