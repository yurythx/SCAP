// Package app conecta toda dependência de plataforma e registra os
// plugins no Kernel. É o ÚNICO lugar que conhece todos os módulos — nenhum
// plugin importa outro; as colaborações entre plugins (ex.: Trâmite ->
// Signum) passam por portas ligadas aqui.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/yurythx/scap/internal/platform/documentos"
	"github.com/yurythx/scap/internal/platform/fluxo"
	"github.com/yurythx/scap/internal/platform/importador"
	"github.com/yurythx/scap/internal/platform/parametros"
	"github.com/yurythx/scap/internal/platform/relatorios"
	"github.com/yurythx/scap/internal/platform/tabelas"

	"github.com/yurythx/scap/internal/platform/calendario"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/yurythx/scap/internal/domain/events"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/branding"
	"github.com/yurythx/scap/internal/platform/canais"
	"github.com/yurythx/scap/internal/platform/config"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/httpserver"
	"github.com/yurythx/scap/internal/platform/iam"
	"github.com/yurythx/scap/internal/platform/idempotency"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/keycloakconfig"
	"github.com/yurythx/scap/internal/platform/lgpd"
	"github.com/yurythx/scap/internal/platform/logging"
	"github.com/yurythx/scap/internal/platform/messaging"
	"github.com/yurythx/scap/internal/platform/metrics"
	"github.com/yurythx/scap/internal/platform/notificacoes"
	"github.com/yurythx/scap/internal/platform/numeracao"
	"github.com/yurythx/scap/internal/platform/outbox"
	"github.com/yurythx/scap/internal/platform/ratelimit"
	"github.com/yurythx/scap/internal/platform/redisx"
	"github.com/yurythx/scap/internal/platform/search"
	"github.com/yurythx/scap/internal/platform/searchindex"
	"github.com/yurythx/scap/internal/platform/secretcrypto"
	"github.com/yurythx/scap/internal/platform/storage"
	"github.com/yurythx/scap/internal/platform/telemetry"
	"github.com/yurythx/scap/internal/platform/tenancy"
	"github.com/yurythx/scap/internal/platform/transparency"
	"github.com/yurythx/scap/internal/platform/typesense"
	"github.com/yurythx/scap/internal/platform/ws"
)

// OutboxSource identifica este backend no campo Source de todo evento.
const OutboxSource = "projeto-nova.platform"

// RateLimiters agrupa os limitadores distribuídos (Redis).
type RateLimiters struct {
	APIGlobal *ratelimit.RedisLimiter // grupo autenticado, por identidade
	Login     *ratelimit.RedisLimiter // login local, por IP (adaptativo)
	WSTicket  *ratelimit.RedisLimiter
	Public    *ratelimit.RedisLimiter // rotas anônimas, por IP
	Contact   *ratelimit.RedisLimiter // formulário de contato, por IP
	Lockout   *ratelimit.Lockout      // lockout progressivo de credenciais
}

// Dependencies guarda todo recurso de plataforma compartilhado.
type Dependencies struct {
	Config         *config.Config
	Logger         *slog.Logger
	DB             *pgxpool.Pool
	Redis          *redis.Client
	Verifier       *auth.Verifier
	LocalSigner    *auth.LocalSigner
	IAM            *iam.Resolver
	Messaging      *messaging.Connection
	Publisher      events.EventPublisher
	Outbox         *outbox.Writer
	OutboxStats    *outbox.Stats
	Storage        storage.Provider
	Hub            *ws.Hub
	Notificacoes   *notificacoes.Service
	Tickets        *ws.TicketStore
	Cipher         *secretcrypto.Cipher
	Canais         *canais.Servico
	RateLimiters   *RateLimiters
	Idempotency    idempotency.Store
	KeycloakCfg    keycloakconfig.Store
	Branding       *branding.Store
	Numeracao      *numeracao.Store
	Calendario     *calendario.Store
	Parametros     *parametros.Store
	Tabelas        *tabelas.Store
	Fluxo          *fluxo.Store
	Importador     *importador.Store
	Relatorios     *relatorios.Engine
	Documentos     *documentos.Store
	LGPD           *lgpd.Service
	Transparency   *transparency.Service
	SearchIndex    *searchindex.Engine // índice da Busca Global (ADR 031); nil sem TYPESENSE_URL
	TrustedProxies []*net.IPNet
	Kernel         *kernel.Kernel
	// Clientes resolve o cliente da requisição pelo host, com o mapa do
	// schema controle em cache (ADR 093).
	Clientes *tenancy.Resolver
	// Credencial reconhece o bearer da máquina (ativos:reportar). Nil
	// recusa esse token e o JWT segue valendo.
	Credencial auth.Credencial

	telemetryShutdown telemetry.Shutdown
	closers           []func()
}

