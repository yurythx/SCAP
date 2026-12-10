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
	"github.com/yurythx/scap/internal/modules/pessoas"
	"github.com/yurythx/scap/internal/modules/pessoas/application"
	"github.com/yurythx/scap/internal/modules/pessoas/domain"
	"github.com/yurythx/scap/internal/modules/pessoas/infrastructure"
	"github.com/yurythx/scap/internal/modules/pessoas/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type quebrado struct {
	*infrastructure.PostgresRepository
}

func (quebrado) Buscar(context.Context, database.DBTX, domain.Filtro, pagination.Params) ([]domain.Pessoa, int64, error) {
	return nil, 0, errors.New("banco fora")
}

var log = slog.New(slog.NewTextHandler(io.Discard, nil))

func roteador(svc *application.Service) http.Handler {
	r := chi.NewRouter()
	transport.RegisterRoutes(r, transport.NewHandlers(svc, log), log)
	return r
}

func pedir(r http.Handler, perms []string, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{Subject: "p", Permissions: perms})))
	return w
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	ob := outbox.NewWriter("nova.pessoas")
	r := roteador(application.NewService(pool, infrastructure.NewPostgresRepository(), ob, log))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewPostgresRepository()}, ob, log))
	gestor := []string{string(transport.PermRead), string(transport.PermManage)}
	leitor := []string{string(transport.PermRead)}
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	cpf := dbtest.CPF()
	corpo := `{"tipo":"fisica","documento_tipo":"cpf","documento":"` + cpf + `","nome":"Pessoa HTTP"}`
	criada := pedir(r, gestor, "POST", "/pessoas/", corpo)
	espera(201, criada, "cadastrar")
	var env struct {
		Data struct {
			ID        string `json:"id"`
			Documento string `json:"documento"`
		} `json:"data"`
	}
	_ = json.Unmarshal(criada.Body.Bytes(), &env)
	id := env.Data.ID
	espera(409, pedir(r, gestor, "POST", "/pessoas/", corpo), "repetido")
	espera(400, pedir(r, gestor, "POST", "/pessoas/", "{"), "cadastrar json")
	espera(200, pedir(r, leitor, "GET", "/pessoas/?q="+cpf, ""), "buscar")
	espera(422, pedir(r, leitor, "GET", "/pessoas/?papel=x", ""), "buscar papel inválido")
	espera(500, pedir(fora, leitor, "GET", "/pessoas/", ""), "buscar fora")
	espera(200, pedir(r, leitor, "GET", "/pessoas/documento?tipo=cpf&numero="+cpf, ""), "encontrar")
	espera(404, pedir(r, leitor, "GET", "/pessoas/documento?tipo=cpf&numero="+dbtest.CPF(), ""), "encontrar inexistente")
	leitura := pedir(r, leitor, "GET", "/pessoas/"+id, "")
	espera(200, leitura, "obter")
	_ = json.Unmarshal(leitura.Body.Bytes(), &env)
	if env.Data.Documento == cpf {
		t.Error("leitor viu o documento inteiro")
	}
	espera(400, pedir(r, leitor, "GET", "/pessoas/x", ""), "obter id")
	espera(404, pedir(r, leitor, "GET", "/pessoas/"+uuid.NewString(), ""), "obter inexistente")
	espera(200, pedir(r, gestor, "PUT", "/pessoas/"+id, `{"nome":"Nome Novo"}`), "alterar")
	espera(400, pedir(r, gestor, "PUT", "/pessoas/x", `{}`), "alterar id")
	espera(400, pedir(r, gestor, "PUT", "/pessoas/"+id, "{"), "alterar json")
	espera(404, pedir(r, gestor, "PUT", "/pessoas/"+uuid.NewString(), `{"nome":"x"}`), "alterar inexistente")
}

func TestModulo(t *testing.T) {
	m := pessoas.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: log, Outbox: outbox.NewWriter("nova.pessoas")})
	if mf := m.Manifest(); mf.Key != pessoas.Key || !mf.Core || len(mf.Permissions) != 2 {
		t.Fatalf("%+v", mf)
	}
	if m.Service() == nil {
		t.Fatal("serviço")
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, []string{string(transport.PermRead)}, "GET", "/pessoas/", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
