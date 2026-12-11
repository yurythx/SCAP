package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/auth"
)

// LimiteDispensaPesquisa é o limite de dispensa por valor (art. 75, II da
// Lei 14.133/2021) acima do qual perfis públicos exigem pesquisa com ≥ 3 cotações.
const LimiteDispensaPesquisa = 59906.02

// TipoFluxoRequisicao é o tipo de definição em platform/fluxo consumido pelas
// requisições de compra quando há alçadas configuradas para o cliente.
const TipoFluxoRequisicao = "compras.requisicao"

var (
	ErrNotFound  = errors.New("registro de compras não encontrado")
	ErrConflict  = errors.New("transição de estado inválida ou conflito em compras")
	ErrForbidden = errors.New("segregação de funções: solicitante não pode aprovar a própria requisição ou atestar a própria medição")
	ErrInvalid   = errors.New("dados de compras inválidos")
)

type Requisicao struct {
	ID                uuid.UUID  `json:"id"`
	EntidadeID        uuid.UUID  `json:"entidade_id"`
	UnidadeID         *uuid.UUID `json:"unidade_id,omitempty"`
	PerfilContratacao string     `json:"perfil_contratacao"`
	Objeto            string     `json:"objeto"`
	Justificativa     string     `json:"justificativa,omitempty"`
	ValorEstimado     float64    `json:"valor_estimado"`
	Status            string     `json:"status"`
	SolicitanteID     uuid.UUID  `json:"solicitante_id"`
	AprovadorID       *uuid.UUID `json:"aprovador_id,omitempty"`
	FluxoInstanciaID  *uuid.UUID `json:"fluxo_instancia_id,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type Cotacao struct {
	ID                 uuid.UUID `json:"id"`
	RequisicaoID       uuid.UUID `json:"requisicao_id"`
	FornecedorPessoaID uuid.UUID `json:"fornecedor_pessoa_id"`
	ValorTotal         float64   `json:"valor_total"`
	PrazoEntregaDias   int       `json:"prazo_entrega_dias"`
	Vencedora          bool      `json:"vencedora"`
	FornecedorNome     string    `json:"fornecedor_nome,omitempty"`
	Observacao         string    `json:"observacao,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

type OrdemFornecimento struct {
	ID                 uuid.UUID  `json:"id"`
	RequisicaoID       uuid.UUID  `json:"requisicao_id"`
	FornecedorPessoaID uuid.UUID  `json:"fornecedor_pessoa_id"`
	Numero             string     `json:"numero"`
	FornecedorNome     string     `json:"fornecedor_nome,omitempty"`
	ValorTotal         float64    `json:"valor_total"`
	ValorMedido        float64    `json:"valor_medido"`
	Status             string     `json:"status"`
	EmitidaEm          time.Time  `json:"emitida_em"`
	ConcluidaEm        *time.Time `json:"concluida_em,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type Medicao struct {
	ID            uuid.UUID  `json:"id"`
	OrdemID       uuid.UUID  `json:"ordem_id"`
	NumeroMedicao int        `json:"numero_medicao"`
	DataMedicao   string     `json:"data_medicao"`
	ValorMedido   float64    `json:"valor_medido"`
	NotaFiscal    string     `json:"nota_fiscal,omitempty"`
	Observacao    string     `json:"observacao,omitempty"`
	Status        string     `json:"status"`
	RegistradorID *uuid.UUID `json:"registrador_id,omitempty"`
	AtestadorID   *uuid.UUID `json:"atestador_id,omitempty"`
	AtestadaEm    *time.Time `json:"atestada_em,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// FiltroRequisicoes é o recorte da listagem de requisições (escopo ADR 013
// no SQL, pela entidade e unidade da requisição).
type FiltroRequisicoes struct {
	Escopo     auth.EscopoSQL
	Status     string
	Texto      string
	EntidadeID *uuid.UUID
}

// FiltroCompras é o recorte das listagens de cotações, ordens e medições: o
// escopo vem da requisição de origem.
type FiltroCompras struct {
	Escopo       auth.EscopoSQL
	RequisicaoID *uuid.UUID
	OrdemID      *uuid.UUID
	Status       string
}
