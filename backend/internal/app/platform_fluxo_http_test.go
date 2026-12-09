package app

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestFluxoHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, u1 := h.user("nova-user")
	u2ID, _ := h.user("nova-user")

	tipo := "rh.ferias_" + uuid.NewString()[:6]
	body := `{"nome":"Aprovação de Férias","descricao":"Chefia imediata","etapas":[{"nome":"Chefia","aprovador_tipo":"chefia_imediata","prazo_dias_uteis":3,"ao_vencer":"avisar"}]}`

	// Apenas parametros:manage salva definições; leitura aberta a autenticados.
	h.expect(http.StatusForbidden, http.MethodPut, "/api/v1/fluxos/definicoes/"+tipo, u1, body)
	saved := h.expect(http.StatusOK, http.MethodPut, "/api/v1/fluxos/definicoes/"+tipo, admin, body).Body.String()
	if !strings.Contains(saved, tipo) {
		t.Fatalf("definição salva deveria conter %s: %s", tipo, saved)
	}
	defs := h.expect(http.StatusOK, http.MethodGet, "/api/v1/fluxos/definicoes", u1, "").Body.String()
	if !strings.Contains(defs, tipo) {
		t.Fatalf("listagem deveria conter %s: %s", tipo, defs)
	}

	// Delegação com vigência.
	hoje := time.Now().Format("2006-01-02")
	amanha := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/fluxos/delegacoes", u1,
		`{"delegado_id":"`+u2ID.String()+`","tipo":"`+tipo+`","inicio":"`+hoje+`","fim":"`+amanha+`"}`)
	delegs := h.expect(http.StatusOK, http.MethodGet, "/api/v1/fluxos/delegacoes", u1, "").Body.String()
	if !strings.Contains(delegs, u2ID.String()) {
		t.Fatalf("delegações deveriam listar %s: %s", u2ID.String(), delegs)
	}

	// Instância inexistente -> 404.
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/fluxos/instancias/"+uuid.NewString(), u1, "")
}
