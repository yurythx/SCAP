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
		"orgao-a.scap.test": {Cliente: a, Unico: true},
		"orgao-b.scap.test": {Cliente: b},
	}
	var visto uuid.UUID
	var unico bool
	h := Middleware(r, discard())(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		visto, _ = Cliente(req.Context())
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

	if rec := fazer(http.MethodGet, "orgao-a.scap.test", ""); rec.Code != http.StatusNoContent || visto != a || !unico {
		t.Fatalf("pelo Host: %d %v", rec.Code, visto)
	}
	// O host do navegador vem no X-Forwarded-Host (o primeiro da lista).
	if rec := fazer(http.MethodGet, "api:8080", "orgao-a.scap.test, proxy.interno"); rec.Code != http.StatusNoContent || visto != a {
		t.Fatalf("pelo X-Forwarded-Host: %d %v", rec.Code, visto)
	}
	if rec := fazer(http.MethodGet, "ninguem.scap.test", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("host sem cliente: %d", rec.Code)
	}
	if rec := fazer(http.MethodPost, "orgao-b.scap.test", ""); rec.Code != http.StatusNoContent || visto != b || unico {
		t.Fatalf("outro cliente: %d %v", rec.Code, visto)
	}
}
