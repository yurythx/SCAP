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

	"github.com/yurythx/scap/internal/modules/almoxarifado"
	"github.com/yurythx/scap/internal/modules/almoxarifado/application"
	"github.com/yurythx/scap/internal/modules/almoxarifado/domain"
	"github.com/yurythx/scap/internal/modules/almoxarifado/infrastructure"
	"github.com/yurythx/scap/internal/modules/almoxarifado/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListItens(context.Context, database.DBTX) ([]domain.Item, error) { return nil, errFora }
func (quebrado) ListMovimentacoes(context.Context, database.DBTX, *uuid.UUID) ([]domain.Movimentacao, error) {
	return nil, errFora
}
func (quebrado) ListEPIEntregas(context.Context, database.DBTX) ([]domain.EPIEntrega, error) {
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
	id := auth.Identity{Subject: "a", Permissions: []string{string(transport.PermRead), string(transport.PermManage)}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	ob := outbox.NewWriter("nova.almoxarifado")
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), ob))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, ob))
	pes := dbtest.Pessoa(t, pool)
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	for _, p := range []string{"/almoxarifado/itens", "/almoxarifado/movimentacoes", "/almoxarifado/epis-entregas"} {
		espera(200, pedir(r, "GET", p, ""), p)
		espera(500, pedir(fora, "GET", p, ""), p+" fora")
		espera(400, pedir(r, "POST", p, "{"), p+" json")
	}
	espera(422, pedir(r, "POST", "/almoxarifado/itens", `{"codigo":"E","descricao":"x","categoria":"epi"}`), "EPI sem CA")
	espera(201, pedir(r, "POST", "/almoxarifado/itens", `{"codigo":"I-`+uuid.NewString()[:8]+`","descricao":"x","ativo":false}`), "item")
	epi := pedir(r, "POST", "/almoxarifado/itens", `{"codigo":"E-`+uuid.NewString()[:8]+`","descricao":"Luva","categoria":"epi","ca_numero":"1","ca_validade":"2099-12-31"}`)
	espera(201, epi, "item EPI")
	var env struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(epi.Body.Bytes(), &env)
	espera(201, pedir(r, "POST", "/almoxarifado/movimentacoes", `{"item_id":"`+env.Data.ID+`","tipo":"entrada","quantidade":5,"valor_unitario":2}`), "entrada")
	espera(201, pedir(r, "POST", "/almoxarifado/epis-entregas", `{"item_id":"`+env.Data.ID+`","pessoa_id":"`+pes.String()+`","quantidade":1,"data_entrega":"2026-12-01"}`), "entrega")
	espera(422, pedir(r, "GET", "/almoxarifado/movimentacoes?item_id=x", ""), "query")
	espera(200, pedir(r, "GET", "/almoxarifado/movimentacoes?item_id="+uuid.NewString(), ""), "query ok")
	espera(404, pedir(r, "POST", "/almoxarifado/movimentacoes", `{"item_id":"`+uuid.NewString()+`","tipo":"entrada","quantidade":1}`), "mov sem item")
	espera(404, pedir(r, "POST", "/almoxarifado/epis-entregas", `{"item_id":"`+uuid.NewString()+`","pessoa_id":"`+pes.String()+`","data_entrega":"2026-12-01"}`), "entrega sem item")
}

func TestModulo(t *testing.T) {
	m := almoxarifado.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.almoxarifado")})
	if mf := m.Manifest(); mf.Key != almoxarifado.Key || mf.DefaultEnabled || len(mf.Permissions) != 2 {
		t.Fatalf("%+v", mf)
	}
	if c := m.Consumers(); len(c) != 1 || c[0].Queue.Name != almoxarifado.QueueOficina.Name {
		t.Fatalf("%+v", c)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/almoxarifado/itens", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
