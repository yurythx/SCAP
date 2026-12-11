package domain

import (
	"context"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/platform/database"
)

// Repository é a persistência do módulo. O serviço depende desta interface
// (e não do repositório concreto) para que os testes injetem falhas em cada
// chamada (scripts/genfault.py).
type Repository interface {
	CreateItem(ctx context.Context, db database.DBTX, it Item) (Item, error)
	GetItemForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (Item, error)
	UpdateItem(ctx context.Context, db database.DBTX, it Item) (Item, error)
	UpdateSaldoCusto(ctx context.Context, db database.DBTX, id uuid.UUID, saldo, custoMedio float64) error
	ListItens(ctx context.Context, db database.DBTX, f FiltroItens, p pagination.Params) ([]Item, int64, error)
	CreateMovimentacao(ctx context.Context, db database.DBTX, m Movimentacao) (Movimentacao, error)
	ListMovimentacoes(ctx context.Context, db database.DBTX, f FiltroMovimentacoes, p pagination.Params) ([]Movimentacao, int64, error)
	CreateEPIEntrega(ctx context.Context, db database.DBTX, e EPIEntrega) (EPIEntrega, error)
	ListEPIEntregas(ctx context.Context, db database.DBTX, f FiltroEPIEntregas, p pagination.Params) ([]EPIEntrega, int64, error)
}
