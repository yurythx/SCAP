package parametros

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
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

// deTeste registra um parâmetro com chave única (o banco de teste é
// compartilhado entre os pacotes).
func deTeste(t *testing.T) string {
	t.Helper()
	chave := "teste.p" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	Registrar(Parametro{Chave: chave, Modulo: "teste", Nome: "Prazo de teste", Unidade: "dias", Padrao: 10, Minimo: 1, Maximo: 30})
	return chave
}

func TestRegistrar(t *testing.T) {
	Registrar(Parametro{Chave: "teste.ordem_b", Modulo: "teste", Nome: "B", Padrao: 1, Minimo: 0, Maximo: 2})
	Registrar(Parametro{Chave: "teste.ordem_a", Modulo: "teste", Nome: "A", Padrao: 1, Minimo: 1, Maximo: 1})
	if p, ok := Registrado("teste.ordem_b"); !ok || p.Valor != 1 || p.Alterado {
		t.Fatalf("registrado: %+v", p)
	}
	if Padrao("teste.ordem_a") != 1 {
		t.Fatal("padrão")
	}
	lista := Registrados()
	ia, ib := -1, -1
	for i, p := range lista {
		switch p.Chave {
		case "teste.ordem_a":
			ia = i
		case "teste.ordem_b":
			ib = i
		}
	}
	if ia < 0 || ib < 0 || ia > ib {
		t.Fatalf("pela chave: %v", lista)
	}
	for nome, p := range map[string]Parametro{
		"chave sem módulo": {Chave: "solta", Modulo: "teste", Nome: "x", Padrao: 1, Minimo: 1, Maximo: 1},
		"módulo diferente": {Chave: "outro.x", Modulo: "teste", Nome: "x", Padrao: 1, Minimo: 1, Maximo: 1},
		"sem nome":         {Chave: "teste.x", Modulo: "teste", Nome: " ", Padrao: 1, Minimo: 1, Maximo: 1},
		"padrão abaixo":    {Chave: "teste.x", Modulo: "teste", Nome: "x", Padrao: 0, Minimo: 1, Maximo: 2},
		"padrão acima":     {Chave: "teste.x", Modulo: "teste", Nome: "x", Padrao: 3, Minimo: 1, Maximo: 2},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: deveria recusar", nome)
				}
			}()
			Registrar(p)
		}()
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("padrão de chave desconhecida")
			}
		}()
		Padrao("teste.nao_registrado")
	}()
}

func TestLerSalvarVoltarAoPadrao(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	chave := deTeste(t)
	st := NewStore(pool)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM parametros WHERE chave = $1`, chave) })

	if v, err := NoBanco(pool).Inteiro(ctx, chave); err != nil || v != 10 {
		t.Fatalf("sem linha, o padrão: %d %v", v, err)
	}
	ator := dbtest.User(t, pool)
	sete := 7
	p, err := st.Salvar(ctx, chave, &sete, &ator)
	if err != nil || p.Valor != 7 || !p.Alterado || p.Em == nil {
		t.Fatalf("salvar: %+v %v", p, err)
	}
	if v, _ := NoBanco(pool).Inteiro(ctx, chave); v != 7 {
		t.Fatalf("o valor do órgão: %d", v)
	}
	lista, err := st.Listar(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range lista {
		if x.Chave == chave && (x.Valor != 7 || !x.Alterado) {
			t.Fatalf("na lista: %+v", x)
		}
	}
	var acoes int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action = 'parametro.salvo' AND resource_id = $1`, chave).Scan(&acoes); err != nil || acoes != 1 {
		t.Fatalf("auditoria: %d %v", acoes, err)
	}
	if p, err := st.Salvar(ctx, chave, nil, nil); err != nil || p.Valor != 10 || p.Alterado {
		t.Fatalf("volta ao padrão: %+v %v", p, err)
	}

	cem := 100
	if _, err := st.Salvar(ctx, chave, &cem, nil); !errors.Is(err, ErrForaDaFaixa) {
		t.Fatalf("fora da faixa: %v", err)
	}
	if _, err := st.Salvar(ctx, "teste.nao_registrado", &sete, nil); !errors.Is(err, ErrDesconhecido) {
		t.Fatalf("desconhecido: %v", err)
	}
	if _, err := NoBanco(pool).Inteiro(ctx, "teste.nao_registrado"); !errors.Is(err, ErrDesconhecido) {
		t.Fatalf("ler desconhecido: %v", err)
	}
}

