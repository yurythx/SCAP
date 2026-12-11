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
	CreateOS(ctx context.Context, db database.DBTX, os OrdemServico) (OrdemServico, error)
	ListOS(ctx context.Context, db database.DBTX, f FiltroOS, p pagination.Params) ([]OrdemServico, int64, error)
	SituacaoVeiculo(ctx context.Context, db database.DBTX, veiculoID uuid.UUID) (string, error)
	GetOSForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (OrdemServico, error)
	LookupAlmoxCustoMedio(ctx context.Context, db database.DBTX, itemID uuid.UUID) (float64, error)
	AddOSItem(ctx context.Context, db database.DBTX, it OSItem) (OSItem, error)
	ConcluirOS(ctx context.Context, db database.DBTX, id uuid.UUID) (OrdemServico, error)
	CreatePneu(ctx context.Context, db database.DBTX, p Pneu) (Pneu, error)
	ListPneus(ctx context.Context, db database.DBTX, f FiltroPneus, p pagination.Params) ([]Pneu, int64, error)
}
