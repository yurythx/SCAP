// Package almoxarifado é o plug-in de Gestão de Estoque e EPIs da Fase 4 (ADR 099):
// catálogo de materiais, custo médio ponderado, entradas por NF-e e entrega de EPIs
// publicando eventos no outbox para consumo pelo SESMT.
package almoxarifado

import (
	"github.com/yurythx/scap/internal/modules/almoxarifado/application"
	"github.com/yurythx/scap/internal/modules/almoxarifado/infrastructure"
	"github.com/yurythx/scap/internal/modules/almoxarifado/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/messaging"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "almoxarifado"

// QueueOficina recebe eventos de peças aplicadas em OS da oficina (ADR 099).
var QueueOficina = messaging.QueueSpec{
	Name:        "nova.almoxarifado.oficina",
	DLQName:     "nova.almoxarifado.oficina.dlq",
	RoutingKeys: []string{"oficina.os.peca_aplicada"},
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
		Name:           "Almoxarifado e EPIs",
		Description:    "Controle de estoque, custo médio ponderado, entrada NF-e e entrega de EPIs com CA.",
		DefaultEnabled: false,
		Icon:           "package",
		Route:          "/almoxarifado",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar itens, saldos, movimentações e entregas de EPI"},
			{Key: string(transport.PermManage), Description: "Cadastrar itens, registrar movimentações e entregar EPIs"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}

func (m *Module) Consumers() []kernel.Consumer {
	return []kernel.Consumer{
		{Queue: QueueOficina, Handler: m.service.HandleOficinaPecaEvent},
	}
}
