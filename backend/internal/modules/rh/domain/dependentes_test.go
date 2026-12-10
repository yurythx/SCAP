package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidarDependente(t *testing.T) {
	nasc := time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)
	fimAntes, fimRuim := "2025-12-31", "x"
	base := func() Dependente {
		return Dependente{ServidorPessoaID: uuid.New(), DependentePessoaID: uuid.New(), Parentesco: ParentescoFilho, Inicio: "2026-01-01"}
	}
	ruins := map[string]func(d *Dependente) *time.Time{
		"mesma pessoa":          func(d *Dependente) *time.Time { d.DependentePessoaID = d.ServidorPessoaID; return &nasc },
		"sem servidor":          func(d *Dependente) *time.Time { d.ServidorPessoaID = uuid.Nil; return &nasc },
		"parentesco":            func(d *Dependente) *time.Time { d.Parentesco = "primo"; return &nasc },
		"início":                func(d *Dependente) *time.Time { d.Inicio = "01/01/2026"; return &nasc },
		"fim antes do início":   func(d *Dependente) *time.Time { d.Fim = &fimAntes; return &nasc },
		"fim inválido":          func(d *Dependente) *time.Time { d.Fim = &fimRuim; return &nasc },
		"filho sem nascimento":  func(d *Dependente) *time.Time { return nil },
		"cônjuge universitário": func(d *Dependente) *time.Time { d.Parentesco = ParentescoConjuge; d.Universitario = true; return nil },
		"menor sob guarda univ.": func(d *Dependente) *time.Time {
			d.Parentesco = ParentescoMenorGuarda
			d.Universitario = true
			return &nasc
		},
	}
	for nome, mudar := range ruins {
		d := base()
		n := mudar(&d)
		if err := ValidarDependente(&d, n); !errors.Is(err, ErrInvalido) {
			t.Errorf("%s: esperava ErrInvalido, obteve %v", nome, err)
		}
	}
	bons := map[string]func(d *Dependente) *time.Time{
		"filho com nascimento":   func(d *Dependente) *time.Time { return &nasc },
		"cônjuge sem nascimento": func(d *Dependente) *time.Time { d.Parentesco = ParentescoConjuge; return nil },
		"filho incapaz sem data": func(d *Dependente) *time.Time { d.Incapaz = true; return nil },
		"universitário com fim":  func(d *Dependente) *time.Time { f := "2030-12-31"; d.Fim = &f; d.Universitario = true; return &nasc },
		"irmão/neto universitário": func(d *Dependente) *time.Time {
			d.Parentesco = ParentescoIrmaoNeto
			d.Universitario = true
			return &nasc
		},
	}
	for nome, mudar := range bons {
		d := base()
		n := mudar(&d)
		if err := ValidarDependente(&d, n); err != nil {
			t.Errorf("%s: %v", nome, err)
		}
	}
}
