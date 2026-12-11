package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/events"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/almoxarifado/application"
	"github.com/yurythx/scap/internal/modules/almoxarifado/domain"
	"github.com/yurythx/scap/internal/modules/almoxarifado/infrastructure"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
}

func (e *env) svc(repo domain.Repository) *application.Service {
	return application.NewService(e.pool, repo, outbox.NewWriter("nova.almoxarifado"))
}

func str(s string) *string { return &s }

// item cria um item e dá entrada de 10 unidades a R$ 5.
func (e *env) item(epi bool, validade *string) domain.Item {
	e.t.Helper()
	s := e.svc(infrastructure.NewRepository())
	it := domain.Item{Codigo: "A-" + uuid.NewString()[:8], Descricao: "Item", EhEPI: epi, CAValidade: validade, Ativo: true}
	if epi {
		it.CANumero = "12345"
	}
	out, err := s.CreateItem(context.Background(), it)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := s.RegistrarMovimentacao(context.Background(), domain.Movimentacao{ItemID: out.ID, Tipo: "entrada", Quantidade: 10, ValorUnitario: 5}); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func evento(t *testing.T, payload any) events.Event {
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return events.Event{Payload: b}
}

func TestFalhaDoRepositorioPropaga(t *testing.T) {
	e := &env{t: t, pool: dbtest.Pool(t)}
	ctx := context.Background()
	pes := dbtest.Pessoa(t, e.pool)
	type op = func() func(*application.Service) error
	ops := map[string]op{
		"ListItens": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, _, err := s.ListItens(ctx, domain.FiltroItens{}, pagination.New(1, 20, 0))
				return err
			}
		},
		"CreateItem": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, err := s.CreateItem(ctx, domain.Item{Codigo: "F-" + uuid.NewString()[:8], Descricao: "x"})
				return err
			}
		},
		"UpdateItem": func() func(*application.Service) error {
			it := e.item(false, nil)
			return func(s *application.Service) error {
				_, err := s.UpdateItem(ctx, it.ID, domain.Item{Codigo: it.Codigo, Descricao: "y", NCM: "84212300"})
				return err
			}
		},
		"ListMovimentacoes": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, _, err := s.ListMovimentacoes(ctx, domain.FiltroMovimentacoes{}, pagination.New(1, 20, 0))
				return err
			}
		},
		"Saida": func() func(*application.Service) error {
			it := e.item(false, nil)
			return func(s *application.Service) error {
				_, err := s.RegistrarMovimentacao(ctx, domain.Movimentacao{ItemID: it.ID, Tipo: "saida", Quantidade: 1})
				return err
			}
		},
		"ListEPIEntregas": func() func(*application.Service) error {
			return func(s *application.Service) error {
				_, _, err := s.ListEPIEntregas(ctx, domain.FiltroEPIEntregas{}, pagination.New(1, 20, 0))
				return err
			}
		},
		"EntregarEPI": func() func(*application.Service) error {
			it := e.item(true, str("2099-12-31"))
			return func(s *application.Service) error {
				_, err := s.EntregarEPI(ctx, domain.EPIEntrega{ItemID: it.ID, PessoaID: pes, DataEntrega: "2026-12-01"})
				return err
			}
		},
		"Oficina": func() func(*application.Service) error {
			it := e.item(false, nil)
			return func(s *application.Service) error {
				return s.HandleOficinaPecaEvent(ctx, evento(t, map[string]any{"os_id": uuid.NewString(), "almox_item_id": it.ID.String(), "quantidade": 1}))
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

func TestRegrasDoAlmoxarifado(t *testing.T) {
	e := &env{t: t, pool: dbtest.Pool(t)}
	ctx := context.Background()
	s := e.svc(infrastructure.NewRepository())
	pes := dbtest.Pessoa(t, e.pool)
	if _, err := s.CreateItem(ctx, domain.Item{Codigo: "E", Descricao: "x", Categoria: "epi"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("EPI sem CA")
	}
	if epi, err := s.CreateItem(ctx, domain.Item{Codigo: "E-" + uuid.NewString()[:8], Descricao: "x", Categoria: "epi", CANumero: "1"}); err != nil || !epi.EhEPI || epi.UnidadeMedida != "UN" {
		t.Fatalf("categoria epi marca EPI: %+v %v", epi, err)
	}
	if _, err := s.CreateItem(ctx, domain.Item{Codigo: "N-" + uuid.NewString()[:8], Descricao: "x", NCM: "123"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("NCM fora do formato")
	}
	ed := e.item(false, nil)
	if err := e.pool.QueryRow(ctx, `SELECT saldo_atual::float8, custo_medio::float8 FROM almox_itens WHERE id = $1`, ed.ID).Scan(&ed.SaldoAtual, &ed.CustoMedio); err != nil {
		t.Fatal(err)
	}
	alt, err := s.UpdateItem(ctx, ed.ID, domain.Item{Codigo: ed.Codigo, Descricao: "Filtro de óleo", Categoria: "peca_oficina",
		CodigoBarras: " 7891234567895 ", NCM: "8421.23.00", Grupo: " Peças mecânicas ", Ativo: true})
	if err != nil || alt.NCM != "84212300" || alt.CodigoBarras != "7891234567895" || alt.Grupo != "Peças mecânicas" || alt.Descricao != "Filtro de óleo" {
		t.Fatalf("edição com dados fiscais: %+v %v", alt, err)
	}
	if alt.SaldoAtual != ed.SaldoAtual || alt.CustoMedio != ed.CustoMedio {
		t.Fatalf("edição não pode mexer em saldo ou custo: %+v", alt)
	}
	if _, err := s.UpdateItem(ctx, ed.ID, domain.Item{Codigo: ed.Codigo, Descricao: "x", EhEPI: true}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("edição para EPI sem CA")
	}
	if _, err := s.UpdateItem(ctx, uuid.New(), domain.Item{Codigo: "z", Descricao: "x"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("item inexistente: %v", err)
	}
	if _, err := s.UpdateItem(ctx, ed.ID, domain.Item{Codigo: "z", Descricao: "x", Grupo: strings.Repeat("g", domain.GrupoMax+1)}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("grupo longo demais")
	}
	it := e.item(false, nil)
	mov := func(tipo string, qtd, valor float64) (domain.Movimentacao, error) {
		return s.RegistrarMovimentacao(ctx, domain.Movimentacao{ItemID: it.ID, Tipo: tipo, Quantidade: qtd, ValorUnitario: valor})
	}
	if _, err := mov("entrada", 10, 0); err != nil { // sem valor: custo mantido
		t.Fatal(err)
	}
	if m, err := mov("saida", 1, 999); err != nil || m.ValorUnitario != 5 {
		t.Fatalf("saída ao custo médio: %+v %v", m, err)
	}
	if _, err := mov("saida", 1000, 0); !errors.Is(err, domain.ErrSaldoInsuficiente) {
		t.Fatal("saldo insuficiente")
	}
	if _, err := mov("x", 1, 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("tipo inválido")
	}

	entrega := func(item uuid.UUID, ca string, val *string, data string, qtd float64) error {
		_, err := s.EntregarEPI(ctx, domain.EPIEntrega{ItemID: item, PessoaID: pes, Quantidade: qtd, DataEntrega: data, CANumero: ca, CAValidade: val})
		return err
	}
	if err := entrega(it.ID, "", nil, "2026-12-01", 1); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("item comum não sai como EPI")
	}
	epi := e.item(true, str("2026-12-31"))
	if err := entrega(epi.ID, "", nil, "2026-12-01", 1000); !errors.Is(err, domain.ErrSaldoInsuficiente) {
		t.Fatal("saldo do EPI")
	}
	if err := entrega(epi.ID, "999", nil, "2026-12-01", 1); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("CA divergente")
	}
	if err := entrega(epi.ID, "", str("2030-01-01"), "2026-12-01", 1); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("validade divergente")
	}
	if err := entrega(epi.ID, "", nil, "2027-01-05", 1); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("CA vencido")
	}
	if err := entrega(epi.ID, "12345", str("2026-12-31"), "2026-12-01", 0); err != nil {
		t.Fatal(err)
	}
	semVal := e.item(true, nil)
	if err := entrega(semVal.ID, "", nil, "2026-12-01", 1); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("EPI sem validade cadastrada")
	}
	// Item EPI cujo CA foi apagado depois do cadastro.
	if _, err := e.pool.Exec(ctx, `UPDATE almox_itens SET ca_numero = '' WHERE id = $1`, semVal.ID); err != nil {
		t.Fatal(err)
	}
	if err := entrega(semVal.ID, "", nil, "2026-12-01", 1); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("EPI sem CA")
	}

	// Consumidor da oficina: payload ruim e divergências não derrubam a fila.
	oficina := func(p any) error { return s.HandleOficinaPecaEvent(ctx, evento(t, p)) }
	if err := s.HandleOficinaPecaEvent(ctx, events.Event{Payload: []byte("{")}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []map[string]any{
		{"almox_item_id": "x", "quantidade": 1},
		{"almox_item_id": it.ID.String(), "quantidade": 0},
		{"os_id": "curta", "almox_item_id": uuid.NewString(), "quantidade": 1},
		{"os_id": uuid.NewString(), "almox_item_id": it.ID.String(), "quantidade": 1e6},
		{"os_id": "curta", "almox_item_id": it.ID.String(), "quantidade": 1},
	} {
		if err := oficina(p); err != nil {
			t.Fatalf("%v: %v", p, err)
		}
	}
}

