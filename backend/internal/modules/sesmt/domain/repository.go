package domain

import (
	"context"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/database"
)

// Repository é a persistência do módulo. O serviço depende desta interface
// (e não do repositório concreto) para que os testes injetem falhas em cada
// chamada (scripts/genfault.py).
type Repository interface {
	CreateASO(ctx context.Context, db database.DBTX, a ASO) (ASO, error)
	ListASOs(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]ASO, error)
	CreateCAT(ctx context.Context, db database.DBTX, c CAT) (CAT, error)
	ListCATs(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]CAT, error)
	CreateRisco(ctx context.Context, db database.DBTX, ar AmbienteRisco) (AmbienteRisco, error)
	ListRiscos(ctx context.Context, db database.DBTX) ([]AmbienteRisco, error)
	CreateEPIEntrega(ctx context.Context, db database.DBTX, e EPIEntrega) (EPIEntrega, error)
	ListEPIEntregas(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]EPIEntrega, error)
	CreateTreinamento(ctx context.Context, db database.DBTX, t Treinamento) (Treinamento, error)
	ListTreinamentos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]Treinamento, error)
	FindVinculoAtivoByPessoa(ctx context.Context, db database.DBTX, pessoaID uuid.UUID) (uuid.UUID, error)
	ExistsEPIByReferencia(ctx context.Context, db database.DBTX, refID uuid.UUID) (bool, error)
}
