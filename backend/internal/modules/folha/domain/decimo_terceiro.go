package domain

import (
	"fmt"
	"time"
)

// 13º salário (Lei 4.090/1962 e Lei 4.749/1965; para estatutários, a
// gratificação natalina do estatuto do ente, que segue a mesma conta).
//
// Competência do tipo "decimo_terceiro":
//   - mês 1 a 11: 1ª parcela (adiantamento), metade do 13º projetado até
//     dezembro, sem INSS nem IRRF; o FGTS incide no mês do pagamento.
//   - mês 12 ou 13: parcela final, com o 13º integral do ano. INSS e IRRF
//     incidem sobre o valor integral (IRRF em tributação exclusiva, com as
//     deduções legais ou o desconto simplificado), e o adiantamento pago é
//     descontado. O FGTS incide sobre o integral menos o adiantamento.

// Adiantamento13 diz se a competência de 13º é a 1ª parcela.
func Adiantamento13(mes int) bool { return mes <= 11 }

// DiasCorridosNoMes conta os dias de calendário do vínculo no mês (para os
// avos do 13º vale o calendário, não o mês comercial de 30 dias).
func DiasCorridosNoMes(ano, mes int, admissao time.Time, desligamento *time.Time) int {
	ini := data(ano, time.Month(mes))
	fim := ini.AddDate(0, 1, -1)
	a := time.Date(admissao.Year(), admissao.Month(), admissao.Day(), 0, 0, 0, 0, time.UTC)
	if a.After(ini) {
		ini = a
	}
	if desligamento != nil {
		d := time.Date(desligamento.Year(), desligamento.Month(), desligamento.Day(), 0, 0, 0, 0, time.UTC)
		if d.Before(fim) {
			fim = d
		}
	}
	if fim.Before(ini) {
		return 0
	}
	return int(fim.Sub(ini).Hours()/24) + 1
}

// AvosDecimoTerceiro conta 1/12 por mês do ano (de janeiro até ateMes) com
// 15 dias ou mais de trabalho (Lei 4.090/1962, art. 1º, § 2º).
func AvosDecimoTerceiro(ano, ateMes int, admissao time.Time, desligamento *time.Time) int {
	avos := 0
	for m := 1; m <= ateMes && m <= 12; m++ {
		if DiasCorridosNoMes(ano, m, admissao, desligamento) >= 15 {
			avos++
		}
	}
	return avos
}

// Valor13 é o 13º integral proporcional aos avos.
func Valor13(salario float64, avos int) float64 {
	return Round2(salario * float64(avos) / 12)
}

// ValorAdiantamento13 é a 1ª parcela: metade do 13º projetado até dezembro
// (quem está no órgão o ano todo recebe metade do salário).
func ValorAdiantamento13(salario float64, avosProjetados int) float64 {
	return Round2(Valor13(salario, avosProjetados) / 2)
}

// PeriodoESocial devolve o perApur e o indApuracao dos eventos periódicos
// (S-1200/S-1202, S-1210, S-1299): a parcela final do 13º é apuração anual
// (indApuracao 2, perApur "AAAA"); o resto é mensal (1, "AAAA-MM"), inclusive
// a 1ª parcela do 13º, que vai no mês em que é paga.
func PeriodoESocial(c Competencia) (string, int) {
	if c.Tipo == "decimo_terceiro" && !Adiantamento13(c.Mes) {
		return fmt.Sprintf("%04d", c.Ano), 2
	}
	return fmt.Sprintf("%04d-%02d", c.Ano, c.Mes), 1
}
