package app

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type postResp struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Status      string  `json:"status"`
	PublishedAt *string `json:"published_at"`
}

func outboxCount(t *testing.T, h *apiHarness, eventType, aggregateID string) int {
	t.Helper()
	var n int
	if err := h.d.DB.QueryRow(context.Background(),
		`SELECT count(*) FROM outbox_events WHERE event_type = $1 AND aggregate_id = $2`, eventType, aggregateID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCatalogHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")
	title := "Emissão de certidão " + uuid.NewString()[:6]

	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/catalog/admin/services", plain, "")
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/catalog/admin/services", admin,
		`{"title":"x","channels":[{"type":"pombo","label":"a","value":"b"}]}`)
	svc := data[postResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/catalog/admin/services", admin,
		`{"title":"`+title+`","summary":"s","category":"Documentos","requirements":["RG"],"steps":["Pedir","Retirar"],
		  "channels":[{"type":"online","label":"Portal","value":"https://servicos.gov.br"}],"sla":"5 dias","cost":"Gratuito"}`))

	// Rascunho não aparece no site público (anônimo).
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/catalog/services/"+svc.Slug, "", "")
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/catalog/admin/services/"+svc.ID+"/publish", admin, "")
	pub := h.expect(http.StatusOK, http.MethodGet, "/api/v1/catalog/services/"+svc.Slug, "", "")
	if !strings.Contains(pub.Body.String(), `"requirements":["RG"]`) || pub.Header().Get("Cache-Control") == "" {
		t.Fatalf("serviço público com requisitos e cache: %s", pub.Body.String())
	}
	if body := h.expect(http.StatusOK, http.MethodGet, "/api/v1/catalog/categories", "", "").Body.String(); !strings.Contains(body, "Documentos") {
		t.Fatalf("categorias públicas: %s", body)
	}
	if body := h.expect(http.StatusOK, http.MethodGet, "/api/v1/catalog/services?category=Documentos", "", "").Body.String(); !strings.Contains(body, svc.ID) {
		t.Fatal("filtro por categoria no público")
	}
	h.expect(http.StatusOK, http.MethodPost, "/api/v1/catalog/admin/services/"+svc.ID+"/archive", admin, "")
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/catalog/services/"+svc.Slug, "", "")
	h.expect(http.StatusNoContent, http.MethodDelete, "/api/v1/catalog/admin/services/"+svc.ID, admin, "")
}

func TestContactHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, plain := h.user("nova-user")
	msg := func(extra string) string {
		return `{"name":"Maria Silva","email":"maria@example.com","subject":"Dúvida sobre serviço","message":"Gostaria de saber o prazo.","category":"duvida"` + extra + `}`
	}

	// Anônimo: consentimento LGPD obrigatório.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/contact/messages", "", msg(`,"consent":false`))
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/contact/messages", "", `{"name":"x","email":"inválido","subject":"a","message":"b","consent":true}`)
	ok := data[struct {
		Protocol string `json:"protocol"`
	}](t, h.expect(http.StatusAccepted, http.MethodPost, "/api/v1/contact/messages", "", msg(`,"consent":true`)))
	if !strings.HasPrefix(ok.Protocol, "CT-") || ok.Protocol == "CT-RECEBIDO" {
		t.Fatalf("protocolo real esperado: %q", ok.Protocol)
	}
	// Honeypot: mesma resposta de sucesso, nada gravado.
	bot := data[struct {
		Protocol string `json:"protocol"`
	}](t, h.expect(http.StatusAccepted, http.MethodPost, "/api/v1/contact/messages", "", msg(`,"consent":true,"website":"http://spam"`)))
	var stored int
	_ = h.d.DB.QueryRow(context.Background(), `SELECT count(*) FROM contact_messages WHERE protocol = $1`, bot.Protocol).Scan(&stored)
	if stored != 0 {
		t.Fatal("mensagem de bot (honeypot) não pode ser gravada")
	}

	// Gestão exige contact:read / contact:manage.
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/contact/messages", plain, "")
	list := h.expect(http.StatusOK, http.MethodGet, "/api/v1/contact/messages?status=new", admin, "").Body.String()
	if !strings.Contains(list, ok.Protocol) {
		t.Fatalf("mensagem nova deveria estar na caixa: %s", list)
	}
	var id string
	if err := h.d.DB.QueryRow(context.Background(), `SELECT id FROM contact_messages WHERE protocol = $1`, ok.Protocol).Scan(&id); err != nil {
		t.Fatal(err)
	}
	detail := h.expect(http.StatusOK, http.MethodGet, "/api/v1/contact/messages/"+id, admin, "").Body.String()
	if !strings.Contains(detail, `"consent_at"`) {
		t.Fatalf("detalhe deveria registrar o consentimento: %s", detail)
	}
	h.expect(http.StatusUnprocessableEntity, http.MethodPatch, "/api/v1/contact/messages/"+id, admin, `{"status":"sumiu"}`)
	h.expect(http.StatusOK, http.MethodPatch, "/api/v1/contact/messages/"+id, admin, `{"status":"answered","notes":"respondido por e-mail"}`)
	h.expect(http.StatusForbidden, http.MethodPatch, "/api/v1/contact/messages/"+id, plain, `{"status":"archived"}`)

	// Encaminhado por setor (ADR 013, fase 3): a gestão da unidade A vê e
	// trata só o que a triagem encaminhou à área dela.
	o := h.orgEscopo(t)
	setorA := h.gestorEm(t, o.a, "contact:read", "contact:manage")
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/contact/messages/"+id, setorA, "")
	h.expect(http.StatusUnprocessableEntity, http.MethodGet, "/api/v1/contact/messages?unidade_id=x", setorA, "")
	h.expect(http.StatusOK, http.MethodPatch, "/api/v1/contact/messages/"+id, admin, `{"status":"new","unidade_id":"`+o.sub+`"}`)
	if lista := h.expect(http.StatusOK, http.MethodGet, "/api/v1/contact/messages?unidade_id="+o.sub, setorA, "").Body.String(); !strings.Contains(lista, ok.Protocol) {
		t.Fatalf("encaminhada à subunidade de A aparece para A: %s", lista)
	}
	h.expect(http.StatusOK, http.MethodGet, "/api/v1/contact/messages/"+id, setorA, "")
	h.expect(http.StatusForbidden, http.MethodPatch, "/api/v1/contact/messages/"+id, setorA, `{"status":"new","unidade_id":"`+o.b+`"}`)
	h.expect(http.StatusOK, http.MethodPatch, "/api/v1/contact/messages/"+id, setorA, `{"status":"answered"}`) // devolve à caixa geral
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/contact/messages/"+id, setorA, "")
	if outboxCount(t, h, "contact.message.submitted", id) != 1 {
		t.Fatal("envio deveria emitir contact.message.submitted no outbox")
	}
}
