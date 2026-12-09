package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestDocumentosHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, user := h.user("nova-user")

	cod := "oficio_" + uuid.NewString()[:6]
	modBody := `{"nome":"Ofício padrão","tipo":"oficio","template_corpo":"Ofício para {{destinatario}}."}`
	h.expect(http.StatusForbidden, http.MethodPut, "/api/v1/documentos/modelos/"+cod, user, modBody)
	h.expect(http.StatusOK, http.MethodPut, "/api/v1/documentos/modelos/"+cod, admin, modBody)

	emitResp := h.expect(http.StatusCreated, http.MethodPost, "/api/v1/documentos/emitir", user,
		`{"modelo_codigo":"`+cod+`","numero":"10/2026","exercicio":2026,"titulo":"Ofício 10/2026","variaveis":{"destinatario":"Secretaria"}}`)
	var env struct {
		Data struct {
			ID                string `json:"id"`
			CodigoVerificacao string `json:"codigo_verificacao"`
			CorpoRenderizado  string `json:"corpo_renderizado"`
		} `json:"data"`
	}
	if err := json.Unmarshal(emitResp.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(env.Data.CorpoRenderizado, "Secretaria") || env.Data.CodigoVerificacao == "" {
		t.Fatalf("documento emitido inesperado: %+v", env.Data)
	}

	h.expect(http.StatusOK, http.MethodPost, "/api/v1/documentos/"+env.Data.ID+"/assinar", admin,
		`{"tipo":"icp_brasil_a1","titular":"Autoridade","certificado":"AC-ICP"}`)

	// Verificação pública (sem token de autenticação) retorna status assinado e sem expor corpo.
	pub := h.expect(http.StatusOK, http.MethodGet, "/api/v1/documentos/verificar/"+env.Data.CodigoVerificacao, "", "").Body.String()
	if !strings.Contains(pub, `"status":"assinado"`) || strings.Contains(pub, "corpo_renderizado") {
		t.Fatalf("verificação pública inesperada: %s", pub)
	}
}
