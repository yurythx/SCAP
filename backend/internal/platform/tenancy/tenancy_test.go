package tenancy

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestContextoDoCliente(t *testing.T) {
	ctx := context.Background()
	if _, ok := Cliente(ctx); ok {
		t.Fatal("sem cliente")
	}
	if _, ok := Cliente(ComCliente(ctx, uuid.Nil)); ok {
		t.Fatal("o cliente nulo não é cliente")
	}
	c := uuid.New()
	if got, ok := Cliente(ComCliente(ctx, c)); !ok || got != c {
		t.Fatalf("cliente = %v %v", got, ok)
	}
	if Emissor(ctx) != "" || Emissor(ComEmissor(ctx, "https://sso/realms/a")) != "https://sso/realms/a" {
		t.Fatal("emissor do SSO no contexto")
	}
	if Sistema(ctx) || !Sistema(ComoSistema(ctx)) {
		t.Fatal("modo sistema só quando pedido")
	}
}

func TestNovoIDEhVersao7EOrdenado(t *testing.T) {
	a, b := NovoID(), NovoID()
	if a.Version() != 7 || b.Version() != 7 {
		t.Fatalf("versões %d %d", a.Version(), b.Version())
	}
	if a.String() >= b.String() {
		t.Fatalf("UUIDv7 em ordem de criação: %s >= %s", a, b)
	}
}

func TestBancoUnico(t *testing.T) {
	p := &pgxpool.Pool{}
	b := BancoUnico{Pool: p}
	if b.Write(context.Background()) != p || b.Read(context.Background()) != p {
		t.Fatal("o banco único serve leitura e escrita")
	}
}
