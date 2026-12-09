// Package pessoas é o cadastro único de pessoas (ADR 098, entrega 0.3): a
// pessoa física ou jurídica do órgão, com documento único, endereços e os
// papéis que os módulos lhe dão. É do núcleo (nunca se desliga): os outros
// módulos falam com ele pela porta Garantir, ligada em internal/app.
// Gerado a partir do blueprint (make new-module NAME=pessoas).
package pessoas

import (
	"github.com/yurythx/scap/internal/modules/pessoas/application"
	"github.com/yurythx/scap/internal/modules/pessoas/infrastructure"
	"github.com/yurythx/scap/internal/modules/pessoas/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

// Key é a chave do módulo no Kernel.
const Key = "pessoas"

// Module é o cadastro de pessoas.
type Module struct {
	deps     modkit.Deps
	service  *application.Service
	handlers *transport.Handlers
}

// New constrói o módulo.
func New(deps modkit.Deps) *Module {
	svc := application.NewService(deps.Pool, infrastructure.NewPostgresRepository(), deps.Outbox, deps.Logger)
	return &Module{deps: deps, service: svc, handlers: transport.NewHandlers(svc, deps.Logger)}
}

// Service é o caso de uso, para o adaptador da porta em internal/app.
func (m *Module) Service() *application.Service { return m.service }

// Manifest implementa kernel.Plugin.
func (m *Module) Manifest() kernel.Manifest {
	return kernel.Manifest{
		Key:         Key,
		Name:        "Pessoas",
		Description: "Cadastro único de pessoas físicas e jurídicas: documento, endereços e papéis (servidor, fornecedor, contribuinte, cidadão).",
		Core:        true,
		Icon:        "users",
		Route:       "/pessoas",
		Permissions: []kernel.PermissionInfo{
			{Key: string(transport.PermRead), Description: "Consultar o cadastro de pessoas (documento mascarado)"},
			{Key: string(transport.PermManage), Description: "Cadastrar e alterar pessoas (vê o documento inteiro)"},
		},
	}
}

// RegisterRoutes implementa kernel.RouteProvider.
func (m *Module) RegisterRoutes(r kernel.Routes) {
	transport.RegisterRoutes(r.Authed, m.handlers, m.deps.Logger)
}
