package application_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/folha/domain"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

const ano13 = 2026

func (e *env) comp13(ent uuid.UUID, mes int) domain.Competencia {
	e.t.Helper()
	c, err := e.real().CriarCompetencia(e.ctx, domain.Competencia{EntidadeID: ent, Ano: ano13, Mes: mes, Tipo: "decimo_terceiro"})
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// vinculo13 cria um vínculo na entidade com admissão e salário escolhidos.
func (e *env) vinculo13(ent uuid.UUID, regimeTrab, regimePrev string, salario float64, admissao string) uuid.UUID {
	e.t.Helper()
	base := dbtest.VinculoEm(e.t, e.pool, ent, regimeTrab, regimePrev, salario)
	if _, err := e.pool.Exec(e.ctx, `UPDATE rh_vinculos SET data_admissao = $2 WHERE id = $1`, base.ID, admissao); err != nil {
		e.t.Fatal(err)
	}
	return base.ID
}

func (e *env) contracheques(compID uuid.UUID) map[uuid.UUID]domain.Contracheque {
	e.t.Helper()
	l, err := e.real().ListContracheques(e.ctx, compID)
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[uuid.UUID]domain.Contracheque{}
	for _, cc := range l {
		out[cc.VinculoID] = cc
	}
	return out
}

func TestDecimoTerceiroPrimeiraParcelaEFinal(t *testing.T) {
	e := novoEnv(t)
	s := e.real()
	ent := dbtest.Entidade(t, e.pool)
	clt := e.vinculo13(ent, "clt", "rgps", 3000, "2020-01-01")         // ano inteiro: 12 avos
	est := e.vinculo13(ent, "estatutario", "rpps", 3000, "2026-07-17") // 15 dias em julho: 6 avos
	tarde := e.vinculo13(ent, "clt", "rgps", 3000, "2026-12-20")       // 12 dias em dezembro: 0 avos

	// 1ª parcela em novembro: metade do 13º projetado, sem INSS nem IRRF.
	nov := e.comp13(ent, 11)
	if _, err := s.CalcularCompetencia(e.ctx, nov.ID); err != nil {
		t.Fatal(err)
	}
	cc := e.contracheques(nov.ID)
	if c := cc[clt]; c.TotalProventos != 1500 || c.TotalDescontos != 0 || c.ValorLiquido != 1500 || c.ValorFGTS != 120 {
		t.Errorf("1ª parcela CLT: %+v", c)
	}
	if c := cc[est]; c.TotalProventos != 750 || c.ValorFGTS != 0 {
		t.Errorf("1ª parcela estatutário (6 avos, sem FGTS): %+v", c)
	}
	if _, ok := cc[tarde]; ok {
		t.Error("admitido em dezembro não está no órgão em novembro")
	}

	// Final antes de fechar a 1ª parcela: recusada.
	dez := e.comp13(ent, 13)
	if _, err := s.CalcularCompetencia(e.ctx, dez.ID); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("final com 1ª parcela aberta: %v", err)
	}
	if _, err := s.FecharCompetencia(e.ctx, nov.ID, "teste"); err != nil {
		t.Fatal(err)
	}
	// Outra 1ª parcela no mesmo ano: recusada.
	if _, err := s.CalcularCompetencia(e.ctx, e.comp13(ent, 10).ID); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("1ª parcela em dobro: %v", err)
	}

	// A de outubro foi criada, mas recusada no cálculo (segue "aberta"): não bloqueia a final.
	if _, err := s.CalcularCompetencia(e.ctx, dez.ID); err != nil {
		t.Fatal(err)
	}
	cc = e.contracheques(dez.ID)
	dezembro := time.Date(ano13, 12, 1, 0, 0, 0, 0, time.UTC)

	c := cc[clt]
	inss := domain.CalcularPrevidenciaNaCompetencia(3000, "rgps", dezembro)
	irrf := domain.CalcularIRRFNaCompetencia(3000, inss, 0, dezembro)
	if c.TotalProventos != 3000 || c.ValorINSS != inss || c.ValorIRRF != irrf.Valor ||
		c.ValorLiquido != domain.Round2(3000-inss-irrf.Valor-1500) || c.BaseFGTS != 1500 || c.ValorFGTS != 120 {
		t.Errorf("final CLT: %+v (INSS %.2f IRRF %.2f)", c, inss, irrf.Valor)
	}
	c = cc[est]
	rpps := domain.CalcularPrevidenciaNaCompetencia(1500, "rpps", dezembro)
	if c.TotalProventos != 1500 || c.ValorINSS != rpps || c.ValorLiquido != domain.Round2(1500-rpps-c.ValorIRRF-750) || c.ValorFGTS != 0 {
		t.Errorf("final estatutário (6 avos): %+v", c)
	}
	if _, ok := cc[tarde]; ok {
		t.Error("admitido em 20/12 não tem avos e não entra")
	}

	// Parcela final em dobro: recusada; recálculo da mesma é idempotente.
	if _, err := s.CalcularCompetencia(e.ctx, e.comp13(ent, 12).ID); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("final em dobro: %v", err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, dez.ID); err != nil || len(e.contracheques(dez.ID)) != 2 {
		t.Fatalf("recálculo: %v", err)
	}

	// Fechada, a parcela final gera eventos de apuração anual (perApur "AAAA").
	if _, err := s.FecharCompetencia(e.ctx, dez.ID, "teste"); err != nil {
		t.Fatal(err)
	}
	evs, err := s.ListEventosESocial(e.ctx, dez.ID)
	if err != nil || len(evs) == 0 {
		t.Fatalf("eventos: %v", err)
	}
	for _, ev := range evs {
		var p struct {
			Competencia string `json:"competencia"`
			Ind         int    `json:"ind_apuracao"`
		}
		if err := json.Unmarshal(ev.Payload, &p); err != nil || p.Competencia != "2026" || p.Ind != 2 {
			t.Errorf("%s: %s", ev.TipoEvento, ev.Payload)
		}
	}
}

