package application_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/pessoas/application"
	"github.com/yurythx/scap/internal/modules/pessoas/domain"
	"github.com/yurythx/scap/internal/modules/pessoas/infrastructure"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

func svc(pool *pgxpool.Pool, repo domain.Repository) *application.Service {
	return application.NewService(pool, repo, outbox.NewWriter("nova.pessoas"), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func dados() domain.Dados {
	return domain.Dados{Tipo: domain.TipoFisica, DocumentoTipo: domain.DocCPF, Documento: dbtest.CPF(), Nome: "Pessoa de Teste"}
}

func garantir(pool *pgxpool.Pool, s *application.Service, d domain.Dados, papel, origem string) (domain.Pessoa, error) {
	var out domain.Pessoa
	err := database.WithTx(context.Background(), pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.Garantir(ctx, tx, d, papel, origem)
		return err
	})
	return out, err
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	real := svc(pool, infrastructure.NewPostgresRepository())
	type op = func(*application.Service) error
	ops := map[string]func() op{
		"Cadastrar": func() op {
			return func(s *application.Service) error { _, err := s.Cadastrar(ctx, dados()); return err }
		},
		"Alterar": func() op {
			p, err := real.Cadastrar(ctx, dados())
			if err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error {
				_, err := s.Alterar(ctx, p.ID, domain.Dados{Nome: "Outro Nome"})
				return err
			}
		},
		"Obter": func() op {
			p, _ := real.Cadastrar(ctx, dados())
			return func(s *application.Service) error { _, err := s.Obter(ctx, p.ID, false); return err }
		},
		"Encontrar": func() op {
			d := dados()
			_, _ = real.Cadastrar(ctx, d)
			return func(s *application.Service) error {
				_, err := s.Encontrar(ctx, d.DocumentoTipo, d.Documento, false)
				return err
			}
		},
		"Buscar": func() op {
			return func(s *application.Service) error {
				_, _, err := s.Buscar(ctx, domain.Filtro{Papel: domain.PapelFornecedor}, pagination.New(1, 5, 100), false)
				return err
			}
		},
		"GarantirNova": func() op {
			d := dados()
			return func(s *application.Service) error {
				_, err := garantir(pool, s, d, domain.PapelFornecedor, "compras")
				return err
			}
		},
		"GarantirExistente": func() op {
			d := dados()
			_, _ = real.Cadastrar(ctx, d)
			return func(s *application.Service) error {
				_, err := garantir(pool, s, d, domain.PapelServidor, "rh")
				return err
			}
		},
	}
	for nome, o := range ops {
		probe := &faultRepo{inner: infrastructure.NewPostgresRepository()}
		if err := o()(svc(pool, probe)); err != nil {
			t.Fatalf("%s sem falha: %v", nome, err)
		}
		for i := range probe.trace {
			for _, veneno := range []bool{false, true} {
				r := &faultRepo{inner: infrastructure.NewPostgresRepository()}
				if veneno {
					r.poisonAt = i + 1
				} else {
					r.failAt = i + 1
				}
				if err := o()(svc(pool, r)); err == nil && !r.noTx {
					t.Errorf("%s: falha (veneno=%v) na chamada %d (%s) foi engolida", nome, veneno, i+1, probe.trace[i])
				}
			}
		}
	}
}

func TestCadastro(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	s := svc(pool, infrastructure.NewPostgresRepository())
	if _, err := s.Cadastrar(ctx, domain.Dados{}); !errors.Is(err, domain.ErrInvalida) {
		t.Fatal("cadastro vazio")
	}
	d := dados()
	p, err := s.Cadastrar(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cadastrar(ctx, d); !errors.Is(err, domain.ErrDocumentoRepetido) {
		t.Fatal("documento repetido")
	}
	if _, err := s.Alterar(ctx, p.ID, domain.Dados{}); !errors.Is(err, domain.ErrInvalida) {
		t.Fatal("alteração inválida")
	}
	if _, err := s.Alterar(ctx, uuid.New(), domain.Dados{Nome: "x"}); !errors.Is(err, domain.ErrNaoEncontrada) {
		t.Fatal("alterar inexistente")
	}
	if m, err := s.Obter(ctx, p.ID, false); err != nil || m.Documento == d.Documento {
		t.Fatalf("leitura mascarada: %+v %v", m, err)
	}
	if c, err := s.Obter(ctx, p.ID, true); err != nil || c.Documento != d.Documento {
		t.Fatalf("leitura completa: %+v %v", c, err)
	}
	if _, err := s.Encontrar(ctx, domain.DocCPF, "123", false); !errors.Is(err, domain.ErrInvalida) {
		t.Fatal("documento inválido")
	}
	if c, err := s.Encontrar(ctx, domain.DocCPF, d.Documento, true); err != nil || c.ID != p.ID {
		t.Fatalf("encontrar completo: %+v %v", c, err)
	}
	if m, err := s.Encontrar(ctx, domain.DocCPF, d.Documento, false); err != nil || m.Documento == d.Documento {
		t.Fatalf("encontrar mascarado: %+v %v", m, err)
	}
	if _, _, err := s.Buscar(ctx, domain.Filtro{Papel: "x"}, pagination.New(1, 5, 100), false); !errors.Is(err, domain.ErrInvalida) {
		t.Fatal("papel desconhecido")
	}
	if l, _, err := s.Buscar(ctx, domain.Filtro{Texto: d.Documento}, pagination.New(1, 5, 100), true); err != nil || len(l) != 1 || l[0].Documento != d.Documento {
		t.Fatalf("busca completa: %+v %v", l, err)
	}
	if l, _, err := s.Buscar(ctx, domain.Filtro{Texto: d.Documento}, pagination.New(1, 5, 100), false); err != nil || len(l) != 1 || l[0].Documento == d.Documento {
		t.Fatalf("busca mascarada: %+v %v", l, err)
	}
}

func TestGarantir(t *testing.T) {
	pool := dbtest.Pool(t)
	s := svc(pool, infrastructure.NewPostgresRepository())
	d := dados()
	if _, err := garantir(pool, s, d, "x", "rh"); !errors.Is(err, domain.ErrInvalida) {
		t.Fatal("papel desconhecido")
	}
	if _, err := garantir(pool, s, domain.Dados{}, domain.PapelServidor, "rh"); !errors.Is(err, domain.ErrInvalida) {
		t.Fatal("dados inválidos")
	}
	a, err := garantir(pool, s, d, domain.PapelServidor, "rh")
	if err != nil || len(a.Papeis) != 1 {
		t.Fatalf("%+v %v", a, err)
	}
	b, err := garantir(pool, s, d, domain.PapelServidor, "rh")
	if err != nil || b.ID != a.ID || len(b.Papeis) != 1 {
		t.Fatalf("repetir não duplica: %+v %v", b, err)
	}
}

func TestMapError(t *testing.T) {
	var ae *apperrors.Error
	for _, err := range []error{domain.ErrNaoEncontrada, domain.ErrDocumentoRepetido, domain.ErrInvalida} {
		if !errors.As(application.MapError(err), &ae) {
			t.Errorf("%v não mapeado", err)
		}
	}
	boom := errors.New("x")
	if application.MapError(boom) != boom {
		t.Fatal("desconhecido passa adiante")
	}
}
