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
	"github.com/yurythx/scap/internal/modules/financeiro/application"
	"github.com/yurythx/scap/internal/modules/financeiro/domain"
	"github.com/yurythx/scap/internal/modules/financeiro/infrastructure"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/fuso"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	ent  uuid.UUID
	ctx  context.Context
}

func novoEnv(t *testing.T) *env {
	pool := dbtest.Pool(t)
	return &env{t: t, pool: pool, ent: dbtest.Entidade(t, pool), ctx: context.Background()}
}

func (e *env) svc(repo domain.Repository) *application.Service {
	return application.NewService(e.pool, repo, outbox.NewWriter("nova.financeiro"))
}

func (e *env) real() *application.Service { return e.svc(infrastructure.NewRepository()) }

func (e *env) conta(saldo float64) domain.ContaBancaria {
	e.t.Helper()
	c, err := e.real().CriarContaBancaria(e.ctx, domain.ContaBancaria{EntidadeID: e.ent, Codigo: "CB-" + uuid.NewString()[:8], Nome: "x", SaldoAtual: saldo, Ativo: true})
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) titulo(tipo string, valor float64) domain.Titulo {
	e.t.Helper()
	p := dbtest.Pessoa(e.t, e.pool)
	empenho := ""
	if tipo == "pagar" {
		empenho = "NE-2026-0001"
	}
	tt, err := e.real().CriarTitulo(e.ctx, domain.Titulo{EntidadeID: e.ent, PessoaID: &p, Origem: "manual", Tipo: tipo, NumeroEmpenho: empenho, Descricao: "x", ValorOriginal: valor, DataEmissao: "2026-01-10", DataVencimento: "2026-02-10"})
	if err != nil {
		e.t.Fatal(err)
	}
	return tt
}

func (e *env) plano(aceita bool) domain.ContaContabil {
	e.t.Helper()
	c, err := e.real().CriarContaContabil(e.ctx, domain.ContaContabil{Codigo: "PC-" + uuid.NewString()[:8], Nome: "x", Tipo: "ativo", Natureza: "devedora", AceitaLancamento: aceita})
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) ordem() uuid.UUID {
	e.t.Helper()
	var req, ord uuid.UUID
	ctx := context.Background()
	if err := e.pool.QueryRow(ctx, `INSERT INTO compras_requisicoes (entidade_id, perfil_contratacao, objeto, valor_estimado, solicitante_id) VALUES ($1, 'privado', 'x', 100, $2) RETURNING id`, e.ent, uuid.New()).Scan(&req); err != nil {
		e.t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `INSERT INTO compras_ordens (requisicao_id, fornecedor_pessoa_id, numero, valor_total) VALUES ($1, $2, $3, 100) RETURNING id`, req, dbtest.Pessoa(e.t, e.pool), "OF-F-"+uuid.NewString()[:8]).Scan(&ord); err != nil {
		e.t.Fatal(err)
	}
	return ord
}

func evento(t *testing.T, p map[string]any) events.Event {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return events.Event{Payload: b}
}

