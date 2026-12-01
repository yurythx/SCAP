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

// Cliente com realm próprio: o token vale contra o realm do cliente (o
// emissor vem do controle, pelo contexto), não contra o da instalação.
func TestVerifierUsaORealmDoCliente(t *testing.T) {
	instalacao, realm := newTestOIDCProvider(t), newTestOIDCProvider(t)
	v := newTestVerifier(t, instalacao, "nova-backend", "nova-backend")
	exp := time.Now().Add(time.Hour)
	doRealm := realm.signToken(t, tokenOpts{subject: "s", audience: "nova-backend", expiresAt: exp})
	daInstalacao := instalacao.signToken(t, tokenOpts{subject: "s", audience: "nova-backend", expiresAt: exp})
	noRealm := tenancy.ComEmissor(context.Background(), realm.issuer)

	id, err := v.Verify(noRealm, doRealm)
	if err != nil || id.Emissor != realm.issuer {
		t.Fatalf("token do realm do cliente: %q %v", id.Emissor, err)
	}
	if _, err := v.Verify(noRealm, doRealm); err != nil {
		t.Fatalf("segunda vez, do cache: %v", err)
	}
	if _, err := v.Verify(noRealm, daInstalacao); err == nil {
		t.Fatal("token da instalação não vale no cliente com realm próprio")
	}
	if _, err := v.Verify(context.Background(), doRealm); err == nil {
		t.Fatal("sem o emissor do cliente, o token de outro realm não vale")
	}
}

func TestVerifierRealmForaDoAr(t *testing.T) {
	instalacao := newTestOIDCProvider(t)
	v := newTestVerifier(t, instalacao, "nova-backend", "nova-backend")
	fora := tenancy.ComEmissor(context.Background(), "http://127.0.0.1:1/realms/fora")
	if _, err := v.Verify(fora, "x.y.z"); err == nil {
		t.Fatal("realm fora do ar")
	}
	r := v.realms["http://127.0.0.1:1/realms/fora"]
	if r.falha == nil || !r.ate.After(time.Now()) {
		t.Fatalf("a falha fica guardada: %+v", r)
	}
	// Dentro da espera, a falha guardada volta sem novo discovery.
	if _, err := v.verificadorDoRealm(fora, "http://127.0.0.1:1/realms/fora", "a"); err != r.falha {
		t.Fatalf("falha do cache: %v", err)
	}
	// Passada a espera, tenta de novo.
	v.realms["http://127.0.0.1:1/realms/fora"] = realmDoCliente{falha: r.falha, ate: time.Now().Add(-time.Second)}
	if _, err := v.verificadorDoRealm(fora, "http://127.0.0.1:1/realms/fora", "a"); err == nil || err == r.falha {
		t.Fatalf("nova tentativa: %v", err)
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
