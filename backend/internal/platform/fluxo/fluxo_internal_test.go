package fluxo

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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

// linhaOK é uma linha cujo Scan dá certo (deixa os destinos zerados).
type linhaOK struct{}

func (linhaOK) Scan(...any) error { return nil }

// umaLinha é um resultado com uma linha válida.
type umaLinha struct{ lida bool }

func (r *umaLinha) Close()                                       {}
func (r *umaLinha) Err() error                                   { return nil }
func (r *umaLinha) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *umaLinha) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *umaLinha) Scan(...any) error                            { return nil }
func (r *umaLinha) Values() ([]any, error)                       { return nil, nil }
func (r *umaLinha) RawValues() [][]byte                          { return nil }
func (r *umaLinha) Conn() *pgx.Conn                              { return nil }
func (r *umaLinha) Next() bool {
	if r.lida {
		return false
	}
	r.lida = true
	return true
}

// falhaEm faz falhar a n-ésima QueryRow ou o n-ésimo Exec sobre o banco real.
type falhaEm struct {
	database.DBTX
	row, exec   int
	nRow, nExec int
}

func (f *falhaEm) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	f.nRow++
	if f.nRow == f.row {
		return dbtest.Fail{}.QueryRow(ctx, sql)
	}
	return f.DBTX.QueryRow(ctx, sql, args...)
}

func (f *falhaEm) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.nExec++
	if f.nExec == f.exec {
		return pgconn.CommandTag{}, dbtest.ErrInjected
	}
	return f.DBTX.Exec(ctx, sql, args...)
}

func ptr(v float64) *float64 { return &v }

func etapaUsuario(nome string, u uuid.UUID) Etapa {
	return Etapa{Nome: nome, AprovadorTipo: AprovadorUsuario, AprovadorRef: u.String()}
}

func TestValidacoes(t *testing.T) {
	ctx := context.Background()
	st := NewStore(dbtest.Pool(t))
	ok := Etapa{Nome: "x", AprovadorTipo: AprovadorChefiaImediata}
	casos := []Definicao{
		{Tipo: "X", Nome: "x", Etapas: []Etapa{ok}},
		{Tipo: "t.ok", Etapas: []Etapa{ok}},
		{Tipo: "t.ok", Nome: "x"},
		{Tipo: "t.ok", Nome: "x", Etapas: []Etapa{{AprovadorTipo: AprovadorChefiaImediata}}},
		{Tipo: "t.ok", Nome: "x", Etapas: []Etapa{{Nome: "x", AprovadorTipo: "x"}}},
		{Tipo: "t.ok", Nome: "x", Etapas: []Etapa{{Nome: "x", AprovadorTipo: AprovadorUsuario}}},
		{Tipo: "t.ok", Nome: "x", Etapas: []Etapa{{Nome: "x", AprovadorTipo: AprovadorChefiaImediata, PrazoDiasUteis: -1}}},
		{Tipo: "t.ok", Nome: "x", Etapas: []Etapa{{Nome: "x", AprovadorTipo: AprovadorChefiaImediata, AoVencer: "x"}}},
	}
	for i, d := range casos {
		if _, err := st.SalvarDefinicao(ctx, d); !errors.Is(err, ErrInvalido) {
			t.Errorf("caso %d aceito: %v", i, err)
		}
	}
	for nome, d := range map[string]Delegacao{
		"sem delegante": {DelegadoID: uuid.New(), Inicio: "2026-01-01", Fim: "2026-01-02"},
		"para si":       {DeleganteID: uuid.Nil, DelegadoID: uuid.Nil},
		"mesmo usuário": func() Delegacao { u := uuid.New(); return Delegacao{DeleganteID: u, DelegadoID: u} }(),
		"data inválida": {DeleganteID: uuid.New(), DelegadoID: uuid.New(), Inicio: "x", Fim: "2026-01-02"},
		"fim antes":     {DeleganteID: uuid.New(), DelegadoID: uuid.New(), Inicio: "2026-01-02", Fim: "2026-01-01"},
	} {
		if _, err := st.CriarDelegacao(ctx, d); !errors.Is(err, ErrInvalido) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	if _, err := st.Iniciar(ctx, st.db, IniciarPedido{Tipo: "x"}); !errors.Is(err, ErrInvalido) {
		t.Error("iniciar sem referência")
	}
	for _, d := range []string{"x", DecisaoRecusado} {
		if _, err := st.Decidir(ctx, st.db, uuid.New(), uuid.New(), d, ""); !errors.Is(err, ErrInvalido) {
			t.Errorf("decisão %q sem justificativa", d)
		}
	}
	if d := somarDiasUteis(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), 1, nil); d.Weekday() != time.Monday {
		t.Errorf("sexta + 1 dia útil = segunda, veio %v", d.Weekday())
	}
	// Pula feriado nacional ou cadastrado na segunda-feira (2026-12-14) → terça (2026-12-15).
	feriados := map[string]bool{"2026-12-14": true}
	if d := somarDiasUteis(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), 1, feriados); d.Format(time.DateOnly) != "2026-12-15" {
		t.Errorf("sexta + 1 dia útil com feriado na segunda = 2026-12-15, veio %s", d.Format(time.DateOnly))
	}
}

