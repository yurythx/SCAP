package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Documentos válidos de exemplo (gerados pelo algoritmo, não de pessoas).
const (
	cpfValido  = "52998224725"
	cnpjValido = "11222333000181"
)

func TestCPFeCNPJ(t *testing.T) {
	for _, c := range []string{cpfValido, "11144477735"} {
		if !CPFValido(c) {
			t.Errorf("CPF %s deveria valer", c)
		}
	}
	for _, c := range []string{"52998224724", "11111111111", "123", "5299822472a"} {
		if CPFValido(c) {
			t.Errorf("CPF %s não deveria valer", c)
		}
	}
	if !CNPJValido(cnpjValido) {
		t.Error("CNPJ válido")
	}
	for _, c := range []string{"11222333000180", "00000000000000", "1122233300018"} {
		if CNPJValido(c) {
			t.Errorf("CNPJ %s não deveria valer", c)
		}
	}
	if digitoMod11("000000000", 10) != 0 || dvCNPJ("000000000000", []int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}) != 0 {
		t.Error("resto menor que 2 dá dígito 0")
	}
}

func TestNormalizarEMascarar(t *testing.T) {
	casos := []struct{ tipo, entrada, quer string }{
		{DocCPF, "529.982.247-25", cpfValido},
		{DocCNPJ, "11.222.333/0001-81", cnpjValido},
		{DocEstrangeiro, " ab-12.345 ", "AB12345"},
	}
	for _, c := range casos {
		if got, err := NormalizarDocumento(c.tipo, c.entrada); err != nil || got != c.quer {
			t.Errorf("%s %q = %q %v", c.tipo, c.entrada, got, err)
		}
	}
	for _, c := range [][2]string{{DocCPF, "123"}, {DocCNPJ, "123"}, {DocEstrangeiro, "x"}, {"rg", "123"}} {
		if _, err := NormalizarDocumento(c[0], c[1]); !errors.Is(err, ErrInvalida) {
			t.Errorf("%v: %v", c, err)
		}
	}
	for _, c := range [][3]string{
		{DocCPF, cpfValido, "***.982.247-**"},
		{DocCNPJ, cnpjValido, "11.***.***/0001-**"},
		{DocEstrangeiro, "AB12345", "***2345"},
		{DocEstrangeiro, "AB1", "***"},
	} {
		if got := Mascarar(c[0], c[1]); got != c[2] {
			t.Errorf("Mascarar(%s) = %q, quer %q", c[1], got, c[2])
		}
	}
}

func dadosValidos() Dados {
	nasc := "1990-05-17"
	return Dados{
		Tipo: TipoFisica, DocumentoTipo: DocCPF, Documento: "529.982.247-25", Nome: " Maria da Silva ",
		NomeSocial: "Maria", Nascimento: &nasc, Email: " Maria@Exemplo.gov.br ", Telefone: "(65) 3333-0000",
		Enderecos: []Endereco{{CEP: "78000-000", Logradouro: "Rua A", Numero: "10", Bairro: "Centro", MunicipioIBGE: "5103403", UF: "mt"}},
	}
}

