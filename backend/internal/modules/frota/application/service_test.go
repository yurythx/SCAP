package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/frota/application"
	"github.com/yurythx/scap/internal/modules/frota/domain"
	"github.com/yurythx/scap/internal/modules/frota/infrastructure"
	"github.com/yurythx/scap/internal/platform/auth"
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
			return func(s *application.Service) error {
				_, _, err := s.ListVeiculos(ctx, domain.FiltroVeiculos{}, pagination.New(1, 10, 0))
				return err
			}
		},
		"CreateVeiculo": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.CreateVeiculo(ctx, domain.Veiculo{EntidadeID: e.ent, CodigoFrota: "X-" + uuid.NewString()[:8], MarcaModelo: "x", AnoFabricacao: 2020})
				return err
			}
		},
		"ListMotoristas": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, _, err := s.ListMotoristas(ctx, "", pagination.New(1, 10, 0))
				return err
			}
		},
		"CreateMotorista": func() func(*application.Service) error {
			p := dbtest.Pessoa(t, e.pool)
			return func(s *application.Service) error {
				_, err := s.CreateMotorista(ctx, domain.Motorista{PessoaID: p, CNHNumero: uuid.NewString()[:11], CNHCategoria: "B", CNHValidade: futuro(2)})
				return err
			}
		},
		"ListAbastecimentos": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, _, err := s.ListAbastecimentos(ctx, domain.FiltroRegistros{}, pagination.New(1, 10, 0))
				return err
			}
		},
		"RegistrarAbastecimento": func() func(*application.Service) error {
			v, m := e.veiculo("leve"), e.motorista("B", futuro(2))
			return func(s *application.Service) error {
				_, err := s.RegistrarAbastecimento(ctx, domain.Abastecimento{VeiculoID: v.ID, MotoristaID: &m.ID, DataHora: time.Now(), Combustivel: "diesel", Litros: 10, MedidorLeitura: 150})
				return err
			}
		},
		"ListMultas": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, _, err := s.ListMultas(ctx, domain.FiltroRegistros{}, pagination.New(1, 10, 0))
				return err
			}
		},
		"RegistrarMulta": func() func(*application.Service) error {
			v := e.veiculo("leve")
			return func(s *application.Service) error {
				_, err := s.RegistrarMulta(ctx, domain.Multa{VeiculoID: v.ID, DataInfracao: "2026-01-10", Descricao: "Excesso de velocidade", Pontos: 4, Valor: 195.23})
				return err
			}
		},
		"ListTaxas": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, _, err := s.ListTaxas(ctx, domain.FiltroRegistros{}, pagination.New(1, 10, 0))
				return err
			}
		},
		"RegistrarTaxa": func() func(*application.Service) error {
			v := e.veiculo("leve")
			return func(s *application.Service) error {
				_, err := s.RegistrarTaxa(ctx, domain.Taxa{VeiculoID: v.ID, Tipo: "licenciamento", Exercicio: 2026, Vencimento: "2026-06-30", Valor: 180.0})
				return err
			}
		},
		"ListDiarios": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, _, err := s.ListDiarios(ctx, domain.FiltroRegistros{}, pagination.New(1, 10, 0))
				return err
			}
		},
		"RegistrarDiario": func() func(*application.Service) error {
			v := e.veiculo("leve")
			m := e.motorista("B", futuro(1))
			mf := 250.0
			return func(s *application.Service) error {
				_, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: v.ID, MotoristaID: &m.ID, SaidaEm: time.Now(), MedidorInicial: 200, MedidorFinal: &mf, Origem: "Garagem", Destino: "Obra"})
				return err
			}
		},
		"RegistrarMultaComMotorista": func() func(*application.Service) error {
			v := e.veiculo("leve")
			m := e.motorista("B", futuro(1))
			return func(s *application.Service) error {
				_, err := s.RegistrarMulta(ctx, domain.Multa{VeiculoID: v.ID, MotoristaID: &m.ID, DataInfracao: "2026-01-10", Descricao: "x", Valor: 10})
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
	if lista, _, err := s.ListMultas(ctx, domain.FiltroRegistros{VeiculoID: &cam.ID}, pagination.New(1, 10, 0)); err != nil || len(lista) != 1 {
		t.Fatalf("list multas: %+v %v", lista, err)
	}
	if tx, err := s.RegistrarTaxa(ctx, domain.Taxa{VeiculoID: cam.ID, Tipo: "ipva", Exercicio: 2026, Vencimento: "2026-03-10", Valor: 1200}); err != nil || tx.Status != "aberta" {
		t.Fatalf("taxa ok: %+v %v", tx, err)
	}
	if lista, _, err := s.ListTaxas(ctx, domain.FiltroRegistros{VeiculoID: &cam.ID}, pagination.New(1, 10, 0)); err != nil || len(lista) != 1 {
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
	if lista, _, err := s.ListDiarios(ctx, domain.FiltroRegistros{VeiculoID: &cam.ID}, pagination.New(1, 10, 0)); err != nil || len(lista) != 1 {
		t.Fatalf("list diarios: %+v %v", lista, err)
	}

	// Diário: medidor inicial abaixo do atual do veículo (já em 280).
	if _, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: cam.ID, SaidaEm: agora, MedidorInicial: 150}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("diário com medidor inicial abaixo do atual: %v", err)
	}
	// Diário com motorista: CNH incompatível, vencida e válida.
	if _, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: cam.ID, MotoristaID: &soB.ID, SaidaEm: agora, MedidorInicial: 300}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("diário com CNH incompatível: %v", err)
	}
	if _, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: cam.ID, MotoristaID: &d.ID, SaidaEm: agora.AddDate(3, 0, 0), MedidorInicial: 300}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("diário com CNH vencida na saída: %v", err)
	}
	if dr, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: cam.ID, MotoristaID: &d.ID, SaidaEm: agora, MedidorInicial: 300}); err != nil || dr.MotoristaID == nil {
		t.Fatalf("diário com motorista apto: %+v %v", dr, err)
	}
	// Multa: o motorista tem de existir; CNH vencida não impede o registro.
	semID := uuid.New()
	if _, err := s.RegistrarMulta(ctx, domain.Multa{VeiculoID: cam.ID, MotoristaID: &semID, DataInfracao: "2026-01-10", Descricao: "x", Valor: 10}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("multa com motorista inexistente: %v", err)
	}
	if _, err := s.RegistrarMulta(ctx, domain.Multa{VeiculoID: cam.ID, MotoristaID: &soB.ID, DataInfracao: "2026-01-10", Descricao: "x", Valor: 10}); err != nil {
		t.Fatalf("multa com motorista: %v", err)
	}
	// Listagem traz placa/código e o nome do motorista.
	if lista, _, err := s.ListAbastecimentos(ctx, domain.FiltroRegistros{VeiculoID: &cam.ID}, pagination.New(1, 10, 0)); err != nil || len(lista) != 2 || lista[0].VeiculoCodigo != cam.CodigoFrota {
		t.Fatalf("abastecimentos com rótulo: %+v %v", lista, err)
	}

	// Motorista inativo não dirige.
	if _, err := e.pool.Exec(ctx, `UPDATE frota_motoristas SET ativo = false WHERE id = $1`, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := abastece(cam, &d, 400, time.Now()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("motorista inativo: %v", err)
	}
	// Veículo baixado: sem uso novo; multa e taxa ainda entram.
	if _, err := e.pool.Exec(ctx, `UPDATE frota_veiculos SET situacao = 'baixado' WHERE id = $1`, cam.ID); err != nil {
		t.Fatal(err)
	}
	if err := abastece(cam, nil, 500, time.Now()); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("abastecimento em veículo baixado: %v", err)
	}
	if _, err := s.RegistrarDiario(ctx, domain.DiarioBordo{VeiculoID: cam.ID, SaidaEm: agora, MedidorInicial: 500}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("diário em veículo baixado: %v", err)
	}
	if _, err := s.RegistrarMulta(ctx, domain.Multa{VeiculoID: cam.ID, DataInfracao: "2026-01-10", Descricao: "depois da baixa", Valor: 10}); err != nil {
		t.Fatalf("multa em veículo baixado: %v", err)
	}
}

