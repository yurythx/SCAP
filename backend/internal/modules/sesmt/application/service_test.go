package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/events"
	"github.com/yurythx/scap/internal/modules/sesmt/application"
	"github.com/yurythx/scap/internal/modules/sesmt/domain"
	"github.com/yurythx/scap/internal/modules/sesmt/infrastructure"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

func svc(pool *pgxpool.Pool, repo domain.Repository) *application.Service {
	return application.NewService(pool, repo, outbox.NewWriter("nova.sesmt"))
}

func evento(t *testing.T, p map[string]any) events.Event {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return events.Event{Payload: b}
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	v := dbtest.Vinculo(t, pool)
	ops := map[string]func() func(*application.Service) error{
		"ListASOs": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListASOs(ctx, &v.ID); return err }
		},
		"ASO": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.RegistrarASO(ctx, domain.ASO{VinculoID: v.ID, Tipo: "periodico", DataExame: "2026-01-10", Resultado: "apto"})
				return err
			}
		},
		"ListCATs": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListCATs(ctx, nil); return err }
		},
		"CAT": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.RegistrarCAT(ctx, domain.CAT{VinculoID: v.ID, DataOcorrencia: time.Now(), Tipo: "tipico", Descricao: "x"})
				return err
			}
		},
		"ListRiscos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListRiscos(ctx); return err }
		},
		"Risco": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.RegistrarRisco(ctx, domain.AmbienteRisco{AgenteCodigo: "01.01.001", AgenteDescricao: "Ruído", VigenciaInicio: "2026-01-01"})
				return err
			}
		},
		"ListEPI": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListEPIEntregas(ctx, nil); return err }
		},
		"ListTreinamentos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListTreinamentos(ctx, &v.ID); return err }
		},
		"Treinamento": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.RegistrarTreinamento(ctx, domain.Treinamento{VinculoID: v.ID, NRCodigo: "NR-35", Titulo: "Trabalho em Altura", CargaHoraria: 8, DataRealizacao: "2026-01-10"})
				return err
			}
		},
		"Evento": func() func(*application.Service) error {
			ev := evento(t, map[string]any{"entrega_id": uuid.NewString(), "pessoa_id": v.PessoaID.String(), "ca_numero": "123", "data_entrega": "2026-01-10", "quantidade": 2})
			return func(s *application.Service) error { return s.HandleAlmoxarifadoEPIEvent(ctx, ev) }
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

func TestEventoDoAlmoxarifado(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	s := svc(pool, infrastructure.NewRepository())
	v := dbtest.Vinculo(t, pool)
	ref := uuid.New()
	// payloads ignorados (sem erro, sem registro)
	for _, ev := range []events.Event{
		{Payload: []byte("{")},
		evento(t, map[string]any{"entrega_id": "x"}),
		evento(t, map[string]any{"entrega_id": ref.String(), "pessoa_id": "x"}),
		evento(t, map[string]any{"entrega_id": ref.String(), "pessoa_id": uuid.NewString(), "ca_numero": "1", "data_entrega": "2026-01-10"}),
	} {
		if err := s.HandleAlmoxarifadoEPIEvent(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	ok := evento(t, map[string]any{"entrega_id": ref.String(), "pessoa_id": v.PessoaID.String(), "ca_numero": "999", "data_entrega": "2026-01-10", "quantidade": 0})
	for range 2 { // a segunda entrega é idempotente
		if err := s.HandleAlmoxarifadoEPIEvent(ctx, ok); err != nil {
			t.Fatal(err)
		}
	}
	l, err := s.ListEPIEntregas(ctx, &v.ID)
	if err != nil || len(l) != 1 || l[0].Quantidade != 1 || l[0].DescricaoEPI != "EPI CA 999" {
		t.Fatalf("espelho: %+v %v", l, err)
	}
	if e, err := s.RegistrarEPIEntrega(ctx, domain.EPIEntrega{VinculoID: v.ID, CANumero: "1", DescricaoEPI: "Luva", Quantidade: 3, DataEntrega: "2026-01-11"}); err != nil || e.Quantidade != 3 {
		t.Fatalf("quantidade informada: %+v %v", e, err)
	}
	if _, err := s.RegistrarTreinamento(ctx, domain.Treinamento{VinculoID: v.ID, NRCodigo: "", Titulo: "NR-10", CargaHoraria: 40, DataRealizacao: "2026-01-11"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("treinamento inválido deveria falhar: %v", err)
	}
	val := "2028-01-11"
	if tr, err := s.RegistrarTreinamento(ctx, domain.Treinamento{VinculoID: v.ID, NRCodigo: "NR-10", Titulo: "Segurança em Eletricidade", CargaHoraria: 40, DataRealizacao: "2026-01-11", Validade: &val, Ministrante: "SENAI", CertificadoNumero: "CERT-10"}); err != nil || tr.NRCodigo != "NR-10" {
		t.Fatalf("treinamento ok: %+v %v", tr, err)
	}
	if lista, err := s.ListTreinamentos(ctx, &v.ID); err != nil || len(lista) != 1 {
		t.Fatalf("list treinamentos: %+v %v", lista, err)
	}
}

func TestMapError(t *testing.T) {
	var ae *apperrors.Error
	if application.MapError(nil) != nil {
		t.Fatal("nil")
	}
	for _, err := range []error{domain.ErrNotFound, domain.ErrInvalid} {
		if !errors.As(application.MapError(err), &ae) {
			t.Errorf("%v não mapeado", err)
		}
	}
	boom := errors.New("x")
	if application.MapError(boom) != boom {
		t.Fatal("desconhecido passa adiante")
	}
}
