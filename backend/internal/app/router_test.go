package app

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/branding"
	"github.com/yurythx/scap/internal/platform/canais"
	"github.com/yurythx/scap/internal/platform/config"
	"github.com/yurythx/scap/internal/platform/documentos"
	"github.com/yurythx/scap/internal/platform/fluxo"
	"github.com/yurythx/scap/internal/platform/iam"
	"github.com/yurythx/scap/internal/platform/idempotency"
	"github.com/yurythx/scap/internal/platform/importador"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/keycloakconfig"
	"github.com/yurythx/scap/internal/platform/lgpd"
	"github.com/yurythx/scap/internal/platform/notificacoes"
	"github.com/yurythx/scap/internal/platform/outbox"
	"github.com/yurythx/scap/internal/platform/passwords"
	"github.com/yurythx/scap/internal/platform/ratelimit"
	"github.com/yurythx/scap/internal/platform/relatorios"
	"github.com/yurythx/scap/internal/platform/secretcrypto"
	"github.com/yurythx/scap/internal/platform/storage/storagetest"
	"github.com/yurythx/scap/internal/platform/tabelas"
	"github.com/yurythx/scap/internal/platform/tenancy"
	"github.com/yurythx/scap/internal/platform/tenancy/tenancytest"
	"github.com/yurythx/scap/internal/platform/transparency"
	"github.com/yurythx/scap/internal/platform/ws"
)

// testDeps monta um Dependencies real (Postgres de teste + Redis em
// memória, storage em memória) sem RabbitMQ/MinIO/Keycloak.
func testDeps(t *testing.T) *Dependencies {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definido — pulando teste de roteamento")
	}
	// O mesmo gancho da produção: toda conexão leva o cliente da requisição.
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	tenancy.PrepararPool(poolCfg)
	// A preparação grava direto no banco, sem cliente: modo sistema. As
	// requisições passam pelo middleware e levam o cliente.
	tenancytest.SistemaSemCliente(poolCfg)
	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	cfg := &config.Config{
		App:         config.AppConfig{Env: "test", Name: "projeto-nova-test"},
		LocalAuth:   config.LocalAuthConfig{Enabled: true, PrivateKeyPEM: pemKey, TokenTTL: time.Hour},
		MinIO:       config.MinIOConfig{Bucket: "nova-test"},
		Upload:      config.UploadConfig{MaxFileBytes: 10 << 20, URLExpiry: time.Minute},
		Signum:      config.SignumConfig{ChallengeTTL: time.Minute},
		Egress:      config.EgressConfig{Timeout: time.Second, MaxAttempts: 3, BatchSize: 10, PollInterval: time.Second},
		Security:    config.SecurityConfig{ConfigEncryptionKey: "MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA=", EventosToken: tokenEventosTeste},
		FrontendURL: "http://localhost:3000",
		MaxPageSize: 100,
	}
	signer, err := auth.NewLocalSigner(cfg.LocalAuth)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := auth.NewVerifier(context.Background(), cfg.Keycloak, signer)
	if err != nil {
		t.Fatal(err)
	}
	cipher, _ := secretcrypto.NewFromBase64Key(cfg.Security.ConfigEncryptionKey)

	d := &Dependencies{
		Config: cfg, Logger: logger, DB: pool, Redis: rdb, Verifier: verifier, LocalSigner: signer,
		IAM: iam.NewResolver(pool, rdb, logger), Outbox: outbox.NewWriter("nova.test"), OutboxStats: outbox.NewStats(pool),
		Storage: storagetest.New(), Hub: ws.NewHub(logger, rdb), Tickets: ws.NewTicketStore(rdb, ws.TicketTTL), Cipher: cipher,
		Idempotency: idempotency.NewPostgresStore(pool), KeycloakCfg: keycloakconfig.NewPostgresStore(pool, cipher),
		Branding: branding.NewStore(pool), Tabelas: tabelas.NewStore(pool), Fluxo: fluxo.NewStore(pool), Importador: importador.NewStore(pool), Relatorios: relatorios.NewEngine(pool), Documentos: documentos.NewStore(pool), LGPD: lgpd.NewService(pool, logger, nil),
		RateLimiters: &RateLimiters{
			APIGlobal: ratelimit.NewRedisLimiter(rdb, 60, 5000, "api"), Login: ratelimit.NewRedisLimiter(rdb, 60, 100, "login"),
			WSTicket: ratelimit.NewRedisLimiter(rdb, 5, 5, "ws"), Public: ratelimit.NewRedisLimiter(rdb, 60, 1000, "public"),
			Contact: ratelimit.NewRedisLimiter(rdb, 60, 100, "contact"),
			Lockout: ratelimit.NewLockout(rdb, 5, time.Minute, time.Hour),
		},
	}
	d.Clientes = tenancy.NovoResolver(pool, logger)
	registrarExecutoresImportador(d.Importador)
	registrarRelatoriosOperacionais(d.Relatorios, pool)
	if err := d.Clientes.Carregar(context.Background()); err != nil {
		t.Fatal(err)
	}
	d.Notificacoes = notificacoes.NewService(pool, d.Hub, logger)
	d.Canais = canais.NovoServico(canais.NewPostgresStore(pool, cipher), canais.Email{}).WithAPIPublica("http://api.test")
	d.Kernel = kernel.New(kernel.NewPostgresStore(pool, logger), logger)
	ligarRelatoriosAoKernel(d.Relatorios, d.Kernel)
	registerPlugins(d)
	if err := d.Kernel.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := pluginsOnInTests(context.Background(), d.Kernel); err != nil {
		t.Fatal(err)
	}
	d.Transparency = transparency.NewService(pool, logger, d.moduleInfo)
	registrarRelatoriosPlataforma(d.Relatorios, pool)
	wireWebSocket(d)
	return d
}

