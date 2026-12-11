package domain

import (
	"context"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
)

// Repository é a persistência do módulo. O serviço depende desta interface
// (e não do repositório concreto) para que os testes injetem falhas em cada
// chamada (scripts/genfault.py).
type Repository interface {
	CreateContaBancaria(ctx context.Context, db database.DBTX, c ContaBancaria) (ContaBancaria, error)
	GetContaBancariaForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (ContaBancaria, error)
	UpdateSaldoConta(ctx context.Context, db database.DBTX, id uuid.UUID, saldo float64) error
	ListContasBancarias(ctx context.Context, db database.DBTX, escopo auth.EscopoSQL) ([]ContaBancaria, error)
	CreateContaContabil(ctx context.Context, db database.DBTX, c ContaContabil) (ContaContabil, error)
	ListPlanoContas(ctx context.Context, db database.DBTX) ([]ContaContabil, error)
	ContaAceitaLancamento(ctx context.Context, db database.DBTX, id uuid.UUID) (bool, error)
	CreateTitulo(ctx context.Context, db database.DBTX, t Titulo) (Titulo, error)
	GetTituloForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (Titulo, error)
	ListTitulos(ctx context.Context, db database.DBTX, f FiltroTitulos, p pagination.Params) ([]Titulo, int64, error)
	CreateBaixa(ctx context.Context, db database.DBTX, b Baixa, novoValorPago float64, novoStatus string) (Baixa, error)
	CreateLancamento(ctx context.Context, db database.DBTX, l Lancamento) (Lancamento, error)
	ListLancamentos(ctx context.Context, db database.DBTX, f FiltroLancamentos, p pagination.Params) ([]Lancamento, int64, error)
	LookupOrdemEntidade(ctx context.Context, db database.DBTX, ordemID uuid.UUID) (uuid.UUID, error)
	LookupEntidadeRegime(ctx context.Context, db database.DBTX, entidadeID uuid.UUID) (string, error)
}
