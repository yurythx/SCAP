package tenancy

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// resolverDeTeste usa um pool do banco de teste e esperas curtas. Segura a
// trava do controle: os testes que criam clientes não se atropelam.
func resolverDeTeste(t *testing.T) (*Resolver, *pgxpool.Pool) {
	t.Helper()
	pool := poolComGanchoN(t, 4)
	dbtest.Exclusivo(t, dbtest.Pool(t), "controle")
	r := NovoResolver(pool, discard())
	r.minBackoff, r.maxBackoff = time.Millisecond, 2*time.Millisecond
	return r, pool
}

// clienteExtra cria um cliente com os hosts dados e o apaga no fim.
func clienteExtra(t *testing.T, pool *pgxpool.Pool, hosts ...string) uuid.UUID {
	t.Helper()
	dbtest.ExigeDono(t)
	ctx := context.Background()
	var id uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO controle.clientes (nome) VALUES ('Órgão de teste') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM controle.clientes WHERE id = $1`, id) })
	if _, err := pool.Exec(ctx, `INSERT INTO controle.roteamento (cliente_id) VALUES ($1)`, id); err != nil {
		t.Fatal(err)
	}
	for _, h := range hosts {
		if _, err := pool.Exec(ctx, `INSERT INTO controle.dominios (host, cliente_id) VALUES ($1, $2)`, h, id); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// esperar repete cond até ela valer ou o prazo acabar.
func esperar(t *testing.T, cond func() bool) {
	t.Helper()
	for fim := time.Now().Add(5 * time.Second); time.Now().Before(fim); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("a condição não chegou a valer")
}

func TestClienteUnicoAtendeQualquerHost(t *testing.T) {
	r, pool := resolverDeTeste(t)
	if _, ok := r.PorHost("qualquer.coisa"); ok {
		t.Fatal("antes de carregar, ninguém")
	}
	if err := r.Carregar(context.Background()); err != nil {
		t.Fatal(err)
	}
	d, ok := r.PorHost("scap.exemplo.gov.br")
	if !ok || d.Cliente == uuid.Nil || d.Banco != "principal" || d.SomenteLeitura || !d.Unico {
		t.Fatalf("o cliente principal atende tudo: %+v %v", d, ok)
	}
	if c := r.Clientes(); len(c) != 1 || c[0] != d.Cliente {
		t.Fatalf("clientes ativos: %v", c)
	}
	// Com o domínio cadastrado (como em produção), o host dele também vem
	// marcado como instalação de um cliente só.
	dbtest.ExigeDono(t) // cadastra domínio no controle
	if _, err := pool.Exec(context.Background(), `INSERT INTO controle.dominios (host, cliente_id) VALUES ('unico.scap.test', $1)`, d.Cliente); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM controle.dominios WHERE host = 'unico.scap.test'`)
	})
	if err := r.Carregar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d, ok := r.PorHost("unico.scap.test"); !ok || !d.Unico {
		t.Fatalf("domínio do cliente único: %+v %v", d, ok)
	}
}

func TestVariosClientesPeloHost(t *testing.T) {
	r, pool := resolverDeTeste(t)
	outro := clienteExtra(t, pool, "orgao-b.scap.test")
	if _, err := pool.Exec(context.Background(), `UPDATE controle.roteamento SET somente_leitura = true WHERE cliente_id = $1`, outro); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE controle.clientes SET emissor_sso = 'https://sso.b.test/realms/b' WHERE id = $1`, outro); err != nil {
		t.Fatal(err)
	}
	if err := r.Carregar(context.Background()); err != nil {
		t.Fatal(err)
	}
	d, ok := r.PorHost(" ORGAO-B.scap.test:443 ")
	if !ok || d.Cliente != outro || !d.SomenteLeitura || d.EmissorSSO != "https://sso.b.test/realms/b" || d.Unico {
		t.Fatalf("host com porta e maiúsculas: %+v %v", d, ok)
	}
	if _, ok := r.PorHost("desconhecido.scap.test"); ok {
		t.Fatal("com dois clientes, host sem cadastro não entra em nenhum")
	}
	if c := r.Clientes(); len(c) != 2 || !slices.Contains(c, outro) {
		t.Fatalf("clientes ativos: %v", c)
	}
}

func TestCarregarFalha(t *testing.T) {
	r, pool := resolverDeTeste(t)
	r.consulta = `SELECT 'não é uuid', 'b', false, '', '{}'::text[]`
	if err := r.Carregar(context.Background()); err == nil {
		t.Fatal("linha ilegível")
	}
	pool.Close()
	r.consulta = sqlMapa
	if err := r.Carregar(context.Background()); err == nil {
		t.Fatal("pool fechado")
	}
}

func TestEscutarRecarregaNoAvisoEReconecta(t *testing.T) {
	r, pool := resolverDeTeste(t)
	ctx, cancel := context.WithCancel(context.Background())
	feito := make(chan struct{})
	go func() { r.Escutar(ctx); close(feito) }()
	t.Cleanup(func() { cancel(); <-feito })

	// O aviso do NOTIFY recarrega o cache.
	a := clienteExtra(t, pool, "aviso-a.scap.test")
	esperar(t, func() bool { d, ok := r.PorHost("aviso-a.scap.test"); return ok && d.Cliente == a })

	// A conexão do LISTEN cai: o resolvedor reconecta e volta a ouvir.
	if _, err := dbtest.Pool(t).Exec(context.Background(),
		`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query = 'LISTEN controle_alterado'`); err != nil {
		t.Fatal(err)
	}
	b := clienteExtra(t, pool, "aviso-b.scap.test")
	esperar(t, func() bool { d, ok := r.PorHost("aviso-b.scap.test"); return ok && d.Cliente == b })

}

func TestEscutarSemBancoTentaDeNovoAteParar(t *testing.T) {
	r, pool := resolverDeTeste(t)
	pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	r.Escutar(ctx) // volta quando o prazo acaba, depois de várias tentativas

	// O prazo acaba no meio da espera entre tentativas: volta na hora.
	r.minBackoff = time.Hour
	ctx2, cancel2 := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel2()
	inicio := time.Now()
	r.Escutar(ctx2)
	if time.Since(inicio) > 10*time.Second {
		t.Fatal("deveria voltar ao fim do prazo, sem esperar a próxima tentativa")
	}
}

func TestEscutarComCanalInvalidoERecargaQueFalha(t *testing.T) {
	r, _ := resolverDeTeste(t)
	r.canal = "canal invalido"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	r.Escutar(ctx)

	// LISTEN funciona, mas a recarga falha: o cache antigo continua.
	r2 := NovoResolver(r.pool, discard())
	r2.minBackoff, r2.maxBackoff = time.Millisecond, 2*time.Millisecond
	r2.consulta = `SELECT 1`
	ctx2, cancel2 := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel2()
	r2.Escutar(ctx2)
}
