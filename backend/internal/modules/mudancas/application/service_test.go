package application_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/mudancas/application"
	"github.com/yurythx/scap/internal/modules/mudancas/domain"
	"github.com/yurythx/scap/internal/modules/mudancas/transport"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

var errFalha = errors.New("falha")

func admin() auth.Identity { return auth.Identity{Roles: []string{auth.RoleAdmin}, UserID: uuid.New()} }

func com(u uuid.UUID, perms ...string) auth.Identity {
	return auth.Identity{UserID: uuid.New(), Scopes: []auth.Scope{{UnidadeID: &u, Permissions: perms, Unidades: []uuid.UUID{u}}}}
}

type repo struct {
	m       domain.Mudanca
	falha   map[string]bool
	ligado  bool
	ligados []domain.Vinculo
	ocupada bool
}

func (r repo) err(m string) error {
	if r.falha[m] {
		return errFalha
	}
	return nil
}
func (r repo) List(context.Context, database.DBTX, domain.Filtro) ([]domain.Mudanca, error) {
	return []domain.Mudanca{}, r.err("List")
}
func (r repo) Get(context.Context, database.DBTX, uuid.UUID) (domain.Mudanca, error) {
	return r.m, r.err("Get")
}
func (r repo) Travar(context.Context, database.DBTX, uuid.UUID) error { return r.err("Travar") }
func (r repo) Insert(_ context.Context, _ database.DBTX, m domain.Mudanca) (domain.Mudanca, error) {
	return m, r.err("Insert")
}
func (r repo) Update(context.Context, database.DBTX, domain.Mudanca) error { return r.err("Update") }
func (r repo) Aprovacoes(context.Context, database.DBTX, uuid.UUID) ([]domain.Aprovacao, error) {
	return []domain.Aprovacao{}, r.err("Aprovacoes")
}
func (r repo) InsertAprovacao(context.Context, database.DBTX, uuid.UUID, domain.Aprovacao) error {
	return r.err("InsertAprovacao")
}
func (r repo) Vinculos(context.Context, database.DBTX, uuid.UUID) ([]domain.Vinculo, error) {
	if err := r.err("Vinculos"); err != nil {
		return nil, err
	}
	if r.ligados != nil {
		return r.ligados, nil
	}
	return []domain.Vinculo{}, nil
}
func (r repo) Vincular(context.Context, database.DBTX, uuid.UUID, domain.Vinculo, uuid.UUID) (bool, error) {
	return r.ligado, r.err("Vincular")
}
func (r repo) Desvincular(context.Context, database.DBTX, uuid.UUID, string, uuid.UUID) (bool, error) {
	return r.ligado, r.err("Desvincular")
}
func (r repo) JanelaOcupada(context.Context, database.DBTX, *uuid.UUID, time.Time, time.Time) (bool, error) {
	return r.ocupada, r.err("JanelaOcupada")
}
func (r repo) ListCongelamentos(context.Context, database.DBTX, domain.Filtro) ([]domain.Congelamento, error) {
	return []domain.Congelamento{}, r.err("ListCongelamentos")
}
func (r repo) InsertCongelamento(_ context.Context, _ database.DBTX, c domain.Congelamento) (domain.Congelamento, error) {
	return c, r.err("InsertCongelamento")
}
func (r repo) DeleteCongelamento(context.Context, database.DBTX, uuid.UUID) error {
	return r.err("DeleteCongelamento")
}

type eventos struct{ err error }

func (e eventos) Write(context.Context, pgx.Tx, string, string, string, uuid.UUID, any) error {
	return e.err
}

type portas struct {
	alvo  domain.Alvo
	err   error
	ligar bool
}

func (p portas) Disponivel(string) bool { return p.ligar }
func (p portas) Consultar(context.Context, database.DBTX, string, uuid.UUID) (domain.Alvo, error) {
	return p.alvo, p.err
}

type produtos struct {
	unidade *uuid.UUID
	err     error
}