func (e *env) lanc(deb, cred uuid.UUID) domain.Lancamento {
	return domain.Lancamento{EntidadeID: e.ent, DataLancamento: "2026-01-10", Historico: "x",
		Itens: []domain.LancamentoItem{{ContaID: deb, Tipo: "debito", Valor: 10}, {ContaID: cred, Tipo: "credito", Valor: 10}}}
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	e := novoEnv(t)
	type op = func(*application.Service) error
	ops := map[string]func() op{
		"ListContas": func() op {
			return func(s *application.Service) error { _, err := s.ListContasBancarias(e.ctx); return err }
		},
		"Conta": func() op {
			return func(s *application.Service) error {
				_, err := s.CriarContaBancaria(e.ctx, domain.ContaBancaria{EntidadeID: e.ent, Codigo: "F-" + uuid.NewString()[:8], Nome: "x"})
				return err
			}
		},
		"ListPlano": func() op {
			return func(s *application.Service) error { _, err := s.ListPlanoContas(e.ctx); return err }
		},
		"Plano": func() op {
			return func(s *application.Service) error {
				_, err := s.CriarContaContabil(e.ctx, domain.ContaContabil{Codigo: "F-" + uuid.NewString()[:8], Nome: "x", Tipo: "ativo", Natureza: "devedora"})
				return err
			}
		},
		"ListTitulos": func() op { return func(s *application.Service) error { _, err := s.ListTitulos(e.ctx); return err } },
		"Baixa": func() op {
			tt, c := e.titulo("pagar", 10), e.conta(100)
			return func(s *application.Service) error {
				_, err := s.BaixarTitulo(e.ctx, domain.Baixa{TituloID: tt.ID, ContaBancariaID: c.ID, DataBaixa: "2026-01-10", Valor: 4})
				return err
			}
		},
		"ListLanc": func() op {
			return func(s *application.Service) error { _, err := s.ListLancamentos(e.ctx); return err }
		},
		"Lancamento": func() op {
			l := e.lanc(e.plano(true).ID, e.plano(true).ID)
			return func(s *application.Service) error { _, err := s.RegistrarLancamento(e.ctx, l); return err }
		},
		"Medicao": func() op {
			ev := evento(t, map[string]any{"medicao_id": uuid.NewString(), "ordem_id": e.ordem().String(), "fornecedor_pessoa_id": dbtest.Pessoa(t, e.pool).String(), "valor_medido": 10})
			return func(s *application.Service) error { return s.HandleComprasMedicaoEvent(e.ctx, ev) }
		},
		"Folha": func() op {
			ev := evento(t, map[string]any{"competencia_id": uuid.NewString(), "entidade_id": e.ent.String(), "ano": 2026, "mes": 1, "tipo": "mensal", "total_liquido": 10, "total_fgts": 1})
			return func(s *application.Service) error { return s.HandleFolhaFechadaEvent(e.ctx, ev) }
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

func TestBaixas(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	baixar := func(tt, c uuid.UUID, v float64) error {
		_, err := s.BaixarTitulo(e.ctx, domain.Baixa{TituloID: tt, ContaBancariaID: c, DataBaixa: "2026-01-10", Valor: v})
		return err
	}
	if err := baixar(uuid.New(), uuid.New(), 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("valor zero")
	}
	if _, err := s.CriarTitulo(e.ctx, domain.Titulo{ValorOriginal: 0}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("título zero")
	}
	pagar, receber, conta := e.titulo("pagar", 10), e.titulo("receber", 10), e.conta(5)
	if err := baixar(pagar.ID, conta.ID, 11); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("baixa acima do título")
	}
	if err := baixar(pagar.ID, conta.ID, 6); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("pagamento sem saldo")
	}
	if err := baixar(receber.ID, conta.ID, 10); err != nil {
		t.Fatal(err)
	}
	if err := baixar(receber.ID, conta.ID, 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("título liquidado")
	}
	if err := baixar(pagar.ID, conta.ID, 10); err != nil {
		t.Fatalf("saldo 15 após receber paga 10: %v", err)
	}
	// B5 (Lei 4.320/64 arts. 60-64): entidade sob administracao_direta exige numero_empenho.
	p := dbtest.Pessoa(t, e.pool)
	semEmpenho, err := s.CriarTitulo(e.ctx, domain.Titulo{EntidadeID: e.ent, PessoaID: &p, Origem: "manual", Tipo: "pagar", Descricao: "sem ne", ValorOriginal: 2, DataEmissao: "2026-01-10", DataVencimento: "2026-02-10"})
	if err != nil {
		t.Fatal(err)
	}
	if err := baixar(semEmpenho.ID, conta.ID, 2); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("administracao_direta sem empenho deveria falhar: %v", err)
	}
	// Sob regime empresa_estatal, pagamento societário dispensa empenho prévio.
	if _, err := e.pool.Exec(e.ctx, `UPDATE entidades SET regime = 'empresa_estatal' WHERE id = $1`, e.ent); err != nil {
		t.Fatal(err)
	}
	if err := baixar(semEmpenho.ID, conta.ID, 2); err != nil {
		t.Fatalf("empresa_estatal sem empenho deveria baixar: %v", err)
	}
}

