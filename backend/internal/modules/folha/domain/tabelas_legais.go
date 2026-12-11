package domain

import (
	"math"
	"time"
)

// Tabelas legais da folha versionadas por vigência (2ª auditoria, A2).
//
// Cada competência usa a tabela vigente no 1º dia do mês. Para atualizar
// um ano novo, ACRESCENTE uma tabela com a nova vigência (nunca altere
// uma tabela passada: recálculo de competência antiga tem de dar o mesmo
// resultado). Fontes:
//   - INSS 2025: Portaria Interministerial MPS/MF nº 6/2025.
//   - INSS 2026: Portaria Interministerial MPS/MF nº 13/2026
//     (salário mínimo R$ 1.621,00, teto R$ 8.475,55).
//   - IRRF a partir de 05/2025: MP 1.294/2025 convertida (faixa isenta até
//     R$ 2.428,80, desconto simplificado R$ 607,20).
//   - IRRF a partir de 01/2026: Lei 15.270/2025 (redutor: imposto zero até
//     R$ 5.000,00 de rendimentos tributáveis, redução decrescente até
//     R$ 7.350,00 pela fórmula 978,62 − 0,133145 × rendimentos).

// FaixaINSS é uma faixa progressiva da contribuição do segurado.
type FaixaINSS struct {
	Limite   float64
	Aliquota float64
}

// TabelaINSS é a tabela do segurado empregado vigente a partir de Vigencia.
type TabelaINSS struct {
	Vigencia time.Time
	Faixas   []FaixaINSS
}

// FaixaIRRF é uma faixa da tabela progressiva mensal (Limite 0 = sem teto).
type FaixaIRRF struct {
	Limite   float64
	Aliquota float64
	Deducao  float64
}

// RedutorIRRF é a redução mensal da Lei 15.270/2025.
type RedutorIRRF struct {
	LimiteIsencao   float64 // até aqui o imposto fica zero
	ReducaoMaxima   float64 // redução máxima na faixa isenta
	LimiteTransicao float64 // acima daqui não há redução
	Constante       float64 // 978,62
	Fator           float64 // 0,133145
}

// TabelaIRRF é a tabela mensal do IRRF vigente a partir de Vigencia.
type TabelaIRRF struct {
	Vigencia             time.Time
	Isencao              float64
	Faixas               []FaixaIRRF
	DeducaoDependente    float64
	DescontoSimplificado float64
	Redutor              *RedutorIRRF
}

func data(a int, m time.Month) time.Time { return time.Date(a, m, 1, 0, 0, 0, 0, time.UTC) }

var tabelasINSS = []TabelaINSS{
	{Vigencia: data(2025, time.January), Faixas: []FaixaINSS{
		{1518.00, 0.075}, {2793.88, 0.09}, {4190.83, 0.12}, {8157.41, 0.14},
	}},
	{Vigencia: data(2026, time.January), Faixas: []FaixaINSS{
		{1621.00, 0.075}, {2902.84, 0.09}, {4354.27, 0.12}, {8475.55, 0.14},
	}},
}

var faixasIRRF2025 = []FaixaIRRF{
	{2826.65, 0.075, 182.16}, {3751.05, 0.15, 394.16}, {4664.68, 0.225, 675.49}, {0, 0.275, 908.73},
}

var tabelasIRRF = []TabelaIRRF{
	{Vigencia: data(2024, time.February), Isencao: 2259.20, DeducaoDependente: 189.59, DescontoSimplificado: 564.80,
		Faixas: []FaixaIRRF{{2826.65, 0.075, 169.44}, {3751.05, 0.15, 381.44}, {4664.68, 0.225, 662.77}, {0, 0.275, 896.00}}},
	{Vigencia: data(2025, time.May), Isencao: 2428.80, DeducaoDependente: 189.59, DescontoSimplificado: 607.20,
		Faixas: faixasIRRF2025},
	{Vigencia: data(2026, time.January), Isencao: 2428.80, DeducaoDependente: 189.59, DescontoSimplificado: 607.20,
		Faixas:  faixasIRRF2025,
		Redutor: &RedutorIRRF{LimiteIsencao: 5000.00, ReducaoMaxima: 312.89, LimiteTransicao: 7350.00, Constante: 978.62, Fator: 0.133145}},
}

// TabelaINSSVigente devolve a tabela do INSS vigente na competência.
func TabelaINSSVigente(competencia time.Time) TabelaINSS {
	t := tabelasINSS[0]
	for _, tb := range tabelasINSS {
		if !competencia.Before(tb.Vigencia) {
			t = tb
		}
	}
	return t
}

// TabelaIRRFVigente devolve a tabela do IRRF vigente na competência.
func TabelaIRRFVigente(competencia time.Time) TabelaIRRF {
	t := tabelasIRRF[0]
	for _, tb := range tabelasIRRF {
		if !competencia.Before(tb.Vigencia) {
			t = tb
		}
	}
	return t
}

// Competencia1oDia devolve o 1º dia da competência (ano/mês).
func Competencia1oDia(ano, mes int) time.Time { return data(ano, time.Month(mes)) }

