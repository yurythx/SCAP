package app

import (
	"context"
	"net/http"
	"time"

	"github.com/yurythx/scap/internal/platform/documentos"
	"github.com/yurythx/scap/internal/platform/fluxo"
	"github.com/yurythx/scap/internal/platform/importador"
	"github.com/yurythx/scap/internal/platform/parametros"
	"github.com/yurythx/scap/internal/platform/relatorios"
	"github.com/yurythx/scap/internal/platform/tabelas"

	"github.com/yurythx/scap/internal/platform/calendario"

	"github.com/go-chi/chi/v5"

	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/branding"
	"github.com/yurythx/scap/internal/platform/canais"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/httpserver"
	"github.com/yurythx/scap/internal/platform/iaconfig"
	"github.com/yurythx/scap/internal/platform/idempotency"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/keycloakconfig"
	"github.com/yurythx/scap/internal/platform/lgpd"
	"github.com/yurythx/scap/internal/platform/localauth"
	"github.com/yurythx/scap/internal/platform/notificacoes"
	"github.com/yurythx/scap/internal/platform/numeracao"
	"github.com/yurythx/scap/internal/platform/outbox"
	"github.com/yurythx/scap/internal/platform/redisx"
	"github.com/yurythx/scap/internal/platform/tenancy"
	"github.com/yurythx/scap/internal/platform/transparency"
	"github.com/yurythx/scap/internal/platform/ws"
)

