package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("registro de oficina não encontrado")
	ErrConflict = errors.New("número de OS ou número de fogo já cadastrado")
	ErrInvalid  = errors.New("dados de oficina inválidos")
)

type OrdemServico struct {
	ID                uuid.UUID  `json:"id"`
	VeiculoID         uuid.UUID  `json:"veiculo_id"`
	Numero            string     `json:"numero"`
	Tipo              string     `json:"tipo"`
	Status            string     `json:"status"`
	MedidorAbertura   float64    `json:"medidor_abertura"`
	DescricaoProblema string     `json:"descricao_problema"`
	CustoPecas        float64    `json:"custo_pecas"`
	CustoMaoObra      float64    `json:"custo_mao_obra"`
	AbertaEm          time.Time  `json:"aberta_em"`
	ConcluidaEm       *time.Time `json:"concluida_em,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type OSItem struct {
	ID            uuid.UUID  `json:"id"`
	OSID          uuid.UUID  `json:"os_id"`
	Tipo          string     `json:"tipo"`
	AlmoxItemID   *uuid.UUID `json:"almox_item_id,omitempty"`
	Descricao     string     `json:"descricao"`
	Quantidade    float64    `json:"quantidade"`
	ValorUnitario float64    `json:"valor_unitario"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Pneu struct {
	ID          uuid.UUID  `json:"id"`
	NumeroFogo  string     `json:"numero_fogo"`
	MarcaModelo string     `json:"marca_modelo"`
	Medida      string     `json:"medida"`
	DOT         string     `json:"dot,omitempty"`
	VeiculoID   *uuid.UUID `json:"veiculo_id,omitempty"`
	Posicao     string     `json:"posicao,omitempty"`
	SulcoMM     float64    `json:"sulco_mm"`
	Recapagens  int        `json:"recapagens"`
	Situacao    string     `json:"situacao"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}