// CalcularINSS calcula a contribuição progressiva do segurado (RGPS) na
// competência, limitada ao teto.
func CalcularINSS(base float64, competencia time.Time) float64 {
	if base <= 0 {
		return 0
	}
	var total, anterior float64
	for _, f := range TabelaINSSVigente(competencia).Faixas {
		if base <= anterior {
			break
		}
		total += (math.Min(base, f.Limite) - anterior) * f.Aliquota
		anterior = f.Limite
	}
	return Round2(total)
}

// AliquotaRPPSPadrao é a alíquota do servidor quando o ente não parametriza
// a sua (EC 103/2019, art. 9º, §4º: não inferior à da União, 14%).
const AliquotaRPPSPadrao = 0.14

// CalcularPrevidenciaServidor calcula a contribuição oficial do servidor:
// RGPS pela tabela progressiva vigente; RPPS pela alíquota parametrizada do ente.
func CalcularPrevidenciaServidor(base float64, regimePrevidencia string, competencia time.Time, aliquotaRPPS float64) float64 {
	if base <= 0 {
		return 0
	}
	if regimePrevidencia == "rpps" {
		return Round2(base * aliquotaRPPS)
	}
	return CalcularINSS(base, competencia)
}

// CalcularPrevidenciaNaCompetencia calcula a contribuição oficial do
// servidor usando a alíquota RPPS padrão (14%) quando não parametrizada.
func CalcularPrevidenciaNaCompetencia(base float64, regimePrevidencia string, competencia time.Time) float64 {
	return CalcularPrevidenciaServidor(base, regimePrevidencia, competencia, AliquotaRPPSPadrao)
}

// ResultadoIRRF detalha o cálculo para conferência no contracheque.
type ResultadoIRRF struct {
	Base         float64 // base de cálculo após deduções
	Deducao      float64 // dedução usada (legal ou simplificada)
	Simplificado bool
	Bruto        float64 // imposto pela tabela progressiva
	Reducao      float64 // redutor da Lei 15.270/2025
	Valor        float64 // imposto a reter
}

// CalcularIRRFNaCompetencia calcula o IRRF mensal: base = rendimentos
// tributáveis − maior entre (previdência oficial + dependentes) e o
// desconto simplificado; aplica a tabela progressiva e, quando vigente, o
// redutor da Lei 15.270/2025 sobre os rendimentos tributáveis.
func CalcularIRRFNaCompetencia(rendimentos, previdencia float64, dependentes int, competencia time.Time) ResultadoIRRF {
	tb := TabelaIRRFVigente(competencia)
	if rendimentos <= 0 {
		return ResultadoIRRF{}
	}
	if dependentes < 0 {
		dependentes = 0
	}
	legal := Round2(previdencia + float64(dependentes)*tb.DeducaoDependente)
	r := ResultadoIRRF{Deducao: legal}
	if tb.DescontoSimplificado > legal {
		r.Deducao, r.Simplificado = tb.DescontoSimplificado, true
	}
	r.Base = Round2(math.Max(0, rendimentos-r.Deducao))
	if r.Base > tb.Isencao {
		for _, f := range tb.Faixas {
			if f.Limite == 0 || r.Base <= f.Limite {
				r.Bruto = Round2(math.Max(0, r.Base*f.Aliquota-f.Deducao))
				break
			}
		}
	}
	if rd := tb.Redutor; rd != nil && r.Bruto > 0 {
		switch {
		case rendimentos <= rd.LimiteIsencao:
			r.Reducao = math.Min(r.Bruto, rd.ReducaoMaxima)
		case rendimentos <= rd.LimiteTransicao:
			r.Reducao = math.Min(r.Bruto, math.Max(0, Round2(rd.Constante-rd.Fator*rendimentos)))
		}
	}
	r.Valor = Round2(math.Max(0, r.Bruto-r.Reducao))
	return r
}

// DiasNoMes devolve os dias a pagar no mês comercial de 30 dias (2ª
// auditoria, B2): mês completo = 30; admissão no dia X = 30 − X + 1;
// desligamento no dia Y = Y (limitado a 30); fora do vínculo = 0.
func DiasNoMes(ano, mes int, admissao, desligamento *time.Time) int {
	ini := data(ano, time.Month(mes))
	ultimo := ini.AddDate(0, 1, -1)
	diaIni, diaFim := 1, 30
	if admissao != nil {
		a := admissao.UTC()
		if a.After(ultimo) {
			return 0
		}
		if !a.Before(ini) {
			diaIni = a.Day()
		}
	}
	if desligamento != nil {
		d := desligamento.UTC()
		if d.Before(ini) {
			return 0
		}
		if !d.After(ultimo) {
			diaFim = d.Day()
			if diaFim == ultimo.Day() {
				diaFim = 30 // trabalhou até o último dia do mês
			}
		}
	}
	if diaIni > 30 {
		diaIni = 30 // admissão no dia 31: 1 dia
	}
	if dias := diaFim - diaIni + 1; dias > 0 {
		return dias
	}
	return 0
}
