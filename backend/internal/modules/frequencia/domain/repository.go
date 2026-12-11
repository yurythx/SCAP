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
	CreateMarcacao(ctx context.Context, db database.DBTX, m Marcacao) (Marcacao, error)
	ListMarcacoes(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]Marcacao, error)
	CreateAbono(ctx context.Context, db database.DBTX, a Abono) (Abono, error)
	ListAbonos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]Abono, error)
	DecidirAbono(ctx context.Context, db database.DBTX, id uuid.UUID, status, obs string) (Abono, error)
	CompetenciaHomologada(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) (bool, error)
	ListMarcacoesCompetencia(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) ([]Marcacao, error)
	ListAbonosAprovadosPorDia(ctx context.Context, db database.DBTX, vinculoID uuid.UUID, competencia string) (map[string]int, error)
	GetJornadaDiariaVinculo(ctx context.Context, db database.DBTX, vinculoID uuid.UUID) (float64, error)
	CreateEspelho(ctx context.Context, db database.DBTX, e Espelho) (Espelho, error)
	ListEspelhos(ctx context.Context, db database.DBTX, vinculoID *uuid.UUID) ([]Espelho, error)
	HomologarEspelho(ctx context.Context, db database.DBTX, id uuid.UUID, actor string) (Espelho, error)
	GetEspelhoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (Espelho, error)
	AtualizarHorasEspelho(ctx context.Context, db database.DBTX, e Espelho) error
}