// NewRouter monta o router HTTP da API: base de plataforma (request id,
// IP real, headers de segurança, CORS, métricas), readiness, WebSocket e
// a API versionada /api/v1 — rotas públicas e autenticadas do núcleo e,
// via Kernel, de cada plugin (protegidas pelo guard de ativação).
func NewRouter(d *Dependencies) chi.Router {
	r := httpserver.New(httpserver.Options{
		Logger:         d.Logger,
		AllowedOrigins: []string{d.Config.FrontendURL},
		// Abaixo do WriteTimeout (10s) do servidor: o handler recebe o
		// cancelamento antes de a conexão ser cortada.
		RequestTimeout: 9 * time.Second,
		MetricsToken:   d.Config.Security.MetricsToken,
		TrustedProxies: d.TrustedProxies,
	})

	readiness := httpserver.ReadyHandler([]httpserver.Check{
		// Rotina da plataforma: não conta como conexão sem cliente (ADR 093).
		{Name: "postgres", Fn: func(ctx context.Context) error { return database.Ping(d.DB)(tenancy.ComoSistema(ctx)) }},
		{Name: "redis", Fn: redisx.Ping(d.Redis)},
		{Name: "rabbitmq", Fn: d.Messaging.Ping},
		{Name: "minio", Fn: d.Storage.Ping},
	}, 3*time.Second)
	r.Get("/ready", readiness)
	r.Get("/readyz", readiness)

	// WebSocket autenticado por ticket de uso único (Redis).
	r.Get("/ws", ws.UpgradeHandler(d.Hub, d.Tickets, d.Config.FrontendURL, d.Logger))

	// Documentação OpenAPI (Swagger UI vendorado, sem CDN).
	r.Get("/openapi.json", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "docs/openapi.json") })
	r.Handle("/docs/assets/*", http.StripPrefix("/docs/assets/", http.FileServer(http.Dir("docs/swagger-ui"))))
	r.Get("/docs", swaggerUI)

	localAuth := localauth.NewHandlers(localauth.NewPostgresStore(d.DB), d.LocalSigner, audit.NewWriter(d.DB),
		d.RateLimiters.Lockout, d.RateLimiters.Login, d.Logger)
	kernelHandlers := kernel.NewHandlers(d.Kernel, d.Logger)
	brandingHandlers := branding.NewHandlers(d.Branding, d.Logger)
	numeracaoHandlers := numeracao.NewHandlers(d.Numeracao, d.Logger)
	calendarioHandlers := calendario.NewHandlers(d.Calendario, d.Logger)
	parametrosHandlers := parametros.NewHandlers(d.Parametros, d.Logger)
	tabelasHandlers := tabelas.NewHandlers(d.Tabelas, d.Logger)
	fluxoHandlers := fluxo.NewHandlers(d.Fluxo, d.Logger)
	importadorHandlers := importador.NewHandlers(d.Importador, d.Logger)
	relatoriosHandlers := relatorios.NewHandlers(d.Relatorios, d.Logger)
	documentosHandlers := documentos.NewHandlers(d.Documentos, d.Logger)
	keycloakHandlers := keycloakconfig.NewHandlers(d.KeycloakCfg, d.Verifier, d.Config.Keycloak, audit.NewWriter(d.DB), d.Logger)
	ia := d.Config.IA
	iaHandlers := iaconfig.NewHandlers(iaconfig.NewPostgresStore(d.DB, d.Cipher), iaconfig.NovoCliente(),
		iaconfig.ConexaoDoAmbiente(ia.Endpoint, ia.APIKey, ia.Modelo, int(ia.Timeout.Seconds())),
		audit.NewWriter(d.DB), d.Logger)
	outboxStats := outbox.NewStatsHandlers(d.OutboxStats, d.Logger)
	canaisHandlers := canais.NewHandlers(d.Canais, audit.NewWriter(d.DB), d.Logger)

	r.Route("/api/v1", func(api chi.Router) {
		// IP real + user agent no context: toda auditoria gravada pelos
		// casos de uso (audit.Meta) carrega a proveniência completa.
		api.Use(audit.CaptureOrigin)
		// O cliente da requisição, pelo host (ADR 093): toda conexão pega
		// daqui em diante carrega o cliente para o RLS.
		api.Use(tenancy.Middleware(d.Clientes, d.Logger))

		// ---------------- grupo PÚBLICO (visitante anônimo) ----------------
		api.Group(func(pub chi.Router) {
			pub.Use(httpserver.RateLimit(d.Logger, d.RateLimiters.Public, httpserver.ClientIPKey))
			kernelHandlers.RegisterAnonymousRoutes(pub)
			brandingHandlers.RegisterPublicRoutes(pub)
			documentosHandlers.RegisterPublicRoutes(pub)
			// O limiter do grupo já cobre estas rotas (evita contar duas vezes).
			lgpd.RegisterPublicRoutes(pub, d.LGPD, unlimited{})
			transparency.RegisterRoutes(pub, d.Transparency, unlimited{})
		})
		// Login local fora do limiter público: tem o próprio (adaptativo).
		localauth.RegisterRoutes(api, localAuth, d.Logger, d.RateLimiters.Login)

		// Webhook do WhatsApp (ADR 078): quem chama é o provedor, sem sessão;
		// o token secreto do endereço (e, na Meta, a assinatura) protege.
		canais.RegisterWebhookRoutes(api, canaisHandlers)

		// ---------------- grupo AUTENTICADO ----------------
		api.Group(func(authed chi.Router) {
			authed.Use(auth.RequireAuthentication(d.Verifier, d.IAM.Enrich, d.Logger, d.Credencial))
			authed.Use(httpserver.RateLimit(d.Logger, d.RateLimiters.APIGlobal, identityRateLimitKey))
			authed.Use(idempotency.Middleware(d.Idempotency, d.Logger))

			authed.With(httpserver.RateLimit(d.Logger, d.RateLimiters.WSTicket, identityRateLimitKey)).
				Post("/ws/ticket", ws.TicketHandler(d.Tickets, d.Logger))
			localauth.RegisterAuthedRoutes(authed, localAuth)
			kernelHandlers.RegisterRoutes(authed)
			brandingHandlers.RegisterAdminRoutes(authed)
			numeracaoHandlers.RegisterRoutes(authed)
			calendarioHandlers.RegisterRoutes(authed)
			parametrosHandlers.RegisterRoutes(authed)
			tabelasHandlers.RegisterRoutes(authed)
			fluxoHandlers.RegisterRoutes(authed)
			importadorHandlers.RegisterRoutes(authed)
			relatoriosHandlers.RegisterRoutes(authed)
			documentosHandlers.RegisterRoutes(authed)
			keycloakconfig.RegisterRoutes(authed, keycloakHandlers, d.Logger)
			iaconfig.RegisterRoutes(authed, iaHandlers, d.Logger)
			canais.RegisterRoutes(authed, canaisHandlers, d.Logger)
			notificacoes.RegisterRoutes(authed, notificacoes.NewHandlers(d.Notificacoes, d.Logger))
			outbox.RegisterStatsRoutes(authed, outboxStats, d.Logger)
			d.LGPD.RegisterRoutes(authed)
			d.LGPD.RegisterDSRRoutes(authed)

			// Plugins: cada um recebe um ponto de montagem público e um
			// autenticado, ambos atrás do guard de ativação do Kernel.
			api.Group(func(pluginPublic chi.Router) {
				// Rota pública que mostra mais a quem está logado: o Blog
				// entrega ao servidor os posts do público-alvo da secretaria
				// dele (ADR 014), que o anônimo não vê.
				pluginPublic.Use(auth.OptionalAuthentication(d.Verifier, d.IAM.Enrich))
				d.Kernel.MountRoutes(pluginPublic, authed, d.Logger)
			})
		})
	})
	return r
}

// unlimited é um Limiter que nunca barra (rotas já limitadas pelo grupo).
type unlimited struct{}

func (unlimited) Allow(context.Context, string) (bool, error) { return true, nil }

// identityRateLimitKey limita por identidade autenticada (fallback: IP).
func identityRateLimitKey(r *http.Request) string {
	if identity, ok := auth.IdentityFromContext(r.Context()); ok && identity.Subject != "" {
		return "sub:" + identity.Subject
	}
	return "ip:" + httpserver.ClientIPKey(r)
}

func swaggerUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'")
	_, _ = w.Write([]byte(`<!DOCTYPE html>
<html lang="pt-BR">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>SCAP — API (OpenAPI 3)</title>
  <link rel="stylesheet" href="/docs/assets/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="/docs/assets/swagger-ui-bundle.js"></script>
  <script src="/docs/assets/swagger-initializer.js"></script>
</body>
</html>`))
}
