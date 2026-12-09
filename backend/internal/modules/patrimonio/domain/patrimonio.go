package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("bem patrimonial não encontrado")
	ErrConflict = errors.New("número de tombamento já cadastrado nesta entidade")
	ErrInvalid  = errors.New("dados patrimoniais inválidos")
)

type Bem struct {
	ID                   uuid.UUID  `json:"id"`
	EntidadeID           uuid.UUID  `json:"entidade_id"`
	UnidadeID            *uuid.UUID `json:"unidade_id,omitempty"`
	ResponsavelPessoaID  *uuid.UUID `json:"responsavel_pessoa_id,omitempty"`
	Tombamento           string     `json:"tombamento"`
	Descricao            string     `json:"descricao"`
	Categoria            string     `json:"categoria"`
	PadraoContabil       string     `json:"padrao_contabil"`
	DataAquisicao        string     `json:"data_aquisicao"`
	ValorAquisicao       float64    `json:"valor_aquisicao"`
	ValorAtual           float64    `json:"valor_atual"`
	TaxaDepreciacaoAnual float64    `json:"taxa_depreciacao_anual"`
	Situacao             string     `json:"situacao"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type Movimentacao struct {
	ID                   uuid.UUID  `json:"id"`
	BemID                uuid.UUID  `json:"bem_id"`
	Tipo                 string     `json:"tipo"`
	UnidadeDestinoID     *uuid.UUID `json:"unidade_destino_id,omitempty"`
	ResponsavelDestinoID *uuid.UUID `json:"responsavel_destino_id,omitempty"`
	ValorAjuste          float64    `json:"valor_ajuste"`
	Motivo               string     `json:"motivo,omitempty"`
	DataMovimento        string     `json:"data_movimento"`
	CreatedAt            time.Time  `json:"created_at"`
}
