package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound            = errors.New("item de almoxarifado não encontrado")
	ErrConflict            = errors.New("código de item já cadastrado")
	ErrSaldoInsuficiente   = errors.New("saldo insuficiente em estoque")
	ErrInvalid             = errors.New("dados de almoxarifado inválidos")
)

type Item struct {
	ID            uuid.UUID `json:"id"`
	Codigo        string    `json:"codigo"`
	Descricao     string    `json:"descricao"`
	UnidadeMedida string    `json:"unidade_medida"`
	Categoria     string    `json:"categoria"`
	EstoqueMinimo float64   `json:"estoque_minimo"`
	SaldoAtual    float64   `json:"saldo_atual"`
	CustoMedio    float64   `json:"custo_medio"`
	EhEPI         bool      `json:"eh_epi"`
	CANumero      string    `json:"ca_numero,omitempty"`
	CAValidade    *string   `json:"ca_validade,omitempty"`
	VidaUtilDias  int       `json:"vida_util_dias"`
	Ativo         bool      `json:"ativo"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Movimentacao struct {
	ID               uuid.UUID  `json:"id"`
	ItemID           uuid.UUID  `json:"item_id"`
	Tipo             string     `json:"tipo"`
	Quantidade       float64    `json:"quantidade"`
	ValorUnitario    float64    `json:"valor_unitario"`
	DocumentoRef     string     `json:"documento_ref,omitempty"`
	ChaveNFe         string     `json:"chave_nfe,omitempty"`
	UnidadeDestinoID *uuid.UUID `json:"unidade_destino_id,omitempty"`
	Observacao       string     `json:"observacao,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

type EPIEntrega struct {
	ID            uuid.UUID `json:"id"`
	ItemID        uuid.UUID `json:"item_id"`
	PessoaID      uuid.UUID `json:"pessoa_id"`
	Quantidade    float64   `json:"quantidade"`
	DataEntrega   string    `json:"data_entrega"`
	CANumero      string    `json:"ca_numero"`
	CAValidade    *string   `json:"ca_validade,omitempty"`
	Tamanho       string    `json:"tamanho,omitempty"`
	TermoAssinado bool      `json:"termo_assinado"`
	CreatedAt     time.Time `json:"created_at"`
}
