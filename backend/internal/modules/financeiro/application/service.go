package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/events"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/financeiro/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/fuso"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type Service struct {
	pool   *pgxpool.Pool
	repo   domain.Repository
	outbox *outbox.Writer
}

func NewService(pool *pgxpool.Pool, repo domain.Repository, ob *outbox.Writer) *Service {
	return &Service{pool: pool, repo: repo, outbox: ob}
}

func MapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrNotFound):
		return apperrors.NotFound(err.Error())
	case errors.Is(err, domain.ErrConflict):
		return apperrors.Conflict(err.Error())
	case errors.Is(err, domain.ErrInvalid):
		return apperrors.Validation(err.Error())
	default:
		return err
	}
}

func (s *Service) ListContasBancarias(ctx context.Context) ([]domain.ContaBancaria, error) {
	return s.repo.ListContasBancarias(ctx, s.pool, auth.EscopoDoContexto(ctx, auth.PermFinanceiroRead))
}

func (s *Service) CriarContaBancaria(ctx context.Context, c domain.ContaBancaria) (domain.ContaBancaria, error) {
	var out domain.ContaBancaria
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateContaBancaria(ctx, tx, c)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "financeiro.conta.criada", "fin_conta_bancaria", out.ID.String(), nil, map[string]any{"codigo": out.Codigo}))
	})
	return out, err
}

func (s *Service) ListPlanoContas(ctx context.Context) ([]domain.ContaContabil, error) {
	return s.repo.ListPlanoContas(ctx, s.pool)
}

func (s *Service) CriarContaContabil(ctx context.Context, c domain.ContaContabil) (domain.ContaContabil, error) {
	if c.Padrao == "" {
		c.Padrao = "pcasp"
	}
	var out domain.ContaContabil
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateContaContabil(ctx, tx, c)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "financeiro.plano.criado", "fin_plano_contas", out.ID.String(), nil, map[string]any{"codigo": out.Codigo, "padrao": out.Padrao}))
	})
	return out, err
}

func (s *Service) ListTitulos(ctx context.Context, f domain.FiltroTitulos, p pagination.Params) ([]domain.Titulo, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermFinanceiroRead)
	return s.repo.ListTitulos(ctx, s.pool, f, p)
}

func (s *Service) CriarTitulo(ctx context.Context, t domain.Titulo) (domain.Titulo, error) {
	if t.ValorOriginal <= 0 {
		return domain.Titulo{}, domain.ErrInvalid
	}
	var out domain.Titulo
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateTitulo(ctx, tx, t)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "financeiro.titulo.criado", "fin_titulo", out.ID.String(), nil, map[string]any{"tipo": out.Tipo, "valor": out.ValorOriginal})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "financeiro.titulo.criado", "fin_titulo", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "tipo": out.Tipo})
	})
	return out, err
}

func (s *Service) BaixarTitulo(ctx context.Context, b domain.Baixa) (domain.Baixa, error) {
	if b.Valor <= 0 {
		return domain.Baixa{}, domain.ErrInvalid
	}
	var out domain.Baixa
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tit, err := s.repo.GetTituloForUpdate(ctx, tx, b.TituloID)
		if err != nil {
			return err
		}
		if err := auth.ExigirEscopo(ctx, auth.PermFinanceiroPagar, auth.InEntidade(tit.EntidadeID)); err != nil {
			return err
		}
		if tit.Status == "liquidado" || tit.Status == "cancelado" {
			return domain.ErrConflict
		}
		novoPago := math.Round((tit.ValorPago+b.Valor)*100) / 100
		if novoPago > tit.ValorOriginal {
			return domain.ErrInvalid
		}
		conta, err := s.repo.GetContaBancariaForUpdate(ctx, tx, b.ContaBancariaID)
		if err != nil {
			return err
		}
		// O dinheiro sai (ou entra) no caixa da própria entidade do título.
		if conta.EntidadeID != tit.EntidadeID {
			return fmt.Errorf("%w: a conta bancária é de outra entidade", domain.ErrInvalid)
		}
		if !conta.Ativo {
			return fmt.Errorf("%w: conta bancária inativa", domain.ErrInvalid)
		}
		var novoSaldo float64
		if tit.Tipo == "pagar" {
			// Efeito real de entidades.regime (B5, Lei 4.320/64 arts. 60-64):
			// administração direta e autarquia/fundação exigem número de empenho
			// prévio antes do pagamento; empresas estatais e organizações privadas
			// operam em regime societário sem empenho obrigatório.
			regime, err := s.repo.LookupEntidadeRegime(ctx, tx, tit.EntidadeID)
			if err != nil {
				return err
			}
			if (regime == "administracao_direta" || regime == "autarquia_fundacao") && strings.TrimSpace(tit.NumeroEmpenho) == "" {
				return fmt.Errorf("%w: entidade sob regime %s exige número de empenho prévio para pagamento", domain.ErrInvalid, regime)
			}
			if conta.SaldoAtual < b.Valor {
				return domain.ErrInvalid
			}
			novoSaldo = math.Round((conta.SaldoAtual-b.Valor)*100) / 100
		} else {
			novoSaldo = math.Round((conta.SaldoAtual+b.Valor)*100) / 100
		}
		if err := s.repo.UpdateSaldoConta(ctx, tx, conta.ID, novoSaldo); err != nil {
			return err
		}
		novoStatus := "parcial"
		if novoPago == tit.ValorOriginal {
			novoStatus = "liquidado"
		}
		out, err = s.repo.CreateBaixa(ctx, tx, b, novoPago, novoStatus)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "financeiro.titulo.baixado", "fin_baixa", out.ID.String(), nil, map[string]any{"valor": out.Valor, "status": novoStatus})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "financeiro.titulo.baixado", "fin_baixa", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "titulo_id": tit.ID.String(), "status": novoStatus})
	})
	return out, err
}

