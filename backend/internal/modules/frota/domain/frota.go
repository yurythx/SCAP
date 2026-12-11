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

type Multa struct {
	ID            uuid.UUID  `json:"id"`
	VeiculoID     uuid.UUID  `json:"veiculo_id"`
	MotoristaID   *uuid.UUID `json:"motorista_id,omitempty"`
	AutoInfracao  string     `json:"auto_infracao,omitempty"`
	DataInfracao  string     `json:"data_infracao"`
	Vencimento    *string    `json:"vencimento,omitempty"`
	Descricao     string     `json:"descricao"`
	LocalInfracao string     `json:"local_infracao,omitempty"`
	Pontos        int        `json:"pontos"`
	Valor         float64    `json:"valor"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Taxa struct {
	ID         uuid.UUID `json:"id"`
	VeiculoID  uuid.UUID `json:"veiculo_id"`
	Tipo       string    `json:"tipo"`
	Exercicio  int       `json:"exercicio"`
	Vencimento string    `json:"vencimento"`
	Valor      float64   `json:"valor"`
	Status     string    `json:"status"`
	Observacao string    `json:"observacao,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type DiarioBordo struct {
	ID             uuid.UUID  `json:"id"`
	VeiculoID      uuid.UUID  `json:"veiculo_id"`
	MotoristaID    *uuid.UUID `json:"motorista_id,omitempty"`
	SaidaEm        time.Time  `json:"saida_em"`
	ChegadaEm      *time.Time `json:"chegada_em,omitempty"`
	MedidorInicial float64    `json:"medidor_inicial"`
	MedidorFinal   *float64   `json:"medidor_final,omitempty"`
	Origem         string     `json:"origem,omitempty"`
	Destino        string     `json:"destino,omitempty"`
	Observacao     string     `json:"observacao,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}