// NewDependencies constrói e valida toda dependência de um processo
// ("api" ou "worker") e registra os plugins no Kernel. Falha rápido se
// qualquer dependência obrigatória (Postgres, Redis, RabbitMQ, discovery
// OIDC) estiver inalcançável.
func NewDependencies(ctx context.Context, component string) (*Dependencies, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("app: load config: %w", err)
	}
	return build(ctx, cfg, component)
}

// build monta as dependências a partir de uma configuração já carregada.
func build(ctx context.Context, cfg *config.Config, component string) (*Dependencies, error) {
	var err error
	serviceName := cfg.App.Name + "-" + component
	logger := logging.New(logging.Options{Level: cfg.App.LogLevel, Format: cfg.App.LogFormat, Service: serviceName, Environment: cfg.App.Env})

	d := &Dependencies{Config: cfg, Logger: logger}
	// A subida só lê dados da plataforma (configuração do SSO, estado dos
	// módulos, mapa dos clientes): roda em modo sistema (ADR 093).
	ctx = tenancy.ComoSistema(ctx)
	fail := func(step string, err error) (*Dependencies, error) {
		d.Close()
		return nil, fmt.Errorf("app: %s: %w", step, err)
	}

	d.telemetryShutdown = telemetry.Setup(ctx, serviceName, cfg.App.Env, cfg.OTELExporterOTLPURL, logger)
	if d.DB, err = database.New(ctx, cfg.Database, tenancy.PrepararPool, tenancy.ObservarSemCliente(avisoSemCliente(logger, time.Minute))); err != nil {
		return fail("connect database", err)
	}
	d.closers = append(d.closers, d.DB.Close)
	d.Clientes = tenancy.NovoResolver(d.DB, logger)
	if err := d.Clientes.Carregar(ctx); err != nil {
		return fail("carregar os clientes", err)
	}
	metrics.RegisterPostgresPoolMetrics(d.DB)

	if d.Redis, err = redisx.Connect(ctx, cfg.Redis.URL); err != nil {
		return fail("connect redis", err)
	}
	d.closers = append(d.closers, func() { _ = d.Redis.Close() })

	if d.LocalSigner, err = auth.NewLocalSigner(cfg.LocalAuth); err != nil {
		return fail("local auth signer", err)
	}
	if d.Verifier, err = auth.NewVerifier(ctx, cfg.Keycloak, d.LocalSigner); err != nil {
		return fail("OIDC verifier", err)
	}
	if d.Cipher, err = secretcrypto.NewFromBase64Key(cfg.Security.ConfigEncryptionKey); err != nil {
		return fail("config encryption cipher", err)
	}
	d.KeycloakCfg = keycloakconfig.NewPostgresStore(d.DB, d.Cipher)
	// A configuração do Keycloak salva pela tela de administração vale já
	// no boot (sem isso, um restart voltaria só às variáveis de ambiente).
	if saved, err := d.KeycloakCfg.Get(ctx); err != nil {
		logger.Error("app: falha ao ler configuração persistida do Keycloak — seguindo com o .env", slog.Any("error", err))
	} else if saved.Configured {
		rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		if err := d.Verifier.Reload(rctx, saved.ToKeycloakConfig()); err != nil {
			logger.Error("app: configuração persistida do Keycloak falhou no discovery — seguindo com o .env", slog.Any("error", err))
		}
		cancel()
	}

	if d.TrustedProxies, err = httpserver.ParseTrustedProxies(cfg.Security.TrustedProxies); err != nil {
		return fail("parse TRUSTED_PROXIES", err)
	}

	if d.Messaging, err = messaging.Connect(ctx, cfg.RabbitMQ.URL, logger); err != nil {
		return fail("connect rabbitmq", err)
	}
	d.closers = append(d.closers, func() { _ = d.Messaging.Close() })
	d.Publisher = messaging.NewPublisher(d.Messaging)

	minio, err := storage.NewMinioProviderWithPresign(cfg.MinIO.Endpoint, cfg.MinIO.PublicEndpoint,
		cfg.MinIO.AccessKey, cfg.MinIO.SecretKey, cfg.MinIO.UseSSL, cfg.MinIO.PublicUseSSL)
	if err != nil {
		return fail("connect minio", err)
	}
	if err := minio.EnsureBucket(ctx, cfg.MinIO.Bucket); err != nil {
		logger.Warn("app: não foi possível garantir o bucket do MinIO no boot", slog.Any("error", err))
	}
	d.Storage = minio

	d.Outbox = outbox.NewWriter(OutboxSource)
	d.OutboxStats = outbox.NewStats(d.DB)
	d.Hub = ws.NewHub(logger, d.Redis)
	d.Notificacoes = notificacoes.NewService(d.DB, d.Hub, logger)
	// O e-mail dos avisos sai pelo canal configurado na tela (ADR 078); o
	// SMTP do ambiente vale enquanto ninguém o configurou.
	d.Canais = canais.NovoServico(canais.NewPostgresStore(d.DB, d.Cipher), canais.Email{
		Host: cfg.Mail.Host, Porta: cfg.Mail.Port, Usuario: cfg.Mail.User, Senha: cfg.Mail.Password, Remetente: cfg.Mail.From,
	})
	d.Canais.WithAPIPublica(cfg.APIPublicURL)
	d.Notificacoes.WithCorreio(d.Canais, cfg.FrontendURL).WithWhatsApp(d.Canais)
	d.Tickets = ws.NewTicketStore(d.Redis, ws.TicketTTL)
	d.IAM = iam.NewResolver(d.DB, d.Redis, logger)
	d.Idempotency = idempotency.NewPostgresStore(d.DB)
	d.Branding = branding.NewStore(d.DB)
	d.Numeracao = numeracao.NewStore(d.DB)
	d.Calendario = calendario.NewStore(d.DB)
	d.Parametros = parametros.NewStore(d.DB)
	d.Tabelas = tabelas.NewStore(d.DB)
	d.Fluxo = fluxo.NewStore(d.DB)
	d.Importador = importador.NewStore(d.DB)
	registrarExecutoresImportador(d.Importador)
	d.Relatorios = relatorios.NewEngine(d.DB)
	registrarRelatoriosOperacionais(d.Relatorios, d.DB)
	registrarRelatoriosPlataforma(d.Relatorios, d.DB)
	d.Documentos = documentos.NewStore(d.DB)
	d.LGPD = lgpd.NewService(d.DB, logger, d.TrustedProxies)
	d.RateLimiters = &RateLimiters{
		APIGlobal: ratelimit.NewRedisLimiter(d.Redis, cfg.APIRateLimit.WindowSeconds, cfg.APIRateLimit.MaxRequests, "api_global"),
		Login:     ratelimit.NewRedisLimiter(d.Redis, cfg.LoginRateLimit.WindowSeconds, cfg.LoginRateLimit.MaxRequests, "login"),
		WSTicket:  ratelimit.NewRedisLimiter(d.Redis, 5, 5, "ws_ticket"),
		Public:    ratelimit.NewRedisLimiter(d.Redis, cfg.PublicRateLimit.WindowSeconds, cfg.PublicRateLimit.MaxRequests, "public"),
		Contact:   ratelimit.NewRedisLimiter(d.Redis, cfg.ContactRateLimit.WindowSeconds, cfg.ContactRateLimit.MaxRequests, "contact"),
		// Conta: 5 falhas liberadas; depois 1min, 2min, 4min... até 24h.
		// IP: teto bem mais alto, janela de 1h e bloqueio máximo de 1h —
		// atrás de NAT o IP é o prédio inteiro (ver Lockout.WithPolicy).
		Lockout: ratelimit.NewLockout(d.Redis, 5, time.Minute, 24*time.Hour).
			WithPolicy("ip:", ratelimit.LockoutPolicy{Threshold: cfg.LoginLockoutIPThreshold, Base: time.Minute, Max: time.Hour, Window: time.Hour}),
	}

	if ts := cfg.Typesense; ts.Enabled() {
		d.SearchIndex = searchindex.New(typesense.New(ts.URL, ts.APIKey, ts.Timeout), ts.Collection, ts.SyncInterval, logger,
			func() []search.Indexer { return searchindex.Indexers(d.Kernel.SearchProviders()) }, d.Clientes.Clientes)
	}

	// ---- Kernel: registro dos plugins, estado e topologia ----
	d.Kernel = kernel.New(kernel.NewPostgresStore(d.DB, logger), logger)
	// Cada worker de módulo roda uma vez por cliente ativo (ADR 093).
	d.Kernel.ComClientes(d.Clientes.Clientes)
	registerPlugins(d)
	ligarRelatoriosAoKernel(d.Relatorios, d.Kernel)
	if err := d.Kernel.Start(ctx); err != nil {
		return fail("kernel start", err)
	}
	if cfg.App.Env == "test" {
		if err := pluginsOnInTests(ctx, d.Kernel); err != nil {
			return fail("ligar plug-ins no teste", err)
		}
	}
	d.Transparency = transparency.NewService(d.DB, logger, d.moduleInfo)
	wireWebSocket(d)

	queues := append(messaging.PlatformQueues(), d.Kernel.Queues()...)
	if d.SearchIndex != nil {
		queues = append(queues, searchindex.Queue(d.indexedModules()))
	}
	if err := declareTopology(d.Messaging, queues); err != nil {
		return fail("declare rabbitmq topology", err)
	}
	return d, nil
}

