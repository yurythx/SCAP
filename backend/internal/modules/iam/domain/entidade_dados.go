package domain

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/platform/importador"
)

// ErrDadosInvalidos marca um dado institucional fora do formato (422).
var ErrDadosInvalidos = errors.New("iam: dados institucionais inválidos")

// Regimes tributários (CRT da NF-e): 1 Simples Nacional, 2 Simples com
// excesso de sublimite, 3 regime normal, 4 MEI. Vazio: não se aplica (por
// exemplo, órgão da administração direta).
var regimesTributarios = map[string]bool{"": true, "1": true, "2": true, "3": true, "4": true}

// DadosInstitucionais são a identificação fiscal, o endereço da sede, o
// contato e os responsáveis da entidade. Texto vazio é "não informado".
// O responsável legal e o contador são pessoas do cadastro de pessoas
// (o CPF fica lá, sob o controle de acesso daquele cadastro).
type DadosInstitucionais struct {
	RazaoSocial         string     `json:"razao_social"`
	NomeFantasia        string     `json:"nome_fantasia"`
	NaturezaJuridica    string     `json:"natureza_juridica"`
	InscricaoEstadual   string     `json:"inscricao_estadual"`
	InscricaoMunicipal  string     `json:"inscricao_municipal"`
	CNAEPrincipal       string     `json:"cnae_principal"`
	RegimeTributario    string     `json:"regime_tributario"`
	DataInicioAtividade *string    `json:"data_inicio_atividade"`
	RegistroJunta       string     `json:"registro_junta"`
	CEP                 string     `json:"cep"`
	Logradouro          string     `json:"logradouro"`
	Numero              string     `json:"numero"`
	Complemento         string     `json:"complemento"`
	Bairro              string     `json:"bairro"`
	MunicipioIBGE       string     `json:"municipio_ibge"`
	MunicipioNome       string     `json:"municipio_nome"`
	UF                  string     `json:"uf"`
	Telefone            string     `json:"telefone"`
	Email               string     `json:"email"`
	Site                string     `json:"site"`
	ResponsavelPessoaID *uuid.UUID `json:"responsavel_pessoa_id"`
	ResponsavelCargo    string     `json:"responsavel_cargo"`
	ContadorPessoaID    *uuid.UUID `json:"contador_pessoa_id"`
	ContadorCRC         string     `json:"contador_crc"`
}

// tamanhoMaximoTexto limita cada campo de texto livre.
const tamanhoMaximoTexto = 300

func soDigitos(s string) string { return importador.ApenasDigitos(s) }

func invalido(campo, formato string) error {
	return fmt.Errorf("%w: %s inválido (%s)", ErrDadosInvalidos, campo, formato)
}

// NormalizarEntidade limpa e confere o documento e os dados institucionais
// antes de gravar: tira espaços, deixa só os dígitos de CNPJ, CEP, CNAE,
// natureza jurídica e município, e põe a UF em maiúsculas.
func NormalizarEntidade(e *Entidade) error {
	e.Documento = strings.TrimSpace(e.Documento)
	if e.Documento != "" {
		doc, ok := importador.ValidarCPFOuCNPJ(e.Documento)
		if !ok || len(doc) != 14 {
			return invalido("CNPJ", "14 dígitos com dígito verificador válido")
		}
		e.Documento = doc
	}
	d := &e.DadosInstitucionais
	for _, p := range []*string{&d.RazaoSocial, &d.NomeFantasia, &d.InscricaoEstadual, &d.InscricaoMunicipal,
		&d.RegimeTributario, &d.RegistroJunta, &d.Logradouro, &d.Numero, &d.Complemento, &d.Bairro,
		&d.MunicipioNome, &d.Telefone, &d.Email, &d.Site, &d.ResponsavelCargo, &d.ContadorCRC} {
		*p = strings.TrimSpace(*p)
		if len([]rune(*p)) > tamanhoMaximoTexto {
			return invalido("texto", fmt.Sprintf("no máximo %d caracteres por campo", tamanhoMaximoTexto))
		}
	}
	digitos := []struct {
		campo, formato string
		valor          *string
		tamanho        int
	}{
		{"natureza jurídica", "código de 4 dígitos da tabela da Receita", &d.NaturezaJuridica, 4},
		{"CNAE principal", "7 dígitos", &d.CNAEPrincipal, 7},
		{"CEP", "8 dígitos", &d.CEP, 8},
		{"município", "código IBGE de 7 dígitos", &d.MunicipioIBGE, 7},
	}
	for _, x := range digitos {
		*x.valor = soDigitos(*x.valor)
		if *x.valor != "" && len(*x.valor) != x.tamanho {
			return invalido(x.campo, x.formato)
		}
	}
	d.UF = strings.ToUpper(strings.TrimSpace(d.UF))
	if d.UF != "" && (len(d.UF) != 2 || strings.Trim(d.UF, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "") {
		return invalido("UF", "sigla de 2 letras")
	}
	if !regimesTributarios[d.RegimeTributario] {
		return invalido("regime tributário", "1, 2, 3 ou 4")
	}
	if d.Email != "" {
		if a, err := mail.ParseAddress(d.Email); err != nil || a.Address != d.Email {
			return invalido("e-mail", "endereço simples, como contato@exemplo.gov.br")
		}
	}
	if d.DataInicioAtividade != nil {
		s := strings.TrimSpace(*d.DataInicioAtividade)
		if s == "" {
			d.DataInicioAtividade = nil
		} else if _, err := time.Parse("2006-01-02", s); err != nil {
			return invalido("início da atividade", "AAAA-MM-DD")
		} else {
			d.DataInicioAtividade = &s
		}
	}
	return nil
}
