// Package oficina é o plug-in opcional de Oficina Mecânica da Fase 4 (ADR 099):
// ordens de serviço preventivas/corretivas/lubrificação, apontamento de peças
// e mão de obra e controle de pneus. Nasce desligado e depende de frota e almoxarifado.
package oficina

import (
	"github.com/yurythx/scap/internal/modules/oficina/application"
	"github.com/yurythx/scap/internal/modules/oficina/infrastructure"
	"github.com/yurythx/scap/internal/modules/oficina/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "oficina"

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
		Name:           "Oficina Mecânica",
		Description:    "Ordens de serviço, apontamento de peças e mão de obra e controle de pneus.",
		DefaultEnabled: false,
		DependsOn:      []string{"frota", "almoxarifado"},
		Icon:           "wrench",
		Route:          "/oficina",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar ordens de serviço e pneus"},
			{Key: string(transport.PermManage), Description: "Abrir/concluir OS, apontar peças e gerenciar pneus"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}
