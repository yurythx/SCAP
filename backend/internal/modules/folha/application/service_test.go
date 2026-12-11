package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/folha/application"
	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/modules/folha/infrastructure"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	ctx  context.Context
}

func novoEnv(t *testing.T) *env {
	return &env{t: t, pool: dbtest.Pool(t), ctx: context.Background()}
}

func (e *env) svc(repo domain.Repository) *application.Service {
	return application.NewService(e.pool, repo, outbox.NewWriter("nova.folha"))
}

func (e *env) real() *application.Service { return e.svc(infrastructure.NewRepository()) }

func (e *env) rubrica(natureza string, incide bool) uuid.UUID {
	e.t.Helper()
	r, err := e.real().CriarRubrica(e.ctx, domain.Rubrica{Codigo: "T" + uuid.NewString()[:8], Nome: "Rubrica", Natureza: natureza, IncideINSS: incide, IncideIRRF: incide, IncideFGTS: incide, Ativo: true})
	if err != nil {
		e.t.Fatal(err)
	}
	return r.ID
}

func (e *env) comp(ent uuid.UUID, tipo string) domain.Competencia {
	e.t.Helper()
	c, err := e.real().CriarCompetencia(e.ctx, domain.Competencia{EntidadeID: ent, Ano: 2025, Mes: 6, Tipo: tipo})
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// cenario cria uma entidade com um vínculo CLT/RGPS de 8.000 (todos os
// descontos e o FGTS incidem) e um lançamento manual de provento.
func (e *env) cenario() (domain.Competencia, dbtest.VinculoFixture) {
	e.t.Helper()
	v := dbtest.VinculoCom(e.t, e.pool, "clt", "rgps", 8000)
	c := e.comp(v.EntidadeID, "")
	if _, err := e.real().LancarManual(e.ctx, c.ID, v.ID, e.rubrica("provento", true), 1, 100); err != nil {
		e.t.Fatal(err)
	}
	return c, v
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	e := novoEnv(t)
	type op = func(*application.Service) error
	ops := map[string]func() op{
		"ListRubricas": func() op { return func(s *application.Service) error { _, err := s.ListRubricas(e.ctx); return err } },
		"Rubrica": func() op {
			return func(s *application.Service) error {
				_, err := s.CriarRubrica(e.ctx, domain.Rubrica{Codigo: "F" + uuid.NewString()[:8], Nome: "x", Natureza: "provento"})
				return err
			}
		},
		"ListComp": func() op {
			return func(s *application.Service) error { _, err := s.ListCompetencias(e.ctx); return err }
		},
		"Comp": func() op {
			ent := dbtest.Entidade(t, e.pool)
			return func(s *application.Service) error {
				_, err := s.CriarCompetencia(e.ctx, domain.Competencia{EntidadeID: ent, Ano: 2025, Mes: 6})
				return err
			}
		},
		"Manual": func() op {
			v := dbtest.Vinculo(t, e.pool)
			c, rub := e.comp(v.EntidadeID, "mensal"), e.rubrica("provento", false)
			return func(s *application.Service) error {
				_, err := s.LancarManual(e.ctx, c.ID, v.ID, rub, 1, 10)
				return err
			}
		},
		"Manual após cálculo": func() op {
			c, v := e.cenario()
			if _, err := e.real().CalcularCompetencia(e.ctx, c.ID); err != nil {
				t.Fatal(err)
			}
			rub := e.rubrica("provento", false)
			return func(s *application.Service) error {
				_, err := s.LancarManual(e.ctx, c.ID, v.ID, rub, 1, 10)
				return err
			}
		},
		"Contracheques": func() op {
			c, _ := e.cenario()
			return func(s *application.Service) error { _, err := s.ListContracheques(e.ctx, c.ID); return err }
		},
		"eSocial": func() op {
			c, _ := e.cenario()
			return func(s *application.Service) error { _, err := s.ListEventosESocial(e.ctx, c.ID); return err }
		},
		"Calcular": func() op {
			c, _ := e.cenario()
			return func(s *application.Service) error { _, err := s.CalcularCompetencia(e.ctx, c.ID); return err }
		},
		"Calcular com férias": func() op {
			c, v := e.cenario()
			e.ferias(v.ID, "2025-06-11", "2025-07-10", "aprovado")
			return func(s *application.Service) error { _, err := s.CalcularCompetencia(e.ctx, c.ID); return err }
		},
		"Calcular com faltas": func() op {
			c, v := e.cenario()
			if _, err := e.pool.Exec(e.ctx, `INSERT INTO frequencia_espelhos (vinculo_id, competencia, horas_previstas, horas_trabalhadas, horas_extras, horas_falta, status) VALUES ($1, '2025-06', 200, 180, 0, 20, 'homologado')`, v.ID); err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.CalcularCompetencia(e.ctx, c.ID); return err }
		},
		"Fechar": func() op {
			c, _ := e.cenario()
			if _, err := e.real().CalcularCompetencia(e.ctx, c.ID); err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.FecharCompetencia(e.ctx, c.ID, "x"); return err }
		},
		"13º 1ª parcela": func() op {
			ent := dbtest.Entidade(t, e.pool)
			dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000)
			c, err := e.real().CriarCompetencia(e.ctx, domain.Competencia{EntidadeID: ent, Ano: 2026, Mes: 11, Tipo: "decimo_terceiro"})
			if err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.CalcularCompetencia(e.ctx, c.ID); return err }
		},
		"13º final": func() op {
			ent := dbtest.Entidade(t, e.pool)
			v := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000)
			adi, err := e.real().CriarCompetencia(e.ctx, domain.Competencia{EntidadeID: ent, Ano: 2026, Mes: 11, Tipo: "decimo_terceiro"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.real().CalcularCompetencia(e.ctx, adi.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := e.real().FecharCompetencia(e.ctx, adi.ID, "x"); err != nil {
				t.Fatal(err)
			}
			c, err := e.real().CriarCompetencia(e.ctx, domain.Competencia{EntidadeID: ent, Ano: 2026, Mes: 13, Tipo: "decimo_terceiro"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.real().LancarManual(e.ctx, c.ID, v.ID, e.rubrica("provento", true), 1, 100); err != nil {
				t.Fatal(err)
			}
			if _, err := e.real().LancarManual(e.ctx, c.ID, v.ID, e.rubrica("desconto", false), 1, 10); err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.CalcularCompetencia(e.ctx, c.ID); return err }
		},
		"Complementar": func() op {
			ent := dbtest.Entidade(t, e.pool)
			v := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000)
			c := e.comp(ent, "complementar")
			if _, err := e.real().LancarManual(e.ctx, c.ID, v.ID, e.rubrica("provento", true), 1, 500); err != nil {
				t.Fatal(err)
			}
			if _, err := e.real().LancarManual(e.ctx, c.ID, v.ID, e.rubrica("desconto", false), 1, 50); err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.CalcularCompetencia(e.ctx, c.ID); return err }
		},
		"Rescisão": func() op {
			ent := dbtest.Entidade(t, e.pool)
			v := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000)
			if _, err := e.pool.Exec(e.ctx, `UPDATE rh_vinculos SET data_desligamento = '2025-06-20', situacao = 'desligado' WHERE id = $1`, v.ID); err != nil {
				t.Fatal(err)
			}
			c := e.comp(ent, "rescisao")
			if _, err := e.real().LancarManual(e.ctx, c.ID, v.ID, e.rubrica("provento", true), 1, 100); err != nil {
				t.Fatal(err)
			}
			if _, err := e.real().LancarManual(e.ctx, c.ID, v.ID, e.rubrica("desconto", false), 1, 10); err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.CalcularCompetencia(e.ctx, c.ID); return err }
		},
		"GetParametros": func() op {
			ent := dbtest.Entidade(t, e.pool)
			if _, err := e.real().SalvarParametrosEntidade(e.ctx, domain.ParametrosPadrao(ent)); err != nil {
				t.Fatal(err)
			}
			return func(s *application.Service) error { _, err := s.GetParametrosEntidade(e.ctx, ent); return err }
		},
		"SalvarParametros": func() op {
			ent := dbtest.Entidade(t, e.pool)
			return func(s *application.Service) error {
				_, err := s.SalvarParametrosEntidade(e.ctx, domain.ParametrosPadrao(ent))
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

func TestCadastros(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	if _, err := s.CriarRubrica(e.ctx, domain.Rubrica{Codigo: " ", Nome: "x"}); !errors.Is(err, domain.ErrValidation) {
		t.Fatal("rubrica sem código")
	}
	r := domain.Rubrica{Codigo: "D" + uuid.NewString()[:8], Nome: "x", Natureza: "provento"}
	if _, err := s.CriarRubrica(e.ctx, r); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CriarRubrica(e.ctx, r); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatal("rubrica duplicada")
	}
	for _, c := range []domain.Competencia{{}, {EntidadeID: uuid.New(), Ano: 1999, Mes: 1}, {EntidadeID: uuid.New(), Ano: 2101, Mes: 1}, {EntidadeID: uuid.New(), Ano: 2025, Mes: 0}, {EntidadeID: uuid.New(), Ano: 2025, Mes: 14}} {
		if _, err := s.CriarCompetencia(e.ctx, c); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("competência inválida aceita: %+v", c)
		}
	}
	ent := dbtest.Entidade(t, e.pool)
	if c := e.comp(ent, ""); c.Tipo != "mensal" || c.Status != "aberta" {
		t.Fatalf("padrão: %+v", c)
	}
	if _, err := s.CriarCompetencia(e.ctx, domain.Competencia{EntidadeID: ent, Ano: 2025, Mes: 6}); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatal("competência duplicada")
	}
}

