package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/frequencia/application"
	"github.com/yurythx/scap/internal/modules/frequencia/domain"
	"github.com/yurythx/scap/internal/modules/frequencia/infrastructure"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

func svc(pool *pgxpool.Pool, repo domain.Repository) *application.Service {
	return application.NewService(pool, repo, outbox.NewWriter("nova.frequencia"))
}

// dia10 é o dia 10 do mês anterior ao meio-dia UTC: dentro da janela de um
// ano e na mesma competência em qualquer fuso brasileiro.
func dia10() time.Time {
	b := time.Now().UTC().AddDate(0, -1, 0)
	return time.Date(b.Year(), b.Month(), 10, 12, 0, 0, 0, time.UTC)
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	d := dia10()
	comp := d.Format("2006-01")
	ops := map[string]func() func(*application.Service) error{
		"ListMarcacoes": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListMarcacoes(ctx, nil); return err }
		},
		"Marcacao": func() func(*application.Service) error {
			v := dbtest.Vinculo(t, pool).ID
			return func(s *application.Service) error {
				_, err := s.RegistrarMarcacao(ctx, domain.Marcacao{VinculoID: v, Tipo: "entrada"})
				return err
			}
		},
		"ListAbonos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListAbonos(ctx, nil); return err }
		},
		"Abono": func() func(*application.Service) error {
			v := dbtest.Vinculo(t, pool).ID
			return func(s *application.Service) error {
				_, err := s.SolicitarAbono(ctx, domain.Abono{VinculoID: v, DataReferencia: comp + "-10", MinutosAbonados: 30, Motivo: "x"})
				return err
			}
		},
		"Decidir": func() func(*application.Service) error {
			v := dbtest.Vinculo(t, pool).ID
			a, err := svc(pool, infrastructure.NewRepository()).SolicitarAbono(ctx, domain.Abono{VinculoID: v, DataReferencia: comp + "-10", MinutosAbonados: 30, Motivo: "x"})
			if err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.DecidirAbono(ctx, a.ID, "aprovado", ""); return err }
		},
		"ListEspelhos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListEspelhos(ctx, nil); return err }
		},
		"Espelho": func() func(*application.Service) error {
			v := dbtest.Vinculo(t, pool).ID
			return func(s *application.Service) error {
				_, err := s.AbrirEspelho(ctx, domain.Espelho{VinculoID: v, Competencia: comp, HorasPrevistas: 160})
				return err
			}
		},
		"Homologar": func() func(*application.Service) error {
			v := dbtest.Vinculo(t, pool).ID
			e, err := svc(pool, infrastructure.NewRepository()).AbrirEspelho(ctx, domain.Espelho{VinculoID: v, Competencia: comp})
			if err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.HomologarEspelho(ctx, e.ID); return err }
		},
	}
	for nome, o := range ops {
		probe := &faultRepo{inner: infrastructure.NewRepository()}
		if err := o()(svc(pool, probe)); err != nil {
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
				if err := o()(svc(pool, r)); err == nil && !r.noTx {
					t.Errorf("%s: falha (veneno=%v) na chamada %d (%s) foi engolida", nome, veneno, i+1, probe.trace[i])
				}
			}
		}
	}
}

