package domain

import "time"

// DiasBeneficioNoMes conta quantos dias do mês (ano/mes) o servidor esteve em
// benefício previdenciário (a partir do 16º dia de licença médica contínua,
// Lei 8.213/1991, art. 60, §3º). Os primeiros 15 dias são pagos pelo órgão.
func DiasBeneficioNoMes(ano, mes int, licencas []PeriodoFerias) int {
	if len(licencas) == 0 {
		return 0
	}
	iniMes := data(ano, time.Month(mes))
	fimMes := iniMes.AddDate(0, 1, -1)
	dias := map[int]bool{}
	for _, l := range licencas {
		iniBen := time.Date(l.Inicio.Year(), l.Inicio.Month(), l.Inicio.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 15)
		fim := time.Date(l.Fim.Year(), l.Fim.Month(), l.Fim.Day(), 0, 0, 0, 0, time.UTC)
		if fim.Before(iniBen) {
			continue // licença <= 15 dias: 100% paga pelo órgão
		}
		if iniBen.Before(iniMes) {
			iniBen = iniMes
		}
		if fim.After(fimMes) {
			fim = fimMes
		}
		for d := iniBen; !d.After(fim); d = d.AddDate(0, 0, 1) {
			dias[d.Day()] = true
		}
	}
	return len(dias)
}

// AvosDecimoTerceiroComAfastamentos conta 1/12 por mês de 1..ateMes com >= 15
// dias trabalhados após descontar os dias em benefício previdenciário (>15d).
func AvosDecimoTerceiroComAfastamentos(ano, ateMes int, admissao time.Time, desligamento *time.Time, licencas []PeriodoFerias) int {
	avos := 0
	for m := 1; m <= ateMes && m <= 12; m++ {
		if DiasCorridosNoMes(ano, m, admissao, desligamento)-DiasBeneficioNoMes(ano, m, licencas) >= 15 {
			avos++
		}
	}
	return avos
}

// AvosFeriasProporcionais calcula os avos (0..12) do período aquisitivo atual
// na rescisão (CLT art. 146, parágrafo único: fração >= 15 dias conta 1/12).
func AvosFeriasProporcionais(admissao, desligamento time.Time) int {
	a := time.Date(admissao.Year(), admissao.Month(), admissao.Day(), 0, 0, 0, 0, time.UTC)
	d := time.Date(desligamento.Year(), desligamento.Month(), desligamento.Day(), 0, 0, 0, 0, time.UTC)
	if d.Before(a) {
		return 0
	}
	// Avança para o início do período aquisitivo corrente.
	inicioPer := a
	for !inicioPer.AddDate(1, 0, 0).After(d) {
		inicioPer = inicioPer.AddDate(1, 0, 0)
	}
	avos := 0
	cur := inicioPer
	for avos < 12 {
		prox := cur.AddDate(0, 1, 0)
		if !prox.After(d) {
			avos++
			cur = prox
			continue
		}
		if int(d.Sub(cur).Hours()/24)+1 >= 15 {
			avos++
		}
		break
	}
	return avos
}
