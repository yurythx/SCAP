package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/rh/application"
	"github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/modules/rh/infrastructure"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/fuso"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type portarias struct {
	err error
	n   int
}

func (p *portarias) EmitirPortariaAfastamento(context.Context, database.DBTX, domain.Vinculo, string, domain.Afastamento) error {
	p.n++
	return p.err
}

type env struct {
	t     *testing.T
	pool  *pgxpool.Pool
	ent   uuid.UUID
	cargo domain.Cargo
	hoje  time.Time
}

func novoEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	e := &env{t: t, pool: pool, ent: dbtest.Entidade(t, pool), hoje: fuso.Hoje(time.Now())}
	c, err := e.svc(infrastructure.NewRepository()).CreateCargo(context.Background(), domain.Cargo{Codigo: "AP-" + uuid.NewString()[:8], Nome: "Cargo"})
	if err != nil {
		t.Fatal(err)
	}
	e.cargo = c
	return e
}

func (e *env) svc(repo domain.Repository) *application.Service {
	s := application.NewService(e.pool, repo, outbox.NewWriter("nova.rh"))
	s.ComPortarias(&portarias{})
	return s
}

func (e *env) dia(d int) string { return e.hoje.AddDate(0, 0, d).Format("2006-01-02") }

func (e *env) vinculo() domain.Vinculo {
	e.t.Helper()
	v, err := e.svc(infrastructure.NewRepository()).CreateVinculo(context.Background(), e.novoVinculo())
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e *env) novoVinculo() domain.Vinculo {
	return domain.Vinculo{PessoaID: dbtest.Pessoa(e.t, e.pool), EntidadeID: e.ent, CargoID: e.cargo.ID,
		Matricula: "M-" + uuid.NewString()[:8], RegimeTrabalho: domain.RegimeCLT, RegimePrevidencia: domain.PrevidenciaRGPS,
		DataAdmissao: "2026-01-01"}
}

