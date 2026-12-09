// Package frequencia é o plug-in de Ponto Eletrônico e Frequência da Fase 1
// (Portaria 671): marcações, abonos e homologação mensal de espelhos.
package frequencia

import (
	"github.com/yurythx/scap/internal/modules/frequencia/application"
	"github.com/yurythx/scap/internal/modules/frequencia/infrastructure"
	"github.com/yurythx/scap/internal/modules/frequencia/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "frequencia"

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
		Name:           "Frequência e Ponto",
		Description:    "Registro de ponto (Portaria 671), abonos e homologação mensal de espelhos.",
		DefaultEnabled: false,
		DependsOn:      []string{"rh"},
		Icon:           "clock",
		Route:          "/frequencia",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar marcações, abonos e espelhos de ponto"},
			{Key: string(transport.PermManage), Description: "Registrar marcações, decidir abonos e homologar espelhos"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}
