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
	CreateBem(ctx context.Context, db database.DBTX, b Bem) (Bem, error)
	GetBem(ctx context.Context, db database.DBTX, id uuid.UUID, forUpdate bool) (Bem, error)
	ListBens(ctx context.Context, db database.DBTX, f FiltroBens, p pagination.Params) ([]Bem, int64, error)
	UpdateBemEstado(ctx context.Context, db database.DBTX, b Bem) error
	CreateMovimentacao(ctx context.Context, db database.DBTX, m Movimentacao) (Movimentacao, error)
	ListMovimentacoes(ctx context.Context, db database.DBTX, f FiltroMovimentacoes, p pagination.Params) ([]Movimentacao, int64, error)
	UnidadeDaEntidade(ctx context.Context, db database.DBTX, unidadeID, entidadeID uuid.UUID) (bool, error)
	DepreciacaoNoMes(ctx context.Context, db database.DBTX, bemID uuid.UUID, dataMov string) (bool, error)
}
