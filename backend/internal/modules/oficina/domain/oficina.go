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
	VeiculoPlaca      string     `json:"veiculo_placa,omitempty"`
	VeiculoCodigo     string     `json:"veiculo_codigo,omitempty"`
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

// FiltroOS restringe a listagem de ordens de serviço. Texto busca pelo número
// da OS, placa (com ou sem hífen), código de frota ou descrição do problema.
type FiltroOS struct {
	Texto     string
	Status    string
	Tipo      string
	VeiculoID *uuid.UUID
}

// FiltroPneus restringe a listagem de pneus. Texto busca por número de fogo,
// marca/modelo ou medida.
type FiltroPneus struct {
	Texto     string
	Situacao  string
	VeiculoID *uuid.UUID
}
