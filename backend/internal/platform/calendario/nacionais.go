// Package calendario calcula os feriados nacionais (ADR 095): ninguém
// precisa cadastrá-los em cada instalação. Os estaduais e municipais são
// do órgão e continuam cadastrados nos módulos.
package calendario

import (
	"sort"
	"time"
)

// Tipos, os mesmos do cadastro do atendimento.
const (
	TipoNacional         = "nacional"
	TipoPontoFacultativo = "ponto_facultativo"
)

// Feriado é um dia sem expediente (ou com expediente facultativo).
type Feriado struct {
	Data string // AAAA-MM-DD
	Nome string
	Tipo string
}

// fixos: Lei 662/1949, Lei 6.802/1980 (Aparecida), Lei 10.607/2002
// (Finados e Proclamação) e Lei 14.759/2023 (Consciência Negra, desde 2024).
var fixos = []struct {
	mes   time.Month
	dia   int
	nome  string
	desde int
}{
	{time.January, 1, "Confraternização Universal", 0},
	{time.April, 21, "Tiradentes", 0},
	{time.May, 1, "Dia do Trabalho", 0},
	{time.September, 7, "Independência do Brasil", 0},
	{time.October, 12, "Nossa Senhora Aparecida", 0},
	{time.November, 2, "Finados", 0},
	{time.November, 15, "Proclamação da República", 0},
	{time.November, 20, "Dia Nacional de Zumbi e da Consciência Negra", 2024},
	{time.December, 25, "Natal", 0},
}

// Pascoa é o domingo de Páscoa do ano (algoritmo de Meeus/Jones/Butcher,
// calendário gregoriano).
func Pascoa(ano int) time.Time {
	a := ano % 19
	b, c := ano/100, ano%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	mes := (h + l - 7*m + 114) / 31
	dia := (h+l-7*m+114)%31 + 1
	return time.Date(ano, time.Month(mes), dia, 0, 0, 0, 0, time.UTC)
}

// Nacionais devolve os feriados nacionais do ano, por data. A Sexta-feira
// Santa é feriado; o Carnaval e o Corpus Christi são ponto facultativo
// federal, que quase todo órgão segue (o cadastro do órgão decide o resto).
func Nacionais(ano int) []Feriado {
	out := make([]Feriado, 0, len(fixos)+4)
	for _, f := range fixos {
		if ano >= f.desde {
			out = append(out, Feriado{time.Date(ano, f.mes, f.dia, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), f.nome, TipoNacional})
		}
	}
	p := Pascoa(ano)
	movel := func(dias int, nome, tipo string) {
		out = append(out, Feriado{p.AddDate(0, 0, dias).Format(time.DateOnly), nome, tipo})
	}
	movel(-48, "Carnaval (segunda-feira)", TipoPontoFacultativo)
	movel(-47, "Carnaval (terça-feira)", TipoPontoFacultativo)
	movel(-2, "Sexta-feira Santa", TipoNacional)
	movel(60, "Corpus Christi", TipoPontoFacultativo)
	sort.Slice(out, func(i, j int) bool { return out[i].Data < out[j].Data })
	return out
}

// NacionaisEntre devolve os feriados nacionais de de a ate (AAAA-MM-DD,
// inclusive). Datas ilegíveis ou invertidas dão a lista vazia.
func NacionaisEntre(de, ate string) []Feriado {
	ini, err1 := time.Parse(time.DateOnly, de)
	fim, err2 := time.Parse(time.DateOnly, ate)
	out := []Feriado{}
	if err1 != nil || err2 != nil || fim.Before(ini) {
		return out
	}
	for ano := ini.Year(); ano <= fim.Year(); ano++ {
		for _, f := range Nacionais(ano) {
			if f.Data >= de && f.Data <= ate {
				out = append(out, f)
			}
		}
	}
	return out
}
