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
	if InstalacaoDeUmCliente(ctx) || !InstalacaoDeUmCliente(ComInstalacaoDeUmCliente(ctx, true)) {
		t.Fatal("instalação de um cliente só quando marcada")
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

func TestComClienteDoTexto(t *testing.T) {
	bg := context.Background()
	if ctx, err := ComClienteDoTexto(bg, ""); err != nil || !Sistema(ctx) {
		t.Fatal("vazio roda em modo sistema")
	}
	c := uuid.New()
	ctx, err := ComClienteDoTexto(bg, c.String())
	if got, ok := Cliente(ctx); err != nil || !ok || got != c {
		t.Fatalf("com o cliente: %v %v", got, err)
	}
	for _, ruim := range []string{"x", uuid.Nil.String()} {
		if _, err := ComClienteDoTexto(bg, ruim); err == nil {
			t.Errorf("%q deveria ser recusado", ruim)
		}
	}
}
