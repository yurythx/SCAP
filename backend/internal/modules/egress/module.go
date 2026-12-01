// Package egress é o plugin Egress: barramento de eventos assíncronos e
// webhooks de saída com proteção anti-SSRF (n8n, Zabbix, Grafana).
package egress

import (
	"github.com/yurythx/scap/internal/modules/egress/application"
	"github.com/yurythx/scap/internal/modules/egress/infrastructure"
	"github.com/yurythx/scap/internal/modules/egress/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/messaging"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/netguard"
)

// Key é a chave do módulo.
const Key = "egress"

// QueueDispatcher recebe TODO evento de domínio do barramento.
var QueueDispatcher = messaging.QueueSpec{
	Name:        "nova.egress.dispatcher",
	DLQName:     "nova.egress.dispatcher.dlq",
	RoutingKeys: []string{"#"},
}

// Module é o plugin.
type Module struct {
	svc      *application.Service
	handlers *transport.Handlers
}

// New constrói o módulo.
func New(deps modkit.Deps) *Module {
	cfg := deps.Config.Egress
	policy := netguard.Policy{AllowPrivate: cfg.AllowPrivateNetworks, AllowHTTP: cfg.AllowPrivateNetworks}
	svc := application.NewService(deps.Pool, infrastructure.NewRepository(), infrastructure.NewDeliverer(cfg.Timeout, policy),
		deps.Cipher, application.Config{MaxAttempts: cfg.MaxAttempts, BatchSize: cfg.BatchSize, PollInterval: cfg.PollInterval}, deps.Logger)
	return &Module{svc: svc, handlers: transport.NewHandlers(svc, deps.Logger, deps.Config.MaxPageSize)}
}

// Manifest implementa kernel.Plugin.
func (m *Module) Manifest() kernel.Manifest {
	return kernel.Manifest{
		Key:            Key,
		Name:           "Egress",
		Description:    "Webhooks de saída assinados, com proteção anti-SSRF.",
		DefaultEnabled: false,
		Icon:           "send",
		Route:          "/configuracao/egress",
		Permissions:    []kernel.PermissionInfo{{Key: "egress:manage", Description: "Gerenciar destinos de webhook e entregas"}},
	}
}

// RegisterRoutes implementa kernel.RouteProvider.
func (m *Module) RegisterRoutes(r kernel.Routes) { m.handlers.RegisterRoutes(r.Authed) }

// Consumers implementa kernel.ConsumerProvider.
func (m *Module) Consumers() []kernel.Consumer {
	return []kernel.Consumer{{Queue: QueueDispatcher, Handler: m.svc.Dispatch}}
}

// Workers implementa kernel.WorkerProvider.
func (m *Module) Workers() []kernel.Worker {
	// Os destinos e as entregas são da plataforma (eventos de todos os clientes).
	return []kernel.Worker{{Name: "delivery", Process: kernel.ProcessWorker, Run: m.svc.RunDeliveries, Plataforma: true}}
}
