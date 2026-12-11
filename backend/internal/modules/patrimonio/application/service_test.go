package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/patrimonio/application"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
	"github.com/yurythx/scap/internal/modules/patrimonio/infrastructure"
	"github.com/yurythx/scap/internal/platform/auth"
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
			return func(s *application.Service) error {
				_, _, err := s.ListBens(ctx, domain.FiltroBens{}, pagination.New(1, 10, 0))
				return err
			}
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
			return func(s *application.Service) error {
				_, _, err := s.ListMovimentacoes(ctx, domain.FiltroMovimentacoes{}, pagination.New(1, 10, 0))
				return err
			}
		},
		"Depreciacao": mov("depreciacao"),
		"Baixa":       mov("baixa"),
		"Transferencia": func() func(*application.Service) error {
			b := e.bem(0)
			var un uuid.UUID
			if err := pool.QueryRow(ctx, `INSERT INTO unidades (entidade_id, nome, slug) VALUES ($1, $2, $2) RETURNING id`, e.ent, "f-"+uuid.NewString()[:10]).Scan(&un); err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error {
				_, err := s.RegistrarMovimentacao(ctx, domain.Movimentacao{BemID: b.ID, Tipo: "transferencia", UnidadeDestinoID: &un, DataMovimento: "2026-03-01"})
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
	// Transferência: o destino é obrigatório e a unidade tem de ser da entidade do bem.
	b := e.bem(12)
	unOutra, resp := dbtest.Unidade(t, pool), dbtest.Pessoa(t, pool)
	var un uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO unidades (entidade_id, nome, slug) VALUES ($1, $2, $2) RETURNING id`, e.ent, "u-"+uuid.NewString()[:10]).Scan(&un); err != nil {
		t.Fatal(err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "transferencia", UnidadeDestinoID: &unOutra}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("transferência para unidade de outra entidade: %v", err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "transferencia"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("transferência sem destino: %v", err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "transferencia", UnidadeDestinoID: &un, ResponsavelDestinoID: &resp}); err != nil {
		t.Fatal(err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "transferencia", ResponsavelDestinoID: &resp}); err != nil {
		t.Fatalf("transferência só de responsável: %v", err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "inventario", DataMovimento: "2025-12-31"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("movimentação anterior à aquisição: %v", err)
	}
	if _, err := reg(domain.Movimentacao{BemID: b.ID, Tipo: "inventario", DataMovimento: "10/05/2026"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("data inválida: %v", err)
	}
	if _, err := s.TombarBem(ctx, domain.Bem{EntidadeID: e.ent, UnidadeID: &unOutra, Tombamento: "U-" + uuid.NewString()[:8], Descricao: "x", DataAquisicao: "2026-01-01", ValorAquisicao: 10}, false); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("tombar em unidade de outra entidade: %v", err)
	}
	if nb, err := s.TombarBem(ctx, domain.Bem{EntidadeID: e.ent, UnidadeID: &un, Tombamento: "U-" + uuid.NewString()[:8], Descricao: "x", DataAquisicao: "2026-01-01", ValorAquisicao: 10}, false); err != nil || nb.UnidadeID == nil {
		t.Fatalf("tombar na unidade da entidade: %+v %v", nb, err)
	}

	// ADR 013: escopo na unidade de origem e na de destino; listagens no SQL.
	naUnidade := auth.WithIdentity(ctx, auth.Identity{Scopes: []auth.Scope{{Permissions: []string{"patrimonio:read", "patrimonio:manage"}, EntidadeID: &e.ent, UnidadeID: &un, Unidades: []uuid.UUID{un}}}})
	semUnidade := e.bem(0)
	_, err = s.RegistrarMovimentacao(naUnidade, domain.Movimentacao{BemID: semUnidade.ID, Tipo: "inventario", DataMovimento: "2026-05-10"})
	var ae *apperrors.Error
	if !errors.As(err, &ae) || ae.Status != 403 {
		t.Fatalf("gestor da unidade não age em bem só da entidade: %v", err)
	}
	if _, err := s.RegistrarMovimentacao(naUnidade, domain.Movimentacao{BemID: b.ID, Tipo: "inventario", DataMovimento: "2026-05-10"}); err != nil {
		t.Fatalf("gestor da unidade age em bem da unidade: %v", err)
	}
	var un2 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO unidades (entidade_id, nome, slug) VALUES ($1, $2, $2) RETURNING id`, e.ent, "u-"+uuid.NewString()[:10]).Scan(&un2); err != nil {
		t.Fatal(err)
	}
	_, err = s.RegistrarMovimentacao(naUnidade, domain.Movimentacao{BemID: b.ID, Tipo: "transferencia", UnidadeDestinoID: &un2, DataMovimento: "2026-05-10"})
	if !errors.As(err, &ae) || ae.Status != 403 {
		t.Fatalf("transferir para unidade fora do escopo: %v", err)
	}
	pg := pagination.New(1, 100, 0)
	if l, total, err := s.ListBens(naUnidade, domain.FiltroBens{}, pg); err != nil || int64(len(l)) != total || len(l) != 2 {
		t.Fatalf("bens no escopo da unidade: %d de %d %v", len(l), total, err)
	}
	if l, _, _ := s.ListBens(ctx, domain.FiltroBens{Texto: b.Tombamento, Situacao: "em_uso", Categoria: "moveis_equipamentos", EntidadeID: &e.ent, UnidadeID: &un}, pg); len(l) != 1 {
		t.Fatalf("busca de bem: %d", len(l))
	}
	if l, _, err := s.ListMovimentacoes(naUnidade, domain.FiltroMovimentacoes{BemID: &b.ID, Tipo: "transferencia"}, pg); err != nil || len(l) != 2 {
		t.Fatalf("movimentações no escopo: %d %v", len(l), err)
	}
	if l, _, _ := s.ListMovimentacoes(naUnidade, domain.FiltroMovimentacoes{BemID: &semUnidade.ID}, pg); len(l) != 0 {
		t.Fatalf("movimentações fora do escopo: %d", len(l))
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
