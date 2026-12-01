package calendario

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
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/fuso"
)

// Ano longe do presente: os testes de outros pacotes não cadastram nele.
const anoDeTeste = 2093

func TestValidar(t *testing.T) {
	ok := Novo{Data: " 2093-03-19 ", Nome: " São José ", Tipo: TipoMunicipal}
	if n, err := ok.validar(); err != nil || n.Data != "2093-03-19" || n.Nome != "São José" {
		t.Fatalf("válido: %+v %v", n, err)
	}
	for nome, n := range map[string]Novo{
		"data":     {Data: "19/03/2093", Nome: "x", Tipo: TipoMunicipal},
		"nome":     {Data: "2093-03-19", Nome: "x", Tipo: TipoMunicipal},
		"longo":    {Data: "2093-03-19", Nome: strings.Repeat("x", 161), Tipo: TipoMunicipal},
		"nacional": {Data: "2093-03-19", Nome: "Natal", Tipo: TipoNacional},
	} {
		if _, err := n.validar(); !errors.Is(err, ErrInvalido) {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

func TestAnoCriarExcluir(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	st := NewStore(pool)
	un := dbtest.Unidade(t, pool)

	orgao, err := st.Criar(ctx, Novo{Data: "2093-03-19", Nome: "São José", Tipo: TipoEstadual})
	if err != nil || orgao.Origem != OrigemOrgao || orgao.ID == nil {
		t.Fatalf("de todo o órgão: %+v %v", orgao, err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM feriados WHERE id = $1`, *orgao.ID) })
	daUnidade, err := st.Criar(ctx, Novo{Data: "2093-03-19", Nome: "Aniversário da secretaria", Tipo: TipoPontoFacultativo, UnidadeID: &un})
	if err != nil || daUnidade.Origem != OrigemUnidade {
		t.Fatalf("da unidade: %+v %v", daUnidade, err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM feriados WHERE id = $1`, *daUnidade.ID) })

	if _, err := st.Criar(ctx, Novo{Data: "2093-03-19", Nome: "Outro", Tipo: TipoMunicipal}); !errors.Is(err, ErrRepetido) {
		t.Fatalf("repetido no mesmo alcance: %v", err)
	}
	fantasma := uuid.New()
	if _, err := st.Criar(ctx, Novo{Data: "2093-03-20", Nome: "Fantasma", Tipo: TipoMunicipal, UnidadeID: &fantasma}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("unidade inexistente: %v", err)
	}
	if _, err := st.Criar(ctx, Novo{Data: "x"}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("inválido: %v", err)
	}

	lista, err := st.Ano(ctx, anoDeTeste)
	if err != nil {
		t.Fatal(err)
	}
	var nacionais, noDia []Item
	for _, it := range lista {
		if it.Origem == OrigemNacional {
			nacionais = append(nacionais, it)
		}
		if it.Data == "2093-03-19" {
			noDia = append(noDia, it)
		}
	}
	if len(nacionais) != len(Nacionais(anoDeTeste)) || len(noDia) != 2 || noDia[0].Origem != OrigemOrgao || noDia[1].UnidadeNome == "" {
		t.Fatalf("o ano: %d nacionais, no dia %+v", len(nacionais), noDia)
	}
	for i := 1; i < len(lista); i++ {
		if lista[i-1].Data > lista[i].Data {
			t.Fatalf("fora de ordem: %v", lista)
		}
	}

	var acoes int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE resource_type = 'feriado' AND resource_id = $1`, orgao.ID.String()).Scan(&acoes); err != nil || acoes != 1 {
		t.Fatalf("auditoria do cadastro: %d %v", acoes, err)
	}
	if err := st.Excluir(ctx, *orgao.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.Excluir(ctx, *orgao.ID); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("excluir de novo: %v", err)
	}
}

func TestFalhasDoBanco(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	if _, err := (&Store{pool: pool, db: dbtest.Fail{}}).Ano(ctx, anoDeTeste); err == nil {
		t.Fatal("listar com o banco fora")
	}
	if _, err := (&Store{pool: pool, db: dbtest.ScanFail{}}).Ano(ctx, anoDeTeste); err == nil {
		t.Fatal("leitura de uma linha")
	}
	fechado := dbtest.Pool(t)
	fechado.Close()
	if _, err := NewStore(fechado).Criar(ctx, Novo{Data: "2093-04-01", Nome: "Teste", Tipo: TipoMunicipal}); err == nil {
		t.Fatal("cadastrar com o banco fora")
	}
	if err := NewStore(fechado).Excluir(ctx, uuid.New()); err == nil {
		t.Fatal("excluir com o banco fora")
	}

	novo := Novo{Data: "2093-04-01", Nome: "Teste", Tipo: TipoMunicipal}
	for nome, passo := range map[string]func(tx database.DBTX) error{
		"cadastro":              func(tx database.DBTX) error { _, err := criar(ctx, dbtest.Fail{}, novo); return err },
		"auditoria do cadastro": func(tx database.DBTX) error { _, err := criar(ctx, &execFalha{DBTX: tx}, novo); return err },
		"exclusão":              func(tx database.DBTX) error { return excluir(ctx, dbtest.Fail{}, uuid.New()) },
		"auditoria da exclusão": func(tx database.DBTX) error {
			it, err := criar(ctx, tx, Novo{Data: "2093-04-02", Nome: "Teste", Tipo: TipoMunicipal})
			if err != nil {
				return nil
			}
			return excluir(ctx, &execFalha{DBTX: tx}, *it.ID)
		},
	} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := passo(tx); err == nil {
			t.Errorf("%s: a falha volta", nome)
		}
		_ = tx.Rollback(ctx)
	}
}

// execFalha faz falhar todo Exec (a gravação da auditoria).
type execFalha struct{ database.DBTX }

func (execFalha) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, dbtest.ErrInjected
}

func rotas(st *Store, id auth.Identity) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
		})
	})
	h := NewHandlers(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.agora = func() int { return anoDeTeste }
	h.RegisterRoutes(r)
	return r
}

func pedir(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandlers(t *testing.T) {
	pool := dbtest.Pool(t)
	admin := auth.Identity{Username: "admin", Permissions: []string{"*"}}
	h := rotas(NewStore(pool), admin)

	rec := pedir(h, http.MethodPost, "/feriados", `{"data":"2093-05-05","nome":"Feriado do teste","tipo":"municipal"}`)
	var criado struct {
		Data Item `json:"data"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &criado) != nil || criado.Data.ID == nil {
		t.Fatalf("criar: %d %s", rec.Code, rec.Body.String())
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM feriados WHERE id = $1`, *criado.Data.ID) })

	for nome, c := range map[string]struct {
		method, path, body string
		quer               int
	}{
		"ano corrente":      {http.MethodGet, "/feriados", "", http.StatusOK},
		"ano pedido":        {http.MethodGet, "/feriados?ano=2026", "", http.StatusOK},
		"ano inválido":      {http.MethodGet, "/feriados?ano=x", "", http.StatusBadRequest},
		"ano fora da faixa": {http.MethodGet, "/feriados?ano=1500", "", http.StatusBadRequest},
		"corpo ilegível":    {http.MethodPost, "/feriados", `{`, http.StatusBadRequest},
		"inválido":          {http.MethodPost, "/feriados", `{"data":"2093-05-06","nome":"x","tipo":"municipal"}`, http.StatusUnprocessableEntity},
		"repetido":          {http.MethodPost, "/feriados", `{"data":"2093-05-05","nome":"Outro","tipo":"municipal"}`, http.StatusConflict},
		"id inválido":       {http.MethodDelete, "/feriados/x", "", http.StatusBadRequest},
	} {
		if rec := pedir(h, c.method, c.path, c.body); rec.Code != c.quer {
			t.Errorf("%s: %d %s", nome, rec.Code, rec.Body.String())
		}
	}
	// Em ordem: excluir e, depois, o mesmo de novo.
	if rec := pedir(h, http.MethodDelete, "/feriados/"+criado.Data.ID.String(), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("excluir: %d", rec.Code)
	}
	if rec := pedir(h, http.MethodDelete, "/feriados/"+criado.Data.ID.String(), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("excluir de novo: %d", rec.Code)
	}

	fora := rotas(&Store{pool: pool, db: dbtest.Fail{}}, admin)
	if rec := pedir(fora, http.MethodGet, "/feriados", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("listar com o banco fora: %d", rec.Code)
	}
	fechado := dbtest.Pool(t)
	fechado.Close()
	if rec := pedir(rotas(NewStore(fechado), admin), http.MethodPost, "/feriados", `{"data":"2093-05-07","nome":"Teste","tipo":"municipal"}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("criar com o banco fora: %d", rec.Code)
	}

	servidor := rotas(NewStore(pool), auth.Identity{UserID: uuid.New(), Username: "ze"})
	if rec := pedir(servidor, http.MethodGet, "/feriados", ""); rec.Code != http.StatusOK {
		t.Fatalf("qualquer sessão lê: %d", rec.Code)
	}
	if rec := pedir(servidor, http.MethodPost, "/feriados", `{}`); rec.Code != http.StatusForbidden {
		t.Fatalf("sem feriados:manage: %d", rec.Code)
	}
}

func TestAnoCorrenteNoFusoDaInstalacao(t *testing.T) {
	if got := NewHandlers(nil, slog.Default()).agora(); got != fuso.Hoje(time.Now()).Year() {
		t.Fatalf("ano corrente: %d", got)
	}
}