func TestLancamentoManual(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	v := dbtest.Vinculo(t, e.pool)
	c, rub := e.comp(v.EntidadeID, ""), e.rubrica("provento", false)
	if _, err := s.LancarManual(e.ctx, c.ID, v.ID, rub, 1, -1); !errors.Is(err, domain.ErrValidation) {
		t.Fatal("valor negativo")
	}
	if _, err := s.LancarManual(e.ctx, uuid.New(), v.ID, rub, 1, 1); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("competência inexistente")
	}
	if _, err := s.LancarManual(e.ctx, c.ID, uuid.New(), rub, 1, 1); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("vínculo inexistente")
	}
	if _, err := s.LancarManual(e.ctx, c.ID, v.ID, uuid.New(), 1, 1); !errors.Is(err, domain.ErrValidation) {
		t.Fatal("rubrica inexistente")
	}
	if it, err := s.LancarManual(e.ctx, c.ID, v.ID, rub, 1, 10.005); err != nil || it.Origem != "manual" {
		t.Fatalf("%+v %v", it, err)
	}
}

func TestCalculoEFechamento(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	ent := dbtest.Entidade(t, e.pool)
	clt := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000)
	est := dbtest.VinculoEm(t, e.pool, ent, "estatutario", "rpps", 9000)
	meio := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000)
	zero := dbtest.VinculoEm(t, e.pool, ent, "estagiario", "rgps", 0)
	saiu := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000)
	if _, err := e.pool.Exec(e.ctx, `UPDATE rh_vinculos SET data_admissao = '2025-06-16' WHERE id = $1`, meio.ID); err != nil {
		t.Fatal(err)
	}
	c := e.comp(ent, "mensal")
	prov, provSem, desc := e.rubrica("provento", true), e.rubrica("provento", false), e.rubrica("desconto", false)
	for _, l := range []struct {
		v   uuid.UUID
		rub uuid.UUID
		val float64
	}{{clt.ID, prov, 200}, {clt.ID, provSem, 50}, {clt.ID, desc, 30}, {saiu.ID, prov, 1}} {
		if _, err := s.LancarManual(e.ctx, c.ID, l.v, l.rub, 1, l.val); err != nil {
			t.Fatal(err)
		}
	}
	// desligado antes da competência: o contracheque criado pelo lançamento sai no cálculo
	if _, err := e.pool.Exec(e.ctx, `UPDATE rh_vinculos SET situacao = 'desligado', data_desligamento = '2025-05-31' WHERE id = $1`, saiu.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FecharCompetencia(e.ctx, c.ID, "x"); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatal("fechar sem calcular")
	}
	for range 2 { // recálculo é idempotente
		if _, err := s.CalcularCompetencia(e.ctx, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	ccs, err := s.ListContracheques(e.ctx, c.ID)
	if err != nil || len(ccs) != 4 {
		t.Fatalf("contracheques: %d %v", len(ccs), err)
	}
	por := map[uuid.UUID]domain.Contracheque{}
	for _, cc := range ccs {
		por[cc.VinculoID] = cc
	}
	if cc := por[clt.ID]; cc.TotalProventos != 3250 || cc.BaseINSS != 3200 || cc.BaseFGTS != 3200 || cc.ValorFGTS != 256 {
		t.Errorf("CLT com manuais: %+v", cc)
	}
	if cc := por[meio.ID]; cc.TotalProventos != 1500 {
		t.Errorf("admissão no dia 16 paga 15 dias: %+v", cc)
	}
	if cc := por[est.ID]; cc.ValorFGTS != 0 || cc.ValorINSS <= 0 || cc.ValorIRRF <= 0 {
		t.Errorf("estatutário/RPPS: %+v", cc)
	}
	if cc := por[zero.ID]; cc.ValorLiquido != 0 {
		t.Errorf("sem salário: %+v", cc)
	}
	f, err := s.FecharCompetencia(e.ctx, c.ID, "gestor")
	if err != nil || f.Status != "fechada" {
		t.Fatalf("%+v %v", f, err)
	}
	evs, err := s.ListEventosESocial(e.ctx, c.ID)
	if err != nil || len(evs) != 9 { // 4×(S-1200|S-1202 + S-1210) + S-1299
		t.Fatalf("eventos eSocial: %d %v", len(evs), err)
	}
	if _, err := s.FecharCompetencia(e.ctx, c.ID, "x"); !errors.Is(err, domain.ErrCompetenciaClosed) {
		t.Fatal("refechar")
	}
	if _, err := s.CalcularCompetencia(e.ctx, c.ID); !errors.Is(err, domain.ErrCompetenciaClosed) {
		t.Fatal("recalcular fechada")
	}
	if _, err := s.LancarManual(e.ctx, c.ID, clt.ID, prov, 1, 1); !errors.Is(err, domain.ErrCompetenciaClosed) {
		t.Fatal("lançar em fechada")
	}
}

func TestParametrosEEncargosPatronais(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	ent := dbtest.Entidade(t, e.pool)
	// Sem cadastro prévio retorna os padrões legais.
	padrao, err := s.GetParametrosEntidade(e.ctx, ent)
	if err != nil || padrao.AliquotaRPPSServidor != 0.14 || padrao.AliquotaINSSPatronal != 0.20 {
		t.Fatalf("padrão: %+v %v", padrao, err)
	}
	if _, err := s.SalvarParametrosEntidade(e.ctx, domain.ParametrosEntidade{}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("parâmetros inválidos aceitos: %v", err)
	}
	// Configura RPPS 11% servidor / 18% patronal e INSS 20% + RAT 3% × FAP 1,0 + Terceiros 0% (órgão público).
	custom := domain.ParametrosEntidade{
		EntidadeID: ent, AliquotaRPPSServidor: 0.11, AliquotaRPPSPatronal: 0.18,
		AliquotaINSSPatronal: 0.20, AliquotaRAT: 0.03, FAP: 1.0, AliquotaTerceiros: 0,
	}
	if _, err := s.SalvarParametrosEntidade(e.ctx, custom); err != nil {
		t.Fatal(err)
	}
	dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 4000)
	dbtest.VinculoEm(t, e.pool, ent, "estatutario", "rpps", 5000)
	comp := e.comp(ent, "mensal")
	calc, err := s.CalcularCompetencia(e.ctx, comp.ID)
	if err != nil {
		t.Fatal(err)
	}
	// RGPS 4000 × 23% = 920; RPPS 5000 × 18% = 900.
	if calc.TotalINSSPatronal != 920 || calc.TotalRPPSPatronal != 900 {
		t.Fatalf("totais patronais: got (%.2f, %.2f), want (920, 900)", calc.TotalINSSPatronal, calc.TotalRPPSPatronal)
	}
	ccs, err := s.ListContracheques(e.ctx, comp.ID)
	if err != nil || len(ccs) != 2 {
		t.Fatalf("contracheques: %d %v", len(ccs), err)
	}
	for _, cc := range ccs {
		if cc.RegimePrevidencia == "rpps" && (cc.ValorINSS != 550 || cc.ValorRPPSPatronal != 900) {
			t.Errorf("RPPS servidor 11%% (550) e patronal 18%% (900): %+v", cc)
		}
		if cc.RegimePrevidencia == "rgps" && cc.ValorINSSPatronal != 920 {
			t.Errorf("RGPS patronal 23%% (920): %+v", cc)
		}
	}
}

