package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/compras/application"
	"github.com/yurythx/scap/internal/modules/compras/domain"
	"github.com/yurythx/scap/internal/modules/compras/infrastructure"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type env struct {
	t                  *testing.T
	pool               *pgxpool.Pool
	ent                uuid.UUID
	solicitante, chefe context.Context
}

func novoEnv(t *testing.T) *env {
	pool := dbtest.Pool(t)
	return &env{t: t, pool: pool, ent: dbtest.Entidade(t, pool),
		solicitante: auth.WithIdentity(context.Background(), auth.Identity{Subject: "s", UserID: uuid.New()}),
		chefe:       auth.WithIdentity(context.Background(), auth.Identity{Subject: "c", UserID: uuid.New()}),
	}
}

func (e *env) svc(repo domain.Repository) *application.Service {
	return application.NewService(e.pool, repo, outbox.NewWriter("nova.compras"))
}

func (e *env) real() *application.Service { return e.svc(infrastructure.NewRepository()) }

func (e *env) req(valor float64, aprovar bool) domain.Requisicao {
	e.t.Helper()
	r, err := e.real().CriarRequisicao(e.solicitante, domain.Requisicao{EntidadeID: e.ent, PerfilContratacao: "lei_14133", Objeto: "x", ValorEstimado: valor})
	if err != nil {
		e.t.Fatal(err)
	}
	if aprovar {
		if r, err = e.real().DecidirRequisicao(e.chefe, r.ID, "aprovada"); err != nil {
			e.t.Fatal(err)
		}
	}
	return r
}

func (e *env) cot(req uuid.UUID, forn uuid.UUID, valor float64) {
	e.t.Helper()
	if _, err := e.real().RegistrarCotacao(e.solicitante, domain.Cotacao{RequisicaoID: req, FornecedorPessoaID: forn, ValorTotal: valor}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) ordem(valor float64) domain.OrdemFornecimento {
	e.t.Helper()
	r := e.req(valor, true)
	f := dbtest.Pessoa(e.t, e.pool)
	e.cot(r.ID, f, valor)
	o, err := e.real().EmitirOrdem(e.solicitante, domain.OrdemFornecimento{RequisicaoID: r.ID, FornecedorPessoaID: f, ValorTotal: valor})
	if err != nil {
		e.t.Fatal(err)
	}
	return o
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	e := novoEnv(t)
	type op = func(*application.Service) error
	ops := map[string]func() op{
		"ListRequisicoes": func() op {
			return func(s *application.Service) error { _, err := s.ListRequisicoes(e.chefe); return err }
		},
		"Criar": func() op {
			return func(s *application.Service) error {
				_, err := s.CriarRequisicao(e.solicitante, domain.Requisicao{EntidadeID: e.ent, PerfilContratacao: "privado", Objeto: "x", ValorEstimado: 1})
				return err
			}
		},
		"Decidir": func() op {
			r := e.req(10, false)
			return func(s *application.Service) error {
				_, err := s.DecidirRequisicao(e.chefe, r.ID, "aprovada")
				return err
			}
		},
		"ListCotacoes": func() op {
			return func(s *application.Service) error { _, err := s.ListCotacoes(e.chefe, nil); return err }
		},
		"Cotacao": func() op {
			r := e.req(10, false)
			f := dbtest.Pessoa(t, e.pool)
			return func(s *application.Service) error {
				_, err := s.RegistrarCotacao(e.chefe, domain.Cotacao{RequisicaoID: r.ID, FornecedorPessoaID: f, ValorTotal: 5})
				return err
			}
		},
		"ListOrdens": func() op { return func(s *application.Service) error { _, err := s.ListOrdens(e.chefe); return err } },
		"Emitir": func() op {
			r := e.req(10, true)
			f := dbtest.Pessoa(t, e.pool)
			e.cot(r.ID, f, 10)
			return func(s *application.Service) error {
				_, err := s.EmitirOrdem(e.chefe, domain.OrdemFornecimento{RequisicaoID: r.ID, FornecedorPessoaID: f, ValorTotal: 4})
				return err
			}
		},
		"ListMedicoes": func() op {
			return func(s *application.Service) error { _, err := s.ListMedicoes(e.chefe, nil); return err }
		},
		"Medicao": func() op {
			o := e.ordem(10)
			return func(s *application.Service) error {
				_, err := s.RegistrarMedicao(e.chefe, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-10", ValorMedido: 4})
				return err
			}
		},
	}
	for nome, o := range ops {
		probe := &faultRepo{inner: infrastructure.NewRepository()}
		if err := o()(e.svc(probe)); err != nil {
			t.Fatalf("%s sem falha: %v", nome, err)
		}
		for i := range probe.trace {
			for _, veneno := range []bool{false, true} {
				r := &faultRepo{inner: infrastructure.NewRepository()}
				if veneno {
					r.poisonAt = i + 1
				} else {
					r.failAt = i + 1
				}
				if err := o()(e.svc(r)); err == nil && !r.noTx {
					t.Errorf("%s: falha (veneno=%v) na chamada %d (%s) foi engolida", nome, veneno, i+1, probe.trace[i])
				}
			}
		}
	}
}

func TestRequisicaoECotacao(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	for _, r := range []domain.Requisicao{{ValorEstimado: 0}, {ValorEstimado: 1}} {
		if _, err := s.CriarRequisicao(context.Background(), r); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("requisição inválida aceita: %+v", r)
		}
	}
	sol := uuid.New()
	if r, err := s.CriarRequisicao(context.Background(), domain.Requisicao{EntidadeID: e.ent, PerfilContratacao: "privado", Objeto: "x", ValorEstimado: 1, SolicitanteID: sol}); err != nil || r.SolicitanteID != sol {
		t.Fatalf("solicitante informado: %+v %v", r, err)
	}
	r := e.req(10, false)
	if _, err := s.DecidirRequisicao(e.chefe, r.ID, "x"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("status inválido")
	}
	if _, err := s.DecidirRequisicao(e.solicitante, r.ID, "aprovada"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("solicitante aprovando a própria requisição")
	}
	if _, err := s.DecidirRequisicao(context.Background(), r.ID, "aprovada"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("aprovação sem ator")
	}
	if _, err := s.DecidirRequisicao(e.solicitante, r.ID, "cancelada"); err != nil {
		t.Fatalf("solicitante pode cancelar: %v", err)
	}
	if _, err := s.DecidirRequisicao(e.chefe, r.ID, "aprovada"); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("decidir requisição encerrada")
	}
	f := dbtest.Pessoa(t, e.pool)
	if _, err := s.RegistrarCotacao(e.chefe, domain.Cotacao{RequisicaoID: r.ID, FornecedorPessoaID: f, ValorTotal: 1}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("cotação em requisição cancelada")
	}
	for _, c := range []domain.Cotacao{{ValorTotal: 0}, {ValorTotal: 1, PrazoEntregaDias: -1}} {
		if _, err := s.RegistrarCotacao(e.chefe, c); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("cotação inválida aceita: %+v", c)
		}
	}
}