func (p produtos) Consultar(context.Context, database.DBTX, uuid.UUID) (*uuid.UUID, error) {
	return p.unidade, p.err
}

func TestMapError(t *testing.T) {
	for _, err := range []error{domain.ErrNaoEncontrado, domain.ErrEntradaInvalida, domain.ErrTipoInvalido, domain.ErrForaDoEscopo,
		domain.ErrUnidadeInexistente, domain.ErrTransicaoInvalida, domain.ErrNaoEditavel, domain.ErrSemJanela, domain.ErrSemReversao,
		domain.ErrSemParecer, domain.ErrSemResultado, domain.ErrAutoAprovacao, domain.ErrVinculoInvalido, domain.ErrVinculoInexistente,
		domain.ErrDeOutraUnidade, domain.ErrIntegracaoDesligada, domain.ErrMudancaEncerrada, domain.ErrCongelada, domain.ErrRiscoDivergente} {
		var app *apperrors.Error
		if !errors.As(application.MapError(err), &app) {
			t.Errorf("%v", err)
		}
	}
	if application.MapError(nil) != nil || application.MapError(errFalha) != errFalha {
		t.Fatal("nil e desconhecido")
	}
}

func TestRegras(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	u, outra := uuid.New(), uuid.New()
	ini := time.Now().Add(time.Hour)
	fim := ini.Add(time.Hour)
	in := domain.Entrada{Titulo: "Trocar fonte", Tipo: domain.TipoNormal, Risco: "baixo", PlanoReversao: "voltar",
		InicioPlanejado: &ini, FimPlanejado: &fim, UnidadeID: &u, ProdutoID: &u}
	gestor, aprovador := com(u, "mudancas:manage"), com(u, "mudancas:aprovar")
	base, _ := domain.Nova(in, gestor.UserID)
	ok := produtos{unidade: &u}
	svc := func(r repo, p domain.Portas, pr domain.Produtos, e eventos) *application.Service {
		return application.NewService(pool, r, e, p, pr)
	}
	falhando := func(ms ...string) repo {
		r := repo{m: base, falha: map[string]bool{}, ligado: true}
		for _, m := range ms {
			r.falha[m] = true
		}
		return r
	}

	// Leitura.
	if lista, err := svc(falhando(), nil, ok, eventos{}).Listar(ctx, auth.Identity{}, application.FiltroEntrada{}); err != nil || len(lista) != 0 {
		t.Fatal("sem cobertura")
	}
	if _, err := svc(falhando(), nil, ok, eventos{}).Listar(ctx, aprovador, application.FiltroEntrada{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc(falhando("List"), nil, ok, eventos{}).Listar(ctx, admin(), application.FiltroEntrada{}); err == nil {
		t.Fatal("lista")
	}
	for _, m := range []string{"Get", "Aprovacoes", "Vinculos"} {
		if _, err := svc(falhando(m), nil, ok, eventos{}).Obter(ctx, gestor, base.ID); err == nil {
			t.Errorf("obter com falha em %s", m)
		}
	}
	if _, err := svc(falhando(), nil, ok, eventos{}).Obter(ctx, com(outra, "mudancas:manage"), base.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatal("fora do escopo")
	}

	// Criação.
	if _, err := svc(falhando(), nil, ok, eventos{}).Criar(ctx, gestor, domain.Entrada{}); !errors.Is(err, domain.ErrEntradaInvalida) {
		t.Fatal(err)
	}
	if _, err := svc(falhando(), nil, ok, eventos{}).Criar(ctx, aprovador, in); !errors.Is(err, domain.ErrForaDoEscopo) {
		t.Fatal(err)
	}
	if _, err := svc(falhando(), nil, nil, eventos{}).Criar(ctx, gestor, in); !errors.Is(err, domain.ErrIntegracaoDesligada) {
		t.Fatal(err)
	}
	if _, err := svc(falhando(), nil, produtos{err: errFalha}, eventos{}).Criar(ctx, gestor, in); !errors.Is(err, errFalha) {
		t.Fatal(err)
	}
	if _, err := svc(falhando(), nil, produtos{unidade: &outra}, eventos{}).Criar(ctx, gestor, in); !errors.Is(err, domain.ErrDeOutraUnidade) {
		t.Fatal(err)
	}
	if _, err := svc(falhando("Insert"), nil, ok, eventos{}).Criar(ctx, gestor, in); err == nil {
		t.Fatal("insert")
	}

	// alterar.
	for _, m := range []string{"Travar", "Get"} {
		if _, err := svc(falhando(m), nil, ok, eventos{}).Transicionar(ctx, gestor, base.ID, domain.Cancelada, "", false); err == nil {
			t.Errorf("alterar com falha em %s", m)
		}
	}
	if _, err := svc(falhando(), nil, ok, eventos{}).Transicionar(ctx, com(outra, "mudancas:manage"), base.ID, domain.Cancelada, "", false); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatal("outra unidade")
	}
	if _, err := svc(falhando("Update"), nil, ok, eventos{}).Transicionar(ctx, gestor, base.ID, domain.EmAvaliacao, "", false); err == nil {
		t.Fatal("update da passagem")
	}
	avaliacao := falhando("InsertAprovacao")
	avaliacao.m.Estado = domain.EmAvaliacao
	if _, err := svc(avaliacao, nil, ok, eventos{}).Transicionar(ctx, aprovador, base.ID, domain.Aprovada, "", false); err == nil {
		t.Fatal("registro da decisão")
	}

	// Edição.
	if _, err := svc(falhando(), nil, ok, eventos{}).Atualizar(ctx, aprovador, base.ID, in); !errors.Is(err, domain.ErrForaDoEscopo) {
		t.Fatal("aprovador não edita")
	}
	if _, err := svc(falhando(), nil, ok, eventos{}).Atualizar(ctx, gestor, base.ID, domain.Entrada{}); !errors.Is(err, domain.ErrEntradaInvalida) {
		t.Fatal(err)
	}
	fora := in
	fora.UnidadeID = &outra
	if _, err := svc(falhando(), nil, ok, eventos{}).Atualizar(ctx, gestor, base.ID, fora); !errors.Is(err, domain.ErrForaDoEscopo) {
		t.Fatal("mover para fora")
	}
	if _, err := svc(falhando(), nil, nil, eventos{}).Atualizar(ctx, gestor, base.ID, in); !errors.Is(err, domain.ErrIntegracaoDesligada) {
		t.Fatal("produto na edição")
	}
	if _, err := svc(falhando("Update"), nil, ok, eventos{}).Atualizar(ctx, gestor, base.ID, in); err != nil {
		t.Fatalf("edição sem mudança não grava: %v", err)
	}
	mudada := in
	mudada.Risco = "alto"
	if _, err := svc(falhando("Update"), nil, ok, eventos{}).Atualizar(ctx, gestor, base.ID, mudada); err == nil {
		t.Fatal("update")
	}

	// Vínculos.
	alvo := uuid.New()
	vincular := func(r repo, p domain.Portas, quem auth.Identity, tipo string, ligar bool) error {
		_, err := svc(r, p, ok, eventos{}).Vincular(ctx, quem, base.ID, tipo, alvo, ligar)
		return err
	}
	disponivel := portas{ligar: true, alvo: domain.Alvo{Rotulo: "x", UnidadeID: &u, Tipo: "incidente"}}
	if err := vincular(falhando(), disponivel, aprovador, domain.VinculoAtivo, true); !errors.Is(err, domain.ErrForaDoEscopo) {
		t.Fatal("aprovador não vincula")
	}
	if err := vincular(falhando(), disponivel, gestor, "cometa", true); !errors.Is(err, domain.ErrVinculoInvalido) {
		t.Fatal(err)
	}
	cancelada := falhando()
	cancelada.m.Estado = domain.Cancelada
	if err := vincular(cancelada, disponivel, gestor, domain.VinculoAtivo, true); !errors.Is(err, domain.ErrMudancaEncerrada) {
		t.Fatal(err)
	}
	for nome, p := range map[string]domain.Portas{
		"sem portas":    nil,
		"desligado":     portas{},
		"inexistente":   portas{ligar: true, err: domain.ErrVinculoInexistente},
		"outra unidade": portas{ligar: true, alvo: domain.Alvo{UnidadeID: &outra}},
	} {
		if err := vincular(falhando(), p, gestor, domain.VinculoAtivo, true); err == nil {
			t.Errorf("vínculo %s", nome)
		}
	}
	if err := vincular(falhando(), portas{ligar: true, alvo: domain.Alvo{UnidadeID: &u, Tipo: "requisicao"}}, gestor, domain.VinculoIncidente, true); !errors.Is(err, domain.ErrVinculoInvalido) {
		t.Fatal("requisição não se liga")
	}
	if err := vincular(falhando("Vincular"), disponivel, gestor, domain.VinculoIncidente, true); err == nil {
		t.Fatal("vincular")
	}
	if err := vincular(falhando("Desvincular"), disponivel, gestor, domain.VinculoAtivo, false); err == nil {
		t.Fatal("desvincular")
	}
	if _, err := svc(falhando(), disponivel, ok, eventos{errFalha}).Vincular(ctx, gestor, base.ID, domain.VinculoAtivo, alvo, true); err == nil {
		t.Fatal("evento do vínculo")
	}
	semMudar := falhando()
	semMudar.ligado = false
	if err := vincular(semMudar, disponivel, gestor, domain.VinculoAtivo, false); err != nil {
		t.Fatal("desvincular o que não havia não é erro")
	}
}

type efeitos struct {
	err     error
	tipos   []string
	entrega domain.Entrega
}

func (e *efeitos) Resolver(_ context.Context, _ database.DBTX, tipo string, _ uuid.UUID, _ domain.Resolucao) (domain.Entrega, error) {
	e.tipos = append(e.tipos, tipo)
	return e.entrega, e.err
}

func TestCascataNaMesmaTransacao(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	u := uuid.New()
	gestor := com(u, "mudancas:manage")
	base, err := domain.Nova(domain.Entrada{Titulo: "Trocar fonte", Tipo: domain.TipoPadrao, Risco: "baixo", UnidadeID: &u}, gestor.UserID)
	if err != nil {
		t.Fatal(err)
	}
	base.Estado = domain.EmExecucao
	inc, prob, ativo := uuid.New(), uuid.New(), uuid.New()
	r := repo{m: base, ligados: []domain.Vinculo{
		{Tipo: domain.VinculoAtivo, AlvoID: ativo},
		{Tipo: domain.VinculoProblema, AlvoID: prob},
		{Tipo: domain.VinculoIncidente, AlvoID: inc},
	}}
	svc := application.NewService(pool, r, eventos{}, nil, nil)
	if _, err := svc.Transicionar(ctx, gestor, base.ID, domain.Concluida, "", true); !errors.Is(err, domain.ErrCascataIndisponivel) {
		t.Fatalf("sem efeitos: %v", err)
	}
	var app *apperrors.Error
	if !errors.As(application.MapError(&domain.VinculoRecusado{Mensagem: "parada"}), &app) || app.Status != http.StatusConflict {
		t.Fatalf("recusa: %+v", app)
	}
	entregou := false
	fx := &efeitos{entrega: func(context.Context) { entregou = true }}
	if _, err := svc.ComEfeitos(fx).Transicionar(ctx, gestor, base.ID, domain.Concluida, "", true); err != nil {
		t.Fatal(err)
	}
	if !entregou || len(fx.tipos) != 2 || fx.tipos[0] != domain.VinculoIncidente || fx.tipos[1] != domain.VinculoProblema {
		t.Fatalf("efeitos: %+v entregou=%v", fx.tipos, entregou)
	}
	fx.err = &domain.VinculoRecusado{Mensagem: "a solicitação #3 está aberta; só se conclui a partir do atendimento"}
	fx.tipos = nil
	entregou = false
	if _, err := svc.Transicionar(ctx, gestor, base.ID, domain.Concluida, "", true); !errors.As(err, &app) {
		t.Fatal(err)
	}
	if entregou {
		t.Fatal("recusa não entrega aviso")
	}
	fx.tipos = nil
	if _, err := svc.Transicionar(ctx, gestor, base.ID, domain.Concluida, "", false); err != nil || len(fx.tipos) != 0 {
		t.Fatal("sem o pedido, os vínculos ficam")
	}
	outro := uuid.New()
	mesmo := repo{m: base, ligados: []domain.Vinculo{
		{Tipo: domain.VinculoIncidente, AlvoID: inc},
		{Tipo: domain.VinculoIncidente, AlvoID: outro},
	}, falha: map[string]bool{"Vinculos": true}}
	if _, err := application.NewService(pool, mesmo, eventos{}, nil, nil).ComEfeitos(fx).Transicionar(ctx, gestor, base.ID, domain.Concluida, "", true); err == nil {
		t.Fatal("vínculos")
	}
	mesmo.falha = nil
	fx.err = nil
	fx.tipos = nil
	if _, err := application.NewService(pool, mesmo, eventos{}, nil, nil).ComEfeitos(fx).Transicionar(ctx, gestor, base.ID, domain.Concluida, "", true); err != nil || len(fx.tipos) != 2 {
		t.Fatalf("mesmo tipo: %v %v", err, fx.tipos)
	}
}

type quadro struct{ err error }

func (q quadro) Mapa(context.Context, database.DBTX, string) (map[string][]string, error) {
	return nil, q.err
}

func TestJanelaECongelamento(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	u := uuid.New()
	ini := time.Now().Add(time.Hour)
	fim := ini.Add(time.Hour)
	in := domain.Entrada{Titulo: "Trocar fonte", Tipo: domain.TipoNormal, Risco: "baixo", PlanoReversao: "voltar",
		InicioPlanejado: &ini, FimPlanejado: &fim, UnidadeID: &u}
	gestor := com(u, "mudancas:manage")
	base, err := domain.Nova(in, gestor.UserID)
	if err != nil {
		t.Fatal(err)
	}
	ocupada := repo{m: base, ocupada: true}
	svc := application.NewService(pool, ocupada, eventos{}, nil, produtos{unidade: &u})
	if _, err := svc.Criar(ctx, gestor, in); !errors.Is(err, domain.ErrCongelada) {
		t.Fatal(err)
	}
	if _, err := svc.Atualizar(ctx, gestor, base.ID, in); !errors.Is(err, domain.ErrCongelada) {
		t.Fatal(err)
	}
	if _, err := svc.Transicionar(ctx, gestor, base.ID, domain.EmAvaliacao, "", false); !errors.Is(err, domain.ErrCongelada) {
		t.Fatal(err)
	}

	livre := application.NewService(pool, repo{m: base}, eventos{}, nil, produtos{unidade: &u})
	livre.ComPassagens(quadro{errFalha})
	if _, err := livre.Listar(ctx, gestor, application.FiltroEntrada{}); err == nil {
		t.Fatal("mapa da lista")
	}
	if _, err := livre.Obter(ctx, gestor, base.ID); err == nil {
		t.Fatal("mapa do obter")
	}
	if _, err := livre.Transicionar(ctx, gestor, base.ID, domain.Cancelada, "", false); err == nil {
		t.Fatal("mapa da passagem")
	}

	vazio := application.NewService(pool, repo{}, eventos{}, nil, nil)
	if lista, err := vazio.ListarCongelamentos(ctx, auth.Identity{}); err != nil || len(lista) != 0 {
		t.Fatalf("sem escopo: %v %v", lista, err)
	}
	if _, err := vazio.CriarCongelamento(ctx, gestor, &u, ini, ini, "recesso"); !errors.Is(err, domain.ErrEntradaInvalida) {
		t.Fatal(err)
	}
	if _, err := vazio.CriarCongelamento(ctx, com(u, "mudancas:aprovar"), &u, ini, fim, "recesso"); !errors.Is(err, domain.ErrForaDoEscopo) {
		t.Fatal(err)
	}
	quebrado := application.NewService(pool, repo{falha: map[string]bool{"InsertCongelamento": true}}, eventos{}, nil, nil)
	if _, err := quebrado.CriarCongelamento(ctx, gestor, &u, ini, fim, "recesso"); err == nil {
		t.Fatal("insert")
	}
	criado, err := vazio.CriarCongelamento(ctx, gestor, &u, ini, fim, " recesso ")
	if err != nil || criado.Motivo != "recesso" {
		t.Fatalf("criar: %+v %v", criado, err)
	}
	if err := vazio.ExcluirCongelamento(ctx, auth.Identity{}, criado.ID); !errors.Is(err, domain.ErrForaDoEscopo) {
		t.Fatal(err)
	}
	if err := application.NewService(pool, repo{falha: map[string]bool{"DeleteCongelamento": true}}, eventos{}, nil, nil).ExcluirCongelamento(ctx, gestor, criado.ID); err == nil {
		t.Fatal("delete")
	}
	if err := vazio.ExcluirCongelamento(ctx, gestor, criado.ID); err != nil {
		t.Fatal(err)
	}
}

func TestCongelamentosHTTP(t *testing.T) {
	pool := dbtest.Pool(t)
	h := transport.NewHandlers(application.NewService(pool, repo{}, eventos{}, nil, nil), slog.New(slog.DiscardHandler))
	r := chi.NewRouter()
	r.Get("/mudancas/congelamentos", h.ListarCongelamentos)
	r.Post("/mudancas/congelamentos", h.CriarCongelamento)
	r.Delete("/mudancas/congelamentos/{id}", h.ExcluirCongelamento)
	u := uuid.New()
	gestor := com(u, "mudancas:manage")
	pedir := func(method, target, body string, id auth.Identity) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(auth.WithIdentity(req.Context(), id))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	falho := transport.NewHandlers(application.NewService(pool, repo{falha: map[string]bool{"ListCongelamentos": true}}, eventos{}, nil, nil), slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), admin()))
	falho.ListarCongelamentos(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("lista: %d", rec.Code)
	}
	corpo := `{"unidade_id":"` + u.String() + `","inicio":"2026-12-01T00:00:00Z","fim":"2026-12-02T00:00:00Z","motivo":"recesso"}`
	if rec := pedir(http.MethodPost, "/mudancas/congelamentos", corpo, com(u, "mudancas:aprovar")); rec.Code != http.StatusForbidden {
		t.Fatalf("criar sem gestão: %d %s", rec.Code, rec.Body.String())
	}
	if rec := pedir(http.MethodPost, "/mudancas/congelamentos", corpo, gestor); rec.Code != http.StatusCreated {
		t.Fatalf("criar: %d %s", rec.Code, rec.Body.String())
	}
	if rec := pedir(http.MethodDelete, "/mudancas/congelamentos/nao-e-uuid", "", gestor); rec.Code < 400 {
		t.Fatalf("id: %d", rec.Code)
	}
	if rec := pedir(http.MethodDelete, "/mudancas/congelamentos/"+uuid.NewString(), "", gestor); rec.Code != http.StatusNoContent {
		t.Fatalf("excluir: %d %s", rec.Code, rec.Body.String())
	}
}

func TestHandlersComFalha(t *testing.T) {
	r := repo{falha: map[string]bool{"List": true}}
	h := transport.NewHandlers(application.NewService(nil, r, eventos{}, nil, nil), slog.New(slog.DiscardHandler))
	req := httptest.NewRequest(http.MethodGet, "/mudancas", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), admin()))
	rec := httptest.NewRecorder()
	h.Listar(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
}
