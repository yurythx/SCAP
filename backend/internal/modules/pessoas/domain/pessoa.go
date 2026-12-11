// Package domain é o cadastro único de pessoas (ADR 098): a pessoa física
// ou jurídica do órgão, com documento único, endereços e os papéis que
// cada módulo lhe dá.
package domain

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Tipos de pessoa.
const (
	TipoFisica   = "fisica"
	TipoJuridica = "juridica"
)

// Tipos de documento.
const (
	DocCPF         = "cpf"
	DocCNPJ        = "cnpj"
	DocEstrangeiro = "estrangeiro" // passaporte ou RNM, para quem não tem CPF
)

// Papéis: cada um diz por que o órgão trata os dados (a base legal, LGPD
// art. 7º) e se há guarda legal que impede a eliminação.
const (
	PapelServidor      = "servidor"
	PapelFornecedor    = "fornecedor"
	PapelContribuinte  = "contribuinte"
	PapelCidadao       = "cidadao"
	PapelDependente    = "dependente"
	PapelRepresentante = "representante"
	PapelCliente       = "cliente"
)

// BaseLegal é a base do tratamento por papel; GuardaLegal, os papéis cujo
// registro o órgão precisa manter (não se anonimiza enquanto existirem).
var (
	BaseLegal = map[string]string{
		PapelServidor:      "obrigação legal (art. 7º, II)",
		PapelFornecedor:    "execução de contrato (art. 7º, V)",
		PapelContribuinte:  "obrigação legal (art. 7º, II)",
		PapelCidadao:       "execução de políticas públicas (art. 7º, III)",
		PapelDependente:    "obrigação legal (art. 7º, II)",
		PapelRepresentante: "execução de políticas públicas (art. 7º, III)",
		PapelCliente:       "execução de contrato (art. 7º, V)",
	}
	GuardaLegal = []string{PapelServidor, PapelFornecedor, PapelContribuinte, PapelDependente, PapelCliente}
)

// Limites.
const (
	NomeMax        = 160
	ComplementoMax = 80
	LogradouroMax  = 160
	EnderecosMax   = 5
	TelefoneMax    = 20
	DocEstrangMax  = 30
	OrigemMax      = 40
)

var (
	ErrNaoEncontrada     = errors.New("pessoas: pessoa não encontrada")
	ErrDocumentoRepetido = errors.New("pessoas: já há pessoa com este documento")
	// ErrInvalida embrulha o motivo, que vai para quem cadastra.
	ErrInvalida = errors.New("pessoas: cadastro inválido")
)

func invalida(formato string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalida, fmt.Sprintf(formato, args...))
}

// Endereco é um endereço da pessoa; um deles é o principal.
type Endereco struct {
	CEP           string `json:"cep"`
	Logradouro    string `json:"logradouro"`
	Numero        string `json:"numero"`
	Complemento   string `json:"complemento"`
	Bairro        string `json:"bairro"`
	MunicipioIBGE string `json:"municipio_ibge"`
	UF            string `json:"uf"`
	Principal     bool   `json:"principal"`
}

// Papel é um papel da pessoa, dado por um módulo.
type Papel struct {
	Papel     string    `json:"papel"`
	Origem    string    `json:"origem"`
	BaseLegal string    `json:"base_legal"`
	Desde     time.Time `json:"desde"`
}