func TestFalhasDoBanco(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	chave := deTeste(t)
	if _, err := NoBanco(dbtest.Fail{}).Inteiro(ctx, chave); err == nil {
		t.Fatal("ler com o banco fora")
	}
	if _, err := (&Store{pool: pool, db: dbtest.Fail{}}).Listar(ctx); err == nil {
		t.Fatal("listar com o banco fora")
	}
	fechado := dbtest.Pool(t)
	fechado.Close()
	um := 1
	if _, err := NewStore(fechado).Salvar(ctx, chave, &um, nil); err == nil {
		t.Fatal("salvar com o banco fora")
	}
	for nome, db := range map[string]func(tx pgx.Tx) database.DBTX{
		"leitura de antes":  func(tx pgx.Tx) database.DBTX { return &falha{DBTX: tx, row: 1} },
		"gravação":          func(tx pgx.Tx) database.DBTX { return &falha{DBTX: tx, exec: 1} },
		"leitura de depois": func(tx pgx.Tx) database.DBTX { return &falha{DBTX: tx, row: 2} },
		"auditoria":         func(tx pgx.Tx) database.DBTX { return &falha{DBTX: tx, exec: 2} },
	} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := salvar(ctx, db(tx), chave, &um, nil); err == nil {
			t.Errorf("%s: a falha volta", nome)
		}
		_ = tx.Rollback(ctx)
	}
}

// falha faz falhar a n-ésima QueryRow ou o n-ésimo Exec.
type falha struct {
	database.DBTX
	row, exec, rows, execs int
}

func (f *falha) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	f.rows++
	if f.rows == f.row {
		return dbtest.Fail{}.QueryRow(ctx, sql)
	}
	return f.DBTX.QueryRow(ctx, sql, args...)
}

func (f *falha) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.execs++
	if f.execs == f.exec {
		return pgconn.CommandTag{}, dbtest.ErrInjected
	}
	return f.DBTX.Exec(ctx, sql, args...)
}

func rotas(st *Store, id auth.Identity) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
		})
	})
	NewHandlers(st, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(r)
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
	chave := deTeste(t)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM parametros WHERE chave = $1`, chave) })
	admin := auth.Identity{Username: "admin", Permissions: []string{"*"}}
	h := rotas(NewStore(pool), admin)

	rec := pedir(h, http.MethodGet, "/parametros", "")
	var lista struct {
		Data []Parametro `json:"data"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &lista) != nil || len(lista.Data) == 0 {
		t.Fatalf("listar: %d %s", rec.Code, rec.Body.String())
	}
	comAtor := rotas(NewStore(pool), auth.Identity{UserID: dbtest.User(t, pool), Username: "ana", Permissions: []string{"*"}})
	for nome, c := range map[string]struct {
		h     http.Handler
		chave string
		body  string
		quer  int
	}{
		"salvar":         {comAtor, chave, `{"valor":5}`, http.StatusOK},
		"voltar":         {h, chave, `{"valor":null}`, http.StatusOK},
		"corpo ilegível": {h, chave, `{`, http.StatusBadRequest},
		"fora da faixa":  {h, chave, `{"valor":99}`, http.StatusUnprocessableEntity},
		"desconhecido":   {h, "teste.nao_registrado", `{"valor":1}`, http.StatusNotFound},
	} {
		if rec := pedir(c.h, http.MethodPut, "/parametros/"+c.chave, c.body); rec.Code != c.quer {
			t.Errorf("%s: %d %s", nome, rec.Code, rec.Body.String())
		}
	}
	fora := rotas(&Store{pool: pool, db: dbtest.Fail{}}, admin)
	if rec := pedir(fora, http.MethodGet, "/parametros", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("listar com o banco fora: %d", rec.Code)
	}
	fechado := dbtest.Pool(t)
	fechado.Close()
	if rec := pedir(rotas(NewStore(fechado), admin), http.MethodPut, "/parametros/"+chave, `{"valor":2}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("salvar com o banco fora: %d", rec.Code)
	}
	if rec := pedir(rotas(NewStore(pool), auth.Identity{UserID: uuid.New()}), http.MethodGet, "/parametros", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("sem parametros:manage: %d", rec.Code)
	}
}
