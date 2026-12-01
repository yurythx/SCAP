package numeracao

import (
	"errors"
	"strings"
	"testing"
)

func TestValidar(t *testing.T) {
	ok := []Serie{
		{Serie: "a", Escopo: EscopoOrgao, Formato: FormatoPadrao, Anual: true},
		{Serie: "a", Escopo: EscopoOrgao, Formato: "Nº {seq}", Anual: false},
		{Serie: "a", Escopo: EscopoEntidade, Formato: "{entidade}-{seq:5}/{ano}", Anual: true},
		{Serie: "a", Escopo: EscopoUnidade, Formato: "{unidade}.{seq:10}/{ano}", Anual: true},
		{Serie: "a", Escopo: EscopoOrgao, Formato: "CT-{ano}-{seq:6}", Anual: true, SemUnidade: true},
	}
	for _, s := range ok {
		if err := Validar(s); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	ruins := map[string]Serie{
		"escopo":                 {Escopo: "mundo", Formato: FormatoPadrao},
		"sem unidade por escopo": {Escopo: EscopoEntidade, Formato: "{entidade}{seq}", SemUnidade: true},
		"curto":                  {Escopo: EscopoOrgao, Formato: "abcd"},
		"longo":                  {Escopo: EscopoOrgao, Formato: "{seq}" + strings.Repeat("x", 80)},
		"dígitos zero":           {Escopo: EscopoOrgao, Formato: "{seq:0}/x"},
		"dígitos demais":         {Escopo: EscopoOrgao, Formato: "{seq:11}/x"},
		"dígitos texto":          {Escopo: EscopoOrgao, Formato: "{seq:x}/xx"},
		"marcador":               {Escopo: EscopoOrgao, Formato: "{seq}/{mes}"},
		"chave sem par":          {Escopo: EscopoOrgao, Formato: "{seq}/{ano"},
		"sem seq":                {Escopo: EscopoOrgao, Formato: "{ano}-xx"},
		"anual sem ano":          {Escopo: EscopoOrgao, Formato: "Nº {seq}", Anual: true},
		"entidade sem sigla":     {Escopo: EscopoEntidade, Formato: FormatoPadrao, Anual: true},
		"unidade sem sigla":      {Escopo: EscopoUnidade, Formato: "{entidade}{seq}/{ano}", Anual: true},
		"sigla sem unidade":      {Escopo: EscopoOrgao, Formato: "{unidade}{seq}", SemUnidade: true},
	}
	for nome, s := range ruins {
		err := Validar(s)
		var inv *Invalida
		if !errors.As(err, &inv) || inv.Motivo == "" || strings.HasPrefix(inv.Error(), "numeracao:") {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

func TestFormatar(t *testing.T) {
	casos := map[string]string{
		FormatoPadrao:                        "000042/2026",
		"{seq}":                              "42",
		"{entidade}-{unidade}-{seq:3}/{ano}": "FMS-SEC-042/2026",
		"{x}{seq}":                           "{x}42",
	}
	for formato, quer := range casos {
		if got := Formatar(formato, 42, 2026, " fms ", "sec"); got != quer {
			t.Errorf("%s = %q, quer %q", formato, got, quer)
		}
	}
	if got := Formatar("{entidade}/{seq}", 1, 2026, "", ""); got != "SN/1" {
		t.Errorf("sigla vazia: %q", got)
	}
}

func TestRegistrar(t *testing.T) {
	Registrar(Serie{Serie: "teste.registro.b", Nome: "B"})
	Registrar(Serie{Serie: "teste.registro.a", Nome: "A", Escopo: EscopoEntidade, Formato: "{entidade}{seq}/{ano}", Anual: true})
	b, ok := Padrao("teste.registro.b")
	if !ok || b.Escopo != EscopoOrgao || b.Formato != FormatoPadrao || b.Configurada {
		t.Fatalf("padrões: %+v", b)
	}
	if _, ok := Padrao("teste.nao.registrada"); ok {
		t.Fatal("não registrada")
	}
	lista := Registradas()
	ia, ib := -1, -1
	for i, s := range lista {
		switch s.Serie {
		case "teste.registro.a":
			ia = i
		case "teste.registro.b":
			ib = i
		}
	}
	if ia < 0 || ib < 0 || ia > ib {
		t.Fatalf("pela série: %v", lista)
	}
	for nome, s := range map[string]Serie{
		"nome da série": {Serie: "Maiúscula", Nome: "x"},
		"sem nome":      {Serie: "teste.x", Nome: " "},
		"formato":       {Serie: "teste.x", Nome: "x", Formato: "{seq}/{mes}"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: deveria recusar", nome)
				}
			}()
			Registrar(s)
		}()
	}
}
