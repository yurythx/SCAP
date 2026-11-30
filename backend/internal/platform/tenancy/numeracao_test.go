package tenancy

import (
	"context"
	"sort"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// O contador de números da plataforma (migração 000080, ADR 093 item 5):
// sem repetição sob concorrência, separado por cliente e entidade, sem
// lacuna quando a transação desfaz, e com a regra do cliente único.

func proximo(t *testing.T, pool *pgxpool.Pool, ctx context.Context, serie string, entidade *uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(ctx, `SELECT proximo_numero($1, 2026, $2)`, serie, entidade).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNumeracaoPorCliente(t *testing.T) {
	_, pool := resolverDeTeste(t)
	bg := context.Background()
	serie := "teste.n" + uuid.NewString()[:8]
	t.Cleanup(func() { _, _ = pool.Exec(bg, `DELETE FROM numeracao WHERE serie = $1`, serie) })
	a, b := ComCliente(bg, uuid.New()), ComCliente(bg, uuid.New())

	// Vinte gravações ao mesmo tempo, cada uma na sua transação: 1 a 20.
	var mu sync.Mutex
	var wg sync.WaitGroup
	var vistos []int
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := pool.Begin(a)
			if err != nil {
				t.Error(err)
				return
			}
			var n int
			if err := tx.QueryRow(bg, `SELECT proximo_numero($1, 2026)`, serie).Scan(&n); err != nil {
				t.Error(err)
				_ = tx.Rollback(bg)
				return
			}
			if err := tx.Commit(bg); err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			vistos = append(vistos, n)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Ints(vistos)
	for i, n := range vistos {
		if n != i+1 {
			t.Fatalf("números repetidos ou com lacuna: %v", vistos)
		}
	}

	// Outro cliente e outra entidade começam do 1.
	if n := proximo(t, pool, b, serie, nil); n != 1 {
		t.Fatalf("cliente b: %d", n)
	}
	ent := uuid.New()
	if n := proximo(t, pool, a, serie, &ent); n != 1 {
		t.Fatalf("entidade nova: %d", n)
	}

	// Desfazer a transação devolve o número.
	tx, err := pool.Begin(b)
	if err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := tx.QueryRow(bg, `SELECT proximo_numero($1, 2026)`, serie).Scan(&n); err != nil || n != 2 {
		t.Fatalf("na transação: %d %v", n, err)
	}
	_ = tx.Rollback(bg)
	if n := proximo(t, pool, b, serie, nil); n != 2 {
		t.Fatalf("depois do rollback, o 2 de novo: %d", n)
	}
}

func TestNumeracaoSemClienteNaSessao(t *testing.T) {
	_, pool := resolverDeTeste(t)
	bg := context.Background()
	serie := "teste.s" + uuid.NewString()[:8]
	t.Cleanup(func() { _, _ = pool.Exec(bg, `DELETE FROM numeracao WHERE serie = $1`, serie) })
	dono := func() uuid.UUID {
		t.Helper()
		var c uuid.UUID
		if err := pool.QueryRow(bg, `SELECT cliente_id FROM numeracao WHERE serie = $1 ORDER BY ultimo DESC LIMIT 1`, serie).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	var principal uuid.UUID
	if err := pool.QueryRow(bg, `SELECT controle.cliente_unico()`).Scan(&principal); err != nil || principal == uuid.Nil {
		t.Fatalf("o banco de teste tem um cliente só: %v %v", principal, err)
	}

	// Com um cliente só, quem grava sem cliente numera para ele.
	proximo(t, pool, bg, serie, nil)
	if got := dono(); got != principal {
		t.Fatalf("cliente único: %v", got)
	}
	_, _ = pool.Exec(bg, `DELETE FROM numeracao WHERE serie = $1`, serie)

	// Com dois, vai para o cliente nulo, sem colidir com nenhum deles.
	clienteExtra(t, pool)
	proximo(t, pool, bg, serie, nil)
	if got := dono(); got != uuid.Nil {
		t.Fatalf("sem cliente e com vários: %v", got)
	}
}