// Pessoa é o registro único.
type Pessoa struct {
	ID            uuid.UUID  `json:"id"`
	Tipo          string     `json:"tipo"`
	DocumentoTipo string     `json:"documento_tipo"`
	Documento     string     `json:"documento"`
	Nome          string     `json:"nome"`
	NomeSocial    string     `json:"nome_social"`
	NomeFantasia  string     `json:"nome_fantasia"`
	Nascimento    *string    `json:"nascimento,omitempty"` // AAAA-MM-DD (nascimento ou abertura)
	Email         string     `json:"email"`
	Telefone      string     `json:"telefone"`
	Enderecos     []Endereco `json:"enderecos"`
	Papeis        []Papel    `json:"papeis"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Dados é o que se cadastra ou altera (sem id, papéis e datas).
type Dados struct {
	Tipo          string     `json:"tipo"`
	DocumentoTipo string     `json:"documento_tipo"`
	Documento     string     `json:"documento"`
	Nome          string     `json:"nome"`
	NomeSocial    string     `json:"nome_social"`
	NomeFantasia  string     `json:"nome_fantasia"`
	Nascimento    *string    `json:"nascimento"`
	Email         string     `json:"email"`
	Telefone      string     `json:"telefone"`
	Enderecos     []Endereco `json:"enderecos"`
}

var (
	soDigitos  = regexp.MustCompile(`\D`)
	cepValido  = regexp.MustCompile(`^\d{8}$`)
	ibgeValido = regexp.MustCompile(`^\d{7}$`)
	ufValida   = regexp.MustCompile(`^[A-Z]{2}$`)
	estrang    = regexp.MustCompile(`^[A-Z0-9]{5,30}$`)
)

// Digitos deixa só os dígitos.
func Digitos(s string) string { return soDigitos.ReplaceAllString(s, "") }

// CPFValido confere os dois dígitos verificadores (e recusa os repetidos).
func CPFValido(cpf string) bool {
	if len(cpf) != 11 || strings.Count(cpf, cpf[:1]) == 11 {
		return false
	}
	return digitoMod11(cpf[:9], 10) == int(cpf[9]-'0') && digitoMod11(cpf[:10], 11) == int(cpf[10]-'0')
}

func digitoMod11(base string, peso int) int {
	soma := 0
	for i, c := range base {
		soma += int(c-'0') * (peso - i)
	}
	if r := soma % 11; r >= 2 {
		return 11 - r
	}
	return 0
}

// CNPJValido confere os dois dígitos verificadores (só numérico).
func CNPJValido(cnpj string) bool {
	if len(cnpj) != 14 || strings.Count(cnpj, cnpj[:1]) == 14 {
		return false
	}
	pesos1 := []int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	pesos2 := append([]int{6}, pesos1...)
	return dvCNPJ(cnpj[:12], pesos1) == int(cnpj[12]-'0') && dvCNPJ(cnpj[:13], pesos2) == int(cnpj[13]-'0')
}

func dvCNPJ(base string, pesos []int) int {
	soma := 0
	for i, c := range base {
		soma += int(c-'0') * pesos[i]
	}
	if r := soma % 11; r >= 2 {
		return 11 - r
	}
	return 0
}

// NormalizarDocumento confere e normaliza o documento pelo tipo.
func NormalizarDocumento(tipo, doc string) (string, error) {
	switch tipo {
	case DocCPF:
		d := Digitos(doc)
		if !CPFValido(d) {
			return "", invalida("CPF inválido")
		}
		return d, nil
	case DocCNPJ:
		d := Digitos(doc)
		if !CNPJValido(d) {
			return "", invalida("CNPJ inválido")
		}
		return d, nil
	case DocEstrangeiro:
		d := strings.ToUpper(strings.NewReplacer(" ", "", ".", "", "-", "", "/", "").Replace(strings.TrimSpace(doc)))
		if !estrang.MatchString(d) {
			return "", invalida("documento estrangeiro de 5 a 30 letras e dígitos")
		}
		return d, nil
	}
	return "", invalida("tipo de documento: cpf, cnpj ou estrangeiro")
}

// Mascarar esconde o meio do documento para quem só consulta.
func Mascarar(tipo, doc string) string {
	switch {
	case tipo == DocCPF && len(doc) == 11:
		return "***." + doc[3:6] + "." + doc[6:9] + "-**"
	case tipo == DocCNPJ && len(doc) == 14:
		return doc[:2] + ".***.***/" + doc[8:12] + "-**"
	case len(doc) > 4:
		return strings.Repeat("*", len(doc)-4) + doc[len(doc)-4:]
	}
	return strings.Repeat("*", len(doc))
}

// Validar confere e normaliza os dados (o documento vem normalizado).
func (d Dados) Validar() (Dados, error) {
	d.Tipo = strings.TrimSpace(d.Tipo)
	d.Nome = strings.TrimSpace(d.Nome)
	d.NomeSocial = strings.TrimSpace(d.NomeSocial)
	d.NomeFantasia = strings.TrimSpace(d.NomeFantasia)
	d.Email = strings.ToLower(strings.TrimSpace(d.Email))
	d.Telefone = strings.TrimSpace(d.Telefone)
	switch {
	case d.Tipo != TipoFisica && d.Tipo != TipoJuridica:
		return d, invalida("tipo de pessoa: fisica ou juridica")
	case d.Tipo == TipoFisica && d.DocumentoTipo == DocCNPJ:
		return d, invalida("pessoa física usa CPF ou documento estrangeiro")
	case d.Tipo == TipoJuridica && d.DocumentoTipo != DocCNPJ:
		return d, invalida("pessoa jurídica usa CNPJ")
	case d.Tipo == TipoJuridica && d.NomeSocial != "":
		return d, invalida("nome social é só de pessoa física")
	case d.Tipo == TipoFisica && d.NomeFantasia != "":
		return d, invalida("nome fantasia é só de pessoa jurídica")
	}
	doc, err := NormalizarDocumento(d.DocumentoTipo, d.Documento)
	if err != nil {
		return d, err
	}
	d.Documento = doc
	for nome, v := range map[string]string{"o nome": d.Nome, "o nome social": d.NomeSocial, "o nome fantasia": d.NomeFantasia} {
		if c := utf8.RuneCountInString(v); c > NomeMax || (nome == "o nome" && c < 2) {
			return d, invalida("%s tem de 2 a %d caracteres", nome, NomeMax)
		}
	}
	if d.Nascimento != nil {
		n, err := time.Parse(time.DateOnly, strings.TrimSpace(*d.Nascimento))
		if err != nil || n.Year() < 1850 || n.After(time.Now()) {
			return d, invalida("data de nascimento ou abertura inválida (AAAA-MM-DD, no passado)")
		}
		s := n.Format(time.DateOnly)
		d.Nascimento = &s
	}
	if d.Email != "" {
		if a, err := mail.ParseAddress(d.Email); err != nil || a.Address != d.Email {
			return d, invalida("e-mail inválido")
		}
	}
	if utf8.RuneCountInString(d.Telefone) > TelefoneMax {
		return d, invalida("telefone até %d caracteres", TelefoneMax)
	}
	enderecos, err := validarEnderecos(d.Enderecos)
	if err != nil {
		return d, err
	}
	d.Enderecos = enderecos
	return d, nil
}

// ValidarEnderecos normaliza e confere uma lista de endereços com as mesmas
// regras do cadastro (usado também pela importação de sistemas legados).
func ValidarEnderecos(lista []Endereco) ([]Endereco, error) { return validarEnderecos(lista) }

func validarEnderecos(lista []Endereco) ([]Endereco, error) {
	if len(lista) > EnderecosMax {
		return nil, invalida("até %d endereços", EnderecosMax)
	}
	out := make([]Endereco, 0, len(lista))
	principais := 0
	for _, e := range lista {
		e.CEP = Digitos(e.CEP)
		e.Logradouro = strings.TrimSpace(e.Logradouro)
		e.Numero = strings.TrimSpace(e.Numero)
		e.Complemento = strings.TrimSpace(e.Complemento)
		e.Bairro = strings.TrimSpace(e.Bairro)
		e.MunicipioIBGE = strings.TrimSpace(e.MunicipioIBGE)
		e.UF = strings.ToUpper(strings.TrimSpace(e.UF))
		switch {
		case !cepValido.MatchString(e.CEP):
			return nil, invalida("CEP com 8 dígitos")
		case e.Logradouro == "" || utf8.RuneCountInString(e.Logradouro) > LogradouroMax:
			return nil, invalida("logradouro de 1 a %d caracteres", LogradouroMax)
		case utf8.RuneCountInString(e.Numero) > 10 || utf8.RuneCountInString(e.Bairro) > 80 || utf8.RuneCountInString(e.Complemento) > ComplementoMax:
			return nil, invalida("número até 10, bairro até 80 e complemento até %d caracteres", ComplementoMax)
		case !ibgeValido.MatchString(e.MunicipioIBGE):
			return nil, invalida("município pelo código IBGE de 7 dígitos")
		case !ufValida.MatchString(e.UF):
			return nil, invalida("UF com 2 letras")
		}
		if e.Principal {
			principais++
		}
		out = append(out, e)
	}
	if len(out) > 0 && principais == 0 {
		out[0].Principal = true
		principais = 1
	}
	if principais > 1 {
		return nil, invalida("só um endereço principal")
	}
	return out, nil
}

// NovaPessoa cria a pessoa a partir dos dados.
func NovaPessoa(d Dados, agora time.Time) (Pessoa, error) {
	d, err := d.Validar()
	if err != nil {
		return Pessoa{}, err
	}
	return Pessoa{
		ID: uuid.Must(uuid.NewV7()), Tipo: d.Tipo, DocumentoTipo: d.DocumentoTipo, Documento: d.Documento,
		Nome: d.Nome, NomeSocial: d.NomeSocial, NomeFantasia: d.NomeFantasia, Nascimento: d.Nascimento,
		Email: d.Email, Telefone: d.Telefone, Enderecos: d.Enderecos, Papeis: []Papel{},
		CreatedAt: agora, UpdatedAt: agora,
	}, nil
}

// Alterar aplica os dados novos. O tipo e o documento não mudam: outro
// documento é outra pessoa.
func (p Pessoa) Alterar(d Dados, agora time.Time) (Pessoa, error) {
	d.Tipo, d.DocumentoTipo, d.Documento = p.Tipo, p.DocumentoTipo, p.Documento
	d, err := d.Validar()
	if err != nil {
		return Pessoa{}, err
	}
	p.Nome, p.NomeSocial, p.NomeFantasia, p.Nascimento = d.Nome, d.NomeSocial, d.NomeFantasia, d.Nascimento
	p.Email, p.Telefone, p.Enderecos, p.UpdatedAt = d.Email, d.Telefone, d.Enderecos, agora
	return p, nil
}

// NovoPapel confere o papel e a origem (o módulo que o dá).
func NovoPapel(papel, origem string, agora time.Time) (Papel, error) {
	base, ok := BaseLegal[papel]
	origem = strings.TrimSpace(origem)
	if !ok {
		return Papel{}, invalida("papel desconhecido: %s", papel)
	}
	if origem == "" || utf8.RuneCountInString(origem) > OrigemMax {
		return Papel{}, invalida("origem do papel de 1 a %d caracteres", OrigemMax)
	}
	return Papel{Papel: papel, Origem: origem, BaseLegal: base, Desde: agora}, nil
}

// TemGuardaLegal diz se algum papel obriga o órgão a manter o registro.
func (p Pessoa) TemGuardaLegal() bool {
	for _, x := range p.Papeis {
		if slices.Contains(GuardaLegal, x.Papel) {
			return true
		}
	}
	return false
}

// Mascarada devolve a pessoa com o documento mascarado.
func (p Pessoa) Mascarada() Pessoa {
	p.Documento = Mascarar(p.DocumentoTipo, p.Documento)
	return p
}
