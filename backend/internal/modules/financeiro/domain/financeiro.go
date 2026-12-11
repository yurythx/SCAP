package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/auth"
)

var (
	ErrNotFound = errors.New("registro financeiro não encontrado")
	ErrConflict = errors.New("conflito ou transição de estado inválida no financeiro")
	ErrInvalid  = errors.New("dados financeiros ou partidas dobradas inválidos")
)

type ContaBancaria struct {
	ID          uuid.UUID `json:"id"`
	EntidadeID  uuid.UUID `json:"entidade_id"`
	Codigo      string    `json:"codigo"`
	Nome        string    `json:"nome"`
	BancoCodigo string    `json:"banco_codigo,omitempty"`
	Agencia     string    `json:"agencia,omitempty"`
	Conta       string    `json:"conta,omitempty"`
	SaldoAtual  float64   `json:"saldo_atual"`
	Ativo       bool      `json:"ativo"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ContaContabil struct {
	ID               uuid.UUID `json:"id"`
	Padrao           string    `json:"padrao"`
	Codigo           string    `json:"codigo"`
	Nome             string    `json:"nome"`
	Tipo             string    `json:"tipo"`
	Natureza         string    `json:"natureza"`
	AceitaLancamento bool      `json:"aceita_lancamento"`
	CreatedAt        time.Time `json:"created_at"`
}

type Titulo struct {
	ID                  uuid.UUID  `json:"id"`
	EntidadeID          uuid.UUID  `json:"entidade_id"`
	PessoaID            *uuid.UUID `json:"pessoa_id"`
	Origem              string     `json:"origem"`
	Tipo                string     `json:"tipo"`
	NumeroDocumento     string     `json:"numero_documento,omitempty"`
	NumeroEmpenho       string     `json:"numero_empenho,omitempty"`
	Descricao           string     `json:"descricao"`
	ValorOriginal       float64    `json:"valor_original"`
	ValorPago           float64    `json:"valor_pago"`
	DataEmissao         string     `json:"data_emissao"`
	DataVencimento      string     `json:"data_vencimento"`
	Status              string     `json:"status"`
	ReferenciaExternaID *uuid.UUID `json:"referencia_externa_id,omitempty"`
	// Só na listagem: quem é o credor/devedor, sem uma consulta por linha.
	PessoaNome      string    `json:"pessoa_nome,omitempty"`
	PessoaDocumento string    `json:"pessoa_documento,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// FiltroTitulos é o recorte da listagem de títulos. Escopo vem da identidade
// (ADR 013) e entra no SQL, antes da paginação. Status vazio = todos.
type FiltroTitulos struct {
	Escopo     auth.EscopoSQL
	Status     []string
	Tipo       string
	Texto      string
	VencDe     string
	VencAte    string
	EntidadeID *uuid.UUID
}

// FiltroLancamentos é o recorte da listagem de lançamentos contábeis.
type FiltroLancamentos struct {
	Escopo     auth.EscopoSQL
	De, Ate    string
	EntidadeID *uuid.UUID
}

type Baixa struct {
	ID              uuid.UUID `json:"id"`
	TituloID        uuid.UUID `json:"titulo_id"`
	ContaBancariaID uuid.UUID `json:"conta_bancaria_id"`
	DataBaixa       string    `json:"data_baixa"`
	Valor           float64   `json:"valor"`
	Observacao      string    `json:"observacao,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type LancamentoItem struct {
	ID      uuid.UUID `json:"id"`
	ContaID uuid.UUID `json:"conta_id"`
	Tipo    string    `json:"tipo"`
	Valor   float64   `json:"valor"`
}

type Lancamento struct {
	ID             uuid.UUID        `json:"id"`
	EntidadeID     uuid.UUID        `json:"entidade_id"`
	DataLancamento string           `json:"data_lancamento"`
	Historico      string           `json:"historico"`
	ValorTotal     float64          `json:"valor_total"`
	Itens          []LancamentoItem `json:"itens"`
	CreatedAt      time.Time        `json:"created_at"`
}
