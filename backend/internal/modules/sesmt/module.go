// Package sesmt é o plug-in de Saúde e Segurança do Trabalho da Fase 1 (ADR 099):
// ASO (S-2220), CAT (S-2210), agentes nocivos (S-2240) e prontuário de EPIs.
package sesmt

import (
	"github.com/yurythx/scap/internal/modules/sesmt/application"
	"github.com/yurythx/scap/internal/modules/sesmt/infrastructure"
	"github.com/yurythx/scap/internal/modules/sesmt/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/messaging"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "sesmt"

// QueueAlmoxarifado recebe eventos de entrega de EPI publicados pelo almoxarifado (ADR 099).
var QueueAlmoxarifado = messaging.QueueSpec{
	Name:        "nova.sesmt.almoxarifado",
	DLQName:     "nova.sesmt.almoxarifado.dlq",
	RoutingKeys: []string{"almoxarifado.epi.entregue"},
}

type Module struct {
	deps     modkit.Deps
	service  *application.Service
	handlers *transport.Handlers
}

func New(deps modkit.Deps) *Module {
	svc := application.NewService(deps.Pool, infrastructure.NewRepository(), deps.Outbox)
	return &Module{deps: deps, service: svc, handlers: transport.NewHandlers(svc, deps.Logger)}
}

func (m *Module) Manifest() kernel.Manifest {
	return kernel.Manifest{
		Key:            Key,
		Name:           "SESMT",
		Description:    "Saúde e segurança do trabalho: ASO, CAT, agentes nocivos (eSocial) e prontuário de EPIs.",
		DefaultEnabled: false,
		DependsOn:      []string{"rh"},
		Icon:           "shield",
		Route:          "/sesmt",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar ASOs, CATs, agentes nocivos e entregas de EPI"},
			{Key: string(transport.PermManage), Description: "Registrar ASOs, CATs, agentes nocivos e entregas de EPI"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}

func (m *Module) Consumers() []kernel.Consumer {
	return []kernel.Consumer{
		{Queue: QueueAlmoxarifado, Handler: m.service.HandleAlmoxarifadoEPIEvent},
	}
}
