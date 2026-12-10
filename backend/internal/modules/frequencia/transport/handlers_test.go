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

	"github.com/yurythx/scap/internal/modules/frequencia"
	"github.com/yurythx/scap/internal/modules/frequencia/application"
	"github.com/yurythx/scap/internal/modules/frequencia/domain"
	"github.com/yurythx/scap/internal/modules/frequencia/infrastructure"
	"github.com/yurythx/scap/internal/modules/frequencia/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListMarcacoes(context.Context, database.DBTX, *uuid.UUID) ([]domain.Marcacao, error) {
	return nil, errFora
}
func (quebrado) ListAbonos(context.Context, database.DBTX, *uuid.UUID) ([]domain.Abono, error) {
	return nil, errFora
}
func (quebrado) ListEspelhos(context.Context, database.DBTX, *uuid.UUID) ([]domain.Espelho, error) {
	return nil, errFora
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
	id := auth.Identity{Subject: "f", Permissions: []string{string(transport.PermRead), string(transport.PermManage)}}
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
	ob := outbox.NewWriter("nova.frequencia")
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), ob))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, ob))
	v := dbtest.Vinculo(t, pool).ID.String()
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	for _, p := range []string{"/frequencia/marcacoes", "/frequencia/abonos", "/frequencia/espelhos"} {
		espera(200, pedir(r, "GET", p+"?vinculo_id="+v, ""), p)
		espera(422, pedir(r, "GET", p+"?vinculo_id=x", ""), p+" filtro inválido")
		espera(500, pedir(fora, "GET", p, ""), p+" fora")
		espera(400, pedir(r, "POST", p, "{"), p+" json")
	}
	espera(201, pedir(r, "POST", "/frequencia/marcacoes", `{"vinculo_id":"`+v+`","data_hora":"2026-01-10T12:00:00Z","tipo":"entrada"}`), "marcação")
	espera(422, pedir(r, "POST", "/frequencia/marcacoes", `{"vinculo_id":"`+v+`","data_hora":"2000-01-10T12:00:00Z","tipo":"entrada","origem":"manual"}`), "marcação antiga")
	ab := pedir(r, "POST", "/frequencia/abonos", `{"vinculo_id":"`+v+`","data_referencia":"2026-01-10","minutos_abonados":30,"motivo":"x"}`)
	espera(201, ab, "abono")
	espera(422, pedir(r, "POST", "/frequencia/abonos", `{"vinculo_id":"`+uuid.NewString()+`","data_referencia":"2026-01-10","minutos_abonados":30,"motivo":"x"}`), "abono sem vínculo")
	espera(422, pedir(r, "POST", "/frequencia/abonos/x/decidir", `{}`), "decidir id")
	espera(400, pedir(r, "POST", "/frequencia/abonos/"+idDe(t, ab)+"/decidir", "{"), "decidir json")
	espera(404, pedir(r, "POST", "/frequencia/abonos/"+uuid.NewString()+"/decidir", `{"status":"aprovado"}`), "decidir inexistente")
	espera(200, pedir(r, "POST", "/frequencia/abonos/"+idDe(t, ab)+"/decidir", `{"status":"aprovado"}`), "decidir")
	es := pedir(r, "POST", "/frequencia/espelhos", `{"vinculo_id":"`+v+`","competencia":"2026-01","horas_previstas":160}`)
	espera(201, es, "espelho")
	espera(409, pedir(r, "POST", "/frequencia/espelhos", `{"vinculo_id":"`+v+`","competencia":"2026-01"}`), "espelho duplicado")
	espera(422, pedir(r, "POST", "/frequencia/espelhos/x/homologar", ""), "homologar id")
	espera(404, pedir(r, "POST", "/frequencia/espelhos/"+uuid.NewString()+"/homologar", ""), "homologar inexistente")
	espera(200, pedir(r, "POST", "/frequencia/espelhos/"+idDe(t, es)+"/homologar", ""), "homologar")
}

func TestModulo(t *testing.T) {
	m := frequencia.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.frequencia")})
	if mf := m.Manifest(); mf.Key != frequencia.Key || mf.DefaultEnabled || len(mf.Permissions) != 2 {
		t.Fatalf("%+v", mf)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/frequencia/espelhos", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