func TestLancamentos(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	a, b, sint := e.plano(true).ID, e.plano(true).ID, e.plano(false).ID
	if c, err := s.CriarContaContabil(e.ctx, domain.ContaContabil{Padrao: "cpc", Codigo: "C-" + uuid.NewString()[:8], Nome: "x", Tipo: "receita", Natureza: "credora"}); err != nil || c.Padrao != "cpc" {
		t.Fatalf("padrão informado: %+v %v", c, err)
	}
	ok := e.lanc(a, b)
	invalidos := []domain.Lancamento{
		{Itens: ok.Itens[:1]},
		{Itens: []domain.LancamentoItem{{ContaID: a, Tipo: "debito", Valor: 0}, ok.Itens[1]}},
		{Itens: []domain.LancamentoItem{{ContaID: a, Tipo: "x", Valor: 10}, ok.Itens[1]}},
		{Itens: []domain.LancamentoItem{ok.Itens[0], {ContaID: b, Tipo: "credito", Valor: 9}}},
		e.lanc(sint, b),
	}
	for i, l := range invalidos {
		if _, err := s.RegistrarLancamento(e.ctx, l); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("lançamento inválido %d aceito: %v", i, err)
		}
	}
	if l, err := s.RegistrarLancamento(e.ctx, ok); err != nil || l.ValorTotal != 10 || len(l.Itens) != 2 {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestEventos(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	forn := dbtest.Pessoa(t, e.pool).String()
	ord := e.ordem().String()
	for _, ev := range []events.Event{
		{Payload: []byte("{")},
		evento(t, map[string]any{"medicao_id": "x"}),
		evento(t, map[string]any{"medicao_id": uuid.NewString(), "ordem_id": ord, "fornecedor_pessoa_id": forn, "valor_medido": 0}),
		evento(t, map[string]any{"medicao_id": uuid.NewString(), "ordem_id": uuid.NewString(), "fornecedor_pessoa_id": forn, "valor_medido": 1}),
	} {
		if err := s.HandleComprasMedicaoEvent(e.ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	medID := uuid.NewString()
	med := evento(t, map[string]any{"medicao_id": medID, "ordem_id": ord, "fornecedor_pessoa_id": forn, "valor_medido": 7, "nota_fiscal": "NF-1"})
	for range 2 { // reentrega idempotente
		if err := s.HandleComprasMedicaoEvent(e.ctx, med); err != nil {
			t.Fatal(err)
		}
	}
	for _, ev := range []events.Event{{Payload: []byte("{")}, evento(t, map[string]any{"competencia_id": "x"})} {
		if err := s.HandleFolhaFechadaEvent(e.ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	comp := uuid.NewString()
	// mes 13 (folha de 13º) vence como dezembro; competência antiga vence hoje
	folha := evento(t, map[string]any{"competencia_id": comp, "entidade_id": e.ent.String(), "ano": 2020, "mes": 13, "tipo": "decimo_terceiro",
		"total_liquido": 100, "total_prev_rgps": 11, "total_prev_rpps": 0, "total_irrf": 5, "total_fgts": 8,
		"total_inss_patronal": 27.8, "total_rpps_patronal": 14})
	for range 2 {
		if err := s.HandleFolhaFechadaEvent(e.ctx, folha); err != nil {
			t.Fatal(err)
		}
	}
	l, err := s.ListTitulos(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	origens := map[string]domain.Titulo{}
	achouMedicao := false
	for _, tt := range l {
		if tt.ReferenciaExternaID != nil && tt.ReferenciaExternaID.String() == comp {
			origens[tt.Origem] = tt
		}
		if tt.ReferenciaExternaID == nil || tt.ReferenciaExternaID.String() != medID {
			continue
		}
		achouMedicao = true
		if tt.NumeroDocumento != "NF-1" || tt.Origem != "compras" || tt.PessoaID == nil || tt.Tipo != "pagar" {
			t.Errorf("título da medição: %+v", tt)
		}
	}
	if !achouMedicao {
		t.Error("medição não gerou título a pagar")
	}
	if len(origens) != 6 {
		t.Fatalf("títulos da folha (RPPS retido zerado não gera; inclui INSS/RPPS patronal): %v", origens)
	}
	hoje := fuso.Hoje(time.Now()).Format("2006-01-02")
	for _, o := range []string{"folha_prev_rgps", "folha_irrf", "folha_fgts"} {
		if v := origens[o].DataVencimento; v != hoje {
			t.Errorf("%s de competência antiga vence hoje (%s), veio %s", o, hoje, v)
		}
	}
	if origens["folha_liquido"].PessoaID != nil {
		t.Error("título da folha não tem credor fictício")
	}

	// 13º futuro: INSS vence em 20/12 do ano; IRRF e FGTS em 20/01 seguinte;
	// o documento leva "13S-" para não confundir com a folha mensal.
	comp13 := uuid.NewString()
	ev13 := evento(t, map[string]any{"competencia_id": comp13, "entidade_id": e.ent.String(), "ano": 2099, "mes": 13, "tipo": "decimo_terceiro",
		"total_liquido": 100, "total_prev_rgps": 11, "total_irrf": 5, "total_fgts": 8})
	if err := s.HandleFolhaFechadaEvent(e.ctx, ev13); err != nil {
		t.Fatal(err)
	}
	l, err = s.ListTitulos(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	venc := map[string]domain.Titulo{}
	for _, tt := range l {
		if tt.ReferenciaExternaID != nil && tt.ReferenciaExternaID.String() == comp13 {
			venc[tt.Origem] = tt
		}
	}
	if venc["folha_prev_rgps"].DataVencimento != "2099-12-20" || venc["folha_irrf"].DataVencimento != "2100-01-20" ||
		venc["folha_fgts"].DataVencimento != "2100-01-20" || venc["folha_prev_rgps"].NumeroDocumento != "INSS-13S-13/2099" {
		t.Errorf("vencimentos do 13º: %+v", venc)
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
