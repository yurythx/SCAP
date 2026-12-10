// Package folha é o plug-in de Folha de Pagamento e eSocial da Fase 3
// (ADR 092, ADR 099): rubricas parametrizáveis, competências por entidade,
// motor de cálculo (INSS/RPPS, IRRF e FGTS), contracheques e eventos periódicos
// do eSocial (S-1200, S-1202, S-1210 e S-1299).
package folha

import (
	"github.com/yurythx/scap/internal/modules/folha/application"
	"github.com/yurythx/scap/internal/modules/folha/infrastructure"
	"github.com/yurythx/scap/internal/modules/folha/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

const Key = "folha"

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
		Name:           "Folha de Pagamento e eSocial",
		Description:    "Rubricas parametrizáveis, cálculo progressivo de INSS/RPPS, IRRF e FGTS, contracheques e eventos periódicos do eSocial.",
		DefaultEnabled: false,
		DependsOn:      []string{"rh"},
		Icon:           "banknote",
		Route:          "/folha",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar rubricas, competências, contracheques e eventos eSocial"},
			{Key: string(transport.PermManage), Description: "Cadastrar rubricas, abrir e calcular competências e lançar eventos manuais"},
			{Key: string(transport.PermFechar), Description: "Fechar competência de folha e gerar eventos periódicos do eSocial"},
		},
	}
}

func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}