func TestFaltasHomologadasNaFolha(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	ent := dbtest.Entidade(t, e.pool)
	v := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 4000)
	// Espelho homologado com 20h de falta (4000 / 200 * 20 = R$ 400,00 de desconto).
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO frequencia_espelhos (vinculo_id, competencia, horas_previstas, horas_trabalhadas, horas_extras, horas_falta, status) VALUES ($1, '2025-06', 200, 180, 0, 20, 'homologado')`, v.ID); err != nil {
		t.Fatal(err)
	}
	comp := e.comp(ent, "mensal")
	if _, err := s.CalcularCompetencia(e.ctx, comp.ID); err != nil {
		t.Fatal(err)
	}
	ccs, err := s.ListContracheques(e.ctx, comp.ID)
	if err != nil || len(ccs) != 1 {
		t.Fatalf("contracheques: %d %v", len(ccs), err)
	}
	// Base previdenciária e FGTS caem de 4000 para 3600 (4000 - 400 de faltas).
	if ccs[0].BaseINSS != 3600 || ccs[0].BaseFGTS != 3600 {
		t.Fatalf("faltas deveriam reduzir bases para 3600: %+v", ccs[0])
	}
}

type tipoDesconhecidoRepo struct{ *infrastructure.Repository }

func (tipoDesconhecidoRepo) GetCompetenciaForUpdate(context.Context, database.DBTX, uuid.UUID) (domain.Competencia, error) {
	return domain.Competencia{ID: uuid.New(), EntidadeID: uuid.New(), Ano: 2025, Mes: 6, Tipo: "desconhecido", Status: "aberta"}, nil
}

func TestComplementarRescisaoEBeneficio(t *testing.T) {
	e := novoEnv(t)
	s := e.real()

	// Tipo desconhecido no motor devolve ErrValidation.
	if _, err := e.svc(tipoDesconhecidoRepo{infrastructure.NewRepository()}).CalcularCompetencia(e.ctx, uuid.New()); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("tipo desconhecido deveria falhar: %v", err)
	}

	// Complementar: só vínculos com lançamentos manuais entram; líquido negativo é recusado.
	ent := dbtest.Entidade(t, e.pool)
	v1 := dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000)
	_ = dbtest.VinculoEm(t, e.pool, ent, "clt", "rgps", 3000) // sem lançamento: fica fora
	comp := e.comp(ent, "complementar")
	if _, err := s.LancarManual(e.ctx, comp.ID, v1.ID, e.rubrica("provento", true), 1, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, comp.ID); err != nil {
		t.Fatal(err)
	}
	ccs, err := s.ListContracheques(e.ctx, comp.ID)
	if err != nil || len(ccs) != 1 || ccs[0].TotalProventos != 1000 {
		t.Fatalf("complementar: %+v %v", ccs, err)
	}
	if _, err := s.LancarManual(e.ctx, comp.ID, v1.ID, e.rubrica("desconto", false), 1, 5000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, comp.ID); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("líquido negativo complementar: %v", err)
	}

	// Rescisão: só desligados na competência entram (saldo salário + 13º prop + férias prop + 1/3 isentas).
	entR := dbtest.Entidade(t, e.pool)
	_ = dbtest.VinculoEm(t, e.pool, entR, "clt", "rgps", 3000) // ativo: fica fora
	vDesl := dbtest.VinculoEm(t, e.pool, entR, "clt", "rgps", 3000)
	if _, err := e.pool.Exec(e.ctx, `UPDATE rh_vinculos SET data_admissao = '2025-01-01', data_desligamento = '2025-06-20', situacao = 'desligado' WHERE id = $1`, vDesl.ID); err != nil {
		t.Fatal(err)
	}
	compR := e.comp(entR, "rescisao")
	if _, err := s.CalcularCompetencia(e.ctx, compR.ID); err != nil {
		t.Fatal(err)
	}
	ccsR, err := s.ListContracheques(e.ctx, compR.ID)
	// Saldo 20/30 = 2000; 13º 6/12 = 1500; férias 6/12 = 1500; 1/3 = 500 => bruto 5500, base INSS/FGTS = 3500.
	if err != nil || len(ccsR) != 1 || ccsR[0].TotalProventos != 5500 || ccsR[0].BaseINSS != 3500 {
		t.Fatalf("rescisão: %+v %v", ccsR, err)
	}
	if _, err := s.LancarManual(e.ctx, compR.ID, vDesl.ID, e.rubrica("desconto", false), 1, 99999); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, compR.ID); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("líquido negativo rescisão: %v", err)
	}

	// Licença médica > 15 dias (01/06 a 30/06 = 30 dias -> 15 dias pagos pelo órgão, 15 em benefício INSS).
	entB := dbtest.Entidade(t, e.pool)
	vBen := dbtest.VinculoEm(t, e.pool, entB, "clt", "rgps", 3000)
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO rh_afastamentos (vinculo_id, tipo, inicio, fim, status) VALUES ($1, 'licenca_medica', '2025-06-01', '2025-06-30', 'aprovado')`, vBen.ID); err != nil {
		t.Fatal(err)
	}
	compB := e.comp(entB, "mensal")
	if _, err := s.CalcularCompetencia(e.ctx, compB.ID); err != nil {
		t.Fatal(err)
	}
	ccsB, err := s.ListContracheques(e.ctx, compB.ID)
	if err != nil || len(ccsB) != 1 || ccsB[0].TotalProventos != 1500 {
		t.Fatalf("benefício >15d deveria pagar 15/30 (1500): %+v %v", ccsB, err)
	}
}

