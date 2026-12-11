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
	CreateRequisicao(ctx context.Context, db database.DBTX, req Requisicao) (Requisicao, error)
	GetRequisicaoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (Requisicao, error)
	ListRequisicoes(ctx context.Context, db database.DBTX, f FiltroRequisicoes, p pagination.Params) ([]Requisicao, int64, error)
	VincularFluxoRequisicao(ctx context.Context, db database.DBTX, id, instanciaID uuid.UUID) error
	DecidirRequisicao(ctx context.Context, db database.DBTX, id uuid.UUID, status string, aprovadorID uuid.UUID) (Requisicao, error)
	CreateCotacao(ctx context.Context, db database.DBTX, c Cotacao) (Cotacao, error)
	ListCotacoes(ctx context.Context, db database.DBTX, f FiltroCompras, p pagination.Params) ([]Cotacao, int64, error)
	CreateOrdem(ctx context.Context, db database.DBTX, o OrdemFornecimento) (OrdemFornecimento, error)
	GetOrdemForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (OrdemFornecimento, error)
	ListOrdens(ctx context.Context, db database.DBTX, f FiltroCompras, p pagination.Params) ([]OrdemFornecimento, int64, error)
	NextNumeroMedicao(ctx context.Context, db database.DBTX, ordemID uuid.UUID) (int, error)
	CreateMedicao(ctx context.Context, db database.DBTX, m Medicao) (Medicao, error)
	GetMedicaoForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (Medicao, error)
	AtestarMedicao(ctx context.Context, db database.DBTX, id uuid.UUID, status string, atestadorID uuid.UUID, ordemID uuid.UUID, novoStatusOrdem string, novoValorMedido float64) (Medicao, error)
	ListMedicoes(ctx context.Context, db database.DBTX, f FiltroCompras, p pagination.Params) ([]Medicao, int64, error)
	AlvoDaOrdem(ctx context.Context, db database.DBTX, ordemID uuid.UUID) (uuid.UUID, *uuid.UUID, error)
	CountCotacoes(ctx context.Context, db database.DBTX, reqID uuid.UUID) (int, error)
	CotacaoDoFornecedor(ctx context.Context, db database.DBTX, reqID, fornID uuid.UUID) (uuid.UUID, float64, error)
	OutraVencedora(ctx context.Context, db database.DBTX, reqID, fornID uuid.UUID) (bool, error)
	MarcarVencedora(ctx context.Context, db database.DBTX, cotacaoID uuid.UUID) error
	SomaOrdensAtivas(ctx context.Context, db database.DBTX, reqID uuid.UUID) (float64, error)
}