func TestRouterMountsEveryPluginAndEnforcesAuthAndGuard(t *testing.T) {
	d := testDeps(t)
	router := NewRouter(d)

	// 1) A tabela de rotas monta sem conflito e contém a superfície dos plugins.
	routes := map[string]bool{}
	_ = chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	})
	for _, want := range []string{
		"GET /api/v1/me", "GET /api/v1/iam/org-tree", "GET /api/v1/audit/verify", "PATCH /api/v1/admin/modules/{key}",
		"GET /api/v1/mercurio/rooms", "GET /api/v1/egress/targets", "GET /api/v1/blog/posts", "GET /api/v1/catalog/services",
		"POST /api/v1/contact/messages", "GET /api/v1/directory/people", "GET /api/v1/calendar/events", "GET /api/v1/files/browse",
		"GET /api/v1/wiki/tree", "GET /api/v1/search", "POST /api/v1/signum/envelopes/{id}/sign", "GET /api/v1/signum/verify/{id}",
		"POST /api/v1/tramite/processos", "POST /api/v1/auth/login", "GET /api/v1/system/public-modules", "GET /api/v1/branding",
	} {
		if !routes[want] {
			t.Errorf("rota ausente: %s", want)
		}
	}

	// 2) Conta local com senha Argon2id -> login -> token RS256.
	username := "rt_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	hash, _ := passwords.Hash("Senha-Forte-123")
	if _, err := d.DB.Exec(context.Background(), `INSERT INTO users (username, email, password_hash, roles) VALUES ($1, $1 || '@nova.test', $2, '{nova-admin}')`,
		username, hash); err != nil {
		t.Fatal(err)
	}
	do := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	rec := do(http.MethodPost, "/api/v1/auth/login", "", `{"username":"`+username+`","password":"Senha-Forte-123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login local: %d %s", rec.Code, rec.Body.String())
	}
	var login struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &login)
	token := login.Data.AccessToken

	// 3) Headers de segurança da skill em toda resposta.
	if got := rec.Header().Get("Strict-Transport-Security"); !strings.Contains(got, "preload") {
		t.Errorf("HSTS sem preload: %q", got)
	}

	// 4) Autenticação obrigatória e IAM resolvendo o admin.
	if rec := do(http.MethodGet, "/api/v1/notificacoes", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem token deveria ser 401, veio %d", rec.Code)
	}
	if rec := do(http.MethodGet, "/api/v1/me", token, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"*"`) {
		t.Fatalf("/me deveria trazer a permissão curinga do nova-admin: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/api/v1/blog/posts", token, ""); rec.Code != http.StatusOK {
		t.Fatalf("blog ativo deveria responder 200, veio %d %s", rec.Code, rec.Body.String())
	}

	// 5) Desativação em runtime: 404 MODULE_DISABLED na hora, sem restart.
	if rec := do(http.MethodPatch, "/api/v1/admin/modules/blog", token, `{"enabled":false}`); rec.Code != http.StatusOK {
		t.Fatalf("desativar blog: %d %s", rec.Code, rec.Body.String())
	}
	t.Cleanup(func() { _ = d.Kernel.SetEnabled(context.Background(), "blog", true, "test") })
	rec = do(http.MethodGet, "/api/v1/blog/posts", token, "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "MODULE_DISABLED") {
		t.Fatalf("blog desativado deveria responder 404 MODULE_DISABLED, veio %d %s", rec.Code, rec.Body.String())
	}
	// Núcleo não desativa.
	if rec := do(http.MethodPatch, "/api/v1/admin/modules/audit", token, `{"enabled":false}`); rec.Code != http.StatusConflict {
		t.Fatalf("desativar o núcleo deveria dar 409, veio %d", rec.Code)
	}
	// Dependência: Signum não desativa com Trâmite ativo.
	if rec := do(http.MethodPatch, "/api/v1/admin/modules/signum", token, `{"enabled":false}`); rec.Code != http.StatusConflict {
		t.Fatalf("desativar dependência de módulo ativo deveria dar 409, veio %d", rec.Code)
	}

	// 6) Rota pública anônima.
	if rec := do(http.MethodGet, "/api/v1/system/public-modules", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("public-modules: %d", rec.Code)
	}
	if rec := do(http.MethodGet, "/api/v1/catalog/services", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("catálogo público: %d %s", rec.Code, rec.Body.String())
	}

	// 7) Autorização por escopo: usuário sem perfil não acessa a auditoria.
	plain := "rt_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := d.DB.Exec(context.Background(), `INSERT INTO users (username, email, password_hash, roles) VALUES ($1, $1 || '@nova.test', $2, '{nova-user}')`,
		plain, hash); err != nil {
		t.Fatal(err)
	}
	rec = do(http.MethodPost, "/api/v1/auth/login", "", `{"username":"`+plain+`","password":"Senha-Forte-123"}`)
	_ = json.Unmarshal(rec.Body.Bytes(), &login)
	if rec := do(http.MethodGet, "/api/v1/audit/logs", login.Data.AccessToken, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("sem audit:read deveria ser 403, veio %d", rec.Code)
	}

	// 8) Idempotência (X-Idempotency-Key): a mesma mutação não executa duas vezes.
	if rec := do(http.MethodPatch, "/api/v1/admin/modules/blog", token, `{"enabled":true}`); rec.Code != http.StatusOK {
		t.Fatalf("reativar blog: %d", rec.Code)
	}
	body := `{"title":"Idempotente ` + uuid.NewString()[:6] + `","kind":"noticia"}`
	req := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/blog/posts", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-Idempotency-Key", uuid.NewString()[:0]+"chave-"+username)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	first, second := req(), req()
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated || first.Body.String() != second.Body.String() {
		t.Fatalf("replay idempotente esperado: %d / %d", first.Code, second.Code)
	}
}
