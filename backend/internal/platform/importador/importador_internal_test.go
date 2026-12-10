package importador

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

type linhaOK struct{}

func (linhaOK) Scan(...any) error { return nil }

// txFalha envolve uma transação real e faz falhar a n-ésima QueryRow, Query ou Exec.
type txFalha struct {
	pgx.Tx
	row, query, exec    int
	nRow, nQuery, nExec int
	rows                pgx.Rows // resultado da Query que "falha", se dado
}

func (t *txFalha) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	t.nRow++
	if t.nRow == t.row {
		return dbtest.Fail{}.QueryRow(ctx, sql)
	}
	return t.Tx.QueryRow(ctx, sql, args...)
}

func (t *txFalha) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	t.nQuery++
	if t.nQuery == t.query {
		if t.rows != nil {
			return t.rows, nil
		}
		return nil, dbtest.ErrInjected
	}
	return t.Tx.Query(ctx, sql, args...)
}

func (t *txFalha) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.nExec++
	if t.nExec == t.exec {
		return pgconn.CommandTag{}, dbtest.ErrInjected
	}
	return t.Tx.Exec(ctx, sql, args...)
}

func cnpj() string {
	d := make([]int, 14)
	for i := range 12 {
		d[i] = rand.IntN(10)
	}
	for idx, pesos := range [][]int{{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}, {6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}} {
		s := 0
		for i, w := range pesos {
			s += d[i] * w
		}
		if r := s % 11; r >= 2 {
			d[12+idx] = 11 - r
		}
	}
	out := ""
	for _, x := range d {
		out += fmt.Sprint(x)
	}
	return out
}

