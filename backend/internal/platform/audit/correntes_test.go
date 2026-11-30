package audit

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

// Cada cliente tem a própria corrente (ADR 093, item 6): começa na posição
// 1, valida sozinha, não espera a dos outros, e a leitura só mostra a dele.
func TestCorrentePorCliente(t *testing.T) {
	pool := testPool(t)
	bg := context.Background()
	a := tenancy.ComCliente(bg, uuid.New())
	b := tenancy.ComCliente(bg, uuid.New())
	w := NewWriter(pool)

	// Os dois clientes gravam ao mesmo tempo.
	var wg sync.WaitGroup
	erros := make(chan error, 20)
	for i := range 10 {
		for _, ctx := range []context.Context{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				erros <- w.Record(ctx, Entry{Action: "test.corrente", Metadata: map[string]any{"i": i}})
			}()
		}
	}
	wg.Wait()
	close(erros)
	for err := range erros {
		if err != nil {
			t.Fatal(err)
		}
	}

	r := NewReader(pool)
	for nome, ctx := range map[string]context.Context{"a": a, "b": b} {
		res, err := r.Verify(ctx, 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Valid || res.Checked != 10 {
			t.Fatalf("corrente de %s: %+v", nome, res)
		}
		lista, total, err := r.List(ctx, Filter{}, pagination.New(1, 50, 100))
		if err != nil || total != 10 || len(lista) != 10 || lista[0].ChainPos != 10 || lista[9].ChainPos != 1 {
			t.Fatalf("leitura de %s: total %d, %d linhas, %v", nome, total, len(lista), err)
		}
		if _, err := r.Get(ctx, lista[0].ID, nil); err != nil {
			t.Fatalf("detalhe de %s: %v", nome, err)
		}
	}

	// O registro de um cliente não aparece para o outro.
	daA, _, err := r.List(a, Filter{}, pagination.New(1, 1, 100))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Get(b, daA[0].ID, nil); err == nil {
		t.Fatal("o cliente b não pode ler o registro do cliente a")
	}
}
