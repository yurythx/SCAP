package tenancy

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Provider entrega o banco do cliente do contexto (ADR 093): o repositório
// pede a conexão por aqui e nunca sabe se o cliente está no pool ou num
// silo. Write vai ao banco principal do cliente; Read pode ir a uma réplica
// quando ela existir, e por enquanto é o mesmo banco.
type Provider interface {
	Write(ctx context.Context) *pgxpool.Pool
	Read(ctx context.Context) *pgxpool.Pool
}

// BancoUnico é o Provider de quando todos os clientes estão num banco só,
// que é o começo do pool. Um Provider com roteamento entra no primeiro silo.
type BancoUnico struct {
	Pool *pgxpool.Pool
}

// Write devolve o banco único.
func (b BancoUnico) Write(context.Context) *pgxpool.Pool { return b.Pool }

// Read devolve o banco único.
func (b BancoUnico) Read(context.Context) *pgxpool.Pool { return b.Pool }
