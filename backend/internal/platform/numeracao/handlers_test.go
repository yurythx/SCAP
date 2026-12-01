package numeracao

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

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
	serie := serieDeTeste(t, Serie{Anual: true})
	admin := auth.Identity{Username: "admin", Permissions: []string{"*"}}
	h := rotas(NewStore(pool), admin)

	rec := pedir(h, http.MethodGet, "/numeracao/series", "")
	var lista struct {
		Data []Serie `json:"data"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &lista) != nil || achar(lista.Data, serie) == nil {
		t.Fatalf("listar: %d %s", rec.Code, rec.Body.String())
	}

	ator := dbtest.User(t, pool)
	comAtor := rotas(NewStore(pool), auth.Identity{UserID: ator, Username: "ana", Permissions: []string{"*"}})
	if rec := pedir(comAtor, http.MethodPut, "/numeracao/series/"+serie, `{"escopo":"orgao","formato":"Nº {seq}/{ano}","anual":true}`); rec.Code != http.StatusOK {
		t.Fatalf("salvar: %d %s", rec.Code, rec.Body.String())
	}
	for nome, c := range map[string]struct {
		path, body string
		quer       int
	}{
		"corpo ilegível": {"/numeracao/series/" + serie, `{`, http.StatusBadRequest},
		"inválida":       {"/numeracao/series/" + serie, `{"escopo":"entidade","formato":"{seq}/{ano}","anual":true}`, http.StatusUnprocessableEntity},
		"desconhecida":   {"/numeracao/series/teste.nao.registrada", `{"escopo":"orgao","formato":"{seq}/{ano}","anual":true}`, http.StatusNotFound},
	} {
		if rec := pedir(h, http.MethodPut, c.path, c.body); rec.Code != c.quer {
			t.Errorf("%s: %d %s", nome, rec.Code, rec.Body.String())
		}
	}

	fora := rotas(&Store{pool: pool, db: dbtest.Fail{}}, admin)
	if rec := pedir(fora, http.MethodGet, "/numeracao/series", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("listar com o banco fora: %d", rec.Code)
	}
	fechado := dbtest.Pool(t)
	fechado.Close()
	if rec := pedir(rotas(NewStore(fechado), admin), http.MethodPut, "/numeracao/series/"+serie, `{"escopo":"orgao","formato":"{seq}/{ano}","anual":true}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("salvar com o banco fora: %d", rec.Code)
	}

	semPermissao := rotas(NewStore(pool), auth.Identity{UserID: uuid.New(), Username: "ze"})
	if rec := pedir(semPermissao, http.MethodGet, "/numeracao/series", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("sem numeracao:manage: %d", rec.Code)
	}
}
