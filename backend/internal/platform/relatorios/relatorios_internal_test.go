package relatorios

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func def(chave, modulo string) Definicao {
	return Definicao{Chave: chave, Modulo: modulo, Titulo: "x", Permissao: "teste:read", Colunas: []Coluna{{Chave: "a", Rotulo: "A"}}}
}

func linhas(v any) GeradorFunc {
	return func(context.Context, map[string]string) ([]map[string]any, error) {
		return []map[string]any{{"a": v}}, nil
	}
}

func TestMotor(t *testing.T) {
	ctx := context.Background()
	defer func() {
		if recover() == nil {
			t.Error("registrar sem permissão deve entrar em pânico")
		}
	}()
	e := NewEngine(nil)
	e.Registrar(def("ok", "m1"), linhas(1))
	e.Registrar(def("off", "m2"), linhas(1))
	e.Registrar(def("func", "m1"), linhas(func() {}))
	e.Registrar(def("erro", "m1"), func(context.Context, map[string]string) ([]map[string]any, error) {
		return nil, errors.New("consulta falhou")
	})
	e.ComModulos(func(m string) bool { return m == "m1" })
	if c := e.Catalogo(); len(c) != 3 {
		t.Errorf("módulo desligado some do catálogo: %+v", c)
	}
	if _, err := e.Gerar(ctx, "ok", "xml", nil, nil); !errors.Is(err, ErrFormatoInvalido) {
		t.Error("formato inválido")
	}
	if _, err := e.Gerar(ctx, "off", "", nil, nil); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("módulo desligado não gera")
	}
	if _, err := e.Gerar(ctx, "func", FormatoJSON, nil, nil); err == nil {
		t.Error("valor que não vira JSON")
	}
	if _, err := e.Gerar(ctx, "erro", FormatoCSV, nil, nil); err == nil {
		t.Error("erro do gerador")
	}
	if r, err := e.Gerar(ctx, "ok", "", nil, nil); err != nil || r.Filename != "ok.csv" {
		t.Errorf("CSV por padrão, sem histórico: %+v %v", r, err)
	}
	e.Registrar(Definicao{Chave: "sem"}, linhas(1))
}

func TestHistoricoComBancoFora(t *testing.T) {
	ctx := context.Background()
	for nome, db := range map[string]*Engine{"fail": {db: dbtest.Fail{}}, "scan": {db: dbtest.ScanFail{}}} {
		if _, err := db.Historico(ctx); err == nil {
			t.Errorf("%s: erro engolido", nome)
		}
	}
}

// Sem trilha no histórico, a exportação não é entregue (falha fechada).
func TestGerarSemHistoricoNaoEntrega(t *testing.T) {
	ctx := context.Background()
	e := &Engine{db: dbtest.Fail{}, regs: map[string]registro{}}
	e.Registrar(def("ok", "m1"), linhas(1))
	if r, err := e.Gerar(ctx, "ok", FormatoJSON, nil, nil); err == nil || r.Dados != nil {
		t.Fatalf("histórico falhou e o relatório saiu: %+v %v", r, err)
	}
	pool := dbtest.Pool(t)
	e = NewEngine(pool)
	e.Registrar(def("ok", "m1"), linhas(1))
	fantasma := uuid.New() // ator que não existe em users: a FK recusa
	if _, err := e.Gerar(ctx, "ok", FormatoJSON, nil, &fantasma); err == nil {
		t.Fatal("ator inexistente: execução sem registro foi entregue")
	}
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e := NewEngine(pool)
	chave := "t." + uuid.NewString()[:8]
	e.Registrar(def(chave, "m1"), linhas(1))
	e.Registrar(def(chave+".erro", "m1"), func(context.Context, map[string]string) ([]map[string]any, error) {
		return nil, errors.New("x")
	})
	e.Registrar(def(chave+".some", "m3"), linhas(1))
	// m3 está ligado na checagem do handler e desligado na geração.
	var chamadas atomic.Int32
	e.ComModulos(func(m string) bool {
		if m != "m3" {
			return true
		}
		return chamadas.Add(1)%2 == 1
	})
	usuario := dbtest.User(t, pool)
	montar := func(e *Engine, perms ...string) http.Handler {
		r := chi.NewRouter()
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				id := auth.Identity{Subject: "r", UserID: usuario, Permissions: perms}
				next.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
			})
		})
		NewHandlers(e, log).RegisterRoutes(r)
		return r
	}
	leitor, estranho := montar(e, "teste:read"), montar(e)
	fora := montar(&Engine{db: dbtest.Fail{}, regs: map[string]registro{}}, "teste:read")
	pedir := func(h http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	for _, c := range []struct {
		h      http.Handler
		metodo string
		url    string
		corpo  string
		want   int
	}{
		{leitor, "GET", "/relatorios/", "", 200},
		{leitor, "POST", "/relatorios/" + chave + "/gerar", `{"formato":"json"}`, 200},
		{leitor, "GET", "/relatorios/historico", "", 200},
		{fora, "GET", "/relatorios/historico", "", 500},
		{leitor, "POST", "/relatorios/" + chave + "/gerar", "{", 400},
		{leitor, "POST", "/relatorios/x/gerar", `{}`, 404},
		{estranho, "POST", "/relatorios/" + chave + "/gerar", `{}`, 403},
		{leitor, "POST", "/relatorios/" + chave + ".erro/gerar", `{}`, 500},
	} {
		if w := pedir(c.h, c.metodo, c.url, c.corpo); w.Code != c.want {
			t.Errorf("%s %s: %d (esperado %d) %s", c.metodo, c.url, w.Code, c.want, w.Body.String())
		}
	}
	chamadas.Store(0)
	if w := pedir(leitor, "POST", "/relatorios/"+chave+".some/gerar", `{}`); w.Code != http.StatusNotFound {
		t.Errorf("módulo desligado no meio da geração: %d", w.Code)
	}
	if w := pedir(leitor, "GET", "/relatorios/historico", ""); !strings.Contains(w.Body.String(), chave) {
		t.Error("execução não apareceu no histórico de quem pode ver")
	}
	// o histórico só mostra execuções que o usuário pode ver
	w := pedir(estranho, "GET", "/relatorios/historico", "")
	if strings.Contains(w.Body.String(), chave) {
		t.Error("histórico vazou relatório sem permissão")
	}
}