func TestMapError(t *testing.T) {
	var ae *apperrors.Error
	if application.MapError(nil) != nil {
		t.Fatal("nil")
	}
	for _, err := range []error{domain.ErrNotFound, domain.ErrConflict, domain.ErrInvalid, domain.ErrSaldoInsuficiente} {
		if !errors.As(application.MapError(err), &ae) {
			t.Errorf("%v não mapeado", err)
		}
	}
	boom := errors.New("x")
	if application.MapError(boom) != boom {
		t.Fatal("desconhecido passa adiante")
	}
}

// TestListagensDoAlmoxarifado: busca e filtros do catálogo, do extrato e das
// entregas de EPI, paginados; item inativo não recebe entrada.
func TestListagensDoAlmoxarifado(t *testing.T) {
	e := &env{t: t, pool: dbtest.Pool(t)}
	ctx := context.Background()
	s := e.svc(infrastructure.NewRepository())
	pg := pagination.New(1, 50, 0)
	sim, nao := true, false

	it := e.item(false, nil)
	if _, err := e.pool.Exec(ctx, `UPDATE almox_itens SET estoque_minimo = 20, codigo_barras = '7891234567895', grupo = 'Grupo `+it.Codigo+`' WHERE id = $1`, it.ID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{it.Codigo, "7891234567895", "Grupo " + it.Codigo} {
		l, total, err := s.ListItens(ctx, domain.FiltroItens{Texto: q, Categoria: "consumo", EhEPI: &nao, Ativo: &sim, AbaixoMinimo: true}, pg)
		if err != nil || len(l) == 0 || total == 0 {
			t.Errorf("busca de item %q: %d %v", q, len(l), err)
		}
	}
	if l, _, _ := s.ListItens(ctx, domain.FiltroItens{Texto: it.Codigo, EhEPI: &sim}, pg); len(l) != 0 {
		t.Errorf("filtro eh_epi: %d", len(l))
	}

	if l, total, err := s.ListMovimentacoes(ctx, domain.FiltroMovimentacoes{ItemID: &it.ID, Tipo: "entrada", De: "2000-01-01", Ate: "2999-12-31"}, pg); err != nil || len(l) != 1 || total != 1 || l[0].ItemCodigo != it.Codigo || l[0].ItemDescricao == "" {
		t.Errorf("extrato filtrado: %+v %v", l, err)
	}
	if l, _, _ := s.ListMovimentacoes(ctx, domain.FiltroMovimentacoes{ItemID: &it.ID, Tipo: "saida"}, pg); len(l) != 0 {
		t.Errorf("filtro de tipo: %d", len(l))
	}

	epi := e.item(true, str("2099-12-31"))
	pes := dbtest.Pessoa(t, e.pool)
	if _, err := s.EntregarEPI(ctx, domain.EPIEntrega{ItemID: epi.ID, PessoaID: pes, Quantidade: 1, DataEntrega: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	if l, total, err := s.ListEPIEntregas(ctx, domain.FiltroEPIEntregas{ItemID: &epi.ID, PessoaID: &pes}, pg); err != nil || len(l) != 1 || total != 1 || l[0].PessoaNome == "" || l[0].ItemDescricao == "" {
		t.Errorf("entregas filtradas: %+v %v", l, err)
	}

	if _, err := e.pool.Exec(ctx, `UPDATE almox_itens SET ativo = false WHERE id = $1`, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegistrarMovimentacao(ctx, domain.Movimentacao{ItemID: it.ID, Tipo: "entrada", Quantidade: 1, ValorUnitario: 1}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("entrada em item inativo: %v", err)
	}
	if _, err := s.RegistrarMovimentacao(ctx, domain.Movimentacao{ItemID: it.ID, Tipo: "saida", Quantidade: 1}); err != nil {
		t.Errorf("saída do saldo de item inativo: %v", err)
	}
}
