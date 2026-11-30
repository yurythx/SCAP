// Package mudancas é o plugin da gestão de mudanças: nada que está em
// operação muda sem registro de quem pediu, quem aprovou e como desfazer.
// Nasce desligado. Problemas, incidentes, ativos e produtos chegam por
// portas ligadas em internal/app.
package mudancas

import (
	"github.com/yurythx/scap/internal/modules/mudancas/application"
	"github.com/yurythx/scap/internal/modules/mudancas/domain"
	"github.com/yurythx/scap/internal/modules/mudancas/infrastructure"
	"github.com/yurythx/scap/internal/modules/mudancas/transport"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
)

// Key é a chave do módulo no Kernel.
const Key = "mudancas"

// Module é o plugin.
type Module struct {
	repo     domain.Repository
	svc      *application.Service
	handlers *transport.Handlers
}

// New constrói o módulo.
func New(deps modkit.Deps, portas domain.Portas, produtos domain.Produtos) *Module {
	repo := infrastructure.NewRepository()
	svc := application.NewService(deps.Pool, repo, deps.Outbox, portas, produtos)
	return &Module{repo: repo, svc: svc, handlers: transport.NewHandlers(svc, deps.Logger)}
}

// Repositorio é a porta usada por outros módulos (ex.: projetos) para
// conferir a mudança sem importar este módulo.
func (m *Module) Repositorio() domain.Repository { return m.repo }

// ComPassagens liga os caminhos acrescentados no quadro.
func (m *Module) ComPassagens(p application.Passagens) {
	if m != nil && m.svc != nil {
		m.svc.ComPassagens(p)
	}
}

// ComEfeitos liga a conclusão dos incidentes e problemas na mesma transação.
func (m *Module) ComEfeitos(e domain.Efeitos) {
	m.svc.ComEfeitos(e)
}

// Manifest implementa kernel.Plugin.
func (m *Module) Manifest() kernel.Manifest {
	return kernel.Manifest{
		Key:            Key,
		Name:           "Mudanças",
		Description:    "Alterações no que está em operação, com janela planejada, plano de reversão e aprovação registrada.",
		DefaultEnabled: false,
		Icon:           "git-pull-request",
		Route:          "/mudancas",
		Permissions: []kernel.PermissionInfo{
			{Key: "mudancas:manage", Description: "Registrar, conduzir e executar as mudanças da unidade"},
			{Key: "mudancas:aprovar", Description: "Aprovar ou rejeitar as mudanças da unidade (não as que pediu)"},
		},
	}
}

// RegisterRoutes implementa kernel.RouteProvider.
func (m *Module) RegisterRoutes(r kernel.Routes) {
	m.handlers.RegisterRoutes(r.Authed)
}