func TestValidar(t *testing.T) {
	d, err := dadosValidos().Validar()
	if err != nil {
		t.Fatal(err)
	}
	if d.Nome != "Maria da Silva" || d.Email != "maria@exemplo.gov.br" || d.Documento != cpfValido ||
		d.Enderecos[0].CEP != "78000000" || d.Enderecos[0].UF != "MT" || !d.Enderecos[0].Principal {
		t.Fatalf("normalização: %+v", d)
	}
	pj := Dados{Tipo: TipoJuridica, DocumentoTipo: DocCNPJ, Documento: cnpjValido, Nome: "Empresa X Ltda", NomeFantasia: "X"}
	if _, err := pj.Validar(); err != nil {
		t.Fatalf("pessoa jurídica: %v", err)
	}
	futuro := time.Now().AddDate(1, 0, 0).Format(time.DateOnly)
	antigo, ruim := "1800-01-01", "17/05/1990"
	muda := func(f func(*Dados)) Dados { d := dadosValidos(); f(&d); return d }
	end := func(f func(*Endereco)) Dados {
		return muda(func(d *Dados) { f(&d.Enderecos[0]) })
	}
	for nome, d := range map[string]Dados{
		"tipo":                {Tipo: "x"},
		"física com CNPJ":     muda(func(d *Dados) { d.DocumentoTipo, d.Documento = DocCNPJ, cnpjValido }),
		"jurídica com CPF":    muda(func(d *Dados) { d.Tipo = TipoJuridica; d.NomeSocial = "" }),
		"social na jurídica":  {Tipo: TipoJuridica, DocumentoTipo: DocCNPJ, Documento: cnpjValido, Nome: "Empresa", NomeSocial: "x"},
		"fantasia na física":  muda(func(d *Dados) { d.NomeFantasia = "x" }),
		"documento":           muda(func(d *Dados) { d.Documento = "1" }),
		"nome curto":          muda(func(d *Dados) { d.Nome = "M" }),
		"nome longo":          muda(func(d *Dados) { d.Nome = strings.Repeat("a", 161) }),
		"nascimento ilegível": muda(func(d *Dados) { d.Nascimento = &ruim }),
		"nascimento futuro":   muda(func(d *Dados) { d.Nascimento = &futuro }),
		"nascimento antigo":   muda(func(d *Dados) { d.Nascimento = &antigo }),
		"e-mail":              muda(func(d *Dados) { d.Email = "não é e-mail" }),
		"e-mail com nome":     muda(func(d *Dados) { d.Email = "Maria <m@x.gov.br>" }),
		"telefone":            muda(func(d *Dados) { d.Telefone = strings.Repeat("9", 21) }),
		"endereços demais":    muda(func(d *Dados) { d.Enderecos = make([]Endereco, 6) }),
		"CEP":                 end(func(e *Endereco) { e.CEP = "123" }),
		"logradouro":          end(func(e *Endereco) { e.Logradouro = " " }),
		"número":              end(func(e *Endereco) { e.Numero = strings.Repeat("1", 11) }),
		"IBGE":                end(func(e *Endereco) { e.MunicipioIBGE = "51034" }),
		"UF":                  end(func(e *Endereco) { e.UF = "M" }),
		"dois principais": muda(func(d *Dados) {
			e := d.Enderecos[0]
			e.Principal = true
			d.Enderecos = []Endereco{e, e}
		}),
	} {
		if _, err := d.Validar(); !errors.Is(err, ErrInvalida) {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

func TestPessoaAlterarEPapeis(t *testing.T) {
	agora := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	p, err := NovaPessoa(dadosValidos(), agora)
	if err != nil || p.ID.Version() != 7 || len(p.Papeis) != 0 || !p.CreatedAt.Equal(agora) {
		t.Fatalf("nova: %+v %v", p, err)
	}
	if _, err := NovaPessoa(Dados{}, agora); err == nil {
		t.Fatal("dados vazios")
	}
	d := dadosValidos()
	d.Tipo, d.DocumentoTipo, d.Documento, d.Nome = TipoJuridica, DocCNPJ, cnpjValido, "Maria Souza"
	depois, err := p.Alterar(d, agora.Add(time.Hour))
	if err != nil || depois.Nome != "Maria Souza" || depois.Documento != cpfValido || depois.Tipo != TipoFisica || !depois.UpdatedAt.After(agora) {
		t.Fatalf("o tipo e o documento não mudam: %+v %v", depois, err)
	}
	d.Nome = "x"
	if _, err := p.Alterar(d, agora); err == nil {
		t.Fatal("alteração inválida")
	}

	x, err := NovoPapel(PapelServidor, " rh ", agora)
	if err != nil || x.Origem != "rh" || x.BaseLegal == "" {
		t.Fatalf("papel: %+v %v", x, err)
	}
	if _, err := NovoPapel("prefeito", "rh", agora); err == nil {
		t.Fatal("papel desconhecido")
	}
	if _, err := NovoPapel(PapelCidadao, " ", agora); err == nil {
		t.Fatal("sem origem")
	}
	if p.TemGuardaLegal() {
		t.Fatal("sem papel, sem guarda")
	}
	cid, _ := NovoPapel(PapelCidadao, "protocolos", agora)
	p.Papeis = []Papel{cid}
	if p.TemGuardaLegal() {
		t.Fatal("cidadão não tem guarda legal")
	}
	p.Papeis = append(p.Papeis, x)
	if !p.TemGuardaLegal() {
		t.Fatal("servidor tem guarda legal")
	}
	if m := p.Mascarada(); m.Documento != "***.982.247-**" || p.Documento != cpfValido {
		t.Fatalf("mascarada: %q (original %q)", m.Documento, p.Documento)
	}
}