func (e *env) afastamento(v domain.Vinculo, tipo string, ini, fim int) domain.Afastamento {
	e.t.Helper()
	a, err := e.svc(infrastructure.NewRepository()).SolicitarAfastamento(context.Background(),
		domain.Afastamento{VinculoID: v.ID, Tipo: tipo, Inicio: e.dia(ini), Fim: e.dia(fim)})
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

// filho cria uma pessoa com nascimento (dependente com limite de idade).
func (e *env) filho() uuid.UUID {
	e.t.Helper()
	id := dbtest.Pessoa(e.t, e.pool)
	if _, err := e.pool.Exec(context.Background(), `UPDATE pessoas SET nascimento = '2015-03-10' WHERE id = $1`, id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) dependente() domain.Dependente {
	e.t.Helper()
	d, err := e.svc(infrastructure.NewRepository()).CreateDependente(context.Background(), domain.Dependente{
		ServidorPessoaID: dbtest.Pessoa(e.t, e.pool), DependentePessoaID: e.filho(), Parentesco: domain.ParentescoFilho, DeduzIRRF: true, Inicio: "2026-01-01"})
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

func TestToDaFalhaDoRepositorioPropaga(t *testing.T) {
	e := novoEnv(t)
	ctx := context.Background()
	type op = func() func(*application.Service) error
	ops := map[string]op{
		"ListCargos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListCargos(ctx); return err }
		},
		"CreateCargo": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.CreateCargo(ctx, domain.Cargo{Codigo: "F-" + uuid.NewString()[:8], Nome: "F"})
				return err
			}
		},
		"ListVinculos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListVinculos(ctx, &e.ent); return err }
		},
		"GetVinculo": func() func(*application.Service) error {
			v := e.vinculo()
			return func(s *application.Service) error { _, err := s.GetVinculo(ctx, v.ID); return err }
		},
		"CreateVinculo": func() func(*application.Service) error {
			v := e.novoVinculo()
			return func(s *application.Service) error { _, err := s.CreateVinculo(ctx, v); return err }
		},
		"ListAfastamentos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListAfastamentos(ctx, nil); return err }
		},
		"SolicitarAfastamento": func() func(*application.Service) error {
			v := e.vinculo()
			return func(s *application.Service) error {
				_, err := s.SolicitarAfastamento(ctx, domain.Afastamento{VinculoID: v.ID, Tipo: "outro", Inicio: e.dia(10), Fim: e.dia(11)})
				return err
			}
		},
		"ListDependentes": func() func(*application.Service) error {
			d := e.dependente()
			return func(s *application.Service) error { _, err := s.ListDependentes(ctx, d.ServidorPessoaID); return err }
		},
		"CreateDependente": func() func(*application.Service) error {
			d := domain.Dependente{ServidorPessoaID: dbtest.Pessoa(t, e.pool), DependentePessoaID: e.filho(), Parentesco: domain.ParentescoFilho, Inicio: "2026-01-01"}
			return func(s *application.Service) error { _, err := s.CreateDependente(ctx, d); return err }
		},
		"EncerrarDependente": func() func(*application.Service) error {
			d := e.dependente()
			return func(s *application.Service) error {
				_, err := s.EncerrarDependente(ctx, d.ID, "2026-06-30")
				return err
			}
		},
		"Aprovar em curso": func() func(*application.Service) error {
			a := e.afastamento(e.vinculo(), "licenca_medica", -1, 1)
			return func(s *application.Service) error {
				_, err := s.DecidirAfastamento(ctx, a.ID, "aprovado", "ok")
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

func TestRegrasDoServico(t *testing.T) {
	e := novoEnv(t)
	ctx := context.Background()
	s := e.svc(infrastructure.NewRepository())
	if _, err := s.CreateCargo(ctx, domain.Cargo{}); !errors.Is(err, domain.ErrInvalido) {
		t.Fatal("cargo inválido")
	}
	if _, err := s.CreateVinculo(ctx, domain.Vinculo{}); !errors.Is(err, domain.ErrInvalido) {
		t.Fatal("vínculo inválido")
	}
	if _, err := s.SolicitarAfastamento(ctx, domain.Afastamento{}); !errors.Is(err, domain.ErrInvalido) {
		t.Fatal("afastamento inválido")
	}
	if _, err := s.DecidirAfastamento(ctx, uuid.New(), "x", ""); !errors.Is(err, domain.ErrInvalido) {
		t.Fatal("status inválido")
	}

	// Dependente: sem nascimento (filho) é recusado; encerrar valida o fim.
	semNasc := domain.Dependente{ServidorPessoaID: dbtest.Pessoa(t, e.pool), DependentePessoaID: dbtest.Pessoa(t, e.pool), Parentesco: domain.ParentescoFilho, Inicio: "2026-01-01"}
	if _, err := s.CreateDependente(ctx, semNasc); !errors.Is(err, domain.ErrInvalido) {
		t.Fatalf("filho sem nascimento: %v", err)
	}
	if _, err := s.CreateDependente(ctx, domain.Dependente{ServidorPessoaID: uuid.New(), DependentePessoaID: uuid.New()}); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("dependente inexistente: %v", err)
	}
	dep := e.dependente()
	if _, err := s.CreateDependente(ctx, domain.Dependente{ServidorPessoaID: dep.ServidorPessoaID, DependentePessoaID: dep.DependentePessoaID, Parentesco: domain.ParentescoFilho, Inicio: "2026-01-01"}); !errors.Is(err, domain.ErrConflito) {
		t.Fatalf("dependente repetido: %v", err)
	}
	for _, fim := range []string{"x", "2025-12-31"} {
		if _, err := s.EncerrarDependente(ctx, dep.ID, fim); !errors.Is(err, domain.ErrInvalido) {
			t.Fatalf("fim %q: %v", fim, err)
		}
	}
	if _, err := s.EncerrarDependente(ctx, uuid.New(), "2026-06-30"); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("encerrar inexistente: %v", err)
	}
	if got, err := s.EncerrarDependente(ctx, dep.ID, "2026-06-30"); err != nil || got.Fim == nil || *got.Fim != "2026-06-30" || got.DependenteNome == "" {
		t.Fatalf("encerrar: %+v %v", got, err)
	}
	if l, err := s.ListDependentes(ctx, dep.ServidorPessoaID); err != nil || len(l) != 1 {
		t.Fatalf("listar: %+v %v", l, err)
	}

	// Desligado não solicita; período sobreposto é recusado.
	desl := e.vinculo()
	if _, err := e.pool.Exec(ctx, `UPDATE rh_vinculos SET situacao = 'desligado' WHERE id = $1`, desl.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SolicitarAfastamento(ctx, domain.Afastamento{VinculoID: desl.ID, Tipo: "outro", Inicio: e.dia(1), Fim: e.dia(2)}); !errors.Is(err, domain.ErrInvalido) {
		t.Fatalf("desligado: %v", err)
	}
	v := e.vinculo()
	e.afastamento(v, "outro", 30, 40)
	if _, err := s.SolicitarAfastamento(ctx, domain.Afastamento{VinculoID: v.ID, Tipo: "outro", Inicio: e.dia(35), Fim: e.dia(45)}); !errors.Is(err, domain.ErrConflito) {
		t.Fatalf("sobreposto: %v", err)
	}

	situacao := func(id uuid.UUID) string {
		got, err := s.GetVinculo(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return got.Situacao
	}
	// Férias em curso -> ferias; licença em curso -> afastado; futuro -> ativo.
	vf := e.vinculo()
	if _, err := s.DecidirAfastamento(ctx, e.afastamento(vf, "ferias", 0, 5).ID, "aprovado", ""); err != nil || situacao(vf.ID) != domain.SituacaoFerias {
		t.Fatalf("férias: %v %s", err, situacao(vf.ID))
	}
	vl := e.vinculo()
	if _, err := s.DecidirAfastamento(ctx, e.afastamento(vl, "licenca_medica", -2, 0).ID, "aprovado", ""); err != nil || situacao(vl.ID) != domain.SituacaoAfastado {
		t.Fatalf("licença: %v %s", err, situacao(vl.ID))
	}
	vfut := e.vinculo()
	if _, err := s.DecidirAfastamento(ctx, e.afastamento(vfut, "licenca_medica", 60, 62).ID, "aprovado", ""); err != nil || situacao(vfut.ID) != domain.SituacaoAtivo {
		t.Fatalf("futuro: %v %s", err, situacao(vfut.ID))
	}
	// Portaria que falha desfaz a aprovação; sem emissor, aprova sem portaria.
	falha := application.NewService(e.pool, infrastructure.NewRepository(), outbox.NewWriter("nova.rh"))
	falha.ComPortarias(&portarias{err: errors.New("documentos fora")})
	if _, err := falha.DecidirAfastamento(ctx, e.afastamento(e.vinculo(), "outro", 70, 71).ID, "aprovado", ""); err == nil {
		t.Fatal("portaria com erro deveria falhar")
	}
	sem := application.NewService(e.pool, infrastructure.NewRepository(), nil)
	if _, err := sem.DecidirAfastamento(ctx, e.afastamento(e.vinculo(), "outro", 80, 81).ID, "aprovado", ""); err != nil {
		t.Fatal(err)
	}
}

func TestMapError(t *testing.T) {
	var ae *apperrors.Error
	if application.MapError(nil) != nil {
		t.Fatal("nil")
	}
	for _, err := range []error{domain.ErrNaoEncontrado, domain.ErrConflito, domain.ErrInvalido} {
		if !errors.As(application.MapError(err), &ae) {
			t.Errorf("%v não mapeado", err)
		}
	}
	boom := errors.New("x")
	if application.MapError(boom) != boom {
		t.Fatal("desconhecido passa adiante")
	}
}

func TestSincronizacaoDiariaAfastamentos(t *testing.T) {
	e := novoEnv(t)
	s := e.svc(infrastructure.NewRepository())
	ctx := context.Background()

	v := e.vinculo()
	// Aprova férias futuras (daqui a 90..95 dias): hoje continua 'ativo'.
	af := e.afastamento(v, "ferias", 90, 95)
	if _, err := s.DecidirAfastamento(ctx, af.ID, "aprovado", ""); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetVinculo(ctx, v.ID)
	if err != nil || got.Situacao != domain.SituacaoAtivo {
		t.Fatalf("antes do início deveria ser ativo: %+v %v", got, err)
	}

	// No dia +91, a rotina diária vira para 'ferias'.
	noMeio := time.Now().UTC().AddDate(0, 0, 91)
	if n, err := s.SincronizarSituacaoAfastamentos(ctx, noMeio); err != nil || n < 1 {
		t.Fatalf("sincronizar início: n=%d err=%v", n, err)
	}
	if got, _ = s.GetVinculo(ctx, v.ID); got.Situacao != domain.SituacaoFerias {
		t.Fatalf("em curso deveria ser ferias: %s", got.Situacao)
	}
	// Idempotente na segunda chamada no mesmo dia.
	if n, err := s.SincronizarSituacaoAfastamentos(ctx, noMeio); err != nil || n != 0 {
		t.Fatalf("idempotência: n=%d err=%v", n, err)
	}
	// Após o término (dia +100), volta para 'ativo'.
	depois := time.Now().UTC().AddDate(0, 0, 100)
	if n, err := s.SincronizarSituacaoAfastamentos(ctx, depois); err != nil || n < 1 {
		t.Fatalf("sincronizar fim: n=%d err=%v", n, err)
	}
	if got, _ = s.GetVinculo(ctx, v.ID); got.Situacao != domain.SituacaoAtivo {
		t.Fatalf("após o fim deveria voltar a ativo: %s", got.Situacao)
	}

	// Erro do repositório propaga.
	if _, err := e.svc(&faultRepo{inner: infrastructure.NewRepository(), failAt: 1}).SincronizarSituacaoAfastamentos(ctx, noMeio); err == nil {
		t.Fatal("erro do repositório deveria propagar")
	}

	// Worker periódico dispara na partida, no ticker e encerra limpo ao cancelar ctx.
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := s.RunSincronizacaoDiaria(runCtx, 5*time.Millisecond); err != nil {
		t.Fatalf("RunSincronizacaoDiaria: %v", err)
	}
}
