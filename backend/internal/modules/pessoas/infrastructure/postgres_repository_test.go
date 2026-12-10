package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/pessoas/domain"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

// CPFDeTeste gera um CPF válido e novo a cada chamada (o banco de teste é
// compartilhado entre pacotes e execuções).
func CPFDeTeste() string {
	base := fmt.Sprintf("%09d", rand.IntN(999999999))
	d1 := dv(base, 10)
	d2 := dv(base+fmt.Sprint(d1), 11)
	return fmt.Sprintf("%s%d%d", base, d1, d2)
}

func dv(base string, peso int) int {
	soma := 0
	for i, c := range base {
		soma += int(c-'0') * (peso - i)
	}
	if r := soma % 11; r >= 2 {
		return 11 - r
	}
	return 0
}

func pessoa(t *testing.T, nome string) domain.Pessoa {
	t.Helper()
	p, err := domain.NovaPessoa(domain.Dados{Tipo: domain.TipoFisica, DocumentoTipo: domain.DocCPF, Documento: CPFDeTeste(),
		Nome: nome, Enderecos: []domain.Endereco{
			{CEP: "78000000", Logradouro: "Rua A", MunicipioIBGE: "5103403", UF: "MT"},
			{CEP: "78000001", Logradouro: "Rua B", MunicipioIBGE: "5103403", UF: "MT"},
		}}, time.Now().UTC().Truncate(time.Microsecond))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRepositorioReal(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	r := NewPostgresRepository()
	marca := "Teste " + uuid.NewString()[:8]
	p := pessoa(t, marca+" Maria")
	if err := r.Inserir(ctx, pool, p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM pessoas WHERE id = $1`, p.ID) })
	if err := r.Inserir(ctx, pool, p); !errors.Is(err, domain.ErrDocumentoRepetido) {
		t.Fatalf("documento repetido: %v", err)
	}

	lida, err := r.Obter(ctx, pool, p.ID)
	if err != nil || lida.Documento != p.Documento || len(lida.Enderecos) != 2 || !lida.Enderecos[0].Principal || len(lida.Papeis) != 0 {
		t.Fatalf("obter: %+v %v", lida, err)
	}
	if _, err := r.PorDocumento(ctx, pool, domain.DocCPF, p.Documento); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Obter(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNaoEncontrada) {
		t.Fatalf("inexistente: %v", err)
	}

	p.Nome = marca + " Maria Souza"
	p.Enderecos = p.Enderecos[1:]
	p.Enderecos[0].Principal = true
	if err := r.Atualizar(ctx, pool, p); err != nil {
		t.Fatal(err)
	}
	if lida, _ := r.Obter(ctx, pool, p.ID); lida.Nome != p.Nome || len(lida.Enderecos) != 1 || lida.Enderecos[0].CEP != "78000001" {
		t.Fatalf("depois de atualizar: %+v", lida)
	}
	fantasma := p
	fantasma.ID = uuid.New()
	if err := r.Atualizar(ctx, pool, fantasma); !errors.Is(err, domain.ErrNaoEncontrada) {
		t.Fatalf("atualizar inexistente: %v", err)
	}

	x, _ := domain.NovoPapel(domain.PapelCidadao, "teste", time.Now().UTC())
	if novo, err := r.AdicionarPapel(ctx, pool, p.ID, x); err != nil || !novo {
		t.Fatalf("papel novo: %v %v", novo, err)
	}
	if novo, err := r.AdicionarPapel(ctx, pool, p.ID, x); err != nil || novo {
		t.Fatalf("papel repetido: %v %v", novo, err)
	}

	outra := pessoa(t, marca+" João")
	if err := r.Inserir(ctx, pool, outra); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM pessoas WHERE id = $1`, outra.ID) })
	pg := pagination.New(1, 10, 100)
	for nome, c := range map[string]struct {
		f    domain.Filtro
		quer int
	}{
		"pelo nome, sem caixa":     {domain.Filtro{Texto: lowerASCII(marca)}, 2},
		"pelo começo do documento": {domain.Filtro{Texto: p.Documento[:9]}, 1},
		"pelo papel":               {domain.Filtro{Texto: marca, Papel: domain.PapelCidadao}, 1},
		"curinga é texto":          {domain.Filtro{Texto: marca + "%"}, 0},
	} {
		lista, total, err := r.Buscar(ctx, pool, c.f, pg)
		if err != nil || int(total) != c.quer || len(lista) != c.quer {
			t.Errorf("%s: %d %d %v", nome, total, len(lista), err)
		}
	}
	lista, _, _ := r.Buscar(ctx, pool, domain.Filtro{Texto: marca, Papel: domain.PapelCidadao}, pg)
	if len(lista) != 1 || len(lista[0].Papeis) != 1 || len(lista[0].Enderecos) != 0 {
		t.Fatalf("a lista traz os papéis e não os endereços: %+v", lista)
	}
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	r := NewPostgresRepository()
	p := pessoa(t, "Falha")
	if err := r.Inserir(ctx, dbtest.Fail{}, p); err == nil {
		t.Fatal("inserir")
	}
	if err := r.Atualizar(ctx, dbtest.Fail{}, p); err == nil {
		t.Fatal("atualizar")
	}
	if _, err := r.Obter(ctx, dbtest.Fail{}, p.ID); err == nil {
		t.Fatal("obter")
	}
	if _, _, err := r.Buscar(ctx, dbtest.Fail{}, domain.Filtro{}, pagination.New(1, 5, 100)); err == nil {
		t.Fatal("buscar")
	}
	if _, err := r.AdicionarPapel(ctx, dbtest.Fail{}, p.ID, domain.Papel{}); err == nil {
		t.Fatal("papel")
	}
	if _, err := r.papeis(ctx, dbtest.ScanFail{}, nil); err == nil {
		t.Fatal("leitura dos papéis")
	}
	if _, err := r.papeis(ctx, &dbtest.Seq{Queries: []dbtest.QueryResult{{Rows: dbtest.ErrRows()}}}, nil); err == nil {
		t.Fatal("fim dos papéis")
	}
}

