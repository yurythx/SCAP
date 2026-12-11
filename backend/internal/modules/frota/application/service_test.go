package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/frota/application"
	"github.com/yurythx/scap/internal/modules/frota/domain"
	"github.com/yurythx/scap/internal/modules/frota/infrastructure"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	ent  uuid.UUID
}

func novoEnv(t *testing.T) *env {
	pool := dbtest.Pool(t)
	return &env{t: t, pool: pool, ent: dbtest.Entidade(t, pool)}
}

func (e *env) svc(repo domain.Repository) *application.Service {
	return application.NewService(e.pool, repo, outbox.NewWriter("nova.frota"))
}

func (e *env) veiculo(tipo string) domain.Veiculo {
	e.t.Helper()
	v, err := e.svc(infrastructure.NewRepository()).CreateVeiculo(context.Background(), domain.Veiculo{EntidadeID: e.ent, CodigoFrota: "F-" + uuid.NewString()[:8], Tipo: tipo, MarcaModelo: "x", AnoFabricacao: 2020, MedidorAtual: 100})
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e *env) motorista(cat, validade string) domain.Motorista {
	e.t.Helper()
	m, err := e.svc(infrastructure.NewRepository()).CreateMotorista(context.Background(), domain.Motorista{PessoaID: dbtest.Pessoa(e.t, e.pool), CNHNumero: uuid.NewString()[:11], CNHCategoria: cat, CNHValidade: validade, Ativo: true})
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

func futuro(anos int) string { return time.Now().AddDate(anos, 0, 0).Format("2006-01-02") }

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	e := novoEnv(t)
	ctx := context.Background()
	type op = func() func(*application.Service) error
	ops := map[string]op{
		"ListVeiculos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListVeiculos(ctx); return err }
		},
		"CreateVeiculo": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.CreateVeiculo(ctx, domain.Veiculo{EntidadeID: e.ent, CodigoFrota: "X-" + uuid.NewString()[:8], MarcaModelo: "x", AnoFabricacao: 2020})
				return err
			}
		},
		"ListMotoristas": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListMotoristas(ctx); return err }
		},
		"CreateMotorista": func() func(*application.Service) error {
			p := dbtest.Pessoa(t, e.pool)
			return func(s *application.Service) error {
				_, err := s.CreateMotorista(ctx, domain.Motorista{PessoaID: p, CNHNumero: uuid.NewString()[:11], CNHCategoria: "B", CNHValidade: futuro(2)})
				return err
			}
		},
		"ListAbastecimentos": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListAbastecimentos(ctx, nil); return err }
		},
		"RegistrarAbastecimento": func() func(*application.Service) error {
			v, m := e.veiculo("leve"), e.motorista("B", futuro(2))
			return func(s *application.Service) error {
				_, err := s.RegistrarAbastecimento(ctx, domain.Abastecimento{VeiculoID: v.ID, MotoristaID: &m.ID, DataHora: time.Now(), Combustivel: "diesel", Litros: 10, MedidorLeitura: 150})
				return err
			}
		},
		"ListMultas": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListMultas(ctx, nil); return err }
		},
		"RegistrarMulta": func() func(*application.Service) error {
			v := e.veiculo("leve")
			return func(s *application.Service) error {
				_, err := s.RegistrarMulta(ctx, domain.Multa{VeiculoID: v.ID, DataInfracao: "2026-01-10", Descricao: "Excesso de velocidade", Pontos: 4, Valor: 195.23})
				return err
			}
		},
		"ListTaxas": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListTaxas(ctx, nil); return err }
		},
		"RegistrarTaxa": func() func(*application.Service) error {
			v := e.veiculo("leve")
			return func(s *application.Service) error {
				_, err := s.RegistrarTaxa(ctx, domain.Taxa{VeiculoID: v.ID, Tipo: "licenciamento", Exercicio: 2026, Vencimento: "2026-06-30", Valor: 180.0})
				return err
			}
		},
		"ListDiarios": func() func(*application.Service) error {
			return func(s *application.Service) error { _, err := s.ListDiarios(ctx, nil); return err }
		},
		"RegistrarDiario": func() func(*application.Service) error {
			v := e.veiculo("leve")
			mf := 250.0
			return func(s *application.Service) error {
				_, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: v.ID, SaidaEm: time.Now(), MedidorInicial: 200, MedidorFinal: &mf, Origem: "Garagem", Destino: "Obra"})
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

