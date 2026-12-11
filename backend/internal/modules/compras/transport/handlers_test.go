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
	"github.com/yurythx/scap/internal/modules/compras"
	"github.com/yurythx/scap/internal/modules/compras/application"
	"github.com/yurythx/scap/internal/modules/compras/domain"
	"github.com/yurythx/scap/internal/modules/compras/infrastructure"
	"github.com/yurythx/scap/internal/modules/compras/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

// global é a concessão sem escopo (ADR 013) das identidades de teste.
var global = []auth.Scope{{Permissions: []string{"*"}}}

func (quebrado) ListRequisicoes(context.Context, database.DBTX, domain.FiltroRequisicoes, pagination.Params) ([]domain.Requisicao, int64, error) {
	return nil, 0, errFora
}
func (quebrado) ListCotacoes(context.Context, database.DBTX, domain.FiltroCompras, pagination.Params) ([]domain.Cotacao, int64, error) {
	return nil, 0, errFora
}
func (quebrado) ListOrdens(context.Context, database.DBTX, domain.FiltroCompras, pagination.Params) ([]domain.OrdemFornecimento, int64, error) {
	return nil, 0, errFora
}
func (quebrado) ListMedicoes(context.Context, database.DBTX, domain.FiltroCompras, pagination.Params) ([]domain.Medicao, int64, error) {
	return nil, 0, errFora
}

func roteador(svc *application.Service) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	transport.RegisterRoutes(r, transport.NewHandlers(svc, log), log)
	return r
}

var usuario = uuid.New()

