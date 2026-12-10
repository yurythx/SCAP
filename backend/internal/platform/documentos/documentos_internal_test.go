package documentos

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
	"github.com/jackc/pgx/v5"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

// semLinhaDepoisFalha: a 1ª QueryRow não acha linha; as seguintes falham.
type semLinhaDepoisFalha struct {
	dbtest.Fail
	n int
}

type linhaErro struct{ err error }

func (l linhaErro) Scan(...any) error { return l.err }

func (s *semLinhaDepoisFalha) QueryRow(context.Context, string, ...any) pgx.Row {
	s.n++
	if s.n == 1 {
		return linhaErro{pgx.ErrNoRows}
	}
	return linhaErro{dbtest.ErrInjected}
}

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	for nome, st := range map[string]*Store{"fail": {db: dbtest.Fail{}}, "scan": {db: dbtest.ScanFail{}}, "rows": {db: dbtest.RowsErr{}}} {
		erros := map[string]error{}
		_, erros["salvar"] = st.SalvarModelo(ctx, Modelo{Codigo: "m.x", Nome: "x", Tipo: "oficio", TemplateCorpo: "x"})
		_, erros["listar"] = st.ListarModelos(ctx)
		_, erros["modelo da emissão"] = st.Emitir(ctx, EmitirPedido{ModeloCodigo: "m.x", Titulo: "x"})
		_, erros["emitir"] = st.Emitir(ctx, EmitirPedido{Tipo: "oficio", Titulo: "x", Corpo: "x"})
		_, erros["assinar"] = st.RegistrarAssinatura(ctx, uuid.New(), AssinaturaEletronica, "x", "")
		_, erros["obter"] = st.Obter(ctx, uuid.New())
		_, erros["verificar"] = st.VerificarPublico(ctx, "x")
		for op, err := range erros {
			if err == nil || errors.Is(err, ErrNaoEncontrado) {
				t.Errorf("%s/%s: %v", nome, op, err)
			}
		}
	}
}

