package infrastructure

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/iam/domain"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestChefiasPropagamErrosDoBanco(t *testing.T) {
	r := NewRepository()
	ctx := context.Background()
	id := uuid.New()
	p := domain.Posicao{UnidadeID: &id}
	dia := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	calls := map[string]func(db database.DBTX) error{
		"ListChefias":      func(db database.DBTX) error { _, err := r.ListChefias(ctx, db, p); return err },
		"GetChefia":        func(db database.DBTX) error { _, err := r.GetChefia(ctx, db, id); return err },
		"CreateChefia":     func(db database.DBTX) error { _, err := r.CreateChefia(ctx, db, domain.Chefia{}); return err },
		"EncerrarChefia":   func(db database.DBTX) error { _, err := r.EncerrarChefia(ctx, db, id, dia, "x"); return err },
		"DeleteChefia":     func(db database.DBTX) error { return r.DeleteChefia(ctx, db, id) },
		"ChefiasVigentes":  func(db database.DBTX) error { _, err := r.ChefiasVigentes(ctx, db, p, dia); return err },
		"LotacaoPrincipal": func(db database.DBTX) error { _, _, err := r.LotacaoPrincipal(ctx, db, id); return err },
		"UnidadeAcima":     func(db database.DBTX) error { _, err := r.UnidadeAcima(ctx, db, id); return err },
	}
	for name, call := range calls {
		if err := call(dbtest.Fail{}); !errors.Is(err, dbtest.ErrInjected) {
			t.Errorf("%s com o banco fora: %v", name, err)
		}
	}
	for _, name := range []string{"ListChefias", "ChefiasVigentes"} {
		if err := calls[name](dbtest.ScanFail{}); err == nil {
			t.Errorf("%s com linha ilegível deveria falhar", name)
		}
		if err := calls[name](dbtest.RowsErr{}); !errors.Is(err, dbtest.ErrInjected) {
			t.Errorf("%s com erro durante a leitura: %v", name, err)
		}
	}
}

func TestChefiasNoBanco(t *testing.T) {
	pool := dbtest.Pool(t)
	r := NewRepository()
	ctx := context.Background()
	un := dbtest.Unidade(t, pool)
	chefe, outro := dbtest.User(t, pool), dbtest.User(t, pool)
	p := domain.Posicao{UnidadeID: &un}
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	jun := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)

	c, err := r.CreateChefia(ctx, pool, domain.Chefia{Posicao: p, UserID: chefe, Papel: domain.PapelTitular, Ordem: 1, Inicio: jan, Fim: &jun, Ato: "Portaria 1"})
	if err != nil || c.Nome == "" || !c.Inicio.Equal(jan) || c.Fim == nil || !c.Fim.Equal(jun) {
		t.Fatalf("criar: %+v %v", c, err)
	}
	// Outro titular no mesmo período: sobreposto. A mesma pessoa como
	// substituta no período: também.
	if _, err := r.CreateChefia(ctx, pool, domain.Chefia{Posicao: p, UserID: outro, Papel: domain.PapelTitular, Ordem: 1, Inicio: jun}); !errors.Is(err, domain.ErrChefiaSobreposta) {
		t.Fatalf("titular sobreposto: %v", err)
	}
	if _, err := r.CreateChefia(ctx, pool, domain.Chefia{Posicao: p, UserID: chefe, Papel: domain.PapelSubstituto, Ordem: 1, Inicio: jan}); !errors.Is(err, domain.ErrChefiaSobreposta) {
		t.Fatalf("mesma pessoa sobreposta: %v", err)
	}
	// Depois do fim, outro titular entra.
	if _, err := r.CreateChefia(ctx, pool, domain.Chefia{Posicao: p, UserID: outro, Papel: domain.PapelTitular, Ordem: 1, Inicio: jun.AddDate(0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	if v, err := r.ChefiasVigentes(ctx, pool, p, jun); err != nil || len(v) != 1 || v[0].UserID != chefe {
		t.Fatalf("vigentes em junho: %+v %v", v, err)
	}
	if l, err := r.ListChefias(ctx, pool, p); err != nil || len(l) != 2 || l[0].UserID != outro {
		t.Fatalf("histórico: %+v %v", l, err)
	}
	if _, err := r.EncerrarChefia(ctx, pool, c.ID, jan, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteChefia(ctx, pool, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("excluir inexistente: %v", err)
	}
	if err := r.DeleteChefia(ctx, pool, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.LotacaoPrincipal(ctx, pool, chefe); ok || err != nil {
		t.Fatalf("sem lotação principal: %v %v", ok, err)
	}
	if mae, err := r.UnidadeAcima(ctx, pool, un); mae != nil || err != nil {
		t.Fatalf("unidade de primeiro nível: %v %v", mae, err)
	}
}