func TestApuracaoEHomologacao(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := auth.WithIdentity(context.Background(), auth.Identity{Subject: "u", Username: "gestor"})
	s := svc(pool, infrastructure.NewRepository())
	v := dbtest.Vinculo(t, pool).ID
	d := dia10()
	comp := d.Format("2006-01")
	marca := func(h int, tipo string) {
		t.Helper()
		if _, err := s.RegistrarMarcacao(ctx, domain.Marcacao{VinculoID: v, DataHora: d.Add(time.Duration(h) * time.Hour), Tipo: tipo, Origem: "manual"}); err != nil {
			t.Fatal(err)
		}
	}
	// saída sem entrada é ignorada; 2h manhã + 3h tarde = 5h
	marca(-1, "saida")
	marca(0, "entrada")
	marca(2, "saida_intervalo")
	marca(3, "retorno_intervalo")
	marca(6, "saida")
	if _, err := s.RegistrarMarcacao(ctx, domain.Marcacao{VinculoID: v, DataHora: time.Now().AddDate(-2, 0, 0), Tipo: "entrada", Origem: "rep_p"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("marcação fora da janela")
	}
	a, err := s.SolicitarAbono(ctx, domain.Abono{VinculoID: v, DataReferencia: comp + "-11", MinutosAbonados: 60, Motivo: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SolicitarAbono(ctx, domain.Abono{VinculoID: v, DataReferencia: "2026"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("data de referência curta")
	}
	e, err := s.AbrirEspelho(ctx, domain.Espelho{VinculoID: v, Competencia: comp, HorasPrevistas: 4})
	if err != nil || e.HorasTrabalhadas != 5 || e.HorasExtras != 1 || e.HorasFalta != 0 {
		t.Fatalf("apuração na abertura: %+v %v", e, err)
	}
	// abono aprovado depois da abertura entra na homologação
	if _, err := s.DecidirAbono(ctx, a.ID, "aprovado", "ok"); err != nil {
		t.Fatal(err)
	}
	h, err := s.HomologarEspelho(ctx, e.ID)
	if err != nil || h.HorasTrabalhadas != 6 || h.HorasExtras != 2 || h.HomologadoPor != "gestor" {
		t.Fatalf("homologação recalcula: %+v %v", h, err)
	}
	if _, err := s.HomologarEspelho(ctx, e.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("rehomologar")
	}
	if _, err := s.RegistrarMarcacao(ctx, domain.Marcacao{VinculoID: v, DataHora: d, Tipo: "entrada", Origem: "manual"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("marcação em competência homologada")
	}
	if _, err := s.SolicitarAbono(ctx, domain.Abono{VinculoID: v, DataReferencia: comp + "-12", MinutosAbonados: 1, Motivo: "x"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("abono em competência homologada")
	}

	// falta: previstas acima do trabalhado; sem previsão não há saldo
	v2 := dbtest.Vinculo(t, pool).ID
	if e, err := s.AbrirEspelho(context.Background(), domain.Espelho{VinculoID: v2, Competencia: comp, HorasPrevistas: 8}); err != nil || e.HorasFalta != 8 {
		t.Fatalf("falta: %+v %v", e, err)
	}
	if h, err := s.HomologarEspelho(context.Background(), mustEspelho(t, s, v2, "2020-01").ID); err != nil || h.HomologadoPor != "sistema" || h.HorasFalta != 0 {
		t.Fatalf("sem previsão: %+v %v", h, err)
	}
	for _, e := range []domain.Espelho{{VinculoID: v2, Competencia: "2026-13"}, {VinculoID: v2, Competencia: comp, HorasPrevistas: -1}, {VinculoID: v2, Competencia: comp, HorasPrevistas: 745}} {
		if _, err := s.AbrirEspelho(ctx, e); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("espelho inválido aceito: %+v", e)
		}
	}
	if m, err := s.RegistrarMarcacao(ctx, domain.Marcacao{VinculoID: v2, DataHora: d, Tipo: "entrada"}); err != nil || m.Origem != "web" || m.DataHora.Equal(d) {
		t.Fatalf("web usa o relógio do servidor: %+v %v", m, err)
	}

	// Apuração diária sem compensação automática entre dias: 10h no dia 10 + 6h no dia 11 (previstas 16h, jornada 8h)
	// resulta em 2h extras e 2h faltas (não se anulam sem banco de horas).
	v3 := dbtest.Vinculo(t, pool).ID
	m3 := func(diaOffset, h int, tipo string) {
		t.Helper()
		ts := d.AddDate(0, 0, diaOffset).Add(time.Duration(h) * time.Hour)
		if _, err := s.RegistrarMarcacao(ctx, domain.Marcacao{VinculoID: v3, DataHora: ts, Tipo: tipo, Origem: "manual"}); err != nil {
			t.Fatal(err)
		}
	}
	m3(0, 0, "entrada")
	m3(0, 10, "saida")
	m3(1, 0, "entrada")
	m3(1, 6, "saida")
	if esp3, err := s.AbrirEspelho(ctx, domain.Espelho{VinculoID: v3, Competencia: comp, HorasPrevistas: 16}); err != nil || esp3.HorasTrabalhadas != 16 || esp3.HorasExtras != 2 || esp3.HorasFalta != 2 {
		t.Fatalf("apuração diária sem compensação: %+v %v", esp3, err)
	}
	if ms, err := s.ListMarcacoes(ctx, &v); err != nil || len(ms) == 0 {
		t.Fatalf("listar marcações: %d %v", len(ms), err)
	}
	if abs, err := s.ListAbonos(ctx, &v); err != nil || len(abs) == 0 {
		t.Fatalf("listar abonos: %d %v", len(abs), err)
	}
}

func mustEspelho(t *testing.T, s *application.Service, v uuid.UUID, comp string) domain.Espelho {
	t.Helper()
	e, err := s.AbrirEspelho(context.Background(), domain.Espelho{VinculoID: v, Competencia: comp})
	if err != nil {
		t.Fatal(err)
	}
	return e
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
