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
	CreateVeiculo(ctx context.Context, db database.DBTX, v Veiculo) (Veiculo, error)
	ListVeiculos(ctx context.Context, db database.DBTX, f FiltroVeiculos, p pagination.Params) ([]Veiculo, int64, error)
	CreateMotorista(ctx context.Context, db database.DBTX, m Motorista) (Motorista, error)
	ListMotoristas(ctx context.Context, db database.DBTX, texto string, p pagination.Params) ([]Motorista, int64, error)
	GetVeiculoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (Veiculo, error)
	GetMotorista(ctx context.Context, db database.DBTX, id uuid.UUID) (Motorista, error)
	CreateAbastecimento(ctx context.Context, db database.DBTX, a Abastecimento) (Abastecimento, error)
	ListAbastecimentos(ctx context.Context, db database.DBTX, f FiltroRegistros, p pagination.Params) ([]Abastecimento, int64, error)
	CreateMulta(ctx context.Context, db database.DBTX, m Multa) (Multa, error)
	ListMultas(ctx context.Context, db database.DBTX, f FiltroRegistros, p pagination.Params) ([]Multa, int64, error)
	CreateTaxa(ctx context.Context, db database.DBTX, t Taxa) (Taxa, error)
	ListTaxas(ctx context.Context, db database.DBTX, f FiltroRegistros, p pagination.Params) ([]Taxa, int64, error)
	CreateDiario(ctx context.Context, db database.DBTX, d DiarioBordo) (DiarioBordo, error)
	ListDiarios(ctx context.Context, db database.DBTX, f FiltroRegistros, p pagination.Params) ([]DiarioBordo, int64, error)
}