func TestFalhasDoBanco(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	def := Definicao{Tipo: "t.f", Nome: "x", Etapas: []Etapa{{Nome: "x", AprovadorTipo: AprovadorChefiaImediata, Ordem: 1, AoVencer: AoVencerAvisar}}}
	erros := map[string]error{}
	_, erros["upsert"] = salvarDefinicaoTx(ctx, dbtest.Fail{}, def)
	_, erros["limpar etapas"] = salvarDefinicaoTx(ctx, &dbtest.Seq{Row: linhaOK{}}, def)
	_, erros["gravar etapa"] = salvarDefinicaoTx(ctx, &falhaEm{DBTX: pool, row: 2}, Definicao{Tipo: "t.f." + uuid.NewString()[:6], Nome: "x", Etapas: def.Etapas})
	fechado := dbtest.Pool(t)
	fechado.Close()
	_, erros["begin"] = NewStore(fechado).SalvarDefinicao(ctx, def)
	for nome, st := range map[string]*Store{"fail": {db: dbtest.Fail{}}, "scan": {db: dbtest.ScanFail{}}, "rows": {db: dbtest.RowsErr{}}} {
		_, erros[nome+" listar definições"] = st.ListarDefinicoes(ctx)
		_, erros[nome+" listar delegações"] = st.ListarDelegacoes(ctx, uuid.New())
		_, erros[nome+" etapas"] = listarEtapas(ctx, st.db, uuid.New())
		_, erros[nome+" obter definição"] = st.ObterDefinicao(ctx, st.db, "x")
		_, erros[nome+" obter instância"] = st.ObterInstancia(ctx, st.db, uuid.New())
		_, erros[nome+" carregar feriados"] = carregarFeriados(ctx, st.db, nil, "2026-01-01", "2026-01-10")
	}
	_, erros["criar delegação"] = (&Store{db: dbtest.Fail{}}).CriarDelegacao(ctx, Delegacao{DeleganteID: uuid.New(), DelegadoID: uuid.New(), Inicio: "2026-01-01", Fim: "2026-01-02"})
	_, erros["etapas da listagem"] = (&Store{db: &dbtest.Seq{Queries: []dbtest.QueryResult{{Rows: &umaLinha{}}, {Err: dbtest.ErrInjected}}}}).ListarDefinicoes(ctx)
	_, erros["etapas da definição"] = (&Store{}).ObterDefinicao(ctx, &dbtest.Seq{Row: linhaOK{}}, "x")
	_, erros["decisões da instância"] = (&Store{}).ObterInstancia(ctx, &dbtest.Seq{Row: linhaOK{}}, uuid.New())
	_, erros["leitura das decisões"] = (&Store{}).ObterInstancia(ctx, &dbtest.Seq{Row: linhaOK{}, Queries: []dbtest.QueryResult{{Rows: dbtest.BadRows()}}}, uuid.New())
	for nome, err := range erros {
		if err == nil || errors.Is(err, ErrNaoEncontrado) {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

func TestMotor(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	sol, chefe, subst, dir, outro := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)
	st := NewStore(pool).WithChefia(func(_ context.Context, u uuid.UUID) (uuid.UUID, error) {
		switch u {
		case sol:
			return chefe, nil
		case outro:
			return uuid.Nil, errors.New("sem lotação")
		}
		return uuid.Nil, nil
	})
	novoTipo := func() string { return "t.m" + strings.ReplaceAll(uuid.NewString()[:8], "-", "") }
	salvar := func(tipo string, ativo bool, etapas ...Etapa) {
		t.Helper()
		if _, err := st.SalvarDefinicao(ctx, Definicao{Tipo: tipo, Nome: "x", Ativo: ativo, Etapas: etapas}); err != nil {
			t.Fatal(err)
		}
	}
	iniciar := func(tipo string, quem uuid.UUID, valor *float64) Instancia {
		t.Helper()
		i, err := st.Iniciar(ctx, pool, IniciarPedido{Tipo: tipo, ReferenciaID: "r", SolicitanteID: quem, Valor: valor})
		if err != nil {
			t.Fatal(err)
		}
		return i
	}

	if _, err := st.Iniciar(ctx, pool, IniciarPedido{Tipo: "nao.existe", ReferenciaID: "r", SolicitanteID: sol}); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("definição inexistente")
	}
	inativo := novoTipo()
	salvar(inativo, false, etapaUsuario("x", dir))
	if _, err := st.Iniciar(ctx, pool, IniciarPedido{Tipo: inativo, ReferenciaID: "r", SolicitanteID: sol}); !errors.Is(err, ErrInvalido) {
		t.Error("definição inativa")
	}

	// chefia → diretoria acima de 10 mil (com prazo) → perfil de unidade
	tipo := novoTipo()
	salvar(tipo, true,
		Etapa{Nome: "Chefia", AprovadorTipo: AprovadorChefiaImediata},
		Etapa{Nome: "Diretoria", AprovadorTipo: AprovadorUsuario, AprovadorRef: dir.String(), AlcadaValorMin: ptr(10000), PrazoDiasUteis: 2, AoVencer: AoVencerEscalar},
		Etapa{Nome: "Unidade", AprovadorTipo: AprovadorPerfilUnidade, AprovadorRef: "gestor"},
	)
	if i := iniciar(tipo, sol, nil); i.EtapaAtual != 1 || i.Status != StatusEmAndamento {
		t.Fatalf("%+v", i)
	}
	if _, err := st.Iniciar(ctx, pool, IniciarPedido{Tipo: tipo, ReferenciaID: "r", SolicitanteID: uuid.New()}); err == nil {
		t.Error("solicitante inexistente")
	}

	grande := iniciar(tipo, sol, ptr(50000))
	if _, err := st.Decidir(ctx, pool, uuid.New(), chefe, DecisaoAprovado, ""); !errors.Is(err, ErrNaoEncontrado) {
		t.Error("instância inexistente")
	}
	if _, err := st.Decidir(ctx, pool, grande.ID, sol, DecisaoAprovado, ""); !errors.Is(err, ErrNaoAutorizado) {
		t.Error("solicitante decide o próprio pedido")
	}
	if _, err := st.Decidir(ctx, pool, grande.ID, outro, DecisaoAprovado, ""); !errors.Is(err, ErrNaoAutorizado) {
		t.Error("quem não é a chefia nem delegado")
	}
	// delegação da chefia para o substituto
	if _, err := st.CriarDelegacao(ctx, Delegacao{DeleganteID: chefe, DelegadoID: subst, Inicio: time.Now().AddDate(0, 0, -1).Format("2006-01-02"), Fim: time.Now().AddDate(0, 0, 1).Format("2006-01-02")}); err != nil {
		t.Fatal(err)
	}
	if l, err := st.ListarDelegacoes(ctx, subst); err != nil || len(l) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	i, err := st.Decidir(ctx, pool, grande.ID, subst, DecisaoAprovado, "")
	if err != nil || i.EtapaAtual != 2 || len(i.Decisoes) != 1 || i.Decisoes[0].EmNomeDeID == nil {
		t.Fatalf("decisão delegada: %+v %v", i, err)
	}
	if i, err = st.Decidir(ctx, pool, grande.ID, dir, DecisaoAprovado, ""); err != nil || i.EtapaAtual != 3 || i.Decisoes[1].PrazoEm == nil {
		t.Fatalf("diretoria com prazo: %+v %v", i, err)
	}
	if i, err = st.Decidir(ctx, pool, grande.ID, outro, DecisaoAprovado, ""); err != nil || i.Status != StatusAprovado {
		t.Fatalf("perfil de unidade encerra: %+v %v", i, err)
	}
	if _, err := st.Decidir(ctx, pool, grande.ID, dir, DecisaoAprovado, ""); !errors.Is(err, ErrEncerrado) {
		t.Error("instância encerrada")
	}

	semValor := iniciar(tipo, sol, nil)
	if i, err := st.Decidir(ctx, pool, semValor.ID, chefe, DecisaoAprovado, ""); err != nil || i.EtapaAtual != 3 {
		t.Fatalf("sem valor, a etapa de alçada é pulada: %+v %v", i, err)
	}

	pequeno := iniciar(tipo, sol, ptr(10))
	if i, err := st.Decidir(ctx, pool, pequeno.ID, chefe, DecisaoRecusado, "sem verba"); err != nil || i.Status != StatusRecusado {
		t.Fatalf("recusa: %+v %v", i, err)
	}

	// chefia sem resolvedor, com erro do resolvedor e com aprovador_ref inválido
	semChefia := &Store{pool: pool, db: pool}
	x := iniciar(tipo, sol, nil)
	if _, err := semChefia.Decidir(ctx, pool, x.ID, chefe, DecisaoAprovado, ""); !errors.Is(err, ErrNaoAutorizado) {
		t.Error("sem resolvedor de chefia")
	}
	if _, err := st.Decidir(ctx, pool, iniciar(tipo, outro, nil).ID, chefe, DecisaoAprovado, ""); !errors.Is(err, ErrNaoAutorizado) {
		t.Error("resolvedor falhou")
	}
	refRuim := novoTipo()
	salvar(refRuim, true, Etapa{Nome: "x", AprovadorTipo: AprovadorUsuario, AprovadorRef: "não-é-uuid"})
	if _, err := st.Decidir(ctx, pool, iniciar(refRuim, sol, nil).ID, chefe, DecisaoAprovado, ""); !errors.Is(err, ErrInvalido) {
		t.Error("aprovador_ref inválido")
	}

	// sem etapa aplicável: aprova na abertura; etapas trocadas depois: encerrada
	alcada := novoTipo()
	salvar(alcada, true, Etapa{Nome: "x", AprovadorTipo: AprovadorUsuario, AprovadorRef: dir.String(), AlcadaValorMin: ptr(100)})
	if i := iniciar(alcada, sol, ptr(1)); i.Status != StatusAprovado || i.EtapaAtual != 0 {
		t.Fatalf("aprovado direto: %+v", i)
	}
	trocada := iniciar(alcada, sol, ptr(500))
	salvar(alcada, true, Etapa{Nome: "x", AprovadorTipo: AprovadorUsuario, AprovadorRef: dir.String(), AlcadaValorMin: ptr(1000)})
	if _, err := st.Decidir(ctx, pool, trocada.ID, dir, DecisaoAprovado, ""); !errors.Is(err, ErrEncerrado) {
		t.Error("nenhuma etapa aplicável")
	}

	// falhas no meio da decisão
	for nome, db := range map[string]database.DBTX{
		"delegação": &falhaEm{DBTX: pool, row: 2},
		"decisão":   &falhaEm{DBTX: pool, exec: 1},
		"instância": &falhaEm{DBTX: pool, exec: 2},
		"leitura":   &dbtest.Seq{Row: linhaOK{}},
	} {
		alvo := iniciar(tipo, sol, nil)
		if _, err := st.Decidir(ctx, db, alvo.ID, outro, DecisaoAprovado, ""); err == nil {
			t.Errorf("%s: erro engolido", nome)
		}
	}
	direto := novoTipo()
	salvar(direto, true, etapaUsuario("x", dir))
	for nome, db := range map[string]database.DBTX{
		"decisão":   &falhaEm{DBTX: pool, exec: 1},
		"instância": &falhaEm{DBTX: pool, exec: 2},
		"etapas":    &falhaQuery{DBTX: pool, alvo: 2},
	} {
		if _, err := st.Decidir(ctx, db, iniciar(direto, sol, nil).ID, dir, DecisaoAprovado, ""); err == nil {
			t.Errorf("%s (usuário): erro engolido", nome)
		}
	}
	// Feriado cadastrado em public.feriados entra em carregarFeriados e falha na 3ª Query propaga em Decidir.
	if _, err := pool.Exec(ctx, `INSERT INTO public.feriados (data, nome, tipo) VALUES ('2026-12-14', 'Feriado Teste Fluxo', 'municipal') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM public.feriados WHERE nome = 'Feriado Teste Fluxo'`)
	})
	fer, err := carregarFeriados(ctx, pool, nil, "2026-12-10", "2026-12-31")
	if err != nil || !fer["2026-12-14"] || !fer["2026-12-25"] {
		t.Fatalf("carregarFeriados: err=%v fer=%v", err, fer)
	}
	comPrazo := novoTipo()
	salvar(comPrazo, true, Etapa{Nome: "Prazo", AprovadorTipo: AprovadorUsuario, AprovadorRef: dir.String(), PrazoDiasUteis: 2, AoVencer: AoVencerAvisar})
	if _, err := st.Decidir(ctx, &falhaQuery{DBTX: pool, alvo: 3}, iniciar(comPrazo, sol, nil).ID, dir, DecisaoAprovado, ""); err == nil {
		t.Errorf("feriados: erro engolido")
	}
}