func TestDecimoTerceiroRegras(t *testing.T) {
	e := novoEnv(t)
	s := e.real()

	// Sem 1ª parcela, a final paga o 13º inteiro; uma 1ª parcela depois dela é recusada.
	ent := dbtest.Entidade(t, e.pool)
	v := e.vinculo13(ent, "clt", "rgps", 6000, "2020-01-01")
	dez := e.comp13(ent, 12)
	rub := e.rubrica("provento", true)
	if _, err := s.LancarManual(e.ctx, dez.ID, v, rub, 1, 600); err != nil { // média de variáveis
		t.Fatal(err)
	}
	desc := e.rubrica("desconto", false)
	if _, err := s.LancarManual(e.ctx, dez.ID, v, desc, 1, 50); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, dez.ID); err != nil {
		t.Fatal(err)
	}
	if c := e.contracheques(dez.ID)[v]; c.TotalProventos != 6600 || c.BaseFGTS != 6600 || c.ValorIRRF <= 0 {
		t.Errorf("final sem adiantamento, com média: %+v", c)
	}
	if _, err := s.CalcularCompetencia(e.ctx, e.comp13(ent, 11).ID); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("1ª parcela depois da final: %v", err)
	}

	// 1ª parcela não aceita lançamento manual.
	ent2 := dbtest.Entidade(t, e.pool)
	v2 := e.vinculo13(ent2, "clt", "rgps", 3000, "2020-01-01")
	nov := e.comp13(ent2, 11)
	if _, err := s.LancarManual(e.ctx, nov.ID, v2, rub, 1, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, nov.ID); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("manual na 1ª parcela: %v", err)
	}

	// Adiantamento maior que o devido (salário reduzido depois): líquido negativo é erro.
	ent3 := dbtest.Entidade(t, e.pool)
	v3 := e.vinculo13(ent3, "clt", "rgps", 8000, "2020-01-01")
	adi := e.comp13(ent3, 6)
	if _, err := s.CalcularCompetencia(e.ctx, adi.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FecharCompetencia(e.ctx, adi.ID, "teste"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(e.ctx, `UPDATE rh_vinculos SET salario_mensal = 1000 WHERE id = $1`, v3); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, e.comp13(ent3, 13).ID); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("adiantamento maior que o devido: %v", err)
	}

	// Vínculo com lançamento manual e zero avos (admitido em 20/12) entra só com o lançamento.
	ent4 := dbtest.Entidade(t, e.pool)
	v4 := e.vinculo13(ent4, "clt", "rgps", 3000, "2026-12-20")
	fin := e.comp13(ent4, 13)
	if _, err := s.LancarManual(e.ctx, fin.ID, v4, rub, 1, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CalcularCompetencia(e.ctx, fin.ID); err != nil {
		t.Fatal(err)
	}
	if c := e.contracheques(fin.ID)[v4]; c.TotalProventos != 100 {
		t.Errorf("zero avos com lançamento: %+v", c)
	}
}
