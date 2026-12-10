package app

import (
	"net/http"
	"strings"
	"testing"
)

// Relatório expõe dados de negócio (salários, credores): cada um exige a
// permissão de leitura do módulo dono e some com o módulo desligado
// (2ª auditoria, achado A1).
func TestRelatoriosHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, user := h.user("nova-user")

	cat := h.expect(http.StatusOK, http.MethodGet, "/api/v1/relatorios", admin, "").Body.String()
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
			t.Fatalf("catálogo do administrador deveria conter %s: %s", k, cat)
		}
	}
	if !strings.Contains(cat, `"permissao":"rh:read"`) {
		t.Fatalf("definição deveria declarar a permissão exigida: %s", cat)
	}
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/relatorios/almox.posicao_estoque/gerar", admin, `{"formato":"csv"}`)
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/relatorios/financeiro.titulos_abertos/gerar", admin, `{"formato":"json"}`)

	csvResp := h.expect(http.StatusOK, http.MethodPost, "/api/v1/relatorios/plataforma.entidades/gerar", admin, `{"formato":"csv"}`)
	if !strings.Contains(csvResp.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("esperava Content-Type text/csv, veio %s", csvResp.Header().Get("Content-Type"))
	}
	if !strings.Contains(csvResp.Body.String(), "Nome;Sigla;Documento;Regime;Ativo") {
		t.Fatalf("cabeçalho CSV inesperado: %s", csvResp.Body.String())
	}
	hist := h.expect(http.StatusOK, http.MethodGet, "/api/v1/relatorios/historico", admin, "").Body.String()
	if !strings.Contains(hist, `"plataforma.entidades"`) {
		t.Fatalf("histórico deveria registrar geração: %s", hist)
	}

	// Usuário sem permissão: catálogo e histórico vazios, geração 403.
	if c := h.expect(http.StatusOK, http.MethodGet, "/api/v1/relatorios", user, "").Body.String(); strings.Contains(c, `"chave"`) {
		t.Fatalf("usuário sem permissão não deveria ver relatórios: %s", c)
	}
	for _, k := range []string{"rh.vinculos_ativos", "financeiro.titulos_abertos", "folha.resumo_competencias", "plataforma.entidades"} {
		h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/relatorios/"+k+"/gerar", user, `{"formato":"json"}`)
	}
	if hu := h.expect(http.StatusOK, http.MethodGet, "/api/v1/relatorios/historico", user, "").Body.String(); strings.Contains(hu, `"chave"`) {
		t.Fatalf("usuário sem permissão não deveria ver o histórico: %s", hu)
	}

	// Módulo desligado: relatório some e não é gerado.
	h.setModule(admin, "folha", false)
	if c := h.expect(http.StatusOK, http.MethodGet, "/api/v1/relatorios", admin, "").Body.String(); strings.Contains(c, `"folha.resumo_competencias"`) {
		t.Fatalf("relatório de módulo desligado não deveria aparecer: %s", c)
	}
	h.expect(http.StatusNotFound, http.MethodPost, "/api/v1/relatorios/folha.resumo_competencias/gerar", admin, `{"formato":"json"}`)
	h.setModule(admin, "folha", true)

	h.expect(http.StatusNotFound, http.MethodPost, "/api/v1/relatorios/nao_existe/gerar", admin, `{"formato":"csv"}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/relatorios/plataforma.entidades/gerar", admin, `{"formato":"xml"}`)
}
