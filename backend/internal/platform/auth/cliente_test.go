package auth

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/tenancy"
)

// A sessão só vale no cliente da requisição (ADR 093, item 13).
func TestDoCliente(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	bg := context.Background()
	noA := tenancy.ComEmissor(tenancy.ComCliente(bg, a), "")
	noAComRealm := tenancy.ComEmissor(tenancy.ComCliente(bg, a), "https://sso.a.gov.br/realms/a")
	for nome, c := range map[string]struct {
		ctx  context.Context
		id   Identity
		quer bool
	}{
		"sem cliente na requisição":       {bg, Identity{Source: SourceLocal}, true},
		"sessão local do mesmo cliente":   {noA, Identity{Source: SourceLocal, Cliente: a}, true},
		"sessão local de outro cliente":   {noA, Identity{Source: SourceLocal, Cliente: b}, false},
		"sessão local sem cliente":        {noA, Identity{Source: SourceLocal}, false},
		"keycloak, emissor da instalação": {noA, Identity{Source: SourceKeycloak, Emissor: "https://qualquer"}, true},
		"keycloak do realm do cliente":    {noAComRealm, Identity{Source: SourceKeycloak, Emissor: "https://sso.a.gov.br/realms/a"}, true},
		"keycloak de outro realm":         {noAComRealm, Identity{Source: SourceKeycloak, Emissor: "https://sso.b.gov.br/realms/b"}, false},
		"credencial de máquina":           {noA, Identity{Source: SourceAgente}, true},
	} {
		if got := doCliente(c.ctx, c.id); got != c.quer {
			t.Errorf("%s: %v, quer %v", nome, got, c.quer)
		}
	}
}

func TestTokenLocalLevaOCliente(t *testing.T) {
	signer := testSigner(t, time.Hour)
	cliente := uuid.New()
	tok, _, err := signer.IssueToken(LocalAccount{Cliente: cliente, ID: "u1", Username: "ana"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := signer.verifyToken(tok)
	if err != nil || id.Cliente != cliente {
		t.Fatalf("cli no token: %v %v", id.Cliente, err)
	}
	// Sem cliente na conta, o token sai sem cli (e não vale em cliente nenhum).
	tok, _, _ = signer.IssueToken(LocalAccount{ID: "u1"})
	if id, err := signer.verifyToken(tok); err != nil || id.Cliente != uuid.Nil {
		t.Fatalf("sem cli: %v %v", id.Cliente, err)
	}
	// cli que não é uuid: o token é recusado.
	claims := localClaims{
		RegisteredClaims: jwt.RegisteredClaims{Issuer: LocalIssuer, Audience: jwt.ClaimStrings{LocalIssuer},
			Subject: "u1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		Cliente: "nao-e-uuid",
	}
	ruim, _ := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(signer.privateKey)
	if _, err := signer.verifyToken(ruim); err == nil {
		t.Fatal("cli inválido deveria ser recusado")
	}
}

func TestMiddlewaresConferemOCliente(t *testing.T) {
	provider := newTestOIDCProvider(t)
	verifier := newTestVerifier(t, provider, "nova-backend", "nova-backend")
	token := provider.signToken(t, tokenOpts{subject: "s", audience: "nova-backend", expiresAt: time.Now().Add(time.Hour)})
	cliente := uuid.New()

	pedir := func(h http.Handler, emissor string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req = req.WithContext(tenancy.ComEmissor(tenancy.ComCliente(req.Context(), cliente), emissor))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	exigida := RequireAuthentication(verifier, nil, slog.Default())(testHandlerEchoIdentity())
	if rec := pedir(exigida, provider.issuer); rec.Code != http.StatusOK {
		t.Fatalf("realm do cliente: %d %s", rec.Code, rec.Body.String())
	}
	if rec := pedir(exigida, "https://outro.realm/realms/x"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token de outro realm: %d", rec.Code)
	}

	var autenticado bool
	opcional := OptionalAuthentication(verifier, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, autenticado = IdentityFromContext(r.Context())
	}))
	pedir(opcional, provider.issuer)
	if !autenticado {
		t.Fatal("rota pública com token do realm do cliente: autenticado")
	}
	pedir(opcional, "https://outro.realm/realms/x")
	if autenticado {
		t.Fatal("rota pública com token de outro realm: segue anônimo")
	}
}

func TestVerifierPreencheOEmissor(t *testing.T) {
	provider := newTestOIDCProvider(t)
	verifier := newTestVerifier(t, provider, "nova-backend", "nova-backend")
	token := provider.signToken(t, tokenOpts{subject: "s", audience: "nova-backend", expiresAt: time.Now().Add(time.Hour)})
	id, err := verifier.Verify(context.Background(), token)
	if err != nil || id.Emissor != provider.issuer {
		t.Fatalf("emissor: %q %v", id.Emissor, err)
	}
}

// A configuração da plataforma: com um cliente só, o administrador dele
// opera; com vários, só o papel de operador (ADR 093).
func TestRequireOperador(t *testing.T) {
	h := RequireOperador(slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	pedir := func(unico bool, roles ...string) int {
		req := httptest.NewRequest(http.MethodPut, "/admin/keycloak", nil)
		ctx := tenancy.ComInstalacaoDeUmCliente(req.Context(), unico)
		ctx = WithIdentity(ctx, Identity{Subject: "s", Roles: roles})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req.WithContext(ctx))
		return rec.Code
	}
	if c := pedir(true, RoleAdmin); c != http.StatusNoContent {
		t.Fatalf("um cliente só, administrador: %d", c)
	}
	if c := pedir(false, RoleAdmin); c != http.StatusForbidden {
		t.Fatalf("vários clientes, administrador de órgão: %d", c)
	}
	if c := pedir(false, RoleOperador); c != http.StatusNoContent {
		t.Fatalf("vários clientes, operador: %d", c)
	}
}
