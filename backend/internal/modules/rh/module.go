// Package rh é o plug-in de Gestão de Pessoas da Fase 1 (ADR 092, ADR 098,
// ADR 099): cargos, vínculos (RPPS/Estatutário e RGPS/CLT) e afastamentos.
// Nasce desligado (DefaultEnabled: false) e segue o padrão Microkernel.
package rh

import (
	"github.com/yurythx/scap/internal/modules/rh/application"
	"github.com/yurythx/scap/internal/modules/rh/infrastructure"
	"github.com/yurythx/scap/internal/modules/rh/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "rh"

type Module struct {
	deps     modkit.Deps
	service  *application.Service
	handlers *transport.Handlers
}

func New(deps modkit.Deps) *Module {
	svc := application.NewService(deps.Pool, infrastructure.NewRepository(), deps.Outbox)
	return &Module{deps: deps, service: svc, handlers: transport.NewHandlers(svc, deps.Logger)}
}

func (m *Module) ComPortarias(p application.PortariaEmitter) { m.service.ComPortarias(p) }

func (m *Module) Manifest() kernel.Manifest {
	return kernel.Manifest{
		Key:            Key,
		Name:           "Gestão de Pessoas (RH)",
		Description:    "Cadastro funcional (RPPS e RGPS/CLT), cargos, vínculos, férias e afastamentos.",
		DefaultEnabled: false,
		Icon:           "briefcase",
		Route:          "/rh",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar cargos, vínculos e afastamentos"},
			{Key: string(transport.PermManage), Description: "Cadastrar cargos, vínculos e decidir afastamentos"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}
