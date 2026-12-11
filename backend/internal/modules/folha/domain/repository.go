package domain

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
)

// Repository é a persistência do módulo. O serviço depende desta interface
// (e não do repositório concreto) para que os testes injetem falhas em cada
// chamada (scripts/genfault.py).
type Repository interface {
	ListRubricas(ctx context.Context, db database.DBTX) ([]Rubrica, error)
	CriarRubrica(ctx context.Context, db database.DBTX, x Rubrica) (Rubrica, error)
	EnsureRubricaSistema(ctx context.Context, db database.DBTX, codigo, nome, natureza, esocial string, inss, irrf, fgts bool) (uuid.UUID, error)
	ListCompetencias(ctx context.Context, db database.DBTX, escopo auth.EscopoSQL) ([]Competencia, error)
	GetCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID) (Competencia, error)
	ReabrirCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID) error
	CriarCompetencia(ctx context.Context, db database.DBTX, x Competencia) (Competencia, error)
	GetCompetenciaForUpdate(ctx context.Context, db database.DBTX, id uuid.UUID) (Competencia, error)
	ListVinculosAtivos(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, inicio, fim time.Time) ([]VinculoAtivo, error)
	ListDependentesIRRF(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, inicio, fim time.Time) (map[uuid.UUID][]DependenteIRRF, error)
	ListFeriasAprovadas(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, inicio, fim time.Time) (map[uuid.UUID][]PeriodoFerias, error)
	ListLicencasMedicasAprovadas(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, inicio, fim time.Time) (map[uuid.UUID][]PeriodoFerias, error)
	ListHorasFaltaHomologadas(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, competencia string) (map[uuid.UUID]float64, error)
	ListOutras13DoAno(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, ano int, exceto uuid.UUID) ([]Competencia, error)
	Adiantamentos13Pagos(ctx context.Context, db database.DBTX, entidadeID uuid.UUID, ano int) (map[uuid.UUID]float64, error)
	ListLancamentosManuais(ctx context.Context, db database.DBTX, compID uuid.UUID) (map[uuid.UUID][]LancamentoManual, error)
	UpsertContracheque(ctx context.Context, db database.DBTX, c Contracheque) (Contracheque, error)
	LimparItensAutomaticos(ctx context.Context, db database.DBTX, ccID uuid.UUID) error
	InserirItem(ctx context.Context, db database.DBTX, item ItemFolha) (ItemFolha, error)
	AtualizarTotaisCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID, bruto, descontos, liquido, fgts, inssPat, rppsPat float64) (Competencia, error)
	FecharCompetencia(ctx context.Context, db database.DBTX, id uuid.UUID, ator string) (Competencia, error)
	ListContrachequesTx(ctx context.Context, db database.DBTX, compID uuid.UUID) ([]Contracheque, error)
	ListContracheques(ctx context.Context, db database.DBTX, compID uuid.UUID) ([]Contracheque, error)
	GetVinculo(ctx context.Context, db database.DBTX, vinculoID uuid.UUID) (VinculoAtivo, error)
	InserirEventoESocial(ctx context.Context, db database.DBTX, ev EventoESocial) (EventoESocial, error)
	ListEventosESocial(ctx context.Context, db database.DBTX, compID uuid.UUID) ([]EventoESocial, error)
	RemoverContrachequesFora(ctx context.Context, db database.DBTX, compID uuid.UUID, manter []uuid.UUID) error
	GetParametrosEntidade(ctx context.Context, db database.DBTX, entidadeID uuid.UUID) (ParametrosEntidade, error)
	UpsertParametrosEntidade(ctx context.Context, db database.DBTX, p ParametrosEntidade) (ParametrosEntidade, error)
}
