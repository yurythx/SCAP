// Package tenancy é o multicliente da plataforma (ADR 089 e ADR 093): o
// cliente da requisição no contexto, a variável de conexão que as
// políticas de RLS leem, a escolha do banco do cliente (pool ou silo) e a
// resolução do cliente pelo host, com o mapa do schema controle em cache.
package tenancy

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type ctxKey int

const (
	clienteKey ctxKey = iota
	sistemaKey
	emissorKey
	unicoKey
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

// ComInstalacaoDeUmCliente marca a requisição de uma instalação com um
// cliente só (o middleware põe; ver Destino.Unico).
func ComInstalacaoDeUmCliente(ctx context.Context, unico bool) context.Context {
	return context.WithValue(ctx, unicoKey, unico)
}

// InstalacaoDeUmCliente informa se a requisição é de uma instalação com um
// cliente só: nela, o administrador do cliente opera a plataforma.
func InstalacaoDeUmCliente(ctx context.Context) bool {
	u, _ := ctx.Value(unicoKey).(bool)
	return u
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

// ComClienteDoTexto põe no contexto o cliente informado num comando de
// administração (-cliente <uuid>). Vazio roda em modo sistema: com um
// cliente só, o que se grava cai nele (o default da coluna); com vários,
// a gravação falha e o operador precisa dizer o cliente.
func ComClienteDoTexto(ctx context.Context, texto string) (context.Context, error) {
	if texto == "" {
		return ComoSistema(ctx), nil
	}
	c, err := uuid.Parse(texto)
	if err != nil || c == uuid.Nil {
		return ctx, fmt.Errorf("-cliente precisa ser o id (uuid) do cliente: %q", texto)
	}
	return ComCliente(ctx, c), nil
}
