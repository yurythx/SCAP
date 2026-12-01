package auth

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/config"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

// A sessão local só vale no cliente da requisição; a do Keycloak vale em
// qualquer cliente da instalação, que tem um SSO só (ADR 096).
func TestDoCliente(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	bg := context.Background()
	noA := tenancy.ComCliente(bg, a)
	for nome, c := range map[string]struct {
		ctx  context.Context
		id   Identity
		quer bool
	}{
		"sem cliente na requisição":     {bg, Identity{Source: SourceLocal}, true},
		"sessão local do mesmo cliente": {noA, Identity{Source: SourceLocal, Cliente: a}, true},
		"sessão local de outro cliente": {noA, Identity{Source: SourceLocal, Cliente: b}, false},
		"sessão local sem cliente":      {noA, Identity{Source: SourceLocal}, false},
		"keycloak da instalação":        {noA, Identity{Source: SourceKeycloak}, true},
		"credencial de máquina":         {noA, Identity{Source: SourceAgente}, true},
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

// Um SSO por instalação (ADR 096): o token do emissor configurado vale em
// qualquer cliente; o de outro emissor não vale em nenhum.
func TestUmSSOPorInstalacao(t *testing.T) {
	instalacao, outro := newTestOIDCProvider(t), newTestOIDCProvider(t)
	verifier := newTestVerifier(t, instalacao, "nova-backend", "nova-backend")
	exp := time.Now().Add(time.Hour)
	daInstalacao := instalacao.signToken(t, tokenOpts{subject: "s", audience: "nova-backend", expiresAt: exp})
	deOutro := outro.signToken(t, tokenOpts{subject: "s", audience: "nova-backend", expiresAt: exp})

	pedir := func(h http.Handler, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req = req.WithContext(tenancy.ComCliente(req.Context(), uuid.New()))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	exigida := RequireAuthentication(verifier, nil, slog.Default())(testHandlerEchoIdentity())
	if rec := pedir(exigida, daInstalacao); rec.Code != http.StatusOK {
		t.Fatalf("token da instalação: %d %s", rec.Code, rec.Body.String())
	}
	if rec := pedir(exigida, deOutro); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token de outro emissor: %d", rec.Code)
	}

	var autenticado bool
	opcional := OptionalAuthentication(verifier, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, autenticado = IdentityFromContext(r.Context())
	}))
	pedir(opcional, daInstalacao)
	if !autenticado {
		t.Fatal("rota pública com token da instalação: autenticado")
	}
	pedir(opcional, deOutro)
	if autenticado {
		t.Fatal("rota pública com token de outro emissor: segue anônimo")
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

// Sessão local de outro órgão: o token é válido, mas não neste cliente.
func TestRequireAuthenticationRecusaSessaoDeOutroCliente(t *testing.T) {
	signer := testSigner(t, time.Hour)
	v, err := NewVerifier(context.Background(), config.KeycloakConfig{}, signer)
	if err != nil {
		t.Fatal(err)
	}
	a, b := uuid.New(), uuid.New()
	tok, _, err := signer.IssueToken(LocalAccount{Cliente: b, ID: uuid.NewString(), Username: "ana"})
	if err != nil {
		t.Fatal(err)
	}
	h := RequireAuthentication(v, nil, slog.Default())(testHandlerEchoIdentity())
	pedir := func(cliente uuid.UUID) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req.WithContext(tenancy.ComCliente(req.Context(), cliente)))
		return rec.Code
	}
	if c := pedir(b); c != http.StatusOK {
		t.Fatalf("no próprio cliente: %d", c)
	}
	if c := pedir(a); c != http.StatusUnauthorized {
		t.Fatalf("em outro cliente: %d", c)
	}
}

// Os roles herdados do Nova seguem valendo como sinônimos (M3b).
func TestSinonimosDosRoles(t *testing.T) {
	got := ComSinonimos([]string{"nova-admin", "outro", "scap-admin", "scap-user"})
	want := []string{"nova-admin", "scap-admin", "outro", "scap-user", "nova-user"}
	if !slices.Equal(got, want) {
		t.Fatalf("sinônimos: %v", got)
	}
	if !ContemRole([]string{"nova-admin"}, RoleAdmin) || !ContemRole([]string{"scap-user"}, "nova-user") || ContemRole([]string{"outro"}, RoleAdmin) {
		t.Fatal("ContemRole por qualquer dos nomes")
	}
	legado := Identity{Roles: ComSinonimos([]string{"nova-admin"})}
	if !legado.IsAdmin() || !legado.HasRole("nova-admin") {
		t.Fatal("conta com o nome herdado continua administradora")
	}
}