// declareTopology declara exchanges e filas (núcleo + plugins) num canal
// próprio, fechado ao fim.
func declareTopology(conn *messaging.Connection, queues []messaging.QueueSpec) error {
	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	defer func() { _ = ch.Close() }()
	return messaging.DeclareTopology(ch, queues)
}

// indexedModules lista os plugins registrados (ativos ou não) que alimentam
// o índice da busca — os eventos deles disparam a recarga.
func (d *Dependencies) indexedModules() []string {
	var out []string
	for _, p := range d.Kernel.Plugins() {
		sp, ok := p.(kernel.SearchProvider)
		if ok && len(searchindex.Indexers(sp.SearchProviders())) > 0 {
			out = append(out, p.Manifest().Key)
		}
	}
	return out
}

func (d *Dependencies) moduleInfo() []transparency.ModuleInfo {
	out := []transparency.ModuleInfo{}
	for _, s := range d.Kernel.Status() {
		out = append(out, transparency.ModuleInfo{Key: s.Key, Name: s.Name, Description: s.Description, Enabled: s.Enabled})
	}
	return out
}

// wireWebSocket liga o Hub ao estado do Kernel: tópicos de um plugin só
// podem ser assinados enquanto ele está ativo, e desativá-lo derruba as
// assinaturas na hora (em todas as réplicas, via NOTIFY -> Reload).
func wireWebSocket(d *Dependencies) {
	d.Hub.SetModuleGate(d.Kernel.Enabled)
	for _, p := range d.Kernel.Plugins() {
		if wp, ok := p.(kernel.WSProvider); ok {
			d.Hub.RegisterModule(p.Manifest().Key, wp.WSAuthorizer(), wp.WSInbound())
		}
	}
	d.Kernel.OnChange(func(_ context.Context, key string, enabled bool) {
		if !enabled {
			d.Hub.DropModule(key)
		}
	})
}

// Close libera tudo que NewDependencies abriu (ordem inversa).
func (d *Dependencies) Close() {
	for i := len(d.closers) - 1; i >= 0; i-- {
		d.closers[i]()
	}
	d.closers = nil
	if d.telemetryShutdown != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = d.telemetryShutdown(ctx)
		d.telemetryShutdown = nil
	}
}