type linhaOK struct{}

func (linhaOK) Scan(...any) error { return nil }

func TestFalhasNoMeioDoCaminho(t *testing.T) {
	ctx := context.Background()
	r := NewPostgresRepository()
	p := pessoa(t, "Meio")
	falha := dbtest.ExecResult{Err: dbtest.ErrInjected}
	casos := map[string]error{
		"endereço ao inserir":   r.Inserir(ctx, &dbtest.Seq{Execs: []dbtest.ExecResult{dbtest.OK, falha}}, p),
		"limpar endereços":      r.Atualizar(ctx, &dbtest.Seq{Execs: []dbtest.ExecResult{dbtest.OK, falha}}, p),
		"atualizar inexistente": r.Atualizar(ctx, &dbtest.Seq{Execs: []dbtest.ExecResult{{Tag: pgconn.NewCommandTag("UPDATE 0")}}}, p),
	}
	_, casos["consulta de endereços"] = r.Obter(ctx, &dbtest.Seq{Row: linhaOK{}}, p.ID)
	_, casos["leitura de endereços"] = r.Obter(ctx, &dbtest.Seq{Row: linhaOK{}, Queries: []dbtest.QueryResult{{Rows: dbtest.BadRows()}}}, p.ID)
	_, casos["papéis ao obter"] = r.Obter(ctx, &dbtest.Seq{Row: linhaOK{}, Queries: []dbtest.QueryResult{{Rows: dbtest.NoRows()}, {Err: dbtest.ErrInjected}}}, p.ID)
	_, _, casos["consulta da busca"] = r.Buscar(ctx, &dbtest.Seq{Row: linhaOK{}}, domain.Filtro{}, pagination.New(1, 5, 100))
	_, _, casos["leitura da busca"] = r.Buscar(ctx, &dbtest.Seq{Row: linhaOK{}, Queries: []dbtest.QueryResult{{Rows: dbtest.BadRows()}}}, domain.Filtro{}, pagination.New(1, 5, 100))
	_, _, casos["papéis da busca"] = r.Buscar(ctx, &dbtest.Seq{Row: linhaOK{}, Queries: []dbtest.QueryResult{{Rows: dbtest.NoRows()}, {Err: dbtest.ErrInjected}}}, domain.Filtro{}, pagination.New(1, 5, 100))
	for nome, err := range casos {
		if err == nil {
			t.Errorf("%s: erro engolido", nome)
		}
	}
}
