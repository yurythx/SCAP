package tenancy

import (
	"context"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Canal do NOTIFY disparado pelos gatilhos do schema controle.
const canalControle = "controle_alterado"

// Destino é para onde vai a requisição de um cliente.
type Destino struct {
	Cliente        uuid.UUID
	Banco          string
	SomenteLeitura bool
	// EmissorSSO é o realm do Keycloak do cliente; vazio = o da instalação.
	EmissorSSO string
	// Unico: a instalação tem um cliente só (órgão único ou implantação
	// própria); o administrador dele é também o operador da plataforma.
	Unico bool
}

// Resolver guarda em memória o mapa do schema controle (host → cliente →
// banco): nenhuma requisição consulta o banco para saber de quem é. Uma
// mudança no mapa chega por NOTIFY e recarrega o cache (ADR 093).
type Resolver struct {
	pool       *pgxpool.Pool
	logger     *slog.Logger
	consulta   string
	canal      string
	minBackoff time.Duration
	maxBackoff time.Duration

	mu      sync.RWMutex
	porHost map[string]Destino
	unico   *Destino
	todos   []uuid.UUID
}

// NovoResolver cria o resolvedor. Carregar precisa rodar antes do primeiro uso.
func NovoResolver(pool *pgxpool.Pool, logger *slog.Logger) *Resolver {
	return &Resolver{pool: pool, logger: logger, consulta: sqlMapa, canal: canalControle,
		minBackoff: time.Second, maxBackoff: 30 * time.Second}
}

const sqlMapa = `
SELECT c.id, r.banco, r.somente_leitura, coalesce(c.emissor_sso, ''),
       coalesce(array_agg(d.host ORDER BY d.host) FILTER (WHERE d.host IS NOT NULL), '{}')
  FROM controle.clientes c
  JOIN controle.roteamento r ON r.cliente_id = c.id
  LEFT JOIN controle.dominios d ON d.cliente_id = c.id
 WHERE c.ativo
 GROUP BY c.id, r.banco, r.somente_leitura, c.emissor_sso`

// linhaDoMapa é uma linha de sqlMapa.
type linhaDoMapa struct {
	Destino
	Hosts []string
}

// Carregar lê o mapa inteiro e troca o cache de uma vez.
func (r *Resolver) Carregar(ctx context.Context) error {
	rows, err := r.pool.Query(ComoSistema(ctx), r.consulta)
	if err != nil {
		return err
	}
	linhas, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (linhaDoMapa, error) {
		var l linhaDoMapa
		err := row.Scan(&l.Cliente, &l.Banco, &l.SomenteLeitura, &l.EmissorSSO, &l.Hosts)
		return l, err
	})
	if err != nil {
		return err
	}
	porHost := map[string]Destino{}
	todos := make([]uuid.UUID, 0, len(linhas))
	for _, l := range linhas {
		todos = append(todos, l.Cliente)
		for _, h := range l.Hosts {
			porHost[h] = l.Destino
		}
	}
	// Com um cliente só, qualquer host entra nele: é a instalação de um
	// órgão (ou o começo do SaaS), que não precisa cadastrar domínio.
	var unico *Destino
	if len(linhas) == 1 {
		linhas[0].Unico = true
		unico = &linhas[0].Destino
		for h := range porHost {
			porHost[h] = linhas[0].Destino
		}
	}
	r.mu.Lock()
	r.porHost, r.unico, r.todos = porHost, unico, todos
	r.mu.Unlock()
	return nil
}

// Clientes devolve os clientes ativos: as rotinas da plataforma que
// trabalham para todos (a carga do índice da busca, as recorrências)
// rodam uma vez para cada um, com o contexto dele.
func (r *Resolver) Clientes() []uuid.UUID {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Clone(r.todos)
}

// PorHost devolve o destino do host (sem porta, sem diferença de caixa).
func (r *Resolver) PorHost(host string) (Destino, bool) {
	host = strings.ToLower(strings.TrimSpace(host))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if d, ok := r.porHost[host]; ok {
		return d, true
	}
	if r.unico != nil {
		return *r.unico, true
	}
	return Destino{}, false
}

// Escutar mantém o cache em dia: LISTEN no canal do controle, recarga a
// cada aviso e logo após (re)conectar, e nova tentativa com espera
// crescente se a conexão cair. Volta quando ctx termina.
func (r *Resolver) Escutar(ctx context.Context) {
	espera := r.minBackoff
	for {
		escutando, err := r.escutarUmaVez(ctx)
		if ctx.Err() != nil {
			return
		}
		if escutando {
			espera = r.minBackoff
		}
		r.logger.Warn("tenancy: LISTEN do controle caiu, reconectando",
			slog.Any("error", err), slog.Duration("retry_in", espera))
		select {
		case <-ctx.Done():
			return
		case <-time.After(espera):
		}
		espera = min(espera*2, r.maxBackoff)
	}
}

// escutarUmaVez devolve escutando=true se o LISTEN chegou a valer.
func (r *Resolver) escutarUmaVez(ctx context.Context) (bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "LISTEN "+r.canal); err != nil {
		return false, err
	}
	// O mapa pode ter mudado enquanto a conexão esteve fora.
	r.recarregar(ctx)
	for {
		if _, err := conn.Conn().WaitForNotification(ctx); err != nil {
			return true, err
		}
		r.recarregar(ctx)
	}
}

func (r *Resolver) recarregar(ctx context.Context) {
	if err := r.Carregar(ctx); err != nil && ctx.Err() == nil {
		// O cache anterior continua valendo até a próxima recarga.
		r.logger.Warn("tenancy: recarga do controle falhou", slog.Any("error", err))
	}
}