func TestOrdemNasceDaCotacaoVencedora(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	emitir := func(req, forn uuid.UUID, v float64) error {
		_, err := s.EmitirOrdem(e.chefe, domain.OrdemFornecimento{RequisicaoID: req, FornecedorPessoaID: forn, ValorTotal: v})
		return err
	}
	if err := emitir(uuid.New(), uuid.New(), 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("valor zero")
	}
	pend := e.req(100, false)
	if err := emitir(pend.ID, uuid.New(), 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("requisição não aprovada")
	}
	r := e.req(100, true)
	f1, f2 := dbtest.Pessoa(t, e.pool), dbtest.Pessoa(t, e.pool)
	e.cot(r.ID, f1, 100)
	e.cot(r.ID, f2, 90)
	if err := emitir(r.ID, dbtest.Pessoa(t, e.pool), 1); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("fornecedor sem cotação")
	}
	if err := emitir(r.ID, f2, 95); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("valor acima da cotação")
	}
	if err := emitir(r.ID, f2, 60); err != nil {
		t.Fatal(err)
	}
	if err := emitir(r.ID, f1, 10); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("outra cotação já venceu")
	}
	if err := emitir(r.ID, f2, 50); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("soma acima do aprovado")
	}
}

func TestMedicoes(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	o := e.ordem(10)
	med := func(v float64) error {
		_, err := s.RegistrarMedicao(e.chefe, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-10", ValorMedido: v})
		return err
	}
	if err := med(0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("valor zero")
	}
	if err := med(11); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("acima do total da ordem")
	}
	if err := med(4); err != nil {
		t.Fatal(err)
	}
	if err := med(6); err != nil {
		t.Fatal(err)
	}
	if err := med(1); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("ordem concluída")
	}
	l, err := s.ListMedicoes(e.chefe, &o.ID)
	if err != nil || len(l) != 2 {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestMapError(t *testing.T) {
	var ae *apperrors.Error
	if application.MapError(nil) != nil {
		t.Fatal("nil")
	}
	for _, err := range []error{domain.ErrNotFound, domain.ErrConflict, domain.ErrForbidden, domain.ErrInvalid} {
		if !errors.As(application.MapError(err), &ae) {
			t.Errorf("%v não mapeado", err)
		}
	}
	boom := errors.New("x")
	if application.MapError(boom) != boom {
		t.Fatal("desconhecido passa adiante")
	}
}
