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
	"github.com/yurythx/scap/internal/modules/financeiro"
	"github.com/yurythx/scap/internal/modules/financeiro/application"
	"github.com/yurythx/scap/internal/modules/financeiro/domain"
	"github.com/yurythx/scap/internal/modules/financeiro/infrastructure"
	"github.com/yurythx/scap/internal/modules/financeiro/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListContasBancarias(context.Context, database.DBTX, auth.EscopoSQL) ([]domain.ContaBancaria, error) {
	return nil, errFora
}
func (quebrado) ListPlanoContas(context.Context, database.DBTX) ([]domain.ContaContabil, error) {
	return nil, errFora
}
func (quebrado) ListTitulos(context.Context, database.DBTX, domain.FiltroTitulos, pagination.Params) ([]domain.Titulo, int64, error) {
	return nil, 0, errFora
}
func (quebrado) ListLancamentos(context.Context, database.DBTX, domain.FiltroLancamentos, pagination.Params) ([]domain.Lancamento, int64, error) {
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
	perms := []string{string(transport.PermRead), string(transport.PermManage), string(transport.PermPagar)}
	id := auth.Identity{Subject: "f", Permissions: perms, Scopes: []auth.Scope{{Permissions: perms}}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func pedirOutraEntidade(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	outra := uuid.New()
	perms := []string{string(transport.PermRead), string(transport.PermManage), string(transport.PermPagar)}
	id := auth.Identity{Subject: "f-scoped", Permissions: perms, Scopes: []auth.Scope{{EntidadeID: &outra, Permissions: perms}}}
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
	ob := outbox.NewWriter("nova.financeiro")
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), ob))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, ob))
	ent := dbtest.Entidade(t, pool).String()
	pes := dbtest.Pessoa(t, pool).String()
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	for _, p := range []string{"/financeiro/contas", "/financeiro/plano-contas", "/financeiro/titulos", "/financeiro/lancamentos"} {
		espera(200, pedir(r, "GET", p, ""), p)
		espera(500, pedir(fora, "GET", p, ""), p+" fora")
		espera(400, pedir(r, "POST", p, "{"), p+" json")
	}
	conta := pedir(r, "POST", "/financeiro/contas", `{"entidade_id":"`+ent+`","codigo":"CB-`+uuid.NewString()[:8]+`","nome":"x","saldo_atual":100}`)
	espera(201, conta, "conta")
	espera(201, pedir(r, "POST", "/financeiro/contas", `{"entidade_id":"`+ent+`","codigo":"CI-`+uuid.NewString()[:8]+`","nome":"x","ativo":false}`), "conta inativa")
	espera(422, pedir(r, "POST", "/financeiro/contas", `{"entidade_id":"`+uuid.NewString()+`","codigo":"x","nome":"x"}`), "conta sem entidade")
	deb := pedir(r, "POST", "/financeiro/plano-contas", `{"codigo":"D-`+uuid.NewString()[:8]+`","nome":"x","tipo":"ativo","natureza":"devedora"}`)
	espera(201, deb, "plano")
	cred := pedir(r, "POST", "/financeiro/plano-contas", `{"codigo":"K-`+uuid.NewString()[:8]+`","nome":"x","tipo":"passivo","natureza":"credora","aceita_lancamento":true}`)
	espera(201, cred, "plano 2")
	dup := `{"codigo":"U-` + uuid.NewString()[:8] + `","nome":"x","tipo":"ativo","natureza":"devedora"}`
	pedir(r, "POST", "/financeiro/plano-contas", dup)
	espera(409, pedir(r, "POST", "/financeiro/plano-contas", dup), "plano duplicado")
	tit := pedir(r, "POST", "/financeiro/titulos", `{"entidade_id":"`+ent+`","pessoa_id":"`+pes+`","tipo":"pagar","numero_empenho":"NE-2026-01","descricao":"x","valor_original":10,"data_emissao":"2026-01-10","data_vencimento":"2026-02-10"}`)
	espera(201, tit, "título")
	espera(422, pedir(r, "POST", "/financeiro/titulos", `{"entidade_id":"`+ent+`","pessoa_id":"`+uuid.NewString()+`","tipo":"pagar","descricao":"x","valor_original":10,"data_emissao":"2026-01-10","data_vencimento":"2026-02-10"}`), "título sem pessoa")
	espera(422, pedir(r, "POST", "/financeiro/titulos/x/baixar", `{}`), "baixar id")
	espera(400, pedir(r, "POST", "/financeiro/titulos/"+idDe(t, tit)+"/baixar", "{"), "baixar json")
	espera(404, pedir(r, "POST", "/financeiro/titulos/"+uuid.NewString()+"/baixar", `{"conta_bancaria_id":"`+idDe(t, conta)+`","data_baixa":"2026-01-10","valor":1}`), "baixar inexistente")
	espera(201, pedir(r, "POST", "/financeiro/titulos/"+idDe(t, tit)+"/baixar", `{"conta_bancaria_id":"`+idDe(t, conta)+`","data_baixa":"2026-01-10","valor":10}`), "baixar")
	lanc := `{"entidade_id":"` + ent + `","data_lancamento":"2026-01-10","historico":"x","itens":[{"conta_id":"` + idDe(t, deb) + `","tipo":"debito","valor":5},{"conta_id":"` + idDe(t, cred) + `","tipo":"credito","valor":5}]}`
	espera(201, pedir(r, "POST", "/financeiro/lancamentos", lanc), "lançamento")
	espera(422, pedir(r, "POST", "/financeiro/lancamentos", strings.Replace(lanc, `"valor":5}]`, `"valor":4}]`, 1)), "lançamento desbalanceado")
	espera(403, pedirOutraEntidade(r, "POST", "/financeiro/contas", `{"entidade_id":"`+ent+`","codigo":"CB-FORA","nome":"x"}`), "conta fora escopo")
	espera(403, pedirOutraEntidade(r, "POST", "/financeiro/titulos", `{"entidade_id":"`+ent+`","pessoa_id":"`+pes+`","tipo":"pagar","descricao":"x","valor_original":10,"data_emissao":"2026-01-10","data_vencimento":"2026-02-10"}`), "título fora escopo")
	espera(403, pedirOutraEntidade(r, "POST", "/financeiro/lancamentos", lanc), "lançamento fora escopo")
	espera(200, pedirOutraEntidade(r, "GET", "/financeiro/contas", ""), "list contas filtrado")
	espera(200, pedirOutraEntidade(r, "GET", "/financeiro/titulos", ""), "list títulos filtrado")
	espera(200, pedirOutraEntidade(r, "GET", "/financeiro/lancamentos", ""), "list lançamentos filtrado")
	espera(403, pedirOutraEntidade(r, "POST", "/financeiro/titulos/"+idDe(t, tit)+"/baixar", `{"conta_bancaria_id":"`+idDe(t, conta)+`","data_baixa":"2026-01-10","valor":1}`), "baixar fora escopo")

	// Filtros e paginação da listagem de títulos.
	for _, q := range []string{
		"?status=aberto,parcial&tipo=pagar&q=x&vencimento_de=2026-01-01&vencimento_ate=2026-12-31&entidade_id=" + ent + "&page=1&page_size=5",
		"?status=todos", "?status=liquidado,cancelado",
	} {
		espera(200, pedir(r, "GET", "/financeiro/titulos"+q, ""), "títulos "+q)
	}
	for _, q := range []string{"?status=pago", "?tipo=outro", "?vencimento_de=10/01/2026", "?vencimento_ate=x", "?entidade_id=x"} {
		espera(422, pedir(r, "GET", "/financeiro/titulos"+q, ""), "títulos inválido "+q)
	}
	w := pedir(r, "GET", "/financeiro/titulos?status=liquidado&entidade_id="+ent+"&page_size=1", "")
	var pagina struct {
		Data []map[string]any `json:"data"`
		Meta struct {
			TotalItems int `json:"total_items"`
			PageSize   int `json:"page_size"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pagina); err != nil || len(pagina.Data) != 1 || pagina.Meta.TotalItems != 1 || pagina.Meta.PageSize != 1 {
		t.Fatalf("página de títulos: %s", w.Body.String())
	}
	if pagina.Data[0]["pessoa_nome"] == nil {
		t.Error("listagem sem o nome da pessoa")
	}
	espera(200, pedir(r, "GET", "/financeiro/lancamentos?de=2026-01-01&ate=2026-12-31&entidade_id="+ent, ""), "lançamentos filtro")
	for _, q := range []string{"?de=x", "?ate=2026-13-01", "?entidade_id=x"} {
		espera(422, pedir(r, "GET", "/financeiro/lancamentos"+q, ""), "lançamentos inválido "+q)
	}
}

func TestModulo(t *testing.T) {
	m := financeiro.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.financeiro")})
	if mf := m.Manifest(); mf.Key != financeiro.Key || mf.DefaultEnabled || len(mf.Permissions) != 3 {
		t.Fatalf("%+v", mf)
	}
	if c := m.Consumers(); len(c) != 2 {
		t.Fatalf("%+v", c)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/financeiro/titulos", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
