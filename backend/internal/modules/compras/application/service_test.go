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
		"EmitirPublicoPesquisa": func() op {
			r := e.req(70000, true)
			f1, f2, f3 := dbtest.Pessoa(t, e.pool), dbtest.Pessoa(t, e.pool), dbtest.Pessoa(t, e.pool)
			e.cot(r.ID, f1, 70000)
			e.cot(r.ID, f2, 68000)
			e.cot(r.ID, f3, 65000)
			return func(s *application.Service) error {
				_, err := s.EmitirOrdem(e.chefe, domain.OrdemFornecimento{RequisicaoID: r.ID, FornecedorPessoaID: f3, ValorTotal: 65000})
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
		"AtestarMedicao": func() op {
			o := e.ordem(10)
			m, err := e.real().RegistrarMedicao(e.solicitante, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-10", ValorMedido: 4})
			if err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error {
				_, err := s.AtestarMedicao(e.chefe, m.ID, "aprovada")
				return err
			}
		},
		"RecusarMedicao": func() op {
			o := e.ordem(10)
			m, err := e.real().RegistrarMedicao(e.solicitante, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-10", ValorMedido: 4})
			if err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error {
				_, err := s.AtestarMedicao(e.chefe, m.ID, "recusada")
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
	// B5: perfil público acima do limite de dispensa (59.906,02) exige >= 3 cotações.
	rPub := e.req(70000, true)
	fp1, fp2, fp3 := dbtest.Pessoa(t, e.pool), dbtest.Pessoa(t, e.pool), dbtest.Pessoa(t, e.pool)
	e.cot(rPub.ID, fp1, 69000)
	e.cot(rPub.ID, fp2, 68000)
	if err := emitir(rPub.ID, fp2, 68000); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("perfil público com 2 cotações acima do limite deveria falhar: %v", err)
	}
	e.cot(rPub.ID, fp3, 67000)
	if err := emitir(rPub.ID, fp3, 67000); err != nil {
		t.Fatalf("perfil público com 3 cotações deveria emitir: %v", err)
	}
	// Perfil privado acima do limite aceita 1 cotação.
	rPriv, err := s.CriarRequisicao(e.solicitante, domain.Requisicao{EntidadeID: e.ent, PerfilContratacao: "privado", Objeto: "priv", ValorEstimado: 70000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecidirRequisicao(e.chefe, rPriv.ID, "aprovada"); err != nil {
		t.Fatal(err)
	}
	fPriv := dbtest.Pessoa(t, e.pool)
	e.cot(rPriv.ID, fPriv, 70000)
	if err := emitir(rPriv.ID, fPriv, 70000); err != nil {
		t.Fatalf("perfil privado com 1 cotação deveria emitir: %v", err)
	}
}

func TestMedicoes(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	o := e.ordem(10)
	if _, err := s.RegistrarMedicao(e.solicitante, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-10", ValorMedido: 0}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("valor zero")
	}
	if _, err := s.RegistrarMedicao(context.Background(), domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-10", ValorMedido: 1}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("medição sem ator")
	}
	if _, err := s.RegistrarMedicao(e.solicitante, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-10", ValorMedido: 11}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("acima do total da ordem")
	}
	m1, err := s.RegistrarMedicao(e.solicitante, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-10", ValorMedido: 4})
	if err != nil || m1.Status != "aguardando_atesto" {
		t.Fatalf("m1: %+v %v", m1, err)
	}
	m2, err := s.RegistrarMedicao(e.solicitante, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-11", ValorMedido: 6})
	if err != nil {
		t.Fatal(err)
	}
	m3, err := s.RegistrarMedicao(e.solicitante, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-12", ValorMedido: 8})
	if err != nil {
		t.Fatal(err)
	}
	// Validações do atesto do fiscal (art. 117, Lei 14.133).
	if _, err := s.AtestarMedicao(e.chefe, m1.ID, "x"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("status inválido no atesto")
	}
	if _, err := s.AtestarMedicao(context.Background(), m1.ID, "aprovada"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("atesto sem ator")
	}
	if _, err := s.AtestarMedicao(e.solicitante, m1.ID, "aprovada"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("registrador atestando a própria medição")
	}
	if m1At, err := s.AtestarMedicao(e.chefe, m1.ID, "aprovada"); err != nil || m1At.Status != "aprovada" {
		t.Fatalf("atesto m1: %+v %v", m1At, err)
	}
	if _, err := s.AtestarMedicao(e.chefe, m1.ID, "aprovada"); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("re-atestar medição já aprovada")
	}
	// m3 (valor 8) excede o saldo restante da ordem (6) ao tentar atestar.
	if _, err := s.AtestarMedicao(e.chefe, m3.ID, "aprovada"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("atesto acima do saldo restante: %v", err)
	}
	// Aprova m2 (4 + 6 = 10 -> ordem concluída).
	if m2At, err := s.AtestarMedicao(e.chefe, m2.ID, "aprovada"); err != nil || m2At.Status != "aprovada" {
		t.Fatalf("atesto m2: %+v %v", m2At, err)
	}
	// Atestar m3 com ordem já concluída devolve conflito.
	if _, err := s.AtestarMedicao(e.chefe, m3.ID, "aprovada"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("atesto em ordem concluída: %v", err)
	}
	// Recusar m3 é permitido mesmo com ordem concluída.
	if m3Rec, err := s.AtestarMedicao(e.chefe, m3.ID, "recusada"); err != nil || m3Rec.Status != "recusada" {
		t.Fatalf("recusa m3: %+v %v", m3Rec, err)
	}
	if _, err := s.RegistrarMedicao(e.solicitante, domain.Medicao{OrdemID: o.ID, DataMedicao: "2026-01-13", ValorMedido: 1}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("registrar medição em ordem concluída")
	}
	l, err := s.ListMedicoes(e.chefe, &o.ID)
	if err != nil || len(l) != 3 {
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
