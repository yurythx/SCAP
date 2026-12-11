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
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/frota"
	"github.com/yurythx/scap/internal/modules/frota/application"
	"github.com/yurythx/scap/internal/modules/frota/domain"
	"github.com/yurythx/scap/internal/modules/frota/infrastructure"
	"github.com/yurythx/scap/internal/modules/frota/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListVeiculos(context.Context, database.DBTX) ([]domain.Veiculo, error) {
	return nil, errFora
}
func (quebrado) ListMotoristas(context.Context, database.DBTX) ([]domain.Motorista, error) {
	return nil, errFora
}
func (quebrado) ListAbastecimentos(context.Context, database.DBTX, *uuid.UUID) ([]domain.Abastecimento, error) {
	return nil, errFora
}
func (quebrado) ListMultas(context.Context, database.DBTX, *uuid.UUID) ([]domain.Multa, error) {
	return nil, errFora
}
func (quebrado) ListTaxas(context.Context, database.DBTX, *uuid.UUID) ([]domain.Taxa, error) {
	return nil, errFora
}
func (quebrado) ListDiarios(context.Context, database.DBTX, *uuid.UUID) ([]domain.DiarioBordo, error) {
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
	perms := []string{string(transport.PermRead), string(transport.PermManage)}
	id := auth.Identity{Subject: "f", Permissions: perms, Scopes: []auth.Scope{{Permissions: perms}}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func pedirOutraEntidade(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	outra := uuid.New()
	perms := []string{string(transport.PermRead), string(transport.PermManage)}
	id := auth.Identity{Subject: "f-scoped", Permissions: perms, Scopes: []auth.Scope{{EntidadeID: &outra, Permissions: perms}}}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
	return w
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	ob := outbox.NewWriter("nova.frota")
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), ob))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, ob))
	ent, pes := dbtest.Entidade(t, pool), dbtest.Pessoa(t, pool)
	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	for _, p := range []string{"/frota/veiculos", "/frota/motoristas", "/frota/abastecimentos", "/frota/multas", "/frota/taxas", "/frota/diarios"} {
		espera(200, pedir(r, "GET", p, ""), p)
		espera(500, pedir(fora, "GET", p, ""), p+" fora")
		espera(400, pedir(r, "POST", p, "{"), p+" json")
	}
	espera(422, pedir(r, "POST", "/frota/veiculos", `{"entidade_id":"`+ent.String()+`","codigo_frota":"X","marca_modelo":"x","ano_fabricacao":1900}`), "ano")
	veic := pedir(r, "POST", "/frota/veiculos", `{"entidade_id":"`+ent.String()+`","codigo_frota":"V-`+uuid.NewString()[:8]+`","marca_modelo":"x","ano_fabricacao":2020}`)
	espera(201, veic, "veículo")
	espera(403, pedirOutraEntidade(r, "POST", "/frota/veiculos", `{"entidade_id":"`+ent.String()+`","codigo_frota":"V-FORA","marca_modelo":"x","ano_fabricacao":2020}`), "veículo fora escopo")
	espera(200, pedirOutraEntidade(r, "GET", "/frota/veiculos", ""), "list veículos filtrado")
	var env struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(veic.Body.Bytes(), &env)
	espera(201, pedir(r, "POST", "/frota/abastecimentos", `{"veiculo_id":"`+env.Data.ID+`","data_hora":"`+time.Now().UTC().Format(time.RFC3339)+`","combustivel":"diesel","litros":10,"medidor_leitura":5}`), "abastecimento")
	validade := time.Now().AddDate(1, 0, 0).Format("2006-01-02")
	espera(422, pedir(r, "POST", "/frota/motoristas", `{"pessoa_id":"`+pes.String()+`","cnh_numero":"1","cnh_categoria":"B","cnh_validade":"2000-01-01"}`), "CNH vencida")
	espera(201, pedir(r, "POST", "/frota/motoristas", `{"pessoa_id":"`+pes.String()+`","cnh_numero":"`+uuid.NewString()[:11]+`","cnh_categoria":"B","cnh_validade":"`+validade+`","ativo":false}`), "motorista")
	espera(422, pedir(r, "GET", "/frota/abastecimentos?veiculo_id=x", ""), "query")
	espera(200, pedir(r, "GET", "/frota/abastecimentos?veiculo_id="+uuid.NewString(), ""), "query ok")
	espera(404, pedir(r, "POST", "/frota/abastecimentos", `{"veiculo_id":"`+uuid.NewString()+`","data_hora":"2026-12-01T10:00:00Z","combustivel":"diesel","litros":10}`), "sem veículo")
	espera(422, pedir(r, "GET", "/frota/multas?veiculo_id=x", ""), "multas query")
	espera(200, pedir(r, "GET", "/frota/multas?veiculo_id="+env.Data.ID, ""), "multas query ok")
	espera(201, pedir(r, "POST", "/frota/multas", `{"veiculo_id":"`+env.Data.ID+`","data_infracao":"2026-01-10","descricao":"Estacionamento irregular","pontos":3,"valor":130.16}`), "multa")
	espera(422, pedir(r, "POST", "/frota/multas", `{"veiculo_id":"`+uuid.NewString()+`","data_infracao":"2026-01-10","descricao":"X","valor":100}`), "multa sem veículo")
	espera(422, pedir(r, "GET", "/frota/taxas?veiculo_id=x", ""), "taxas query")
	espera(200, pedir(r, "GET", "/frota/taxas?veiculo_id="+env.Data.ID, ""), "taxas query ok")
	espera(201, pedir(r, "POST", "/frota/taxas", `{"veiculo_id":"`+env.Data.ID+`","tipo":"licenciamento","exercicio":2026,"vencimento":"2026-05-30","valor":180}`), "taxa")
	espera(422, pedir(r, "POST", "/frota/taxas", `{"veiculo_id":"`+uuid.NewString()+`","tipo":"ipva","exercicio":2026,"vencimento":"2026-05-30","valor":100}`), "taxa sem veículo")
	espera(422, pedir(r, "GET", "/frota/diarios?veiculo_id=x", ""), "diarios query")
	espera(200, pedir(r, "GET", "/frota/diarios?veiculo_id="+env.Data.ID, ""), "diarios query ok")
	espera(201, pedir(r, "POST", "/frota/diarios", `{"veiculo_id":"`+env.Data.ID+`","saida_em":"2026-01-10T08:00:00Z","medidor_inicial":100,"medidor_final":150,"origem":"Garagem","destino":"Obra"}`), "diario")
	espera(422, pedir(r, "POST", "/frota/diarios", `{"veiculo_id":"`+uuid.NewString()+`","saida_em":"2026-01-10T08:00:00Z","medidor_inicial":100}`), "diario sem veículo")
}

func TestModulo(t *testing.T) {
	m := frota.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.frota")})
	if mf := m.Manifest(); mf.Key != frota.Key || mf.DefaultEnabled || len(mf.Permissions) != 2 {
		t.Fatalf("%+v", mf)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/frota/veiculos", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
}
