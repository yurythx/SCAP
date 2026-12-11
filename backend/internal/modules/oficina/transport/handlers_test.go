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
	"github.com/yurythx/scap/internal/modules/oficina"
	"github.com/yurythx/scap/internal/modules/oficina/application"
	"github.com/yurythx/scap/internal/modules/oficina/domain"
	"github.com/yurythx/scap/internal/modules/oficina/infrastructure"
	"github.com/yurythx/scap/internal/modules/oficina/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListOS(context.Context, database.DBTX, domain.FiltroOS, pagination.Params) ([]domain.OrdemServico, int64, error) {
	return nil, 0, errFora
}
func (quebrado) ListPneus(context.Context, database.DBTX, domain.FiltroPneus, pagination.Params) ([]domain.Pneu, int64, error) {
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
	id := auth.Identity{Subject: "o", Permissions: []string{string(transport.PermRead), string(transport.PermManage)}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	ob := outbox.NewWriter("nova.oficina")
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), ob))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, ob))
	var veic uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO frota_veiculos (entidade_id, codigo_frota, tipo, marca_modelo, ano_fabricacao, medidor_tipo)
		VALUES ($1, $2, 'leve', 'x', 2020, 'hodometro') RETURNING id`, dbtest.Entidade(t, pool), "OT-"+uuid.NewString()[:8]).Scan(&veic); err != nil {
		t.Fatal(err)
	}
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	for _, p := range []string{"/oficina/os", "/oficina/pneus"} {
		espera(200, pedir(r, "GET", p, ""), p)
		espera(500, pedir(fora, "GET", p, ""), p+" fora")
		espera(400, pedir(r, "POST", p, "{"), p+" json")
	}
	espera(404, pedir(r, "POST", "/oficina/os", `{"veiculo_id":"`+uuid.NewString()+`","numero":"1","descricao_problema":"x"}`), "OS sem veículo")
	for _, q := range []string{"os?status=x", "os?tipo=x", "os?veiculo_id=x", "pneus?situacao=x", "pneus?veiculo_id=x"} {
		espera(422, pedir(r, "GET", "/oficina/"+q, ""), q)
	}
	espera(200, pedir(r, "GET", "/oficina/os?q=OS-&status=aberta&tipo=corretiva&veiculo_id="+veic.String()+"&page_size=5", ""), "OS filtradas")
	espera(200, pedir(r, "GET", "/oficina/pneus?q=P-&situacao=estoque&veiculo_id="+veic.String(), ""), "pneus filtrados")
	os := pedir(r, "POST", "/oficina/os", `{"veiculo_id":"`+veic.String()+`","numero":"OS-`+uuid.NewString()[:8]+`","descricao_problema":"x"}`)
	espera(201, os, "OS")
	var env struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(os.Body.Bytes(), &env)
	espera(422, pedir(r, "POST", "/oficina/os/x/itens", `{}`), "item id")
	espera(400, pedir(r, "POST", "/oficina/os/"+env.Data.ID+"/itens", "{"), "item json")
	espera(404, pedir(r, "POST", "/oficina/os/"+uuid.NewString()+"/itens", `{"tipo":"mao_obra","descricao":"x","quantidade":1}`), "item OS inexistente")
	espera(201, pedir(r, "POST", "/oficina/os/"+env.Data.ID+"/itens", `{"tipo":"mao_obra","descricao":"x","quantidade":1,"valor_unitario":10}`), "item")
	espera(422, pedir(r, "POST", "/oficina/os/x/concluir", ""), "concluir id")
	espera(404, pedir(r, "POST", "/oficina/os/"+uuid.NewString()+"/concluir", ""), "concluir inexistente")
	espera(200, pedir(r, "POST", "/oficina/os/"+env.Data.ID+"/concluir", ""), "concluir")
	espera(201, pedir(r, "POST", "/oficina/pneus", `{"numero_fogo":"P-`+uuid.NewString()[:8]+`","marca_modelo":"x","medida":"x"}`), "pneu")
	dup := `{"numero_fogo":"D-` + uuid.NewString()[:8] + `","marca_modelo":"x","medida":"x"}`
	pedir(r, "POST", "/oficina/pneus", dup)
	espera(409, pedir(r, "POST", "/oficina/pneus", dup), "pneu duplicado")
}

func TestModulo(t *testing.T) {
	m := oficina.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.oficina")})
	if mf := m.Manifest(); mf.Key != oficina.Key || mf.DefaultEnabled || len(mf.Permissions) != 2 || len(mf.DependsOn) != 2 {
		t.Fatalf("%+v", mf)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/oficina/os", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
