// Package financeiro é o plug-in de Financeiro, Tesouraria e Contabilidade da Fase 6
// (ADR 099): contas bancárias, plano de contas PCASP/CPC, contas a pagar/receber
// (consumindo compras.medicao.aprovada via Outbox) e lançamentos por partidas dobradas.
package financeiro

import (
	"github.com/yurythx/scap/internal/modules/financeiro/application"
	"github.com/yurythx/scap/internal/modules/financeiro/infrastructure"
	"github.com/yurythx/scap/internal/modules/financeiro/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/messaging"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "financeiro"

// QueueCompras recebe eventos de medições aprovadas em compras para gerar títulos a pagar.
var QueueCompras = messaging.QueueSpec{
	Name:        "nova.financeiro.compras",
	DLQName:     "nova.financeiro.compras.dlq",
	RoutingKeys: []string{"compras.medicao.aprovada"},
}

// QueueFolha recebe eventos de fechamento de competência da folha para gerar título a pagar.
var QueueFolha = messaging.QueueSpec{
	Name:        "nova.financeiro.folha",
	DLQName:     "nova.financeiro.folha.dlq",
	RoutingKeys: []string{"folha.competencia.fechada"},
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
		Name:           "Financeiro e Contabilidade",
		Description:    "Contas a pagar/receber, tesouraria, plano de contas (PCASP/CPC) e partidas dobradas.",
		DefaultEnabled: false,
		Icon:           "wallet",
		Route:          "/financeiro",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar contas, plano de contas, títulos e lançamentos"},
			{Key: string(transport.PermManage), Description: "Cadastrar contas, plano de contas, títulos e lançamentos"},
			{Key: string(transport.PermPagar), Description: "Efetuar baixas e pagamentos de títulos"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}

func (m *Module) Consumers() []kernel.Consumer {
	return []kernel.Consumer{
		{Queue: QueueCompras, Handler: m.service.HandleComprasMedicaoEvent},
		{Queue: QueueFolha, Handler: m.service.HandleFolhaFechadaEvent},
	}
}