func TestRegrasDaFrota(t *testing.T) {
	e := novoEnv(t)
	ctx := context.Background()
	s := e.svc(infrastructure.NewRepository())
	if _, err := s.CreateVeiculo(ctx, domain.Veiculo{AnoFabricacao: 1900}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("ano inválido")
	}
	if maq := e.veiculo("maquina_pesada"); maq.MedidorTipo != "horimetro" {
		t.Fatalf("máquina usa horímetro: %+v", maq)
	}
	if v := e.veiculo(""); v.Tipo != "leve" || v.MedidorTipo != "hodometro" {
		t.Fatalf("padrões: %+v", v)
	}
	if _, err := s.CreateMotorista(ctx, domain.Motorista{CNHValidade: "2000-01-01"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("CNH vencida")
	}
	abastece := func(v domain.Veiculo, m *domain.Motorista, leitura float64, quando time.Time) error {
		a := domain.Abastecimento{VeiculoID: v.ID, DataHora: quando, Combustivel: "diesel", Litros: 10, MedidorLeitura: leitura}
		if m != nil {
			a.MotoristaID = &m.ID
		}
		_, err := s.RegistrarAbastecimento(ctx, a)
		return err
	}
	cam := e.veiculo("caminhao")
	if err := abastece(cam, nil, 50, time.Now()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("hodômetro regressivo")
	}
	soB := e.motorista("AB", futuro(1))
	if err := abastece(cam, &soB, 120, time.Now()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("categoria incompatível")
	}
	if err := abastece(cam, &soB, 120, time.Now().AddDate(3, 0, 0)); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("CNH vencida na data")
	}
	d := e.motorista("D", futuro(1))
	if err := abastece(cam, &d, 130, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := abastece(cam, nil, 140, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegistrarMulta(ctx, domain.Multa{VeiculoID: cam.ID, DataInfracao: "2026-01-10", Descricao: "", Valor: 100}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("multa sem descrição")
	}
	if _, err := s.RegistrarTaxa(ctx, domain.Taxa{VeiculoID: cam.ID, Tipo: "ipva", Exercicio: 1900, Vencimento: "2026-03-10", Valor: 100}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("taxa com exercício inválido")
	}
	if m, err := s.RegistrarMulta(ctx, domain.Multa{VeiculoID: cam.ID, AutoInfracao: "AI-001", DataInfracao: "2026-01-10", Descricao: "Avanço de sinal", Pontos: 7, Valor: 293.47}); err != nil || m.Status != "aberta" {
		t.Fatalf("multa ok: %+v %v", m, err)
	}
	if lista, err := s.ListMultas(ctx, &cam.ID); err != nil || len(lista) != 1 {
		t.Fatalf("list multas: %+v %v", lista, err)
	}
	if tx, err := s.RegistrarTaxa(ctx, domain.Taxa{VeiculoID: cam.ID, Tipo: "ipva", Exercicio: 2026, Vencimento: "2026-03-10", Valor: 1200}); err != nil || tx.Status != "aberta" {
		t.Fatalf("taxa ok: %+v %v", tx, err)
	}
	if lista, err := s.ListTaxas(ctx, &cam.ID); err != nil || len(lista) != 1 {
		t.Fatalf("list taxas: %+v %v", lista, err)
	}
	mfRuim := 50.0
	if _, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: cam.ID, SaidaEm: time.Now(), MedidorInicial: 100, MedidorFinal: &mfRuim}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("diário com medidor final menor que inicial")
	}
	agora := time.Now()
	antes := agora.Add(-time.Hour)
	if _, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: cam.ID, SaidaEm: agora, ChegadaEm: &antes, MedidorInicial: 100}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("diário com chegada anterior à saída")
	}
	mfOk := 280.0
	depois := agora.Add(time.Hour)
	if dr, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: cam.ID, SaidaEm: agora, ChegadaEm: &depois, MedidorInicial: 200, MedidorFinal: &mfOk, Origem: "Garagem", Destino: "Centro"}); err != nil || dr.MedidorInicial != 200 {
		t.Fatalf("diário ok: %+v %v", dr, err)
	}
	if lista, err := s.ListDiarios(ctx, &cam.ID); err != nil || len(lista) != 1 {
		t.Fatalf("list diarios: %+v %v", lista, err)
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
