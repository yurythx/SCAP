// Package tenancy é o multicliente da plataforma (ADR 089 e ADR 093): o
// cliente da requisição no contexto, a variável de conexão que as
// políticas de RLS leem, a escolha do banco do cliente (pool ou silo) e a
// resolução do cliente pelo host, com o mapa do schema controle em cache.
package tenancy

import (
	"context"

	"github.com/google/uuid"
)

type ctxKey int

const (
	clienteKey ctxKey = iota
	sistemaKey
	emissorKey
)

// ComCliente devolve um contexto da requisição de um cliente: as conexões
// pegas com ele enxergam só os dados desse cliente.
func ComCliente(ctx context.Context, cliente uuid.UUID) context.Context {
	return context.WithValue(ctx, clienteKey, cliente)
}

// Cliente devolve o cliente do contexto.
func Cliente(ctx context.Context) (uuid.UUID, bool) {
	c, ok := ctx.Value(clienteKey).(uuid.UUID)
	return c, ok && c != uuid.Nil
}

// ComEmissor guarda o emissor do SSO do cliente da requisição (o realm do
// Keycloak dele); vazio = o emissor da instalação.
func ComEmissor(ctx context.Context, emissor string) context.Context {
	return context.WithValue(ctx, emissorKey, emissor)
}

// Emissor devolve o emissor do SSO do cliente da requisição.
func Emissor(ctx context.Context) string {
	e, _ := ctx.Value(emissorKey).(string)
	return e
}

// ComoSistema marca o contexto de uma rotina da plataforma que atravessa
// clientes (relay do outbox, kernel, migrações, a ferramenta de exportar um
// cliente). É uma escolha explícita: a requisição comum nunca a recebe.
func ComoSistema(ctx context.Context) context.Context {
	return context.WithValue(ctx, sistemaKey, true)
}

// Sistema informa se o contexto é de uma rotina da plataforma.
func Sistema(ctx context.Context) bool {
	s, _ := ctx.Value(sistemaKey).(bool)
	return s
}

// NovoID gera a chave primária das tabelas novas: UUIDv7, ordenado pelo
// tempo, para o índice crescer em ordem (ADR 093). Só falha se o gerador
// de números aleatórios do sistema falhar, e então não há o que fazer.
func NovoID() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
