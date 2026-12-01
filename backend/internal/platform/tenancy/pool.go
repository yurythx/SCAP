package tenancy

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// sqlVariaveis grava as duas variáveis da conexão num só ida e volta.
const sqlVariaveis = `SELECT set_config('app.cliente_id', $1, false), set_config('app.sistema', $2, false)`

// PrepararPool liga ao pool o gancho que grava, a cada vez que uma conexão
// é entregue, o cliente e o modo sistema do contexto de quem a pediu. Toda
// consulta (dentro ou fora de transação, de qualquer módulo) passa a
// carregar o cliente sem que o repositório saiba disso.
//
// A variável é de sessão e é regravada em toda entrega, com o valor do
// novo contexto (vazio quando não há cliente): nada passa de um uso da
// conexão para o outro. Com um PgBouncer em modo transaction na frente
// (ADR 093), isto vira SET LOCAL na abertura de cada transação.
func PrepararPool(cfg *pgxpool.Config) {
	cfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		cliente := ""
		if c, ok := Cliente(ctx); ok {
			cliente = c.String()
		}
		sistema := ""
		if Sistema(ctx) {
			sistema = "on"
		}
		if _, err := conn.Exec(ctx, sqlVariaveis, cliente, sistema); err != nil {
			// A conexão não sabe a quem serve: descarta e falha a entrega.
			return false, err
		}
		return true, nil
	}
}

// ObservarSemCliente devolve um ajuste do pool (aplicado depois de
// PrepararPool) que chama aviso a cada conexão entregue sem cliente e
// fora do modo sistema. É a medição que antecede o modo estrito do RLS
// (ADR 093): enquanto houver aviso, alguma rotina ainda consulta o banco
// sem dizer de quem são os dados.
func ObservarSemCliente(aviso func(ctx context.Context)) func(*pgxpool.Config) {
	return func(cfg *pgxpool.Config) {
		anterior := cfg.PrepareConn
		cfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
			if _, ok := Cliente(ctx); !ok && !Sistema(ctx) {
				aviso(ctx)
			}
			if anterior == nil {
				return true, nil
			}
			return anterior(ctx, conn)
		}
	}
}
