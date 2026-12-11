package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/events"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/almoxarifado/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/database"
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
	case errors.Is(err, domain.ErrSaldoInsuficiente), errors.Is(err, domain.ErrInvalid):
		return apperrors.Validation(err.Error())
	default:
		return err
	}
}

func (s *Service) ListItens(ctx context.Context, f domain.FiltroItens, p pagination.Params) ([]domain.Item, int64, error) {
	return s.repo.ListItens(ctx, s.pool, f, p)
}

// prepararItem aplica os padrões e as regras do cadastro: EPI exige CA
// (NR-6) e os dados fiscais precisam estar no formato oficial.
func prepararItem(it *domain.Item) error {
	if it.UnidadeMedida == "" {
		it.UnidadeMedida = "UN"
	}
	if it.Categoria == "" {
		it.Categoria = "consumo"
	}
	if it.Categoria == "epi" {
		it.EhEPI = true
	}
	if it.EhEPI && strings.TrimSpace(it.CANumero) == "" {
		return domain.ErrInvalid
	}
	return domain.NormalizarDadosFiscais(it)
}

func (s *Service) CreateItem(ctx context.Context, it domain.Item) (domain.Item, error) {
	if err := prepararItem(&it); err != nil {
		return domain.Item{}, err
	}
	var out domain.Item
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateItem(ctx, tx, it)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "almoxarifado.item.criado", "almox_item", out.ID.String(), nil, map[string]any{"codigo": out.Codigo, "eh_epi": out.EhEPI}))
	})
	return out, err
}

// UpdateItem altera o cadastro do item. Saldo e custo médio não mudam aqui:
// só por movimentação.
func (s *Service) UpdateItem(ctx context.Context, id uuid.UUID, it domain.Item) (domain.Item, error) {
	if err := prepararItem(&it); err != nil {
		return domain.Item{}, err
	}
	var out domain.Item
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		antes, err := s.repo.GetItemForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		it.ID = id
		out, err = s.repo.UpdateItem(ctx, tx, it)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "almoxarifado.item.alterado", "almox_item", out.ID.String(),
			map[string]any{"codigo": antes.Codigo, "eh_epi": antes.EhEPI, "ca_numero": antes.CANumero, "ativo": antes.Ativo},
			map[string]any{"codigo": out.Codigo, "eh_epi": out.EhEPI, "ca_numero": out.CANumero, "ativo": out.Ativo}))
	})
	return out, err
}

func (s *Service) ListMovimentacoes(ctx context.Context, f domain.FiltroMovimentacoes, p pagination.Params) ([]domain.Movimentacao, int64, error) {
	return s.repo.ListMovimentacoes(ctx, s.pool, f, p)
}

func (s *Service) RegistrarMovimentacao(ctx context.Context, m domain.Movimentacao) (domain.Movimentacao, error) {
	var out domain.Movimentacao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		it, err := s.repo.GetItemForUpdate(ctx, tx, m.ItemID)
		if err != nil {
			return err
		}
		var novoSaldo float64
		novoCusto := it.CustoMedio
		switch m.Tipo {
		case "entrada", "ajuste_entrada":
			// Item inativo não recebe estoque novo; o saldo remanescente
			// ainda pode sair (consumo, ajuste, baixa).
			if !it.Ativo {
				return fmt.Errorf("%w: item inativo não recebe entrada", domain.ErrInvalid)
			}
			novoSaldo = it.SaldoAtual + m.Quantidade
			if novoSaldo > 0 && m.ValorUnitario > 0 {
				novoCusto = ((it.SaldoAtual * it.CustoMedio) + (m.Quantidade * m.ValorUnitario)) / novoSaldo
			}
		case "saida", "ajuste_saida", "baixa_oficina":
			if it.SaldoAtual < m.Quantidade {
				return domain.ErrSaldoInsuficiente
			}
			novoSaldo = it.SaldoAtual - m.Quantidade
			// Saídas são sempre valoradas pelo custo médio ponderado vigente.
			m.ValorUnitario = it.CustoMedio
		default:
			return domain.ErrInvalid
		}
		if err := s.repo.UpdateSaldoCusto(ctx, tx, it.ID, novoSaldo, novoCusto); err != nil {
			return err
		}
		out, err = s.repo.CreateMovimentacao(ctx, tx, m)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "almoxarifado.movimentacao.registrada", "almox_movimentacao", out.ID.String(), nil, map[string]any{"tipo": out.Tipo, "qtd": out.Quantidade})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "almoxarifado.movimentacao.registrada", "almox_movimentacao", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "item_id": out.ItemID.String(), "tipo": out.Tipo})
	})
	return out, err
}

func (s *Service) ListEPIEntregas(ctx context.Context, f domain.FiltroEPIEntregas, p pagination.Params) ([]domain.EPIEntrega, int64, error) {
	return s.repo.ListEPIEntregas(ctx, s.pool, f, p)
}

