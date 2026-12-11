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

	"github.com/yurythx/scap/internal/modules/folha"
	"github.com/yurythx/scap/internal/modules/folha/application"
	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/modules/folha/infrastructure"
	"github.com/yurythx/scap/internal/modules/folha/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListRubricas(context.Context, database.DBTX) ([]domain.Rubrica, error) {
	return nil, errFora
}
func (quebrado) ListCompetencias(context.Context, database.DBTX, auth.EscopoSQL) ([]domain.Competencia, error) {
	return nil, errFora
}
func (quebrado) ListContracheques(context.Context, database.DBTX, uuid.UUID) ([]domain.Contracheque, error) {
	return nil, errFora
}
func (quebrado) ListEventosESocial(context.Context, database.DBTX, uuid.UUID) ([]domain.EventoESocial, error) {
	return nil, errFora
}
func (quebrado) GetParametrosEntidade(context.Context, database.DBTX, uuid.UUID) (domain.ParametrosEntidade, error) {
	return domain.ParametrosEntidade{}, errFora
}

func roteador(svc *application.Service) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	transport.RegisterRoutes(r, transport.NewHandlers(svc, log), log)
	return r
}

func pedirComo(r http.Handler, comIdentidade bool, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	if comIdentidade {
		perms := []string{string(transport.PermRead), string(transport.PermManage), string(transport.PermFechar)}
		id := auth.Identity{Subject: "f", Username: "gestor", Permissions: perms, Scopes: []auth.Scope{{Permissions: perms}}}
		req = req.WithContext(auth.WithIdentity(req.Context(), id))
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func pedir(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	return pedirComo(r, true, metodo, url, corpo)
}

func pedirOutraEntidade(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	outra := uuid.New()
	perms := []string{string(transport.PermRead), string(transport.PermManage), string(transport.PermFechar)}
	id := auth.Identity{Subject: "f-scoped", Username: "gestor", Permissions: perms, Scopes: []auth.Scope{{EntidadeID: &outra, Permissions: perms}}}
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
	ob := outbox.NewWriter("nova.folha")
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), ob))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, ob))
	v := dbtest.Vinculo(t, pool)
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	for _, p := range []string{"/folha/rubricas", "/folha/competencias"} {
		espera(200, pedir(r, "GET", p, ""), p)
		espera(500, pedir(fora, "GET", p, ""), p+" fora")
		espera(400, pedir(r, "POST", p, "{"), p+" json")
	}
	rub := pedir(r, "POST", "/folha/rubricas", `{"codigo":"H`+uuid.NewString()[:8]+`","nome":"x","natureza":"provento"}`)
	espera(201, rub, "rubrica")
	espera(201, pedir(r, "POST", "/folha/rubricas", `{"codigo":"I`+uuid.NewString()[:8]+`","nome":"x","natureza":"desconto","ativo":false}`), "rubrica inativa")
	espera(422, pedir(r, "POST", "/folha/rubricas", `{"codigo":"  ","nome":"x","natureza":"provento"}`), "rubrica em branco")
	comp := pedir(r, "POST", "/folha/competencias", `{"entidade_id":"`+v.EntidadeID.String()+`","ano":2025,"mes":6}`)
	espera(201, comp, "competência")
	espera(409, pedir(r, "POST", "/folha/competencias", `{"entidade_id":"`+v.EntidadeID.String()+`","ano":2025,"mes":6}`), "competência duplicada")
	c := idDe(t, comp)
	for _, suf := range []string{"calcular", "fechar", "lancamentos"} {
		espera(422, pedir(r, "POST", "/folha/competencias/x/"+suf, `{}`), suf+" id")
	}
	for _, suf := range []string{"contracheques", "esocial"} {
		espera(422, pedir(r, "GET", "/folha/competencias/x/"+suf, ""), suf+" id")
		espera(200, pedir(r, "GET", "/folha/competencias/"+c+"/"+suf, ""), suf)
		espera(500, pedir(fora, "GET", "/folha/competencias/"+c+"/"+suf, ""), suf+" fora")
	}
	espera(400, pedir(r, "POST", "/folha/competencias/"+c+"/lancamentos", "{"), "lançamento json")
	espera(404, pedir(r, "POST", "/folha/competencias/"+uuid.NewString()+"/lancamentos", `{"vinculo_id":"`+v.ID.String()+`","rubrica_id":"`+idDe(t, rub)+`","valor":1}`), "lançamento sem competência")
	espera(201, pedir(r, "POST", "/folha/competencias/"+c+"/lancamentos", `{"vinculo_id":"`+v.ID.String()+`","rubrica_id":"`+idDe(t, rub)+`","referencia":1,"valor":10}`), "lançamento")
	espera(404, pedir(r, "POST", "/folha/competencias/"+uuid.NewString()+"/calcular", ""), "calcular inexistente")
	espera(200, pedir(r, "POST", "/folha/competencias/"+c+"/calcular", ""), "calcular")
	espera(404, pedir(r, "POST", "/folha/competencias/"+uuid.NewString()+"/fechar", ""), "fechar inexistente")
	espera(200, pedir(r, "POST", "/folha/competencias/"+c+"/fechar", ""), "fechar")

	// Parâmetros previdenciários e patronais por entidade.
	espera(422, pedir(r, "GET", "/folha/parametros/x", ""), "parametros get id")
	espera(200, pedir(r, "GET", "/folha/parametros/"+v.EntidadeID.String(), ""), "parametros get padrão")
	espera(500, pedir(fora, "GET", "/folha/parametros/"+v.EntidadeID.String(), ""), "parametros get fora")
	espera(422, pedir(r, "PUT", "/folha/parametros/x", `{}`), "parametros put id")
	espera(400, pedir(r, "PUT", "/folha/parametros/"+v.EntidadeID.String(), "{"), "parametros put json")
	paramBody := `{"aliquota_rpps_servidor":0.14,"aliquota_rpps_patronal":0.18,"aliquota_inss_patronal":0.20,"aliquota_rat":0.02,"fap":1.0,"aliquota_terceiros":0.058}`
	espera(422, pedir(r, "PUT", "/folha/parametros/"+uuid.NewString(), paramBody), "parametros put entidade inexistente")
	espera(200, pedir(r, "PUT", "/folha/parametros/"+v.EntidadeID.String(), paramBody), "parametros put ok")
	espera(403, pedirOutraEntidade(r, "POST", "/folha/competencias", `{"entidade_id":"`+v.EntidadeID.String()+`","ano":2025,"mes":7}`), "competência fora escopo")
	espera(403, pedirOutraEntidade(r, "GET", "/folha/parametros/"+v.EntidadeID.String(), ""), "parametros get fora escopo")
	espera(403, pedirOutraEntidade(r, "PUT", "/folha/parametros/"+v.EntidadeID.String(), paramBody), "parametros put fora escopo")
	espera(200, pedirOutraEntidade(r, "GET", "/folha/competencias", ""), "list competências filtrado")
	for _, suf := range []string{"contracheques", "esocial"} {
		espera(403, pedirOutraEntidade(r, "GET", "/folha/competencias/"+c+"/"+suf, ""), suf+" fora escopo")
		espera(404, pedir(r, "GET", "/folha/competencias/"+uuid.NewString()+"/"+suf, ""), suf+" inexistente")
	}
	espera(403, pedirOutraEntidade(r, "POST", "/folha/competencias/"+c+"/calcular", ""), "calcular fora escopo")
}

func TestFecharSemIdentidade(t *testing.T) {
	pool := dbtest.Pool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := transport.NewHandlers(application.NewService(pool, infrastructure.NewRepository(), nil), log)
	r := chi.NewRouter()
	r.Post("/c/{id}/fechar", h.FecharCompetencia)
	if w := pedirComo(r, false, "POST", "/c/"+uuid.NewString()+"/fechar", ""); w.Code != http.StatusNotFound {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestModulo(t *testing.T) {
	m := folha.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.folha")})
	if mf := m.Manifest(); mf.Key != folha.Key || mf.DefaultEnabled || len(mf.Permissions) != 3 {
		t.Fatalf("%+v", mf)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/folha/competencias", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