func TestEscopoEFiltrosDaFrota(t *testing.T) {
	e := novoEnv(t)
	ctx := context.Background()
	s := e.svc(infrastructure.NewRepository())
	v := e.veiculo("leve")
	if _, err := e.pool.Exec(ctx, `UPDATE frota_veiculos SET placa = 'ABC-1D23' WHERE id = $1`, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegistrarAbastecimento(ctx, domain.Abastecimento{VeiculoID: v.ID, DataHora: time.Date(2026, 3, 10, 15, 0, 0, 0, time.UTC), Combustivel: "diesel", Litros: 10, MedidorLeitura: 150}); err != nil {
		t.Fatal(err)
	}
	pg := pagination.New(1, 50, 0)

	// Busca de veículo pela placa com ou sem hífen, pelo código e pelo modelo.
	for _, q := range []string{"abc1d23", "ABC-1D", v.CodigoFrota, "x"} {
		l, total, err := s.ListVeiculos(ctx, domain.FiltroVeiculos{Texto: q, EntidadeID: &e.ent, Situacao: "disponivel", Tipo: "leve"}, pg)
		if err != nil || len(l) == 0 || total == 0 {
			t.Errorf("busca %q: %d %v", q, len(l), err)
		}
	}
	if l, _, _ := s.ListVeiculos(ctx, domain.FiltroVeiculos{Texto: "---", EntidadeID: &e.ent}, pg); len(l) != 0 {
		t.Errorf("termo sem letras nem dígitos não casa placa: %d", len(l))
	}
	// Abastecimento filtrado pelo dia local.
	if l, _, _ := s.ListAbastecimentos(ctx, domain.FiltroRegistros{VeiculoID: &v.ID, De: "2026-03-10", Ate: "2026-03-10"}, pg); len(l) != 1 {
		t.Errorf("abastecimento no dia: %d", len(l))
	}
	if l, _, _ := s.ListAbastecimentos(ctx, domain.FiltroRegistros{VeiculoID: &v.ID, De: "2026-03-11"}, pg); len(l) != 0 {
		t.Errorf("abastecimento depois do dia: %d", len(l))
	}
	if l, _, err := s.ListMotoristas(ctx, "", pg); err != nil || l == nil {
		t.Fatalf("motoristas: %v", err)
	}
	m := e.motorista("B", futuro(1))
	if l, total, err := s.ListMotoristas(ctx, m.CNHNumero, pg); err != nil || len(l) != 1 || total != 1 || l[0].PessoaNome == "" {
		t.Fatalf("busca de motorista pela CNH: %+v %v", l, err)
	}

	// ADR 013: gestor de outra entidade não registra nem vê nada deste veículo.
	outra := dbtest.Entidade(t, e.pool)
	fora := auth.WithIdentity(ctx, auth.Identity{Scopes: []auth.Scope{{Permissions: []string{"frota:read", "frota:manage"}, EntidadeID: &outra}}})
	proibido := func(err error, caso string) {
		t.Helper()
		var ae *apperrors.Error
		if !errors.As(err, &ae) || ae.Status != 403 {
			t.Errorf("%s fora do escopo deveria ser 403: %v", caso, err)
		}
	}
	_, err := s.RegistrarAbastecimento(fora, domain.Abastecimento{VeiculoID: v.ID, DataHora: time.Now(), Combustivel: "diesel", Litros: 1, MedidorLeitura: 200})
	proibido(err, "abastecimento")
	_, err = s.RegistrarMulta(fora, domain.Multa{VeiculoID: v.ID, DataInfracao: "2026-01-10", Descricao: "x", Valor: 1})
	proibido(err, "multa")
	_, err = s.RegistrarTaxa(fora, domain.Taxa{VeiculoID: v.ID, Tipo: "ipva", Exercicio: 2026, Vencimento: "2026-03-10", Valor: 1})
	proibido(err, "taxa")
	_, err = s.RegistrarDiario(fora, domain.DiarioBordo{VeiculoID: v.ID, SaidaEm: time.Now(), MedidorInicial: 200})
	proibido(err, "diário")
	if l, total, _ := s.ListVeiculos(fora, domain.FiltroVeiculos{}, pg); len(l) != 0 || total != 0 {
		t.Errorf("veículos fora do escopo: %d", len(l))
	}
	if l, _, _ := s.ListAbastecimentos(fora, domain.FiltroRegistros{}, pg); len(l) != 0 {
		t.Errorf("abastecimentos fora do escopo: %d", len(l))
	}
	if l, _, _ := s.ListMultas(fora, domain.FiltroRegistros{Status: "aberta", De: "2000-01-01", Ate: "2100-01-01"}, pg); len(l) != 0 {
		t.Errorf("multas fora do escopo: %d", len(l))
	}
	if l, _, _ := s.ListTaxas(fora, domain.FiltroRegistros{Status: "aberta", De: "2000-01-01", Ate: "2100-01-01"}, pg); len(l) != 0 {
		t.Errorf("taxas fora do escopo: %d", len(l))
	}
	if l, _, _ := s.ListDiarios(fora, domain.FiltroRegistros{De: "2000-01-01", Ate: "2100-01-01"}, pg); len(l) != 0 {
		t.Errorf("diários fora do escopo: %d", len(l))
	}
	nesta := auth.WithIdentity(ctx, auth.Identity{Scopes: []auth.Scope{{Permissions: []string{"frota:read", "frota:manage"}, EntidadeID: &e.ent}}})
	if _, err := s.RegistrarTaxa(nesta, domain.Taxa{VeiculoID: v.ID, Tipo: "ipva", Exercicio: 2026, Vencimento: "2026-03-10", Valor: 1}); err != nil {
		t.Fatalf("taxa no próprio escopo: %v", err)
	}
	if l, _, _ := s.ListTaxas(nesta, domain.FiltroRegistros{VeiculoID: &v.ID}, pg); len(l) != 1 || l[0].VeiculoPlaca == "" {
		t.Errorf("taxa no escopo, com placa: %+v", l)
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