func TestRegras(t *testing.T) {
	ctx := context.Background()
	st := NewStore(dbtest.Pool(t))
	for _, m := range []Modelo{{Codigo: "X", Nome: "x", Tipo: "oficio", TemplateCorpo: "x"}, {Codigo: "m.ok", Tipo: "oficio", TemplateCorpo: "x"},
		{Codigo: "m.ok", Nome: "x", Tipo: "x", TemplateCorpo: "x"}, {Codigo: "m.ok", Nome: "x", Tipo: "oficio", TemplateCorpo: " "}} {
		if _, err := st.SalvarModelo(ctx, m); !errors.Is(err, ErrInvalido) {
			t.Errorf("modelo inválido aceito: %+v", m)
		}
	}
	cod := "m." + uuid.NewString()[:8]
	if _, err := st.SalvarModelo(ctx, Modelo{Codigo: cod, Nome: "Ofício", Tipo: "oficio", TemplateCorpo: "Senhor {{nome}}", Ativo: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Emitir(ctx, EmitirPedido{ModeloCodigo: "nao.existe", Titulo: "x"}); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("modelo inexistente")
	}
	d, err := st.Emitir(ctx, EmitirPedido{ModeloCodigo: cod, Titulo: "T", Variaveis: map[string]string{"nome": "Fulano"}})
	if err != nil || d.Tipo != "oficio" || d.CorpoRenderizado != "Senhor Fulano" || d.Exercicio == 0 || d.ModeloID == nil {
		t.Fatalf("emissão pelo modelo: %+v %v", d, err)
	}
	if d2, err := st.Emitir(ctx, EmitirPedido{ModeloCodigo: cod, Tipo: "memorando", Titulo: "T", Corpo: "próprio", Exercicio: 2020}); err != nil || d2.Tipo != "memorando" || d2.CorpoRenderizado != "próprio" {
		t.Fatalf("tipo e corpo informados prevalecem: %+v %v", d2, err)
	}
	if _, err := st.Emitir(ctx, EmitirPedido{Tipo: "oficio", Corpo: "x"}); !errors.Is(err, ErrInvalido) {
		t.Error("sem título")
	}
	if _, err := st.RegistrarAssinatura(ctx, d.ID, "x", "y", ""); !errors.Is(err, ErrInvalido) {
		t.Error("tipo de assinatura inválido")
	}
	if _, err := st.RegistrarAssinatura(ctx, uuid.New(), AssinaturaEletronica, "y", ""); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("documento inexistente")
	}
	if a, err := st.RegistrarAssinatura(ctx, d.ID, AssinaturaICPBrasilA3, "Diretor", "AC"); err != nil || a.Status != StatusAssinado {
		t.Fatalf("assinar: %+v %v", a, err)
	}
	if _, err := st.RegistrarAssinatura(ctx, d.ID, AssinaturaEletronica, "Outro", ""); !errors.Is(err, ErrConflito) {
		t.Errorf("reassinatura deveria ser recusada: %v", err)
	}
	if o, _ := st.Obter(ctx, d.ID); o.AssinaturaTitular != "Diretor" {
		t.Errorf("assinatura original sobrescrita: %+v", o)
	}
	if _, err := (&Store{db: &semLinhaDepoisFalha{}}).RegistrarAssinatura(ctx, d.ID, AssinaturaEletronica, "x", ""); !errors.Is(err, dbtest.ErrInjected) {
		t.Errorf("falha ao checar existência: %v", err)
	}
	if _, err := st.Obter(ctx, uuid.New()); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("obter inexistente")
	}
	if _, err := st.VerificarPublico(ctx, "naoexiste"); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("verificar inexistente")
	}
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	usuario := dbtest.User(t, pool)
	montar := func(st *Store) http.Handler {
		r := chi.NewRouter()
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				id := auth.Identity{Subject: "d", UserID: usuario, Permissions: []string{string(auth.PermParametrosManage)}}
				next.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
			})
		})
		h := NewHandlers(st, log)
		h.RegisterRoutes(r)
		h.RegisterPublicRoutes(r)
		return r
	}
	r, fora := montar(NewStore(pool)), montar(&Store{db: dbtest.Fail{}})
	pedir := func(h http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	cod := "r." + uuid.NewString()[:8]
	emitido := pedir(r, "POST", "/documentos/emitir", `{"tipo":"oficio","titulo":"T","corpo":"C"}`)
	var env struct {
		Data struct {
			ID                string `json:"id"`
			CodigoVerificacao string `json:"codigo_verificacao"`
		} `json:"data"`
	}
	_ = json.Unmarshal(emitido.Body.Bytes(), &env)
	for _, c := range []struct {
		h      http.Handler
		metodo string
		url    string
		corpo  string
		want   int
	}{
		{r, "GET", "/documentos/modelos", "", 200},
		{fora, "GET", "/documentos/modelos", "", 500},
		{r, "PUT", "/documentos/modelos/" + cod, `{"nome":"x","tipo":"oficio","template_corpo":"x"}`, 200},
		{r, "PUT", "/documentos/modelos/" + cod + "i", `{"nome":"x","tipo":"oficio","template_corpo":"x","ativo":false}`, 200},
		{r, "PUT", "/documentos/modelos/X", `{"nome":"x","tipo":"oficio","template_corpo":"x"}`, 422},
		{r, "PUT", "/documentos/modelos/" + cod, "{", 400},
		{r, "POST", "/documentos/emitir", "{", 400},
		{r, "POST", "/documentos/emitir", `{"modelo_codigo":"nao.existe","titulo":"T"}`, 404},
		{fora, "POST", "/documentos/emitir", `{"tipo":"oficio","titulo":"T","corpo":"C"}`, 500},
		{r, "GET", "/documentos/" + env.Data.ID, "", 200},
		{r, "GET", "/documentos/x", "", 400},
		{r, "GET", "/documentos/" + uuid.NewString(), "", 404},
		{r, "POST", "/documentos/x/assinar", `{}`, 400},
		{r, "POST", "/documentos/" + env.Data.ID + "/assinar", "{", 400},
		{r, "POST", "/documentos/" + uuid.NewString() + "/assinar", `{"tipo":"eletronica","titular":"x"}`, 404},
		{r, "POST", "/documentos/" + env.Data.ID + "/assinar", `{"tipo":"icp_brasil_a1","titular":"x","certificado":"c"}`, 200},
		{r, "POST", "/documentos/" + env.Data.ID + "/assinar", `{"tipo":"eletronica","titular":"outro"}`, 409},
		{r, "GET", "/documentos/verificar/" + strings.ToLower(env.Data.CodigoVerificacao), "", 200},
		{r, "GET", "/documentos/verificar/nada", "", 404},
	} {
		if w := pedir(c.h, c.metodo, c.url, c.corpo); w.Code != c.want {
			t.Errorf("%s %s: %d (esperado %d) %s", c.metodo, c.url, w.Code, c.want, w.Body.String())
		}
	}
	if emitido.Code != http.StatusCreated {
		t.Fatalf("emitir: %d %s", emitido.Code, emitido.Body.String())
	}
}