func (s *Service) ListLancamentos(ctx context.Context, f domain.FiltroLancamentos, p pagination.Params) ([]domain.Lancamento, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermFinanceiroRead)
	return s.repo.ListLancamentos(ctx, s.pool, f, p)
}

func (s *Service) RegistrarLancamento(ctx context.Context, l domain.Lancamento) (domain.Lancamento, error) {
	if len(l.Itens) < 2 {
		return domain.Lancamento{}, domain.ErrInvalid
	}
	var sumDeb, sumCred float64
	for _, it := range l.Itens {
		if it.Valor <= 0 {
			return domain.Lancamento{}, domain.ErrInvalid
		}
		switch it.Tipo {
		case "debito":
			sumDeb += it.Valor
		case "credito":
			sumCred += it.Valor
		default:
			return domain.Lancamento{}, domain.ErrInvalid
		}
	}
	sumDeb = math.Round(sumDeb*100) / 100
	sumCred = math.Round(sumCred*100) / 100
	if sumDeb <= 0 || sumDeb != sumCred {
		return domain.Lancamento{}, domain.ErrInvalid
	}
	l.ValorTotal = sumDeb
	var out domain.Lancamento
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		for _, it := range l.Itens {
			aceita, err := s.repo.ContaAceitaLancamento(ctx, tx, it.ContaID)
			if err != nil {
				return err
			}
			if !aceita {
				return domain.ErrInvalid
			}
		}
		var err error
		out, err = s.repo.CreateLancamento(ctx, tx, l)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "financeiro.lancamento.registrado", "fin_lancamento", out.ID.String(), nil, map[string]any{"valor": out.ValorTotal}))
	})
	return out, err
}

type comprasMedicaoEvent struct {
	MedicaoID          string  `json:"medicao_id"`
	OrdemID            string  `json:"ordem_id"`
	FornecedorPessoaID string  `json:"fornecedor_pessoa_id"`
	ValorMedido        float64 `json:"valor_medido"`
	NotaFiscal         string  `json:"nota_fiscal"`
}

// HandleComprasMedicaoEvent consome compras.medicao.aprovada e gera
// automaticamente e de forma idempotente o título a pagar correspondente.
func (s *Service) HandleComprasMedicaoEvent(ctx context.Context, ev events.Event) error {
	var p comprasMedicaoEvent
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return nil
	}
	medID, err1 := uuid.Parse(p.MedicaoID)
	ordID, err2 := uuid.Parse(p.OrdemID)
	fornID, err3 := uuid.Parse(p.FornecedorPessoaID)
	if err1 != nil || err2 != nil || err3 != nil || p.ValorMedido <= 0 {
		return nil
	}
	entID, err := s.repo.LookupOrdemEntidade(ctx, s.pool, ordID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil // ordem inexistente: evento órfão, descartado
	}
	if err != nil {
		return err // falha do banco: devolve à fila para nova tentativa
	}
	hoje := time.Now().UTC().Format("2006-01-02")
	venc := time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")
	_, err = s.CriarTitulo(ctx, domain.Titulo{
		EntidadeID:          entID,
		PessoaID:            &fornID,
		Origem:              "compras",
		Tipo:                "pagar",
		NumeroDocumento:     p.NotaFiscal,
		Descricao:           "Medição de ordem de fornecimento (Compras)",
		ValorOriginal:       p.ValorMedido,
		DataEmissao:         hoje,
		DataVencimento:      venc,
		ReferenciaExternaID: &medID,
	})
	if errors.Is(err, domain.ErrConflict) {
		return nil
	}
	return err
}

