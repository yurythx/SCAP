package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/database"
)

// Chefia na estrutura (ADR 090): cada unidade e cada departamento têm um
// titular e substitutos, cada um com vigência e o ato que o designou.

// Papéis de uma designação.
const (
	PapelTitular    = "titular"
	PapelSubstituto = "substituto"
)

var (
	// ErrChefiaSobreposta: a vigência cruza a de outro titular da posição,
	// ou a da mesma pessoa já designada nela.
	ErrChefiaSobreposta = errors.New("iam: designação sobreposta")
	// ErrSemChefia: nenhuma chefia em exercício acima da pessoa.
	ErrSemChefia = errors.New("iam: sem chefia designada")
)

// Posicao é a unidade ou o departamento de uma chefia (só um dos dois).
type Posicao struct {
	UnidadeID      *uuid.UUID `json:"unidade_id,omitempty"`
	DepartamentoID *uuid.UUID `json:"departamento_id,omitempty"`
}

// Chefia é uma designação de titular ou substituto.
type Chefia struct {
	ID uuid.UUID `json:"id"`
	Posicao
	UserID uuid.UUID `json:"user_id"`
	// Nome é o nome de exibição da pessoa (só leitura).
	Nome  string `json:"nome"`
	Papel string `json:"papel"`
	Ordem int    `json:"ordem"`
	// Inicio e Fim são dias (o fim é inclusive; nil = sem fim previsto).
	Inicio       time.Time  `json:"inicio"`
	Fim          *time.Time `json:"fim,omitempty"`
	Ato          string     `json:"ato"`
	CreatedAt    time.Time  `json:"created_at"`
	CreatedBy    string     `json:"created_by"`
	EncerradaPor string     `json:"encerrada_por,omitempty"`
}

// ChefiaImediata é a resposta a "quem aprova por esta pessoa neste dia".
type ChefiaImediata struct {
	// Posicao é onde a chefia foi achada: o departamento ou a unidade da
	// lotação principal, ou uma unidade acima.
	Posicao
	Titular Chefia `json:"titular"`
	// EmExercicio é quem responde no dia: o titular ou, na ausência dele,
	// o primeiro substituto presente.
	EmExercicio  Chefia `json:"em_exercicio"`
	Substituicao bool   `json:"substituicao"`
}

// ChefiaRepository é a persistência das chefias.
type ChefiaRepository interface {
	// ListChefias devolve as designações da posição, da mais recente para
	// a mais antiga.
	ListChefias(ctx context.Context, db database.DBTX, p Posicao) ([]Chefia, error)
	GetChefia(ctx context.Context, db database.DBTX, id uuid.UUID) (Chefia, error)
	CreateChefia(ctx context.Context, db database.DBTX, c Chefia) (Chefia, error)
	EncerrarChefia(ctx context.Context, db database.DBTX, id uuid.UUID, fim time.Time, por string) (Chefia, error)
	DeleteChefia(ctx context.Context, db database.DBTX, id uuid.UUID) error
	// ChefiasVigentes devolve as designações da posição que valem no dia:
	// o titular primeiro, depois os substitutos pela ordem.
	ChefiasVigentes(ctx context.Context, db database.DBTX, p Posicao, dia time.Time) ([]Chefia, error)
	// LotacaoPrincipal devolve o escopo da lotação principal da pessoa
	// (ok false: ela não tem lotação principal numa unidade).
	LotacaoPrincipal(ctx context.Context, db database.DBTX, userID uuid.UUID) (Scope, bool, error)
	// UnidadeAcima devolve a unidade-mãe (nil no primeiro nível).
	UnidadeAcima(ctx context.Context, db database.DBTX, unidadeID uuid.UUID) (*uuid.UUID, error)
}
