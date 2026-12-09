package transport

import (
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/yurythx/scap/internal/platform/auth"
)

// RegisterRoutes monta as rotas do cadastro. Ler pede pessoas:read (com o
// documento mascarado); cadastrar e alterar, pessoas:manage (que também vê
// o documento inteiro).
func RegisterRoutes(r chi.Router, h *Handlers, logger *slog.Logger) {
	ler := auth.RequirePermission(logger, PermRead)
	gerir := auth.RequirePermission(logger, PermManage)
	r.Route("/pessoas", func(r chi.Router) {
		r.With(ler).Get("/", h.Buscar)
		r.With(ler).Get("/documento", h.Encontrar)
		r.With(ler).Get("/{id}", h.Obter)
		r.With(gerir).Post("/", h.Cadastrar)
		r.With(gerir).Put("/{id}", h.Alterar)
	})
}
