package tenancy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestMiddlewareResolveOClientePeloHost(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	r := NovoResolver(nil, discard())
	r.porHost = map[string]Destino{
		"orgao-a.scap.test": {Cliente: a, Banco: "principal", EmissorSSO: "https://sso.a/realms/a", Unico: true},
		"orgao-b.scap.test": {Cliente: b, Banco: "principal", SomenteLeitura: true},
	}
	var visto uuid.UUID
	var emissor string
	var unico bool
	h := Middleware(r, discard())(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		visto, _ = Cliente(req.Context())
		emissor = Emissor(req.Context())
		unico = InstalacaoDeUmCliente(req.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	fazer := func(method, host, fwd string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1/x", nil)
		req.Host = host
		if fwd != "" {
			req.Header.Set("X-Forwarded-Host", fwd)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := fazer(http.MethodGet, "orgao-a.scap.test", ""); rec.Code != http.StatusNoContent || visto != a || emissor != "https://sso.a/realms/a" || !unico {
		t.Fatalf("pelo Host: %d %v %q", rec.Code, visto, emissor)
	}
	// O host do navegador vem no X-Forwarded-Host (o primeiro da lista).
	if rec := fazer(http.MethodGet, "api:8080", "orgao-a.scap.test, proxy.interno"); rec.Code != http.StatusNoContent || visto != a {
		t.Fatalf("pelo X-Forwarded-Host: %d %v", rec.Code, visto)
	}
	if rec := fazer(http.MethodGet, "ninguem.scap.test", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("host sem cliente: %d", rec.Code)
	}
	// Janela de corte: lê, mas não escreve.
	if rec := fazer(http.MethodGet, "orgao-b.scap.test", ""); rec.Code != http.StatusNoContent || visto != b {
		t.Fatalf("leitura na janela: %d", rec.Code)
	}
	rec := fazer(http.MethodPost, "orgao-b.scap.test", "")
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("escrita na janela: %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}