func pedir(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	perms := []string{string(transport.PermRead), string(transport.PermManage), string(transport.PermAprovar)}
	id := auth.Identity{Subject: "c", UserID: usuario, Permissions: perms, Scopes: []auth.Scope{{Permissions: perms}}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func pedirOutraEntidade(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	outra := uuid.New()
	perms := []string{string(transport.PermRead), string(transport.PermManage), string(transport.PermAprovar)}
	id := auth.Identity{Subject: "c-scoped", UserID: usuario, Permissions: perms, Scopes: []auth.Scope{{EntidadeID: &outra, Permissions: perms}}}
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
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	return env.Data.ID
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	ob := outbox.NewWriter("nova.compras")
	svc := application.NewService(pool, infrastructure.NewRepository(), ob)
	r := roteador(svc)
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, ob))
	ent := dbtest.Entidade(t, pool).String()
	forn := dbtest.Pessoa(t, pool).String()
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	for _, p := range []string{"/compras/requisicoes", "/compras/cotacoes", "/compras/ordens", "/compras/medicoes"} {
		espera(200, pedir(r, "GET", p, ""), p)
		espera(500, pedir(fora, "GET", p, ""), p+" fora")
		espera(400, pedir(r, "POST", p, "{"), p+" json")
	}
	espera(422, pedir(r, "GET", "/compras/cotacoes?requisicao_id=x", ""), "filtro cotações")
	espera(422, pedir(r, "GET", "/compras/medicoes?ordem_id=x", ""), "filtro medições")
	espera(200, pedir(r, "GET", "/compras/cotacoes?requisicao_id="+uuid.NewString(), ""), "filtro cotações ok")
	espera(200, pedir(r, "GET", "/compras/medicoes?ordem_id="+uuid.NewString(), ""), "filtro medições ok")

	propria := pedir(r, "POST", "/compras/requisicoes", `{"entidade_id":"`+ent+`","perfil_contratacao":"privado","objeto":"x","valor_estimado":100}`)
	espera(201, propria, "requisição")
	espera(403, pedirOutraEntidade(r, "POST", "/compras/requisicoes", `{"entidade_id":"`+ent+`","perfil_contratacao":"privado","objeto":"x","valor_estimado":100}`), "requisição fora escopo")
	espera(200, pedirOutraEntidade(r, "GET", "/compras/requisicoes", ""), "list requisições filtrado")
	espera(422, pedir(r, "POST", "/compras/requisicoes", `{"entidade_id":"`+uuid.NewString()+`","perfil_contratacao":"privado","objeto":"x","valor_estimado":1}`), "requisição sem entidade")
	espera(422, pedir(r, "POST", "/compras/requisicoes/x/decidir", `{}`), "decidir id")
	espera(400, pedir(r, "POST", "/compras/requisicoes/"+idDe(t, propria)+"/decidir", "{"), "decidir json")
	espera(403, pedir(r, "POST", "/compras/requisicoes/"+idDe(t, propria)+"/decidir", `{"status":"aprovada"}`), "segregação")
	espera(404, pedir(r, "POST", "/compras/requisicoes/"+uuid.NewString()+"/decidir", `{"status":"aprovada"}`), "decidir inexistente")

	outro := auth.WithIdentity(context.Background(), auth.Identity{Subject: "o", UserID: uuid.New(), Scopes: global})
	req, err := svc.CriarRequisicao(outro, domain.Requisicao{EntidadeID: uuid.MustParse(ent), PerfilContratacao: "privado", Objeto: "x", ValorEstimado: 100})
	if err != nil {
		t.Fatal(err)
	}
	espera(200, pedir(r, "POST", "/compras/requisicoes/"+req.ID.String()+"/decidir", `{"status":"aprovada"}`), "aprovar")
	espera(201, pedir(r, "POST", "/compras/cotacoes", `{"requisicao_id":"`+req.ID.String()+`","fornecedor_pessoa_id":"`+forn+`","valor_total":100}`), "cotação")
	espera(404, pedir(r, "POST", "/compras/cotacoes", `{"requisicao_id":"`+uuid.NewString()+`","fornecedor_pessoa_id":"`+forn+`","valor_total":100}`), "cotação sem requisição")
	ord := pedir(r, "POST", "/compras/ordens", `{"requisicao_id":"`+req.ID.String()+`","fornecedor_pessoa_id":"`+forn+`","valor_total":100}`)
	espera(201, ord, "ordem")
	espera(404, pedir(r, "POST", "/compras/ordens", `{"requisicao_id":"`+uuid.NewString()+`","fornecedor_pessoa_id":"`+forn+`","valor_total":1}`), "ordem sem requisição")
	ordID := idDe(t, ord)
	med := pedir(r, "POST", "/compras/medicoes", `{"ordem_id":"`+ordID+`","data_medicao":"2026-01-10","valor_medido":100}`)
	espera(201, med, "medição")
	medID := idDe(t, med)
	espera(422, pedir(r, "POST", "/compras/medicoes/x/atestar", `{"status":"aprovada"}`), "atestar id inválido")
	espera(400, pedir(r, "POST", "/compras/medicoes/"+medID+"/atestar", "{"), "atestar json")
	espera(403, pedir(r, "POST", "/compras/medicoes/"+medID+"/atestar", `{"status":"aprovada"}`), "atestar própria medição")
	// Outro usuário registra uma medição; o usuário padrão (fiscal) atesta e conclui a ordem.
	medOutro, err := svc.RegistrarMedicao(outro, domain.Medicao{OrdemID: uuid.MustParse(ordID), DataMedicao: "2026-01-10", ValorMedido: 100})
	if err != nil {
		t.Fatal(err)
	}
	espera(200, pedir(r, "POST", "/compras/medicoes/"+medOutro.ID.String()+"/atestar", `{"status":"aprovada"}`), "atestar medição")
	espera(409, pedir(r, "POST", "/compras/medicoes", `{"ordem_id":"`+ordID+`","data_medicao":"2026-01-10","valor_medido":1}`), "medição em ordem concluída")
	for _, u := range []string{
		"/compras/requisicoes?status=aprovada&q=x&entidade_id=" + uuid.NewString() + "&page_size=5",
		"/compras/cotacoes?requisicao_id=" + req.ID.String(), "/compras/ordens?status=concluida&requisicao_id=" + req.ID.String(),
		"/compras/medicoes?status=aprovada&ordem_id=" + ordID,
	} {
		espera(200, pedir(r, "GET", u, ""), u)
	}
	for _, u := range []string{
		"/compras/requisicoes?status=x", "/compras/requisicoes?entidade_id=x", "/compras/cotacoes?requisicao_id=x",
		"/compras/ordens?status=x", "/compras/medicoes?ordem_id=x", "/compras/medicoes?status=emitida",
	} {
		espera(422, pedir(r, "GET", u, ""), u)
	}
}

func TestModulo(t *testing.T) {
	m := compras.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.compras")})
	if mf := m.Manifest(); mf.Key != compras.Key || mf.DefaultEnabled || len(mf.Permissions) != 3 {
		t.Fatalf("%+v", mf)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/compras/ordens", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
