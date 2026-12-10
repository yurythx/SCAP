package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/patrimonio/application"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
	"github.com/yurythx/scap/internal/modules/patrimonio/infrastructure"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	ent  uuid.UUID
}

func (e *env) svc(repo domain.Repository) *application.Service {
	return application.NewService(e.pool, repo, outbox.NewWriter("nova.patrimonio"))
}

func (e *env) bem(taxa float64) domain.Bem {
	e.t.Helper()
	b, err := e.svc(infrastructure.NewRepository()).TombarBem(context.Background(), domain.Bem{EntidadeID: e.ent,
		Tombamento: "P-" + uuid.NewString()[:8], Descricao: "Bem", DataAquisicao: "2026-01-01", ValorAquisicao: 1200, TaxaDepreciacaoAnual: taxa}, false)
	if err != nil {
		e.t.Fatal(err)
	}
	return b
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	pool := dbtest.Pool(t)
	e := &env{t: t, pool: pool, ent: dbtest.Entidade(t, pool)}
	ctx := context.Background()
	type op = func() func(*application.Service) error
	mov := func(tipo string) op {
		return func() func(*application.Service) error {
			b := e.bem(10)
			return func(s *application.Service) error {
				_, err := s.RegistrarMovimentacao(ctx, domain.Movimentacao{BemID: b.ID, Tipo: tipo, DataMovimento: "2026-03-01"})
				return err
			}
		}
	}
	ops := map[string]op{
		"ListBens": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListBens(ctx); return err }
		},
		"GetBem": func() func(*application.Service) error {
			b := e.bem(0)
			return func(s *application.Service) error { _, err := s.GetBem(ctx, b.ID); return err }
		},
		"TombarBem": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.TombarBem(ctx, domain.Bem{EntidadeID: e.ent, Tombamento: "F-" + uuid.NewString()[:8], Descricao: "x", DataAquisicao: "2026-01-01", ValorAquisicao: 10}, false)
				return err
			}
		},
		"ListMovimentacoes": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListMovimentacoes(ctx, nil); return err }
		},
		"Depreciacao": mov("depreciacao"),
		"Baixa":       mov("baixa"),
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

func TestRegrasDoPatrimonio(t *testing.T) {
	pool := dbtest.Pool(t)
	e := &env{t: t, pool: pool, ent: dbtest.Entidade(t, pool)}
	ctx := context.Background()
	s := e.svc(infrastructure.NewRepository())
	if _, err := s.TombarBem(ctx, domain.Bem{ValorAquisicao: 0}, false); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("valor zero")
	}
	cpc, err := s.TombarBem(ctx, domain.Bem{EntidadeID: e.ent, Tombamento: "C-" + uuid.NewString()[:8], Descricao: "x", Categoria: "veiculos",
		PadraoContabil: "cpc", DataAquisicao: "2026-01-01", ValorAquisicao: 100, ValorAtual: 0}, true)
	if err != nil || cpc.ValorAtual != 0 || cpc.PadraoContabil != "cpc" {
		t.Fatalf("valor atual informado: %+v %v", cpc, err)
	}
	reg := func(m domain.Movimentacao) (domain.Movimentacao, error) {
		if m.DataMovimento == "" {
			m.DataMovimento = "2026-05-10"
		}
		return s.RegistrarMovimentacao(ctx, m)
	}
	// Transferência com e sem destino.
	b := e.bem(12)
	un, resp := dbtest.Unidade(t, pool), dbtest.Pessoa(t, pool)
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "transferencia", UnidadeDestinoID: &un, ResponsavelDestinoID: &resp}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "transferencia"}); err != nil {
		t.Fatal(err)
	}
	// Quota automática (1200 × 12% / 12 = 12), limitada ao valor atual.
	if m, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "depreciacao"}); err != nil || m.ValorAjuste != 12 {
		t.Fatalf("quota: %+v %v", m, err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "depreciacao", DataMovimento: "2026-05-20"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("segunda quota no mês: %v", err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "reavaliacao", ValorAjuste: 5}); err != nil {
		t.Fatal(err)
	}
	if m, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "depreciacao", DataMovimento: "2026-06-01"}); err != nil || m.ValorAjuste != 5 {
		t.Fatalf("quota limitada ao valor atual: %+v %v", m, err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "depreciacao", DataMovimento: "2026-07-01", ValorAjuste: 1}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("depreciar abaixo de zero: %v", err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "reavaliacao", ValorAjuste: -1}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("reavaliação negativa")
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "inventario"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "outro"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("tipo inválido")
	}
	if m, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "baixa"}); err != nil || m.ValorAjuste != 0 {
		t.Fatalf("baixa: %+v %v", m, err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "inventario"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("bem baixado é imutável")
	}
}

func TestMapError(t *testing.T) {
	var ae *apperrors.Error
	if application.MapError(nil) != nil {
		t.Fatal("nil")
	}
	for _, err := range []error{domain.ErrNotFound, domain.ErrConflict, domain.ErrInvalid} {
		if !errors.As(application.MapError(err), &ae) {
			t.Errorf("%v não mapeado", err)
		}
	}
	boom := errors.New("x")
	if application.MapError(boom) != boom {
		t.Fatal("desconhecido passa adiante")
	}
}