type folhaFechadaEvent struct {
	CompetenciaID     string  `json:"competencia_id"`
	EntidadeID        string  `json:"entidade_id"`
	Ano               int     `json:"ano"`
	Mes               int     `json:"mes"`
	Tipo              string  `json:"tipo"`
	TotalLiquido      float64 `json:"total_liquido"`
	TotalFGTS         float64 `json:"total_fgts"`
	TotalPrevRGPS     float64 `json:"total_prev_rgps"`
	TotalPrevRPPS     float64 `json:"total_prev_rpps"`
	TotalIRRF         float64 `json:"total_irrf"`
	TotalINSSPatronal float64 `json:"total_inss_patronal"`
	TotalRPPSPatronal float64 `json:"total_rpps_patronal"`
}

// HandleFolhaFechadaEvent consome folha.competencia.fechada e gera, de forma
// idempotente (referência = competência, uma por origem), os títulos a
// pagar da folha: líquido dos servidores, recolhimentos retidos (RGPS/RPPS,
// IRRF), FGTS e encargos patronais (INSS CPP/RAT/Terceiros e RPPS patronal).
// Sem "pessoa" fictícia: o credor fica nulo e a descrição diz a quem se paga.
func (s *Service) HandleFolhaFechadaEvent(ctx context.Context, ev events.Event) error {
	var p folhaFechadaEvent
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return nil
	}
	compID, err1 := uuid.Parse(p.CompetenciaID)
	entID, err2 := uuid.Parse(p.EntidadeID)
	if err1 != nil || err2 != nil {
		return nil
	}
	hoje := fuso.Hoje(time.Now())
	emissao := hoje.Format("2006-01-02")
	// Recolhimentos (DCTFWeb, FGTS Digital): dia 20 do mês seguinte à competência.
	mes := p.Mes
	if mes > 12 {
		mes = 12
	}
	recolhe := time.Date(p.Ano, time.Month(mes)+1, 20, 0, 0, 0, 0, hoje.Location())
	// INSS sobre o 13º (parcela final): DCTFWeb anual, vence em 20/12 do
	// próprio ano (Lei 8.212/1991, art. 30, I, b). IRRF e FGTS do 13º seguem a
	// regra do mês seguinte. O calendário não antecipa para dia útil: confira.
	recolheINSS := recolhe
	if p.Tipo == "decimo_terceiro" && p.Mes >= 12 {
		recolheINSS = time.Date(p.Ano, time.December, 20, 0, 0, 0, 0, hoje.Location())
	}
	if recolhe.Before(hoje) {
		recolhe = hoje
	}
	if recolheINSS.Before(hoje) {
		recolheINSS = hoje
	}
	ref := fmt.Sprintf("%02d/%04d", p.Mes, p.Ano)
	if p.Tipo == "decimo_terceiro" {
		ref = "13S-" + ref // não confunde com a folha mensal do mesmo mês
	}
	titulos := []struct {
		origem, doc, desc, venc string
		valor                   float64
	}{
		{"folha_liquido", "FOLHA-" + ref, "Folha de pagamento " + ref + " (" + p.Tipo + ") — líquido dos servidores", hoje.AddDate(0, 0, 5).Format("2006-01-02"), p.TotalLiquido},
		{"folha_prev_rgps", "INSS-" + ref, "Contribuição previdenciária retida (RGPS/INSS) " + ref + " — Receita Federal (DCTFWeb)", recolheINSS.Format("2006-01-02"), p.TotalPrevRGPS},
		{"folha_prev_rpps", "RPPS-" + ref, "Contribuição previdenciária retida (RPPS) " + ref + " — unidade gestora do RPPS", recolhe.Format("2006-01-02"), p.TotalPrevRPPS},
		{"folha_irrf", "IRRF-" + ref, "IRRF retido na folha " + ref + " — Receita Federal", recolhe.Format("2006-01-02"), p.TotalIRRF},
		{"folha_fgts", "FGTS-" + ref, "FGTS mensal " + ref + " — FGTS Digital", recolhe.Format("2006-01-02"), p.TotalFGTS},
		{"folha_inss_patronal", "INSS-PAT-" + ref, "INSS patronal (CPP/RAT/Terceiros) " + ref + " — Receita Federal (DCTFWeb)", recolheINSS.Format("2006-01-02"), p.TotalINSSPatronal},
		{"folha_rpps_patronal", "RPPS-PAT-" + ref, "Contribuição patronal RPPS " + ref + " — unidade gestora do RPPS", recolhe.Format("2006-01-02"), p.TotalRPPSPatronal},
	}
	for _, t := range titulos {
		if t.valor <= 0 {
			continue
		}
		_, err := s.CriarTitulo(ctx, domain.Titulo{
			EntidadeID:          entID,
			Tipo:                "pagar",
			Origem:              t.origem,
			NumeroDocumento:     t.doc,
			Descricao:           t.desc,
			ValorOriginal:       t.valor,
			DataEmissao:         emissao,
			DataVencimento:      t.venc,
			ReferenciaExternaID: &compID,
		})
		if err != nil && !errors.Is(err, domain.ErrConflict) {
			return err
		}
	}
	return nil
}
