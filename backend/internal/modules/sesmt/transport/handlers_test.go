package transport_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/sesmt"
	"github.com/yurythx/scap/internal/modules/sesmt/application"
	"github.com/yurythx/scap/internal/modules/sesmt/domain"
	"github.com/yurythx/scap/internal/modules/sesmt/infrastructure"
	"github.com/yurythx/scap/internal/modules/sesmt/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListASOs(context.Context, database.DBTX, *uuid.UUID) ([]domain.ASO, error) {
	return nil, errFora
}
func (quebrado) ListCATs(context.Context, database.DBTX, *uuid.UUID) ([]domain.CAT, error) {
	return nil, errFora
}
func (quebrado) ListRiscos(context.Context, database.DBTX) ([]domain.AmbienteRisco, error) {
	return nil, errFora
}
func (quebrado) ListEPIEntregas(context.Context, database.DBTX, *uuid.UUID) ([]domain.EPIEntrega, error) {
	return nil, errFora
}
func (quebrado) ListTreinamentos(context.Context, database.DBTX, *uuid.UUID) ([]domain.Treinamento, error) {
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
	id := auth.Identity{Subject: "s", Permissions: []string{string(transport.PermRead), string(transport.PermManage)}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	ob := outbox.NewWriter("nova.sesmt")
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), ob))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, ob))
	v := dbtest.Vinculo(t, pool).ID.String()
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	for _, p := range []string{"/sesmt/asos", "/sesmt/cats", "/sesmt/riscos", "/sesmt/epis-entregas", "/sesmt/treinamentos"} {
		espera(200, pedir(r, "GET", p, ""), p)
		espera(200, pedir(r, "GET", p+"?vinculo_id="+v, ""), p+" filtro")
		espera(500, pedir(fora, "GET", p, ""), p+" fora")
		espera(400, pedir(r, "POST", p, "{"), p+" json")
	}
	for _, p := range []string{"/sesmt/asos", "/sesmt/cats", "/sesmt/epis-entregas", "/sesmt/treinamentos"} {
		espera(422, pedir(r, "GET", p+"?vinculo_id=x", ""), p+" filtro inválido")
	}
	espera(201, pedir(r, "POST", "/sesmt/asos", `{"vinculo_id":"`+v+`","tipo":"periodico","data_exame":"2026-01-10","resultado":"apto"}`), "ASO")
	espera(422, pedir(r, "POST", "/sesmt/asos", `{"vinculo_id":"`+uuid.NewString()+`","tipo":"periodico","data_exame":"2026-01-10","resultado":"apto"}`), "ASO sem vínculo")
	espera(201, pedir(r, "POST", "/sesmt/cats", `{"vinculo_id":"`+v+`","data_ocorrencia":"2026-01-10T10:00:00Z","tipo":"tipico","descricao":"x"}`), "CAT")
	espera(422, pedir(r, "POST", "/sesmt/cats", `{"vinculo_id":"`+uuid.NewString()+`","data_ocorrencia":"2026-01-10T10:00:00Z","tipo":"tipico","descricao":"x"}`), "CAT sem vínculo")
	espera(201, pedir(r, "POST", "/sesmt/riscos", `{"agente_codigo":"01.01.001","agente_descricao":"Ruído","vigencia_inicio":"2026-01-01"}`), "risco")
	espera(422, pedir(r, "POST", "/sesmt/riscos", `{"cargo_id":"`+uuid.NewString()+`","agente_codigo":"01","agente_descricao":"x","vigencia_inicio":"2026-01-01"}`), "risco cargo inexistente")
	espera(201, pedir(r, "POST", "/sesmt/epis-entregas", `{"vinculo_id":"`+v+`","ca_numero":"1","descricao_epi":"Luva","data_entrega":"2026-01-10"}`), "EPI")
	espera(422, pedir(r, "POST", "/sesmt/epis-entregas", `{"vinculo_id":"`+uuid.NewString()+`","ca_numero":"1","descricao_epi":"Luva","data_entrega":"2026-01-10"}`), "EPI sem vínculo")
	espera(201, pedir(r, "POST", "/sesmt/treinamentos", `{"vinculo_id":"`+v+`","nr_codigo":"NR-35","titulo":"Trabalho em Altura","carga_horaria":8,"data_realizacao":"2026-01-10","validade":"2028-01-10","ministrante":"SENAI","certificado_numero":"CERT-35"}`), "Treinamento")
	espera(422, pedir(r, "POST", "/sesmt/treinamentos", `{"vinculo_id":"`+uuid.NewString()+`","nr_codigo":"NR-35","titulo":"Trabalho em Altura","carga_horaria":8,"data_realizacao":"2026-01-10"}`), "Treinamento sem vínculo")
}

func TestModulo(t *testing.T) {
	m := sesmt.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.sesmt")})
	if mf := m.Manifest(); mf.Key != sesmt.Key || mf.DefaultEnabled || len(mf.Permissions) != 2 {
		t.Fatalf("%+v", mf)
	}
	if c := m.Consumers(); len(c) != 1 || c[0].Queue.Name != sesmt.QueueAlmoxarifado.Name {
		t.Fatalf("%+v", c)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/sesmt/riscos", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