func (s *Service) EntregarEPI(ctx context.Context, e domain.EPIEntrega) (domain.EPIEntrega, error) {
	if e.Quantidade <= 0 {
		e.Quantidade = 1
	}
	var out domain.EPIEntrega
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		it, err := s.repo.GetItemForUpdate(ctx, tx, e.ItemID)
		if err != nil {
			return err
		}
		if !it.EhEPI {
			return domain.ErrInvalid
		}
		if it.SaldoAtual < e.Quantidade {
			return domain.ErrSaldoInsuficiente
		}
		// NR-6: o CA e a validade vêm SEMPRE do cadastro do item (2ª auditoria,
		// B8). Valor divergente enviado pelo cliente é recusado — não se pode
		// "renovar" um CA vencido digitando outra data na entrega.
		caItem := strings.TrimSpace(it.CANumero)
		if caItem == "" {
			return fmt.Errorf("%w: item EPI sem CA cadastrado", domain.ErrInvalid)
		}
		if informado := strings.TrimSpace(e.CANumero); informado != "" && informado != caItem {
			return fmt.Errorf("%w: CA informado difere do CA cadastrado no item", domain.ErrInvalid)
		}
		if it.CAValidade == nil || strings.TrimSpace(*it.CAValidade) == "" {
			return fmt.Errorf("%w: item EPI sem validade do CA cadastrada", domain.ErrInvalid)
		}
		if e.CAValidade != nil && strings.TrimSpace(*e.CAValidade) != "" && strings.TrimSpace(*e.CAValidade) != strings.TrimSpace(*it.CAValidade) {
			return fmt.Errorf("%w: validade do CA informada difere do cadastro do item", domain.ErrInvalid)
		}
		e.CANumero = caItem
		e.CAValidade = it.CAValidade
		valDate, err1 := time.Parse("2006-01-02", *e.CAValidade)
		entDate, err2 := time.Parse("2006-01-02", e.DataEntrega)
		if err1 != nil || err2 != nil || valDate.Before(entDate) {
			return fmt.Errorf("%w: CA vencido na data da entrega", domain.ErrInvalid)
		}
		if err := s.repo.UpdateSaldoCusto(ctx, tx, it.ID, it.SaldoAtual-e.Quantidade, it.CustoMedio); err != nil {
			return err
		}
		if _, err := s.repo.CreateMovimentacao(ctx, tx, domain.Movimentacao{
			ItemID: it.ID, Tipo: "saida", Quantidade: e.Quantidade, ValorUnitario: it.CustoMedio,
			DocumentoRef: "EPI-" + e.CANumero, Observacao: "Entrega de EPI",
		}); err != nil {
			return err
		}
		out, err = s.repo.CreateEPIEntrega(ctx, tx, e)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "almoxarifado.epi.entregue", "almox_epi_entrega", out.ID.String(), nil, map[string]any{"ca": out.CANumero, "qtd": out.Quantidade})); err != nil {
			return err
		}
		// Publica evento no outbox para o SESMT consumir sem acoplamento direto (ADR 099).
		return s.outbox.Write(ctx, tx, "almoxarifado.epi.entregue", "almox_epi_entrega", out.ID.String(), uuid.Nil, map[string]any{
			"entrega_id":    out.ID.String(),
			"item_id":       out.ItemID.String(),
			"pessoa_id":     out.PessoaID.String(),
			"descricao_epi": it.Descricao,
			"ca_numero":     out.CANumero,
			"ca_validade":   out.CAValidade,
			"data_entrega":  out.DataEntrega,
			"quantidade":    out.Quantidade,
		})
	})
	return out, err
}

type oficinaPecaEvent struct {
	OSID        string  `json:"os_id"`
	AlmoxItemID string  `json:"almox_item_id"`
	Quantidade  float64 `json:"quantidade"`
}

// HandleOficinaPecaEvent consome eventos oficina.os.peca_aplicada publicados
// pelo plug-in oficina e executa a baixa automática no estoque (ADR 099).
func (s *Service) HandleOficinaPecaEvent(ctx context.Context, ev events.Event) error {
	var p oficinaPecaEvent
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return nil
	}
	itemID, err := uuid.Parse(p.AlmoxItemID)
	if err != nil || p.Quantidade <= 0 {
		return nil
	}
	docRef := "OS"
	if len(p.OSID) >= 8 {
		docRef = "OS-" + p.OSID[:8]
	}
	_, err = s.RegistrarMovimentacao(ctx, domain.Movimentacao{
		ItemID:       itemID,
		Tipo:         "baixa_oficina",
		Quantidade:   p.Quantidade,
		DocumentoRef: docRef,
		Observacao:   "Baixa automática de peça aplicada na oficina",
	})
	if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrSaldoInsuficiente) {
		_ = audit.NewWriter(s.pool).Record(ctx, audit.Meta(ctx, "almoxarifado.oficina.baixa_divergente", "almox_item", itemID.String(), nil, map[string]any{
			"os_id":      p.OSID,
			"quantidade": p.Quantidade,
			"motivo":     err.Error(),
		}))
		return nil
	}
	return err
}
