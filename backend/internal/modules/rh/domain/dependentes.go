package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Parentescos aceitos como dependente para o IRRF (Lei 9.250/1995, art. 35).
const (
	ParentescoConjuge       = "conjuge"
	ParentescoCompanheiro   = "companheiro"
	ParentescoFilho         = "filho"
	ParentescoEnteado       = "enteado"
	ParentescoPais          = "pais"
	ParentescoAvos          = "avos"
	ParentescoMenorGuarda   = "menor_guarda"
	ParentescoIrmaoNeto     = "irmao_neto"
	ParentescoIncapazTutela = "incapaz_tutela"
)

// Dependente liga uma pessoa do cadastro único ao servidor (pessoa), com a
// vigência em que pode ser deduzido do IRRF.
type Dependente struct {
	ID                 uuid.UUID `json:"id"`
	ServidorPessoaID   uuid.UUID `json:"servidor_pessoa_id"`
	DependentePessoaID uuid.UUID `json:"dependente_pessoa_id"`
	DependenteNome     string    `json:"dependente_nome,omitempty"`
	Parentesco         string    `json:"parentesco"`
	DeduzIRRF          bool      `json:"deduz_irrf"`
	Universitario      bool      `json:"universitario"`
	Incapaz            bool      `json:"incapaz"`
	Inicio             string    `json:"inicio"`
	Fim                *string   `json:"fim,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// ParentescoComLimiteDeIdade diz se o parentesco só vale até certa idade
// (21 anos, ou 24 se universitário), salvo incapacidade: exige a data de
// nascimento do dependente no cadastro de pessoas.
func ParentescoComLimiteDeIdade(p string) bool {
	switch p {
	case ParentescoFilho, ParentescoEnteado, ParentescoMenorGuarda, ParentescoIrmaoNeto:
		return true
	}
	return false
}

// ValidarDependente confere parentesco, vigência e, quando o parentesco tem
// limite de idade, a data de nascimento do dependente.
func ValidarDependente(d *Dependente, nascimento *time.Time) error {
	if d.ServidorPessoaID == uuid.Nil || d.DependentePessoaID == uuid.Nil || d.ServidorPessoaID == d.DependentePessoaID {
		return fmt.Errorf("%w: servidor e dependente devem ser pessoas distintas", ErrInvalido)
	}
	switch d.Parentesco {
	case ParentescoConjuge, ParentescoCompanheiro, ParentescoFilho, ParentescoEnteado, ParentescoPais,
		ParentescoAvos, ParentescoMenorGuarda, ParentescoIrmaoNeto, ParentescoIncapazTutela:
	default:
		return fmt.Errorf("%w: parentesco inválido", ErrInvalido)
	}
	ini, err := time.Parse(time.DateOnly, d.Inicio)
	if err != nil {
		return fmt.Errorf("%w: inicio inválido (use AAAA-MM-DD)", ErrInvalido)
	}
	if d.Fim != nil {
		fim, err := time.Parse(time.DateOnly, *d.Fim)
		if err != nil || fim.Before(ini) {
			return fmt.Errorf("%w: fim inválido ou anterior ao início", ErrInvalido)
		}
	}
	if ParentescoComLimiteDeIdade(d.Parentesco) && !d.Incapaz && nascimento == nil {
		return fmt.Errorf("%w: cadastre a data de nascimento do dependente (o limite de idade do IRRF depende dela)", ErrInvalido)
	}
	if d.Universitario && d.Parentesco != ParentescoFilho && d.Parentesco != ParentescoEnteado && d.Parentesco != ParentescoIrmaoNeto {
		return fmt.Errorf("%w: a extensão até 24 anos por curso superior só vale para filho, enteado, irmão, neto ou bisneto", ErrInvalido)
	}
	return nil
}
