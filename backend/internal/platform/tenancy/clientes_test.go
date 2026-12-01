package tenancy

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Provisionar, listar, exportar e apagar um cliente (ADR 093).
func TestCicloDeVidaDoCliente(t *testing.T) {
	_, pool := resolverDeTeste(t)
	ctx := context.Background()
	const nome = "Prefeitura do teste de provisionamento"

	if _, err := Provisionar(ctx, pool, "  ", nil, ""); err == nil {
		t.Fatal("sem nome não se provisiona")
	}
	id, err := Provisionar(ctx, pool, nome, []string{"Prov.SCAP.test", "prov.scap.test"}, "https://sso.prov/realms/p")
	if err != nil {
		t.Fatal(err)
	}
	apagado := false
	t.Cleanup(func() {
		if !apagado {
			_, _ = ApagarCliente(context.Background(), pool, id, nome)
		}
	})

	if err := AdicionarDominio(ctx, pool, id, " Outro.Prov.SCAP.test "); err != nil {
		t.Fatal(err)
	}
	if err := AdicionarDominio(ctx, pool, id, "outro.prov.scap.test"); err == nil {
		t.Fatal("domínio repetido")
	}
	lista, err := ListarClientes(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(lista, func(c ClienteCadastrado) bool { return c.ID == id })
	if i < 0 || lista[i].Nome != nome || !slices.Equal(lista[i].Hosts, []string{"outro.prov.scap.test", "prov.scap.test"}) ||
		lista[i].EmissorSSO != "https://sso.prov/realms/p" || !lista[i].Ativo || i == 0 {
		t.Fatalf("o cliente novo na lista, depois do primeiro: %+v", lista)
	}
	var perfis int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM perfis WHERE cliente_id = $1`, id).Scan(&perfis); err != nil || perfis == 0 {
		t.Fatalf("os perfis de sistema copiados: %d %v", perfis, err)
	}
	if _, err := pool.Exec(ComCliente(ctx, id), `INSERT INTO calendar_rooms (name) VALUES ('sala do provisionamento')`); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "export")
	n, err := ExportarCliente(ctx, pool, id, dir)
	if err != nil || n < 3 {
		t.Fatalf("exportação: %d tabelas, %v", n, err)
	}
	salas, err := os.ReadFile(filepath.Join(dir, "calendar_rooms.csv"))
	if err != nil || !strings.Contains(string(salas), "sala do provisionamento") || !strings.HasPrefix(string(salas), "id,") {
		t.Fatalf("CSV das salas com cabeçalho: %q %v", salas, err)
	}
	if ficha, err := os.ReadFile(filepath.Join(dir, "cliente.json")); err != nil || !strings.Contains(string(ficha), nome) {
		t.Fatalf("ficha do cliente: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "blog_posts.csv")); !os.IsNotExist(err) {
		t.Fatal("tabela sem linhas do cliente não gera arquivo")
	}

	if _, err := ApagarCliente(ctx, pool, id, "outro nome"); err == nil {
		t.Fatal("a confirmação errada não apaga")
	}
	linhas, err := ApagarCliente(ctx, pool, id, nome)
	if err != nil || linhas < 3 {
		t.Fatalf("apagado: %d %v", linhas, err)
	}
	apagado = true
	if lista, _ := ListarClientes(ctx, pool); slices.ContainsFunc(lista, func(c ClienteCadastrado) bool { return c.ID == id }) {
		t.Fatal("o cliente apagado sai da lista")
	}
}

func TestExportarClienteFalhas(t *testing.T) {
	_, pool := resolverDeTeste(t)
	ctx := context.Background()
	lista, err := ListarClientes(ctx, pool)
	if err != nil || len(lista) == 0 {
		t.Fatal(err)
	}
	principal := lista[0].ID

	if _, err := ExportarCliente(ctx, pool, uuid.New(), t.TempDir()); err == nil {
		t.Fatal("cliente inexistente")
	}
	// A pasta não pode ser criada (o caminho passa por um arquivo).
	arquivo := filepath.Join(t.TempDir(), "arquivo")
	_ = os.WriteFile(arquivo, nil, 0o600)
	if _, err := ExportarCliente(ctx, pool, principal, filepath.Join(arquivo, "sub")); err == nil {
		t.Fatal("pasta impossível")
	}
	// cliente.json não pode ser gravado (é uma pasta).
	dir := t.TempDir()
	_ = os.Mkdir(filepath.Join(dir, "cliente.json"), 0o700)
	if _, err := ExportarCliente(ctx, pool, principal, dir); err == nil {
		t.Fatal("ficha impossível")
	}
	// O CSV de uma tabela não pode ser gravado (é uma pasta).
	dir = t.TempDir()
	_ = os.Mkdir(filepath.Join(dir, "perfis.csv"), 0o700)
	if _, err := ExportarCliente(ctx, pool, principal, dir); err == nil || !strings.Contains(err.Error(), "perfis") {
		t.Fatalf("CSV impossível: %v", err)
	}

	// A lista de tabelas falha no meio.
	original := sqlTabelasComCliente
	sqlTabelasComCliente = "SELECT nao_existe"
	_, err = ExportarCliente(ctx, pool, principal, t.TempDir())
	sqlTabelasComCliente = original
	if err == nil {
		t.Fatal("lista de tabelas com erro")
	}
	// A cópia de uma tabela falha.
	if err := pool.AcquireFunc(ctx, func(c *pgxpool.Conn) error {
		_, err := copiarTabela(ctx, c, "tabela_que_nao_existe", principal, filepath.Join(t.TempDir(), "x.csv"))
		return err
	}); err == nil {
		t.Fatal("cópia de tabela inexistente")
	}

	// Banco fora.
	fechado := poolComGanchoN(t, 1)
	fechado.Close()
	if _, err := ListarClientes(ctx, fechado); err == nil {
		t.Fatal("listar com o banco fora")
	}
	if _, err := ExportarCliente(ctx, fechado, principal, t.TempDir()); err == nil {
		t.Fatal("exportar com o banco fora")
	}
}
