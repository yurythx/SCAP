package tabelas

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	for nome, st := range map[string]*Store{"fail": {pool: pool, db: dbtest.Fail{}}, "scan": {pool: pool, db: dbtest.ScanFail{}}} {
		if _, err := st.Resumos(ctx); err == nil {
			t.Errorf("%s: resumos", nome)
		}
		if _, err := st.Buscar(ctx, TabelaUF, Filtro{}); err == nil {
			t.Errorf("%s: buscar", nome)
		}
		if _, err := st.Obter(ctx, TabelaUF, 2026, "x"); err == nil || errors.Is(err, ErrNaoEncontrado) {
			t.Errorf("%s: obter: %v", nome, err)
		}
	}
	if _, err := gravarLote(ctx, dbtest.Fail{}, TabelaBanco, 2026, "v", []ItemEntrada{{Codigo: "1", Descricao: "x"}}); err == nil {
		t.Error("gravação com o banco fora")
	}
	fechado := dbtest.Pool(t)
	fechado.Close()
	if _, err := NewStore(fechado).CarregarLote(ctx, TabelaBanco, 2026, "v", []ItemEntrada{{Codigo: "1", Descricao: "x"}}); err == nil {
		t.Error("carga sem transação")
	}
}

func TestValidacoesDaCarga(t *testing.T) {
	ctx := context.Background()
	st := NewStore(dbtest.Pool(t))
	ok := []ItemEntrada{{Codigo: "1", Descricao: "x"}}
	if _, err := st.CarregarLote(ctx, "x", 2026, "v", ok); !errors.Is(err, ErrTabelaInvalida) {
		t.Error("tabela desconhecida")
	}
	for nome, c := range map[string]struct {
		ex    int
		ver   string
		itens []ItemEntrada
	}{
		"exercício negativo": {-1, "v", ok},
		"exercício alto":     {2101, "v", ok},
		"sem versão":         {2026, " ", ok},
		"lote vazio":         {2026, "v", nil},
		"item sem código":    {2026, "v", []ItemEntrada{{Descricao: "x"}}},
		"item sem descrição": {2026, "v", []ItemEntrada{{Codigo: "1"}}},
		"código longo":       {2026, "v", []ItemEntrada{{Codigo: strings.Repeat("9", 41), Descricao: "x"}}},
		"descrição longa":    {2026, "v", []ItemEntrada{{Codigo: "1", Descricao: strings.Repeat("x", 301)}}},
	} {
		if _, err := st.CarregarLote(ctx, TabelaBanco, c.ex, c.ver, c.itens); !errors.Is(err, ErrItemInvalido) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	inativo := false
	n, err := st.CarregarLote(ctx, TabelaBanco, 2099, "t1", []ItemEntrada{
		{Codigo: "T01", Descricao: "Banco de teste", Metadados: json.RawMessage(`{"ispb":"1"}`)},
		{Codigo: "T02", Descricao: "Banco inativo", Ativo: &inativo},
	})
	if err != nil || n != 2 {
		t.Fatalf("%d %v", n, err)
	}
	l, err := st.Buscar(ctx, TabelaBanco, Filtro{Exercicio: 2099, Query: "T0", Limit: 999})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range l {
		if it.Codigo == "T02" {
			t.Fatal("item inativo não aparece na busca")
		}
	}
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	montar := func(st *Store) http.Handler {
		r := chi.NewRouter()
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				id := auth.Identity{Subject: "t", Roles: []string{auth.RoleOperador}, Permissions: []string{string(auth.PermParametrosManage)}}
				next.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
			})
		})
		NewHandlers(st, log).RegisterRoutes(r)
		return r
	}
	r, fora := montar(NewStore(pool)), montar(&Store{pool: pool, db: dbtest.Fail{}})
	pedir := func(h http.Handler, metodo, url, corpo string) int {
		req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	for _, c := range []struct {
		h      http.Handler
		metodo string
		url    string
		corpo  string
		want   int
	}{
		{r, "GET", "/tabelas/", "", 200},
		{fora, "GET", "/tabelas/", "", 500},
		{r, "GET", "/tabelas/uf?exercicio=x", "", 400},
		{r, "GET", "/tabelas/uf?limit=x", "", 400},
		{r, "GET", "/tabelas/x", "", 404},
		{r, "GET", "/tabelas/uf?exercicio=2026&q=a&uf=mt&limit=5", "", 200},
		{r, "GET", "/tabelas/uf/xx?exercicio=x", "", 400},
		{r, "GET", "/tabelas/uf/zz?exercicio=2026", "", 404},
		{fora, "GET", "/tabelas/uf/zz?exercicio=2026", "", 500},
		{r, "POST", "/tabelas/banco/lote", "{", 400},
		{r, "POST", "/tabelas/banco/lote", `{"exercicio":2098,"versao":"t2","itens":[{"codigo":"","descricao":"x"}]}`, 422},
		{r, "POST", "/tabelas/banco/lote", `{"exercicio":2098,"versao":"t2","itens":[{"codigo":"T03","descricao":"x"}]}`, 200},
		{r, "GET", "/tabelas/banco/T03?exercicio=2098", "", 200},
		{r, "GET", "/tabelas/x/1", "", 404},
	} {
		if got := pedir(c.h, c.metodo, c.url, c.corpo); got != c.want {
			t.Errorf("%s %s: %d (esperado %d)", c.metodo, c.url, got, c.want)
		}
	}
}
