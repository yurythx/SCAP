package domain

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("registro de frequência não encontrado")
	ErrConflict = errors.New("espelho já existe para esta competência")
	ErrInvalid  = errors.New("dados de frequência inválidos")
)

var reCompetencia = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

type Marcacao struct {
	ID            uuid.UUID `json:"id"`
	VinculoID     uuid.UUID `json:"vinculo_id"`
	DataHora      time.Time `json:"data_hora"`
	Tipo          string    `json:"tipo"`
	Origem        string    `json:"origem"`
	NSR           string    `json:"nsr,omitempty"`
	Justificativa string    `json:"justificativa,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type Abono struct {
	ID                uuid.UUID `json:"id"`
	VinculoID         uuid.UUID `json:"vinculo_id"`
	DataReferencia    string    `json:"data_referencia"`
	MinutosAbonados   int       `json:"minutos_abonados"`
	Motivo            string    `json:"motivo"`
	Status            string    `json:"status"`
	ObservacaoDecisao string    `json:"observacao_decisao,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type Espelho struct {
	ID               uuid.UUID  `json:"id"`
	VinculoID        uuid.UUID  `json:"vinculo_id"`
	Competencia      string     `json:"competencia"`
	HorasPrevistas   float64    `json:"horas_previstas"`
	HorasTrabalhadas float64    `json:"horas_trabalhadas"`
	HorasExtras      float64    `json:"horas_extras"`
	HorasFalta       float64    `json:"horas_falta"`
	Status           string     `json:"status"`
	HomologadoPor    string     `json:"homologado_por,omitempty"`
	HomologadoEm     *time.Time `json:"homologado_em,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func ValidarCompetencia(comp string) error {
	if !reCompetencia.MatchString(strings.TrimSpace(comp)) {
		return ErrInvalid
	}
	return nil
}

// ApurarJornadaDiaria apura horas trabalhadas, extras e faltas dia a dia
// (sem compensação automática entre dias na ausência de banco de horas).
// Horas além do limite diário viram extra e não abatem faltas de outros dias.
func ApurarJornadaDiaria(horasPorDia map[string]float64, horasPrevistas, jornadaDia float64) (trabalhadas, extras, faltas float64) {
	if jornadaDia <= 0 {
		jornadaDia = 8
	}
	limiteDia := jornadaDia
	if horasPrevistas > 0 && horasPrevistas < limiteDia {
		limiteDia = horasPrevistas
	}
	var normais, extrasDiarias float64
	for _, h := range horasPorDia {
		trabalhadas += h
		if horasPrevistas <= 0 {
			continue
		}
		if h > limiteDia {
			extrasDiarias += h - limiteDia
			normais += limiteDia
		} else {
			normais += h
		}
	}
	trabalhadas = math.Round(trabalhadas*100) / 100
	if horasPrevistas <= 0 {
		return trabalhadas, 0, 0
	}
	extras = extrasDiarias
	if normais > horasPrevistas {
		extras += normais - horasPrevistas
	} else {
		faltas = horasPrevistas - normais
	}
	return trabalhadas, math.Round(extras*100) / 100, math.Round(faltas*100) / 100
}