func TestCasosDeRecusa(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	if _, err := s.CalcularCompetencia(e.ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("calcular inexistente")
	}
	if _, err := s.FecharCompetencia(e.ctx, uuid.New(), "x"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("fechar inexistente")
	}
	vazia := e.comp(dbtest.Entidade(t, e.pool), "")
	if _, err := s.CalcularCompetencia(e.ctx, vazia.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FecharCompetencia(e.ctx, vazia.ID, "x"); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatal("fechar sem contracheques")
	}
	v := dbtest.Vinculo(t, e.pool)
	neg := e.comp(v.EntidadeID, "")
	if _, err := s.LancarManual(e.ctx, neg.ID, v.ID, e.rubrica("desconto", false), 1, 99999); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, neg.ID); !errors.Is(err, domain.ErrValidation) {
		t.Fatal("líquido negativo deve ser recusado")
	}
}

func TestFechamentoSemOutbox(t *testing.T) {
	e := novoEnv(t)
	c, _ := e.cenario()
	s := application.NewService(e.pool, infrastructure.NewRepository(), nil)
	if _, err := s.CalcularCompetencia(e.ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if f, err := s.FecharCompetencia(e.ctx, c.ID, "x"); err != nil || f.Status != "fechada" {
		t.Fatalf("%+v %v", f, err)
	}
}

func TestMapError(t *testing.T) {
	var ae *apperrors.Error
	if application.MapError(nil) != nil {
		t.Fatal("nil")
	}
	for _, err := range []error{domain.ErrNotFound, domain.ErrDuplicate, domain.ErrCompetenciaClosed, domain.ErrInvalidTransition, domain.ErrValidation} {
		if !errors.As(application.MapError(err), &ae) {
			t.Errorf("%v não mapeado", err)
		}
	}
	boom := errors.New("x")
	if application.MapError(boom) != boom {
		t.Fatal("desconhecido passa adiante")
	}
}

func proibido(err error) bool {
	var ae *apperrors.Error
	return errors.As(err, &ae) && ae.Status == 403
}

// TestEscopoERegrasDoLancamento: ADR 013 em todas as operações da
// competência; lançamento só de vínculo da mesma entidade; lançamento depois
// do cálculo devolve a competência a 'aberta' (exige recálculo antes de fechar).
func TestEscopoERegrasDoLancamento(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	c, v := e.cenario()
	perms := []string{"folha:read", "folha:manage", "folha:fechar"}
	outra := dbtest.Entidade(t, e.pool)
	fora := auth.WithIdentity(e.ctx, auth.Identity{Scopes: []auth.Scope{{Permissions: perms, EntidadeID: &outra}}})
	nesta := auth.WithIdentity(e.ctx, auth.Identity{Scopes: []auth.Scope{{Permissions: perms, EntidadeID: &v.EntidadeID}}})
	rub := e.rubrica("provento", true)

	contem := func(l []domain.Competencia) bool {
		for _, x := range l {
			if x.ID == c.ID {
				return true
			}
		}
		return false
	}
	if l, err := s.ListCompetencias(fora); err != nil || contem(l) {
		t.Errorf("outra entidade vê a competência: %v", err)
	}
	if l, err := s.ListCompetencias(nesta); err != nil || !contem(l) {
		t.Errorf("competência da entidade some: %v", err)
	}
	if _, err := s.LancarManual(fora, c.ID, v.ID, rub, 1, 10); !proibido(err) {
		t.Errorf("lançar fora do escopo: %v", err)
	}
	if _, err := s.CalcularCompetencia(fora, c.ID); !proibido(err) {
		t.Errorf("calcular fora do escopo: %v", err)
	}
	if _, err := s.ListContracheques(fora, c.ID); !proibido(err) {
		t.Errorf("contracheques fora do escopo: %v", err)
	}
	if _, err := s.ListEventosESocial(fora, c.ID); !proibido(err) {
		t.Errorf("eSocial fora do escopo: %v", err)
	}
	if _, err := s.ListContracheques(nesta, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("contracheques de competência inexistente: %v", err)
	}
	outroVinc := dbtest.Vinculo(t, e.pool)
	if _, err := s.LancarManual(nesta, c.ID, outroVinc.ID, rub, 1, 10); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("vínculo de outra entidade: %v", err)
	}

	if got, err := s.CalcularCompetencia(nesta, c.ID); err != nil || got.Status != "calculada" {
		t.Fatalf("calcular: %+v %v", got, err)
	}
	if _, err := s.FecharCompetencia(fora, c.ID, "x"); !proibido(err) {
		t.Errorf("fechar fora do escopo: %v", err)
	}
	if _, err := s.LancarManual(nesta, c.ID, v.ID, rub, 1, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FecharCompetencia(nesta, c.ID, "x"); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Errorf("fechar com lançamento posterior ao cálculo: %v", err)
	}
	if _, err := s.CalcularCompetencia(nesta, c.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.FecharCompetencia(nesta, c.ID, "x"); err != nil || got.Status != "fechada" {
		t.Errorf("fechar após recálculo: %+v %v", got, err)
	}
	if l, err := s.ListContracheques(nesta, c.ID); err != nil || len(l) == 0 {
		t.Errorf("contracheques: %d %v", len(l), err)
	}
}
