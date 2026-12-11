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
	"github.com/yurythx/scap/internal/modules/rh"
	"github.com/yurythx/scap/internal/modules/rh/application"
	"github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/modules/rh/infrastructure"
	"github.com/yurythx/scap/internal/modules/rh/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/modkit"
	"github.com/yurythx/scap/internal/platform/outbox"
)

var errFora = errors.New("banco fora")

// quebrado falha nas leituras, para os ramos 500 dos handlers.
type quebrado struct{ *infrastructure.Repository }

func (quebrado) ListCargos(context.Context, database.DBTX) ([]domain.Cargo, error) {
	return nil, errFora
}
func (quebrado) ListVinculos(context.Context, database.DBTX, domain.FiltroVinculos, pagination.Params) ([]domain.Vinculo, int64, error) {
	return nil, 0, errFora
}
func (quebrado) ListAfastamentos(context.Context, database.DBTX, domain.FiltroAfastamentos, pagination.Params) ([]domain.Afastamento, int64, error) {
	return nil, 0, errFora
}
func (quebrado) ListDependentes(context.Context, database.DBTX, uuid.UUID) ([]domain.Dependente, error) {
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
	id := auth.Identity{Subject: "rh", Permissions: perms, Scopes: []auth.Scope{{Permissions: perms}}}
	req = req.WithContext(auth.WithIdentity(req.Context(), id))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func pedirOutraEntidade(r http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	outra := uuid.New()
	perms := []string{string(transport.PermRead), string(transport.PermManage)}
	id := auth.Identity{Subject: "rh-scoped", Permissions: perms, Scopes: []auth.Scope{{EntidadeID: &outra, Permissions: perms}}}
	req = req.WithContext(auth.WithIdentity(req.Context(), id))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func id(t *testing.T, w *httptest.ResponseRecorder) string {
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
	r := roteador(application.NewService(pool, infrastructure.NewRepository(), outbox.NewWriter("nova.rh")))
	fora := roteador(application.NewService(pool, quebrado{infrastructure.NewRepository()}, nil))
	ent, pes := dbtest.Entidade(t, pool), dbtest.Pessoa(t, pool)
	sfx := uuid.NewString()[:8]

	espera := func(want int, w *httptest.ResponseRecorder, caso string) {
		t.Helper()
		if w.Code != want {
			t.Errorf("%s: %d (esperado %d) %s", caso, w.Code, want, w.Body.String())
		}
	}
	espera(200, pedir(r, "GET", "/rh/cargos", ""), "lista cargos")
	espera(500, pedir(fora, "GET", "/rh/cargos", ""), "cargos fora")
	espera(400, pedir(r, "POST", "/rh/cargos", "{"), "cargo json")
	espera(422, pedir(r, "POST", "/rh/cargos", `{"codigo":"C","nome":"N","salario_base":-1}`), "cargo inválido")
	espera(201, pedir(r, "POST", "/rh/cargos", `{"codigo":"I-`+sfx+`","nome":"Inativo","ativo":false}`), "cargo inativo")
	cargo := id(t, pedir(r, "POST", "/rh/cargos", `{"codigo":"C-`+sfx+`","nome":"Cargo"}`))

	espera(422, pedir(r, "GET", "/rh/vinculos?entidade_id=x", ""), "vínculos query")
	espera(422, pedir(r, "GET", "/rh/vinculos?situacao=x", ""), "vínculos situação inválida")
	espera(200, pedir(r, "GET", "/rh/vinculos?entidade_id="+ent.String()+"&situacao=ativo&q=M-&page_size=5", ""), "vínculos")
	espera(500, pedir(fora, "GET", "/rh/vinculos", ""), "vínculos fora")
	espera(400, pedir(r, "POST", "/rh/vinculos", "{"), "vínculo json")
	corpo := `{"pessoa_id":"` + pes.String() + `","entidade_id":"` + ent.String() + `","cargo_id":"` + cargo + `","matricula":"M-` + sfx + `","regime_trabalho":"clt","regime_previdencia":"%s","data_admissao":"2026-01-01"}`
	espera(422, pedir(r, "POST", "/rh/vinculos", strings.Replace(corpo, "%s", "rpps", 1)), "vínculo CLT+RPPS")
	vinc := id(t, pedir(r, "POST", "/rh/vinculos", strings.Replace(corpo, "%s", "rgps", 1)))
	espera(400, pedir(r, "GET", "/rh/vinculos/x", ""), "vínculo id")
	espera(404, pedir(r, "GET", "/rh/vinculos/"+uuid.NewString(), ""), "vínculo inexistente")
	espera(200, pedir(r, "GET", "/rh/vinculos/"+vinc, ""), "vínculo")
	espera(403, pedirOutraEntidade(r, "POST", "/rh/vinculos", strings.Replace(corpo, "%s", "rgps", 1)), "vínculo fora escopo")
	espera(403, pedirOutraEntidade(r, "GET", "/rh/vinculos/"+vinc, ""), "get vínculo fora escopo")
	espera(200, pedirOutraEntidade(r, "GET", "/rh/vinculos", ""), "list vínculos filtrado")

	espera(422, pedir(r, "GET", "/rh/afastamentos?vinculo_id=x", ""), "afastamentos query")
	espera(422, pedir(r, "GET", "/rh/afastamentos?status=x", ""), "afastamentos status inválido")
	espera(200, pedir(r, "GET", "/rh/afastamentos?vinculo_id="+vinc+"&status=solicitado", ""), "afastamentos")
	espera(500, pedir(fora, "GET", "/rh/afastamentos", ""), "afastamentos fora")
	espera(400, pedir(r, "POST", "/rh/afastamentos", "{"), "afastamento json")
	espera(404, pedir(r, "POST", "/rh/afastamentos", `{"vinculo_id":"`+uuid.NewString()+`","tipo":"outro","inicio":"2030-01-01","fim":"2030-01-02"}`), "afastamento sem vínculo")
	af := id(t, pedir(r, "POST", "/rh/afastamentos", `{"vinculo_id":"`+vinc+`","tipo":"outro","inicio":"2030-01-01","fim":"2030-01-02"}`))
	espera(400, pedir(r, "POST", "/rh/afastamentos/x/decidir", `{"status":"aprovado"}`), "decidir id")
	espera(400, pedir(r, "POST", "/rh/afastamentos/"+af+"/decidir", "{"), "decidir json")
	espera(404, pedir(r, "POST", "/rh/afastamentos/"+uuid.NewString()+"/decidir", `{"status":"aprovado"}`), "decidir inexistente")
	espera(200, pedir(r, "POST", "/rh/afastamentos/"+af+"/decidir", `{"status":"recusado"}`), "decidir")

	// Dependentes para o IRRF.
	conj := dbtest.Pessoa(t, pool)
	espera(400, pedir(r, "GET", "/rh/pessoas/x/dependentes", ""), "dependentes id")
	espera(500, pedir(fora, "GET", "/rh/pessoas/"+pes.String()+"/dependentes", ""), "dependentes fora")
	espera(400, pedir(r, "POST", "/rh/dependentes", "{"), "dependente json")
	espera(422, pedir(r, "POST", "/rh/dependentes", `{"servidor_pessoa_id":"`+pes.String()+`","dependente_pessoa_id":"`+conj.String()+`","parentesco":"filho","inicio":"2026-01-01"}`), "filho sem nascimento")
	dep := id(t, pedir(r, "POST", "/rh/dependentes", `{"servidor_pessoa_id":"`+pes.String()+`","dependente_pessoa_id":"`+conj.String()+`","parentesco":"conjuge","inicio":"2026-01-01"}`))
	espera(200, pedir(r, "GET", "/rh/pessoas/"+pes.String()+"/dependentes", ""), "dependentes")
	espera(400, pedir(r, "POST", "/rh/dependentes/x/encerrar", `{"fim":"2026-06-30"}`), "encerrar id")
	espera(400, pedir(r, "POST", "/rh/dependentes/"+dep+"/encerrar", "{"), "encerrar json")
	espera(422, pedir(r, "POST", "/rh/dependentes/"+dep+"/encerrar", `{"fim":"2025-01-01"}`), "encerrar antes do início")
	espera(200, pedir(r, "POST", "/rh/dependentes/"+dep+"/encerrar", `{"fim":"2026-06-30"}`), "encerrar")
	espera(201, pedir(r, "POST", "/rh/dependentes", `{"servidor_pessoa_id":"`+pes.String()+`","dependente_pessoa_id":"`+dbtest.Pessoa(t, pool).String()+`","parentesco":"pais","deduz_irrf":false,"inicio":"2026-01-01"}`), "dependente sem dedução")
}

type emissor struct{}

func (emissor) EmitirPortariaAfastamento(context.Context, database.DBTX, domain.Vinculo, string, domain.Afastamento) error {
	return nil
}

func TestModulo(t *testing.T) {
	m := rh.New(modkit.Deps{Pool: dbtest.Pool(t), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Outbox: outbox.NewWriter("nova.rh")})
	m.ComPortarias(emissor{})
	if mf := m.Manifest(); mf.Key != rh.Key || mf.DefaultEnabled || len(mf.Permissions) != 2 {
		t.Fatalf("%+v", mf)
	}
	r := chi.NewRouter()
	m.RegisterRoutes(kernel.Routes{Authed: r})
	if w := pedir(r, "GET", "/rh/cargos", ""); w.Code != http.StatusOK {
		t.Fatalf("rota montada: %d", w.Code)
	}
	ws := m.Workers()
	if len(ws) != 1 || ws[0].Name != "rh_afastamentos_sync" {
		t.Fatalf("workers: %+v", ws)
	}
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ws[0].Run(cctx); err != nil {
		t.Fatalf("worker run: %v", err)
	}
}
