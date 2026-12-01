// Package numeracao numera os documentos e processos dos módulos por
// série, exercício e escopo (entrega 0.2, ADR 095): o órgão escolhe se a
// série conta para todo o órgão, por entidade (o fundo e o RPPS numeram
// separado da prefeitura) ou por unidade, e o formato do número.
//
// O contador é o de proximo_numero (ADR 093, item 5): sem lacunas, porque
// a linha fica travada até o fim da transação de quem numera. Por isso
// Proximo roda na transação do módulo, junto com a gravação do documento.
package numeracao

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// Escopos de uma série.
const (
	EscopoOrgao    = "orgao"
	EscopoEntidade = "entidade"
	EscopoUnidade  = "unidade"
)

// FormatoPadrao é o número de seis dígitos com o ano: 000123/2026.
const FormatoPadrao = "{seq:6}/{ano}"

var (
	// ErrSerieDesconhecida é a série que nenhum módulo registrou.
	ErrSerieDesconhecida = errors.New("numeracao: série desconhecida")
	// ErrSemUnidade é o escopo por entidade ou unidade sem a unidade de quem numera.
	ErrSemUnidade = errors.New("numeracao: a série conta por entidade ou unidade e o documento não tem unidade")
)

// Invalida é a configuração de série recusada, com o motivo para o órgão.
type Invalida struct{ Motivo string }

func (e *Invalida) Error() string { return e.Motivo }

func invalida(formato string, args ...any) error {
	return &Invalida{Motivo: strings.TrimPrefix(fmt.Sprintf(formato, args...), "numeracao: ")}
}

// Serie é a configuração de uma série de números.
type Serie struct {
	Serie   string `json:"serie"`
	Nome    string `json:"nome"`
	Escopo  string `json:"escopo"`
	Formato string `json:"formato"`
	// Anual recomeça a contagem a cada exercício.
	Anual bool `json:"anual"`
	// SemUnidade: o módulo numera sem unidade (o contato do site, por
	// exemplo); a série só pode contar para todo o órgão.
	SemUnidade bool `json:"sem_unidade"`
	// Configurada: o órgão salvou a série; senão vale o padrão do módulo.
	Configurada bool `json:"configurada"`
}

var (
	mu          sync.RWMutex
	registradas = map[string]Serie{}
	nomeSerie   = regexp.MustCompile(`^[a-z][a-z0-9_.]*$`)
	token       = regexp.MustCompile(`\{[^{}]*\}`)
)

// Registrar declara a série de um módulo com o padrão dela. Os módulos
// registram na montagem; a tela de numeração lista as registradas.
func Registrar(s Serie) {
	if !nomeSerie.MatchString(s.Serie) || strings.TrimSpace(s.Nome) == "" {
		panic(fmt.Sprintf("numeracao: série inválida %q", s.Serie))
	}
	if s.Escopo == "" {
		s.Escopo = EscopoOrgao
	}
	if s.Formato == "" {
		s.Formato = FormatoPadrao
	}
	if err := Validar(s); err != nil {
		panic(err)
	}
	s.Configurada = false
	mu.Lock()
	registradas[s.Serie] = s
	mu.Unlock()
}

// Padrao devolve a série registrada.
func Padrao(serie string) (Serie, bool) {
	mu.RLock()
	defer mu.RUnlock()
	s, ok := registradas[serie]
	return s, ok
}

// Registradas devolve as séries registradas, pelo nome.
func Registradas() []Serie {
	mu.RLock()
	out := make([]Serie, 0, len(registradas))
	for _, s := range registradas {
		out = append(out, s)
	}
	mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Serie < out[j].Serie })
	return out
}

// Validar confere o escopo e o formato. O formato precisa do sequencial;
// do ano, se a série recomeça a cada exercício; e da sigla do escopo, senão
// dois escopos dariam o mesmo número.
func Validar(s Serie) error {
	switch s.Escopo {
	case EscopoOrgao, EscopoEntidade, EscopoUnidade:
	default:
		return invalida("numeracao: escopo %q (orgao, entidade ou unidade)", s.Escopo)
	}
	if s.SemUnidade && s.Escopo != EscopoOrgao {
		return invalida("numeracao: a série %s não tem unidade e só conta para todo o órgão", s.Serie)
	}
	if n := utf8.RuneCountInString(s.Formato); n < 5 || n > 80 {
		return invalida("numeracao: o formato tem de 5 a 80 caracteres")
	}
	var seq, ano, entidade, unidade bool
	for _, t := range token.FindAllString(s.Formato, -1) {
		switch {
		case t == "{seq}" || strings.HasPrefix(t, "{seq:"):
			if t != "{seq}" {
				d, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(t, "{seq:"), "}"))
				if err != nil || d < 1 || d > 10 {
					return invalida("numeracao: %s: os dígitos vão de 1 a 10", t)
				}
			}
			seq = true
		case t == "{ano}":
			ano = true
		case t == "{entidade}":
			entidade = true
		case t == "{unidade}":
			unidade = true
		default:
			return invalida("numeracao: marcador desconhecido %s (use {seq}, {seq:N}, {ano}, {entidade}, {unidade})", t)
		}
	}
	if strings.ContainsAny(token.ReplaceAllString(s.Formato, ""), "{}") {
		return invalida("numeracao: chave sem par no formato")
	}
	switch {
	case !seq:
		return invalida("numeracao: o formato precisa do sequencial ({seq} ou {seq:N})")
	case s.Anual && !ano:
		return invalida("numeracao: a série recomeça a cada ano, então o formato precisa do {ano}")
	case s.Escopo == EscopoEntidade && !entidade:
		return invalida("numeracao: a série conta por entidade, então o formato precisa da {entidade}")
	case s.Escopo == EscopoUnidade && !unidade:
		return invalida("numeracao: a série conta por unidade, então o formato precisa da {unidade}")
	case s.SemUnidade && (entidade || unidade):
		return invalida("numeracao: a série %s não tem unidade para pôr a sigla no número", s.Serie)
	}
	return nil
}

// Formatar monta o número. As siglas vazias saem como "SN" (sem nome).
func Formatar(formato string, seq int64, ano int, entidade, unidade string) string {
	return token.ReplaceAllStringFunc(formato, func(t string) string {
		switch {
		case t == "{seq}":
			return strconv.FormatInt(seq, 10)
		case strings.HasPrefix(t, "{seq:"):
			d, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(t, "{seq:"), "}"))
			return fmt.Sprintf("%0*d", d, seq)
		case t == "{ano}":
			return strconv.Itoa(ano)
		case t == "{entidade}":
			return siglaOuSN(entidade)
		case t == "{unidade}":
			return siglaOuSN(unidade)
		}
		return t
	})
}

func siglaOuSN(s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return "SN"
	}
	return strings.ToUpper(s)
}
