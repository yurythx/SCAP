package transport_test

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

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/patrimonio"
	"github.com/yurythx/scap/internal/modules/patrimonio/application"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
	"github.com/yurythx/scap/internal/modules/patrimonio/infrastructure"
	"github.com/yurythx/scap/internal/modules/patrimonio/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListBens(context.Context, database.DBTX, domain.FiltroBens, pagination.Params) ([]domain.Bem, int64, error) {
	return nil, 0, errFora
}
func (quebrado) ListMovimentacoes(context.Context, database.DBTX, domain.FiltroMovimentacoes, pagination.Params) ([]domain.Movimentacao, int64, error) {
	return nil, 0, errFora
}

func roteador(svc *application.Service) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	transport.RegisterRoutes(r, transport.NewHandlers(svc, log), log)
	return r
}

func pedir(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	perms := []string{string(transport.PermRead), string(transport.PermManage)}
	id := auth.Identity{Subject: "p", Permissions: perms, Scopes: []auth.Scope{{Permissions: perms}}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func pedirOutraEntidade(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	outra := uuid.New()
	perms := []string{string(transport.PermRead), string(transport.PermManage)}
	id := auth.Identity{Subject: "p-scoped", Permissions: perms, Scopes: []auth.Scope{{EntidadeID: &outra, Permissions: perms}}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func idDe(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Data.ID == "" {
		t.Fatalf("sem id: %s", w.Body.String())
	}
	return env.Data.ID
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), outbox.NewWriter("nova.patrimonio")))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, outbox.NewWriter("nova.patrimonio")))
	ent := dbtest.Entidade(t, pool)
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	espera(200, pedir(r, "GET", "/patrimonio/bens", ""), "lista")
	espera(500, pedir(fora, "GET", "/patrimonio/bens", ""), "lista fora")
	espera(400, pedir(r, "POST", "/patrimonio/bens", "{"), "json")
	espera(422, pedir(r, "POST", "/patrimonio/bens", `{"entidade_id":"`+ent.String()+`","tombamento":"X","descricao":"x","data_aquisicao":"2026-01-01","valor_aquisicao":10,"valor_atual":-1}`), "valor atual negativo")
	bem := idDe(t, pedir(r, "POST", "/patrimonio/bens", `{"entidade_id":"`+ent.String()+`","tombamento":"T-`+uuid.NewString()[:8]+`","descricao":"x","data_aquisicao":"2026-01-01","valor_aquisicao":10,"valor_atual":5}`))
	espera(422, pedir(r, "GET", "/patrimonio/bens/x", ""), "id")
	espera(404, pedir(r, "GET", "/patrimonio/bens/"+uuid.NewString(), ""), "inexistente")
	espera(200, pedir(r, "GET", "/patrimonio/bens/"+bem, ""), "bem")
	espera(403, pedirOutraEntidade(r, "POST", "/patrimonio/bens", `{"entidade_id":"`+ent.String()+`","tombamento":"T-FORA","descricao":"x","data_aquisicao":"2026-01-01","valor_aquisicao":10}`), "bem fora escopo")
	espera(403, pedirOutraEntidade(r, "GET", "/patrimonio/bens/"+bem, ""), "get bem fora escopo")
	espera(200, pedirOutraEntidade(r, "GET", "/patrimonio/bens", ""), "list bens filtrado")
	espera(422, pedir(r, "GET", "/patrimonio/movimentacoes?bem_id=x", ""), "query")
	espera(200, pedir(r, "GET", "/patrimonio/movimentacoes?bem_id="+bem, ""), "movs")
	espera(500, pedir(fora, "GET", "/patrimonio/movimentacoes", ""), "movs fora")
	espera(400, pedir(r, "POST", "/patrimonio/movimentacoes", "{"), "mov json")
	espera(404, pedir(r, "POST", "/patrimonio/movimentacoes", `{"bem_id":"`+uuid.NewString()+`","tipo":"inventario","data_movimento":"2026-01-01"}`), "mov sem bem")
	espera(201, pedir(r, "POST", "/patrimonio/movimentacoes", `{"bem_id":"`+bem+`","tipo":"inventario","data_movimento":"2026-01-01"}`), "mov")
	espera(403, pedirOutraEntidade(r, "POST", "/patrimonio/movimentacoes", `{"bem_id":"`+bem+`","tipo":"inventario","data_movimento":"2026-01-02"}`), "mov fora escopo")
	for _, u := range []string{
		"/patrimonio/bens?q=t-&situacao=em_uso&categoria=moveis_equipamentos&entidade_id=" + ent.String() + "&unidade_id=" + uuid.NewString() + "&page_size=5",
		"/patrimonio/movimentacoes?tipo=inventario&page=2",
	} {
		espera(200, pedir(r, "GET", u, ""), u)
	}
	for _, u := range []string{"/patrimonio/bens?situacao=x", "/patrimonio/bens?entidade_id=x", "/patrimonio/bens?unidade_id=x", "/patrimonio/movimentacoes?tipo=x"} {
		espera(422, pedir(r, "GET", u, ""), u)
	}
}

func TestModulo(t *testing.T) {
	m := patrimonio.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.patrimonio")})
	if mf := m.Manifest(); mf.Key != patrimonio.Key || mf.DefaultEnabled || len(mf.Permissions) != 2 {
		t.Fatalf("%+v", mf)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/patrimonio/bens", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
