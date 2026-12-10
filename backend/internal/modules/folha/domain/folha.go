package domain

import (
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound          = errors.New("registro de folha não encontrado")
	ErrDuplicate         = errors.New("registro de folha duplicado")
	ErrValidation        = errors.New("dados de folha inválidos")
	ErrCompetenciaClosed = errors.New("competência fechada não permite alterações")
	ErrInvalidTransition = errors.New("transição de estado da competência inválida")
)

type Rubrica struct {
	ID            uuid.UUID `json:"id"`
	Codigo        string    `json:"codigo"`
	Nome          string    `json:"nome"`
	Natureza      string    `json:"natureza"`
	CodigoESocial string    `json:"codigo_esocial"`
	IncideINSS    bool      `json:"incide_inss"`
	IncideIRRF    bool      `json:"incide_irrf"`
	IncideFGTS    bool      `json:"incide_fgts"`
	Automatica    bool      `json:"automatica"`
	Ativo         bool      `json:"ativo"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Competencia struct {
	ID             uuid.UUID  `json:"id"`
	EntidadeID     uuid.UUID  `json:"entidade_id"`
	Ano            int        `json:"ano"`
	Mes            int        `json:"mes"`
	Tipo           string     `json:"tipo"`
	Status         string     `json:"status"`
	TotalBruto     float64    `json:"total_bruto"`
	TotalDescontos float64    `json:"total_descontos"`
	TotalLiquido   float64    `json:"total_liquido"`
	TotalFGTS      float64    `json:"total_fgts"`
	FechadaEm      *time.Time `json:"fechada_em,omitempty"`
	FechadaPor     string     `json:"fechada_por"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type Contracheque struct {
	ID                uuid.UUID `json:"id"`
	CompetenciaID     uuid.UUID `json:"competencia_id"`
	VinculoID         uuid.UUID `json:"vinculo_id"`
	PessoaID          uuid.UUID `json:"pessoa_id"`
	Matricula         string    `json:"matricula"`
	PessoaNome        string    `json:"pessoa_nome"`
	RegimeTrabalho    string    `json:"regime_trabalho"`
	RegimePrevidencia string    `json:"regime_previdencia"`
	SalarioBase       float64   `json:"salario_base"`
	TotalProventos    float64   `json:"total_proventos"`
	TotalDescontos    float64   `json:"total_descontos"`
	ValorLiquido      float64   `json:"valor_liquido"`
	BaseINSS          float64   `json:"base_inss"`
	ValorINSS         float64   `json:"valor_inss"`
	BaseIRRF          float64   `json:"base_irrf"`
	ValorIRRF         float64   `json:"valor_irrf"`
	BaseFGTS          float64   `json:"base_fgts"`
	ValorFGTS         float64   `json:"valor_fgts"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type ItemFolha struct {
	ID             uuid.UUID `json:"id"`
	ContrachequeID uuid.UUID `json:"contracheque_id"`
	RubricaID      uuid.UUID `json:"rubrica_id"`
	Referencia     float64   `json:"referencia"`
	Valor          float64   `json:"valor"`
	Origem         string    `json:"origem"`
	CreatedAt      time.Time `json:"created_at"`
}

type EventoESocial struct {
	ID             uuid.UUID  `json:"id"`
	CompetenciaID  uuid.UUID  `json:"competencia_id"`
	ContrachequeID *uuid.UUID `json:"contracheque_id,omitempty"`
	TipoEvento     string     `json:"tipo_evento"`
	Status         string     `json:"status"`
	Protocolo      string     `json:"protocolo"`
	Payload        []byte     `json:"payload"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// VinculoAtivo representa a projeção mínima de rh_vinculos necessária ao cálculo da folha.
type VinculoAtivo struct {
	VinculoID         uuid.UUID
	PessoaID          uuid.UUID
	Matricula         string
	PessoaNome        string
	RegimeTrabalho    string
	RegimePrevidencia string
	SalarioMensal     float64
}

// LancamentoManual representa uma rubrica lançada manualmente antes/durante o cálculo.
type LancamentoManual struct {
	VinculoID  uuid.UUID
	RubricaID  uuid.UUID
	Natureza   string
	IncideINSS bool
	IncideIRRF bool
	IncideFGTS bool
	Referencia float64
	Valor      float64
}

// Round2 arredonda valores monetários para duas casas decimais.
func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// CalcularPrevidencia calcula a contribuição previdenciária mensal:
// - RGPS: tabela progressiva 2026 (7,5%, 9%, 12%, 14% até o teto de 8.157,41);
// - RPPS: alíquota padrão de 14% (EC 103/2019) sobre a base previdenciária.
func CalcularPrevidencia(base float64, regimePrevidencia string) float64 {
	if base <= 0 {
		return 0
	}
	if regimePrevidencia == "rpps" {
		return Round2(base * 0.14)
	}
	type faixa struct {
		limite   float64
		aliquota float64
	}
	faixas := []faixa{
		{1518.00, 0.075},
		{2793.88, 0.09},
		{4190.83, 0.12},
		{8157.41, 0.14},
	}
	var total, anterior float64
	for _, f := range faixas {
		if base <= anterior {
			break
		}
		topo := math.Min(base, f.limite)
		total += (topo - anterior) * f.aliquota
		anterior = f.limite
	}
	return Round2(total)
}

// CalcularIRRF calcula o Imposto de Renda Retido na Fonte sobre a base tributável
// já deduzida a contribuição previdenciária oficial.
func CalcularIRRF(baseTributavel, previdencia float64) (baseIRRF, valorIRRF float64) {
	baseIRRF = Round2(baseTributavel - previdencia)
	if baseIRRF <= 2259.20 {
		if baseIRRF < 0 {
			baseIRRF = 0
		}
		return baseIRRF, 0
	}
	var aliquota, deducao float64
	switch {
	case baseIRRF <= 2826.65:
		aliquota, deducao = 0.075, 169.44
	case baseIRRF <= 3751.05:
		aliquota, deducao = 0.15, 381.44
	case baseIRRF <= 4664.68:
		aliquota, deducao = 0.225, 662.77
	default:
		aliquota, deducao = 0.275, 896.00
	}
	valor := Round2(baseIRRF*aliquota - deducao)
	if valor < 0 {
		valor = 0
	}
	return baseIRRF, valor
}

// CalcularFGTS calcula o encargo patronal de FGTS (8%) apenas para vínculos CLT.
func CalcularFGTS(base float64, regimeTrabalho string) float64 {
	if base <= 0 || regimeTrabalho != "clt" {
		return 0
	}
	return Round2(base * 0.08)
}
