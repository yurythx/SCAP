// Package frota é o plug-in de Gestão de Frota e Maquinário Pesado da Fase 4 (ADR 099):
// veículos/máquinas com hodômetro e horímetro, motoristas (CNH) e abastecimentos.
package frota

import (
	"github.com/yurythx/scap/internal/modules/frota/application"
	"github.com/yurythx/scap/internal/modules/frota/infrastructure"
	"github.com/yurythx/scap/internal/modules/frota/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "frota"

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
		Name:           "Frota e Maquinário",
		Description:    "Veículos, máquinas pesadas (hodômetro e horímetro), motoristas e abastecimentos.",
		DefaultEnabled: false,
		Icon:           "truck",
		Route:          "/frota",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar veículos, motoristas e abastecimentos"},
			{Key: string(transport.PermManage), Description: "Cadastrar veículos, motoristas e registrar abastecimentos"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}
