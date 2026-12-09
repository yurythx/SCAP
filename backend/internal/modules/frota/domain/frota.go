package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("registro de frota não encontrado")
	ErrConflict = errors.New("código de frota ou CNH já cadastrado")
	ErrInvalid  = errors.New("dados de frota inválidos")
)

type Veiculo struct {
	ID            uuid.UUID `json:"id"`
	EntidadeID    uuid.UUID `json:"entidade_id"`
	CodigoFrota   string    `json:"codigo_frota"`
	Placa         string    `json:"placa,omitempty"`
	Tipo          string    `json:"tipo"`
	MarcaModelo   string    `json:"marca_modelo"`
	AnoFabricacao int       `json:"ano_fabricacao"`
	MedidorTipo   string    `json:"medidor_tipo"`
	MedidorAtual  float64   `json:"medidor_atual"`
	Situacao      string    `json:"situacao"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Motorista struct {
	ID           uuid.UUID `json:"id"`
	PessoaID     uuid.UUID `json:"pessoa_id"`
	CNHNumero    string    `json:"cnh_numero"`
	CNHCategoria string    `json:"cnh_categoria"`
	CNHValidade  string    `json:"cnh_validade"`
	Ativo        bool      `json:"ativo"`
	CreatedAt    time.Time `json:"created_at"`
}

type Abastecimento struct {
	ID             uuid.UUID  `json:"id"`
	VeiculoID      uuid.UUID  `json:"veiculo_id"`
	MotoristaID    *uuid.UUID `json:"motorista_id,omitempty"`
	DataHora       time.Time  `json:"data_hora"`
	Combustivel    string     `json:"combustivel"`
	Litros         float64    `json:"litros"`
	ValorTotal     float64    `json:"valor_total"`
	MedidorLeitura float64    `json:"medidor_leitura"`
	CreatedAt      time.Time  `json:"created_at"`
}
