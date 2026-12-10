package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/oficina/application"
	"github.com/yurythx/scap/internal/modules/oficina/domain"
	"github.com/yurythx/scap/internal/modules/oficina/infrastructure"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	veic uuid.UUID
}

func novoEnv(t *testing.T) *env {
	pool := dbtest.Pool(t)
	var v uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO frota_veiculos (entidade_id, codigo_frota, tipo, marca_modelo, ano_fabricacao, medidor_tipo)
		VALUES ($1, $2, 'caminhao', 'x', 2020, 'hodometro') RETURNING id`, dbtest.Entidade(t, pool), "OF-"+uuid.NewString()[:8]).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return &env{t: t, pool: pool, veic: v}
}

func (e *env) svc(repo domain.Repository) *application.Service {
	return application.NewService(e.pool, repo, outbox.NewWriter("nova.oficina"))
}

func (e *env) os() domain.OrdemServico {
	e.t.Helper()
	o, err := e.svc(infrastructure.NewRepository()).AbrirOS(context.Background(), domain.OrdemServico{VeiculoID: e.veic, Numero: "OS-" + uuid.NewString()[:8], DescricaoProblema: "x"})
	if err != nil {
		e.t.Fatal(err)
	}
	return o
}

func (e *env) peca(custo float64) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `INSERT INTO almox_itens (codigo, descricao, categoria, custo_medio, saldo_atual) VALUES ($1, 'Peça', 'peca_oficina', $2, 10) RETURNING id`,
		"PC-"+uuid.NewString()[:8], custo).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	e := novoEnv(t)
	ctx := context.Background()
	type op = func() func(*application.Service) error
	ops := map[string]op{
		"ListOS": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListOS(ctx); return err }
		},
		"AbrirOS": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.AbrirOS(ctx, domain.OrdemServico{VeiculoID: e.veic, Numero: "F-" + uuid.NewString()[:8], DescricaoProblema: "x"})
				return err
			}
		},
		"Peca": func() func(*application.Service) error {
			o, p := e.os(), e.peca(7)
			return func(s *application.Service) error {
				_, err := s.AdicionarItemOS(ctx, domain.OSItem{OSID: o.ID, Tipo: "peca", AlmoxItemID: &p, Descricao: "x", Quantidade: 1})
				return err
			}
		},
		"Concluir": func() func(*application.Service) error {
			o := e.os()
			return func(s *application.Service) error { _, err := s.ConcluirOS(ctx, o.ID); return err }
		},
		"ListPneus": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListPneus(ctx); return err }
		},
		"CadastrarPneu": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.CadastrarPneu(ctx, domain.Pneu{NumeroFogo: "P-" + uuid.NewString()[:8], MarcaModelo: "x", Medida: "x"})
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

func TestRegrasDaOficina(t *testing.T) {
	e := novoEnv(t)
	ctx := context.Background()
	s := e.svc(infrastructure.NewRepository())
	o := e.os()
	if o.Tipo != "corretiva" {
		t.Fatalf("tipo padrão: %+v", o)
	}
	semCusto := e.peca(0)
	if it, err := s.AdicionarItemOS(ctx, domain.OSItem{OSID: o.ID, Tipo: "peca", AlmoxItemID: &semCusto, Descricao: "x", Quantidade: 1, ValorUnitario: 3}); err != nil || it.ValorUnitario != 3 {
		t.Fatalf("custo zero mantém o informado: %+v %v", it, err)
	}
	if _, err := s.AdicionarItemOS(ctx, domain.OSItem{OSID: o.ID, Tipo: "mao_obra", Descricao: "x", Quantidade: 2, ValorUnitario: 50}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AdicionarItemOS(ctx, domain.OSItem{OSID: o.ID, Tipo: "peca", Descricao: "avulsa", Quantidade: 1, ValorUnitario: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConcluirOS(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConcluirOS(ctx, o.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("reconcluir")
	}
	if _, err := s.AdicionarItemOS(ctx, domain.OSItem{OSID: o.ID, Tipo: "mao_obra", Descricao: "x", Quantidade: 1}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("OS concluída é imutável")
	}
	if p, err := s.CadastrarPneu(ctx, domain.Pneu{NumeroFogo: "M-" + uuid.NewString()[:8], MarcaModelo: "x", Medida: "x", VeiculoID: &e.veic}); err != nil || p.Situacao != "montado" {
		t.Fatalf("pneu montado: %+v %v", p, err)
	}
	if p, err := s.CadastrarPneu(ctx, domain.Pneu{NumeroFogo: "R-" + uuid.NewString()[:8], MarcaModelo: "x", Medida: "x", Situacao: "recapagem"}); err != nil || p.Situacao != "recapagem" {
		t.Fatalf("situação informada: %+v %v", p, err)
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
