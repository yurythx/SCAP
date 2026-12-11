package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("registro SESMT não encontrado")
	ErrInvalid  = errors.New("dados SESMT inválidos")
)

type ASO struct {
	ID         uuid.UUID `json:"id"`
	VinculoID  uuid.UUID `json:"vinculo_id"`
	Tipo       string    `json:"tipo"`
	DataExame  string    `json:"data_exame"`
	Validade   *string   `json:"validade,omitempty"`
	Resultado  string    `json:"resultado"`
	MedicoCRM  string    `json:"medico_crm,omitempty"`
	Observacao string    `json:"observacao,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type CAT struct {
	ID               uuid.UUID `json:"id"`
	VinculoID        uuid.UUID `json:"vinculo_id"`
	DataOcorrencia   time.Time `json:"data_ocorrencia"`
	Tipo             string    `json:"tipo"`
	NumeroCAT        string    `json:"numero_cat,omitempty"`
	CID              string    `json:"cid,omitempty"`
	Descricao        string    `json:"descricao"`
	HouveAfastamento bool      `json:"houve_afastamento"`
	CreatedAt        time.Time `json:"created_at"`
}

type AmbienteRisco struct {
	ID              uuid.UUID  `json:"id"`
	UnidadeID       *uuid.UUID `json:"unidade_id,omitempty"`
	CargoID         *uuid.UUID `json:"cargo_id,omitempty"`
	AgenteCodigo    string     `json:"agente_codigo"`
	AgenteDescricao string     `json:"agente_descricao"`
	Intensidade     string     `json:"intensidade,omitempty"`
	EPIEficaz       bool       `json:"epi_eficaz"`
	EPCEficaz       bool       `json:"epc_eficaz"`
	VigenciaInicio  string     `json:"vigencia_inicio"`
	VigenciaFim     *string    `json:"vigencia_fim,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type EPIEntrega struct {
	ID                       uuid.UUID  `json:"id"`
	VinculoID                uuid.UUID  `json:"vinculo_id"`
	CANumero                 string     `json:"ca_numero"`
	DescricaoEPI             string     `json:"descricao_epi"`
	Quantidade               int        `json:"quantidade"`
	DataEntrega              string     `json:"data_entrega"`
	ValidadeCA               *string    `json:"validade_ca,omitempty"`
	ReferenciaAlmoxarifadoID *uuid.UUID `json:"referencia_almoxarifado_id,omitempty"`
	CreatedAt                time.Time  `json:"created_at"`
}

type Treinamento struct {
	ID                uuid.UUID `json:"id"`
	VinculoID         uuid.UUID `json:"vinculo_id"`
	NRCodigo          string    `json:"nr_codigo"`
	Titulo            string    `json:"titulo"`
	CargaHoraria      int       `json:"carga_horaria"`
	DataRealizacao    string    `json:"data_realizacao"`
	Validade          *string   `json:"validade,omitempty"`
	Ministrante       string    `json:"ministrante,omitempty"`
	CertificadoNumero string    `json:"certificado_numero,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}
