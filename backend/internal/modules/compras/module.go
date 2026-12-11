// Package compras é o plug-in de Compras, Licitações e Contratos da Fase 5 (ADR 099):
// perfis Lei 14.133, Lei 13.303 e privado, requisições com segregação de aprovação,
// cotações, ordens de fornecimento numeradas e medições com teto de saldo.
package compras

import (
	"github.com/yurythx/scap/internal/modules/compras/application"
	"github.com/yurythx/scap/internal/modules/compras/infrastructure"
	"github.com/yurythx/scap/internal/modules/compras/transport"
	"github.com/yurythx/scap/internal/platform/fluxo"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "compras"

type Module struct {
	deps     modkit.Deps
	service  *application.Service
	handlers *transport.Handlers
}

func New(deps modkit.Deps) *Module {
	svc := application.NewService(deps.Pool, infrastructure.NewRepository(), deps.Outbox).
		WithFluxo(fluxo.NewStore(deps.Pool))
	return &Module{deps: deps, service: svc, handlers: transport.NewHandlers(svc, deps.Logger)}
}

func (m *Module) Manifest() kernel.Manifest {
	return kernel.Manifest{
		Key:            Key,
		Name:           "Compras e Licitações",
		Description:    "Requisições (Lei 14.133, Lei 13.303 e privado), cotações, ordens de fornecimento e medições.",
		DefaultEnabled: false,
		Icon:           "shopping-cart",
		Route:          "/compras",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar requisições, cotações, ordens e medições"},
			{Key: string(transport.PermManage), Description: "Criar requisições, registrar cotações, emitir ordens e medições"},
			{Key: string(transport.PermAprovar), Description: "Aprovar, recusar ou cancelar requisições de compra"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}
