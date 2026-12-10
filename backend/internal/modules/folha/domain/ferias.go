package domain

import "time"

// PeriodoFerias é um afastamento de férias aprovado no RH.
type PeriodoFerias struct {
	Inicio time.Time
	Fim    time.Time
}

// DiasFeriasNoMes conta, em mês comercial de 30 dias (mesma convenção de
// DiasNoMes), quantos dias dos períodos de férias caem na competência.
// Gozo até o último dia do mês conta até o dia 30, e o dia 31 não conta.
// O total nunca passa de 30.
func DiasFeriasNoMes(ano, mes int, periodos []PeriodoFerias) int {
	ini := data(ano, time.Month(mes))
	ultimo := ini.AddDate(0, 1, -1)
	total := 0
	for _, p := range periodos {
		a, b := p.Inicio.UTC(), p.Fim.UTC()
		if b.Before(ini) || a.After(ultimo) || b.Before(a) {
			continue
		}
		diaIni, diaFim := 1, 30
		if a.After(ini) {
			diaIni = min(a.Day(), 30)
		}
		if b.Before(ultimo) {
			diaFim = min(b.Day(), 30)
		}
		if d := diaFim - diaIni + 1; d > 0 {
			total += d
		}
	}
	return min(total, 30)
}

// ValorFerias é a remuneração dos dias de gozo (salário ÷ 30 × dias).
func ValorFerias(salarioMensal float64, dias int) float64 {
	if dias <= 0 || salarioMensal <= 0 {
		return 0
	}
	return Round2(salarioMensal / 30 * float64(dias))
}

// TercoFerias é o adicional constitucional de 1/3 (CF, art. 7º, XVII).
func TercoFerias(valorFerias float64) float64 {
	if valorFerias <= 0 {
		return 0
	}
	return Round2(valorFerias / 3)
}

// TercoIncidePrevidencia indica se o 1/3 de férias entra na base da
// contribuição do servidor. No RGPS entra (STF, Tema 985). No RPPS não
// entra, porque é parcela não incorporável à aposentadoria (STF, Tema 163).
func TercoIncidePrevidencia(regimePrevidencia string) bool {
	return regimePrevidencia != "rpps"
}

// RatearPrevidencia separa a parte da contribuição do mês que corresponde à
// parcela de férias, na proporção da base. Ela serve para deduzir o valor
// certo no IRRF de férias, que é calculado em separado. Os centavos de
// arredondamento ficam na parte mensal.
func RatearPrevidencia(contribuicao, baseTotal, baseFerias float64) (mensal, ferias float64) {
	if contribuicao <= 0 || baseTotal <= 0 || baseFerias <= 0 {
		return contribuicao, 0
	}
	if baseFerias >= baseTotal {
		return 0, contribuicao
	}
	ferias = Round2(contribuicao * baseFerias / baseTotal)
	return Round2(contribuicao - ferias), ferias
}