func TestDocumentosEDatas(t *testing.T) {
	for range 300 { // cobre os restos 10 (CPF) e < 2 (CNPJ) dos dígitos
		if _, ok := ValidarCPFOuCNPJ(dbtest.CPF()); !ok {
			t.Fatal("CPF válido recusado")
		}
		if _, ok := ValidarCPFOuCNPJ(cnpj()); !ok {
			t.Fatal("CNPJ válido recusado")
		}
	}
	for _, ruim := range []string{"111.111.111-11", "123.456.789-00", "123.456.789-10", "11.111.111/1111-11", "12.345.678/0001-00", "12.345.678/0001-91", "123"} {
		if _, ok := ValidarCPFOuCNPJ(ruim); ok {
			t.Errorf("%s aceito", ruim)
		}
	}
	if validarCPF("1") || validarCNPJ("1") {
		t.Error("tamanho errado")
	}
	for raw, want := range map[string]bool{"2026-01-10": true, "2026-01-10T00:00:00": true, "1899-12-30": false, "3332-01-01": false, "x": false} {
		if ValidarDataPlausivel(raw) != want {
			t.Errorf("%s", raw)
		}
	}
	norm, motivo := normalizarEValidar(map[string]any{"CPF": "123", "documento": " ", "dt_x": "1800-01-01", "n": 1, "nome": " A "})
	if motivo == "" || norm["nome"] != "A" || norm["n"] != 1 {
		t.Errorf("%v %q", norm, motivo)
	}
}

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	st := NewStore(pool)
	st.RegisterExecutor("x", nil)
	if len(st.executores) != 0 {
		t.Error("executor nulo registrado")
	}
	req := PrepararPedido{Origem: "o", EntidadeDestino: "t.f", Itens: []ItemBruto{{ChaveOrigem: "1", Dados: map[string]any{"a": "b"}}}}
	lote, err := st.PrepararLote(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	execOK := func(context.Context, pgx.Tx, string, map[string]any) (string, error) { return "d", nil }
	em := func(f func(pgx.Tx) error) error {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		return f(tx)
	}
	casos := map[string]func(pgx.Tx) error{
		"criar lote":   func(tx pgx.Tx) error { _, err := prepararTx(ctx, &txFalha{Tx: tx, row: 1}, "o", "d", req); return err },
		"gravar linha": func(tx pgx.Tx) error { _, err := prepararTx(ctx, &txFalha{Tx: tx, exec: 1}, "o", "d", req); return err },
		"totais":       func(tx pgx.Tx) error { _, err := prepararTx(ctx, &txFalha{Tx: tx, row: 2}, "o", "d", req); return err },
		"obter lote": func(tx pgx.Tx) error {
			_, err := st.efetivarTx(ctx, &txFalha{Tx: tx, row: 1}, lote.ID, execOK)
			return err
		},
		"listar válidos": func(tx pgx.Tx) error {
			_, err := st.efetivarTx(ctx, &txFalha{Tx: tx, query: 1}, lote.ID, execOK)
			return err
		},
		"ler válido": func(tx pgx.Tx) error {
			_, err := st.efetivarTx(ctx, &txFalha{Tx: tx, query: 1, rows: dbtest.BadRows()}, lote.ID, execOK)
			return err
		},
		"fim dos válidos": func(tx pgx.Tx) error {
			_, err := st.efetivarTx(ctx, &txFalha{Tx: tx, query: 1, rows: dbtest.ErrRows()}, lote.ID, execOK)
			return err
		},
		"marcar efetivado": func(tx pgx.Tx) error {
			_, err := st.efetivarTx(ctx, &txFalha{Tx: tx, exec: 1}, lote.ID, execOK)
			return err
		},
		"executor": func(tx pgx.Tx) error {
			_, err := st.efetivarTx(ctx, tx, lote.ID, func(context.Context, pgx.Tx, string, map[string]any) (string, error) {
				return "", errors.New("destino recusou")
			})
			return err
		},
		"totais efetivados": func(tx pgx.Tx) error {
			_, err := st.efetivarTx(ctx, &txFalha{Tx: tx, row: 2}, lote.ID, execOK)
			return err
		},
	}
	for nome, f := range casos {
		if err := em(f); err == nil || errors.Is(err, ErrNaoEncontrado) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	for nome, s := range map[string]*Store{"fail": {db: dbtest.Fail{}}, "scan": {db: dbtest.ScanFail{}}} {
		if _, err := s.ListarLotes(ctx); err == nil {
			t.Errorf("%s: listar", nome)
		}
		if _, err := s.ObterLote(ctx, uuid.New()); err == nil || errors.Is(err, ErrNaoEncontrado) {
			t.Errorf("%s: obter", nome)
		}
	}
	for nome, db := range map[string]*dbtest.Seq{
		"consulta dos itens": {Row: linhaOK{}},
		"leitura dos itens":  {Row: linhaOK{}, Queries: []dbtest.QueryResult{{Rows: dbtest.BadRows()}}},
	} {
		if _, err := (&Store{db: db}).ListarItens(ctx, uuid.New(), ""); err == nil {
			t.Errorf("%s: erro engolido", nome)
		}
	}
}

func TestRegras(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	st := NewStore(pool)
	for _, r := range []PrepararPedido{{EntidadeDestino: "d", Itens: []ItemBruto{{}}}, {Origem: "o", Itens: []ItemBruto{{}}}, {Origem: "o", EntidadeDestino: "d"}} {
		if _, err := st.PrepararLote(ctx, r); !errors.Is(err, ErrInvalido) {
			t.Errorf("%+v aceito", r)
		}
	}
	destino := "t." + uuid.NewString()[:8]
	lote, err := st.PrepararLote(ctx, PrepararPedido{Origem: "legado", EntidadeDestino: destino, Itens: []ItemBruto{
		{ChaveOrigem: "1", Dados: map[string]any{"cpf": dbtest.CPF()}},
		{ChaveOrigem: "1", Dados: map[string]any{"cpf": "123"}},
		{ChaveOrigem: "2", Dados: map[string]any{"nome": "ok"}},
		{Dados: map[string]any{"nome": "sem chave"}},
	}})
	if err != nil || lote.TotalValidas != 3 || lote.TotalQuarentena != 1 {
		t.Fatalf("%+v %v", lote, err)
	}
	q, err := st.ListarItens(ctx, lote.ID, ItemQuarentena)
	if err != nil || len(q) != 1 || !strings.Contains(q[0].MotivoQuarentena, "duplicada") || !strings.Contains(q[0].MotivoQuarentena, "inválido") {
		t.Fatalf("motivo acumula documento inválido e chave duplicada: %+v %v", q, err)
	}
	if _, err := st.EfetivarLote(ctx, uuid.New(), nil); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("lote inexistente")
	}
	if _, err := st.EfetivarLote(ctx, lote.ID, nil); !errors.Is(err, ErrInvalido) {
		t.Error("sem executor")
	}
	n := 0
	st.RegisterExecutor(" "+strings.ToUpper(destino)+" ", func(context.Context, pgx.Tx, string, map[string]any) (string, error) {
		n++
		return fmt.Sprint(n), nil
	})
	for range 2 { // idempotente: a segunda efetivação não reaplica
		if l, err := st.EfetivarLote(ctx, lote.ID, nil); err != nil || l.TotalEfetivadas != 3 {
			t.Fatalf("%+v %v", l, err)
		}
	}
	if n != 3 {
		t.Fatalf("executor chamado %d vezes", n)
	}
	if _, err := st.ListarItens(ctx, uuid.New(), ""); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("itens de lote inexistente")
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
				id := auth.Identity{Subject: "i", UserID: usuario, Permissions: []string{string(auth.PermParametrosManage)}}
				next.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
			})
		})
		NewHandlers(st, log).RegisterRoutes(r)
		return r
	}
	st := NewStore(pool)
	destino := "h." + uuid.NewString()[:8]
	st.RegisterExecutor(destino, func(context.Context, pgx.Tx, string, map[string]any) (string, error) { return "x", nil })
	r, fora := montar(st), montar(&Store{db: dbtest.Fail{}})
	pedir := func(h http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	criado := pedir(r, "POST", "/importador/lotes", `{"origem":"o","entidade_destino":"`+destino+`","itens":[{"chave_origem":"1","dados":{"a":"b"}}]}`)
	var env struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(criado.Body.Bytes(), &env)
	semExec := pedir(r, "POST", "/importador/lotes", `{"origem":"o","entidade_destino":"sem.executor","itens":[{"dados":{}}]}`)
	var env2 struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(semExec.Body.Bytes(), &env2)
	for _, c := range []struct {
		h      http.Handler
		metodo string
		url    string
		corpo  string
		want   int
	}{
		{r, "GET", "/importador/lotes", "", 200},
		{fora, "GET", "/importador/lotes", "", 500},
		{r, "POST", "/importador/lotes", "{", 400},
		{r, "POST", "/importador/lotes", `{"origem":" ","entidade_destino":"d","itens":[{"dados":{}}]}`, 422},
		{r, "GET", "/importador/lotes/x", "", 400},
		{r, "GET", "/importador/lotes/" + uuid.NewString(), "", 404},
		{r, "GET", "/importador/lotes/" + env.Data.ID, "", 200},
		{r, "GET", "/importador/lotes/x/itens", "", 400},
		{r, "GET", "/importador/lotes/" + uuid.NewString() + "/itens", "", 404},
		{r, "GET", "/importador/lotes/" + env.Data.ID + "/itens?status=valido", "", 200},
		{r, "POST", "/importador/lotes/x/efetivar", "", 400},
		{r, "POST", "/importador/lotes/" + uuid.NewString() + "/efetivar", "", 404},
		{r, "POST", "/importador/lotes/" + env2.Data.ID + "/efetivar", "", 422},
		{r, "POST", "/importador/lotes/" + env.Data.ID + "/efetivar", "", 200},
		{fora, "GET", "/importador/lotes/" + env.Data.ID, "", 500},
	} {
		if w := pedir(c.h, c.metodo, c.url, c.corpo); w.Code != c.want {
			t.Errorf("%s %s: %d (esperado %d) %s", c.metodo, c.url, w.Code, c.want, w.Body.String())
		}
	}
	if criado.Code != http.StatusCreated {
		t.Fatalf("%d %s", criado.Code, criado.Body.String())
	}
}