// falhaQuery faz falhar a N-ésima Query (na decisão: 1ª decisões, 2ª etapas, 3ª feriados).
type falhaQuery struct {
	database.DBTX
	n    int
	alvo int
}

func (f *falhaQuery) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.n++
	if f.n == f.alvo {
		return nil, dbtest.ErrInjected
	}
	return f.DBTX.Query(ctx, sql, args...)
}

func TestRotas(t *testing.T) {
	pool := dbtest.Pool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sol, dir, gestor, curioso := dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool), dbtest.User(t, pool)
	st := NewStore(pool)
	montar := func(st *Store, id *auth.Identity) http.Handler {
		r := chi.NewRouter()
		if id != nil {
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					next.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), *id)))
				})
			})
		}
		NewHandlers(st, log).RegisterRoutes(r)
		return r
	}
	adm := montar(st, &auth.Identity{Subject: "a", UserID: gestor, Permissions: []string{string(auth.PermParametrosManage)}})
	doSol := montar(st, &auth.Identity{Subject: "s", UserID: sol})
	doDir := montar(st, &auth.Identity{Subject: "d", UserID: dir})
	doCurioso := montar(st, &auth.Identity{Subject: "c", UserID: curioso})
	anonimo := montar(st, nil)
	fora := montar(&Store{pool: pool, db: dbtest.Fail{}}, &auth.Identity{Subject: "a", UserID: gestor, Permissions: []string{string(auth.PermParametrosManage)}})

	tipo := "t.r" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	ctx := context.Background()
	if _, err := st.SalvarDefinicao(ctx, Definicao{Tipo: tipo, Nome: "x", Ativo: true, Etapas: []Etapa{etapaUsuario("x", dir)}}); err != nil {
		t.Fatal(err)
	}
	inst, err := st.Iniciar(ctx, pool, IniciarPedido{Tipo: tipo, ReferenciaID: "r", SolicitanteID: sol})
	if err != nil {
		t.Fatal(err)
	}
	decidida, err := st.Iniciar(ctx, pool, IniciarPedido{Tipo: tipo, ReferenciaID: "r2", SolicitanteID: sol})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Decidir(ctx, pool, decidida.ID, dir, DecisaoAprovado, ""); err != nil {
		t.Fatal(err)
	}
	pedir := func(h http.Handler, metodo, url, corpo string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(metodo, url, strings.NewReader(corpo))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	hoje, amanha := time.Now().Format("2006-01-02"), time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	for _, c := range []struct {
		h      http.Handler
		metodo string
		url    string
		corpo  string
		want   int
	}{
		{adm, "GET", "/fluxos/definicoes", "", 200},
		{fora, "GET", "/fluxos/definicoes", "", 500},
		{adm, "PUT", "/fluxos/definicoes/" + tipo + "b", `{"nome":"x","etapas":[{"nome":"x","aprovador_tipo":"chefia_imediata"}]}`, 200},
		{adm, "PUT", "/fluxos/definicoes/" + tipo + "c", `{"nome":"x","ativo":false,"etapas":[{"nome":"x","aprovador_tipo":"chefia_imediata"}]}`, 200},
		{adm, "PUT", "/fluxos/definicoes/X", `{"nome":"x","etapas":[{"nome":"x","aprovador_tipo":"chefia_imediata"}]}`, 422},
		{adm, "PUT", "/fluxos/definicoes/" + tipo, "{", 400},
		{adm, "GET", "/fluxos/delegacoes", "", 200},
		{fora, "GET", "/fluxos/delegacoes", "", 500},
		{anonimo, "GET", "/fluxos/delegacoes", "", 401},
		{adm, "POST", "/fluxos/delegacoes", `{"delegado_id":"` + dir.String() + `","inicio":"` + hoje + `","fim":"` + amanha + `"}`, 201},
		{adm, "POST", "/fluxos/delegacoes", `{"delegado_id":"` + gestor.String() + `","inicio":"` + hoje + `","fim":"` + amanha + `"}`, 422},
		{adm, "POST", "/fluxos/delegacoes", `{"delegado_id":"` + uuid.NewString() + `","inicio":"` + hoje + `","fim":"` + amanha + `"}`, 422},
		{adm, "POST", "/fluxos/delegacoes", "{", 400},
		{anonimo, "POST", "/fluxos/delegacoes", `{}`, 401},
		{anonimo, "GET", "/fluxos/instancias/" + inst.ID.String(), "", 401},
		{adm, "GET", "/fluxos/instancias/x", "", 400},
		{adm, "GET", "/fluxos/instancias/" + uuid.NewString(), "", 404},
		{adm, "GET", "/fluxos/instancias/" + inst.ID.String(), "", 200},
		{doSol, "GET", "/fluxos/instancias/" + inst.ID.String(), "", 200},
		{doCurioso, "GET", "/fluxos/instancias/" + inst.ID.String(), "", 403},
		{doCurioso, "GET", "/fluxos/instancias/" + decidida.ID.String(), "", 403},
		{doDir, "GET", "/fluxos/instancias/" + decidida.ID.String(), "", 200},
	} {
		if w := pedir(c.h, c.metodo, c.url, c.corpo); w.Code != c.want {
			t.Errorf("%s %s: %d (esperado %d) %s", c.metodo, c.url, w.Code, c.want, w.Body.String())
		}
	}
	var env struct{ Data []Definicao }
	_ = json.Unmarshal(pedir(adm, "GET", "/fluxos/definicoes", "").Body.Bytes(), &env)
	if len(env.Data) == 0 {
		t.Error("definições vazias")
	}
}
