package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yurythx/scap/internal/modules/iam/domain"
)

func ptr(s string) *string { return &s }

// CNPJ fictício com dígitos verificadores válidos.
const cnpjValido = "11.222.333/0001-81"

func TestNormalizarEntidadeLimpaOsCampos(t *testing.T) {
	e := domain.Entidade{Documento: " " + cnpjValido + " ", DadosInstitucionais: domain.DadosInstitucionais{
		RazaoSocial: "  Empresa Pública Exemplo  ", NaturezaJuridica: "201-1", CNAEPrincipal: "8411-6/00",
		CEP: "70.000-000", MunicipioIBGE: "53.0010-8", UF: " df ", RegimeTributario: "3",
		Email: "contato@exemplo.gov.br", DataInicioAtividade: ptr("2018-06-30"),
	}}
	if err := domain.NormalizarEntidade(&e); err != nil {
		t.Fatal(err)
	}
	d := e.DadosInstitucionais
	if e.Documento != "11222333000181" || d.RazaoSocial != "Empresa Pública Exemplo" || d.NaturezaJuridica != "2011" ||
		d.CNAEPrincipal != "8411600" || d.CEP != "70000000" || d.MunicipioIBGE != "5300108" || d.UF != "DF" ||
		*d.DataInicioAtividade != "2018-06-30" {
		t.Fatalf("normalização inesperada: %+v %+v", e.Documento, d)
	}

	vazio := domain.Entidade{DadosInstitucionais: domain.DadosInstitucionais{DataInicioAtividade: ptr("  ")}}
	if err := domain.NormalizarEntidade(&vazio); err != nil || vazio.DataInicioAtividade != nil {
		t.Fatalf("data em branco deveria virar nula: %v", err)
	}
}

func TestNormalizarEntidadeRecusaFormatos(t *testing.T) {
	casos := map[string]domain.Entidade{
		"CPF no lugar do CNPJ":   {Documento: "52998224725"},
		"CNPJ com dígito errado": {Documento: "11222333000182"},
		"natureza jurídica":      {DadosInstitucionais: domain.DadosInstitucionais{NaturezaJuridica: "20"}},
		"CNAE":                   {DadosInstitucionais: domain.DadosInstitucionais{CNAEPrincipal: "84116"}},
		"CEP":                    {DadosInstitucionais: domain.DadosInstitucionais{CEP: "7000000"}},
		"município":              {DadosInstitucionais: domain.DadosInstitucionais{MunicipioIBGE: "53001"}},
		"UF com 3 letras":        {DadosInstitucionais: domain.DadosInstitucionais{UF: "MTT"}},
		"UF com número":          {DadosInstitucionais: domain.DadosInstitucionais{UF: "M1"}},
		"regime tributário":      {DadosInstitucionais: domain.DadosInstitucionais{RegimeTributario: "5"}},
		"e-mail":                 {DadosInstitucionais: domain.DadosInstitucionais{Email: "não é e-mail"}},
		"e-mail com nome":        {DadosInstitucionais: domain.DadosInstitucionais{Email: "Fulano <a@b.br>"}},
		"data":                   {DadosInstitucionais: domain.DadosInstitucionais{DataInicioAtividade: ptr("30/06/2018")}},
		"texto longo":            {DadosInstitucionais: domain.DadosInstitucionais{Logradouro: strings.Repeat("a", 301)}},
	}
	for nome, e := range casos {
		if err := domain.NormalizarEntidade(&e); !errors.Is(err, domain.ErrDadosInvalidos) {
			t.Errorf("%s: esperava ErrDadosInvalidos, veio %v", nome, err)
		}
	}
}
