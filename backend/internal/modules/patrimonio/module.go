// Package patrimonio é o plug-in de Gestão Patrimonial da Fase 4 (ADR 099):
// tombamento (MCASP ou CPC), depreciação, reavaliação, transferências e baixa.
package patrimonio

import (
	"github.com/yurythx/scap/internal/modules/patrimonio/application"
	"github.com/yurythx/scap/internal/modules/patrimonio/infrastructure"
	"github.com/yurythx/scap/internal/modules/patrimonio/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "patrimonio"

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
		Name:           "Patrimônio",
		Description:    "Tombamento (MCASP e CPC), depreciação, transferências, inventário e baixa de bens.",
		DefaultEnabled: false,
		Icon:           "landmark",
		Route:          "/patrimonio",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar bens patrimoniais e movimentações"},
			{Key: string(transport.PermManage), Description: "Tombar, transferir, depreciar e baixar bens patrimoniais"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}
