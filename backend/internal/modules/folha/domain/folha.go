package domain

import (
	"errors"
	"fmt"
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
	ID                uuid.UUID  `json:"id"`
	EntidadeID        uuid.UUID  `json:"entidade_id"`
	Ano               int        `json:"ano"`
	Mes               int        `json:"mes"`
	Tipo              string     `json:"tipo"`
	Status            string     `json:"status"`
	TotalBruto        float64    `json:"total_bruto"`
	TotalDescontos    float64    `json:"total_descontos"`
	TotalLiquido      float64    `json:"total_liquido"`
	TotalFGTS         float64    `json:"total_fgts"`
	TotalINSSPatronal float64    `json:"total_inss_patronal"`
	TotalRPPSPatronal float64    `json:"total_rpps_patronal"`
	FechadaEm         *time.Time `json:"fechada_em,omitempty"`
	FechadaPor        string     `json:"fechada_por"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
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
	ValorINSSPatronal float64   `json:"valor_inss_patronal"`
	ValorRPPSPatronal float64   `json:"valor_rpps_patronal"`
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
	VinculoID           uuid.UUID
	PessoaID            uuid.UUID
	EntidadeID          uuid.UUID
	Matricula           string
	PessoaNome          string
	RegimeTrabalho      string
	RegimePrevidencia   string
	CargaHorariaSemanal int
	SalarioMensal       float64
	DataAdmissao        time.Time
	DataDesligamento    *time.Time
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

// CalcularFGTS calcula o encargo patronal de FGTS (8%) apenas para vínculos CLT.
func CalcularFGTS(base float64, regimeTrabalho string) float64 {
	if base <= 0 || regimeTrabalho != "clt" {
		return 0
	}
	return Round2(base * 0.08)
}

// CalcularDescontoFaltas calcula o desconto proporcional às horas de falta
// homologadas na frequência (CLT art. 64: divisor = carga_horaria_semanal × 5,
// padrão 200h para 40h/semana), limitado ao salário do mês.
func CalcularDescontoFaltas(salarioMensal, salarioMes, horasFalta float64, cargaSemanal int) float64 {
	if salarioMensal <= 0 || salarioMes <= 0 || horasFalta <= 0 {
		return 0
	}
	if cargaSemanal <= 0 {
		cargaSemanal = 40
	}
	val := Round2((salarioMensal / float64(cargaSemanal*5)) * horasFalta)
	if val > salarioMes {
		return salarioMes
	}
	return val
}

// ParametrosEntidade guarda as alíquotas previdenciárias e patronais da entidade.
type ParametrosEntidade struct {
	EntidadeID           uuid.UUID `json:"entidade_id"`
	AliquotaRPPSServidor float64   `json:"aliquota_rpps_servidor"`
	AliquotaRPPSPatronal float64   `json:"aliquota_rpps_patronal"`
	AliquotaINSSPatronal float64   `json:"aliquota_inss_patronal"`
	AliquotaRAT          float64   `json:"aliquota_rat"`
	FAP                  float64   `json:"fap"`
	AliquotaTerceiros    float64   `json:"aliquota_terceiros"`
}

// ParametrosPadrao devolve as alíquotas legais padrão quando a entidade ainda
// não parametrizou as suas (EC 103/2019: RPPS 14%; Lei 8.212/91: INSS patronal
// 20% + RAT 2% × FAP 1,0 + Terceiros 5,8%).
func ParametrosPadrao(entidadeID uuid.UUID) ParametrosEntidade {
	return ParametrosEntidade{
		EntidadeID:           entidadeID,
		AliquotaRPPSServidor: AliquotaRPPSPadrao,
		AliquotaRPPSPatronal: AliquotaRPPSPadrao,
		AliquotaINSSPatronal: 0.20,
		AliquotaRAT:          0.02,
		FAP:                  1.0,
		AliquotaTerceiros:    0.058,
	}
}

// Validar verifica se todas as alíquotas estão dentro das faixas legais.
func (p ParametrosEntidade) Validar() error {
	if p.EntidadeID == uuid.Nil {
		return fmt.Errorf("%w: entidade_id obrigatório", ErrValidation)
	}
	if p.AliquotaRPPSServidor < 0 || p.AliquotaRPPSServidor > 0.5 ||
		p.AliquotaRPPSPatronal < 0 || p.AliquotaRPPSPatronal > 0.5 ||
		p.AliquotaINSSPatronal < 0 || p.AliquotaINSSPatronal > 0.5 ||
		p.AliquotaRAT < 0 || p.AliquotaRAT > 0.1 ||
		p.FAP < 0.5 || p.FAP > 2.0 ||
		p.AliquotaTerceiros < 0 || p.AliquotaTerceiros > 0.2 {
		return fmt.Errorf("%w: alíquotas previdenciárias ou FAP fora da faixa permitida", ErrValidation)
	}
	return nil
}

// CalcularEncargosPatronais calcula a contribuição patronal sobre a base
// previdenciária (sem teto do segurado, Lei 8.212/91 art. 22):
//   - RPPS: base * AliquotaRPPSPatronal
//   - RGPS: base * (AliquotaINSSPatronal + AliquotaRAT*FAP + AliquotaTerceiros)
func CalcularEncargosPatronais(basePrev float64, regimePrevidencia string, p ParametrosEntidade) (inssPatronal, rppsPatronal float64) {
	if basePrev <= 0 {
		return 0, 0
	}
	if regimePrevidencia == "rpps" {
		return 0, Round2(basePrev * p.AliquotaRPPSPatronal)
	}
	aliq := p.AliquotaINSSPatronal + p.AliquotaRAT*p.FAP + p.AliquotaTerceiros
	return Round2(basePrev * aliq), 0
}

// DependenteIRRF é um dependente vigente na competência, como o RH cadastrou.
type DependenteIRRF struct {
	Parentesco    string
	Nascimento    *time.Time
	Universitario bool
	Incapaz       bool
}

// ContarDependentesIRRF conta os dependentes dedutíveis no ano da competência
// (Lei 9.250/1995, art. 35). Cônjuge, companheiro, pais, avós e incapaz sob
// tutela não têm limite de idade. Filho, enteado, irmão/neto/bisneto e menor
// sob guarda contam até o ano em que completam 21 anos (24 se universitário,
// exceto menor sob guarda), como a Receita valida a idade em 31/12; incapaz
// conta em qualquer idade. Sem data de nascimento não se presume a idade:
// não conta (retém a mais, nunca a menos).
func ContarDependentesIRRF(deps []DependenteIRRF, ano int) int {
	n := 0
	for _, d := range deps {
		switch d.Parentesco {
		case "conjuge", "companheiro", "pais", "avos", "incapaz_tutela":
			n++
			continue
		}
		if d.Incapaz {
			n++
			continue
		}
		if d.Nascimento == nil {
			continue
		}
		limite := 21
		if d.Universitario && d.Parentesco != "menor_guarda" {
			limite = 24
		}
		if ano-d.Nascimento.Year() <= limite {
			n++
		}
	}
	return n
}
