package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/oficina/domain"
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
	case errors.Is(err, domain.ErrInvalid):
		return apperrors.Validation(err.Error())
	default:
		return err
	}
}

func (s *Service) ListOS(ctx context.Context, f domain.FiltroOS, p pagination.Params) ([]domain.OrdemServico, int64, error) {
	return s.repo.ListOS(ctx, s.pool, f, p)
}

func (s *Service) AbrirOS(ctx context.Context, os domain.OrdemServico) (domain.OrdemServico, error) {
	if os.Tipo == "" {
		os.Tipo = "corretiva"
	}
	var out domain.OrdemServico
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		sit, err := s.repo.SituacaoVeiculo(ctx, tx, os.VeiculoID)
		if err != nil {
			return err
		}
		if sit == "baixado" {
			return fmt.Errorf("%w: veículo baixado não recebe ordem de serviço", domain.ErrInvalid)
		}
		out, err = s.repo.CreateOS(ctx, tx, os)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "oficina.os.aberta", "oficina_os", out.ID.String(), nil, map[string]any{"numero": out.Numero, "tipo": out.Tipo})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "oficina.os.aberta", "oficina_os", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "veiculo_id": out.VeiculoID.String()})
	})
	return out, err
}

func (s *Service) AdicionarItemOS(ctx context.Context, it domain.OSItem) (domain.OSItem, error) {
	var out domain.OSItem
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		os, err := s.repo.GetOSForUpdate(ctx, tx, it.OSID)
		if err != nil {
			return err
		}
		if os.Status == "concluida" || os.Status == "cancelada" {
			return domain.ErrConflict
		}
		if it.Tipo == "peca" && it.AlmoxItemID != nil {
			custo, err := s.repo.LookupAlmoxCustoMedio(ctx, tx, *it.AlmoxItemID)
			if err != nil {
				return err
			}
			// Valor unitário da peça do almoxarifado segue o custo médio vigente.
			if custo > 0 {
				it.ValorUnitario = custo
			}
		}
		out, err = s.repo.AddOSItem(ctx, tx, it)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "oficina.os.item_adicionado", "oficina_os_item", out.ID.String(), nil, map[string]any{"tipo": out.Tipo, "qtd": out.Quantidade})); err != nil {
			return err
		}
		if out.Tipo == "peca" && out.AlmoxItemID != nil {
			return s.outbox.Write(ctx, tx, "oficina.os.peca_aplicada", "oficina_os_item", out.ID.String(), uuid.Nil, map[string]any{
				"os_id":         out.OSID.String(),
				"almox_item_id": out.AlmoxItemID.String(),
				"quantidade":    out.Quantidade,
			})
		}
		return nil
	})
	return out, err
}

func (s *Service) ConcluirOS(ctx context.Context, id uuid.UUID) (domain.OrdemServico, error) {
	var out domain.OrdemServico
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.ConcluirOS(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "oficina.os.concluida", "oficina_os", out.ID.String(), nil, map[string]any{"custo_pecas": out.CustoPecas, "custo_mao_obra": out.CustoMaoObra})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "oficina.os.concluida", "oficina_os", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String()})
	})
	return out, err
}

func (s *Service) ListPneus(ctx context.Context, f domain.FiltroPneus, p pagination.Params) ([]domain.Pneu, int64, error) {
	return s.repo.ListPneus(ctx, s.pool, f, p)
}

func (s *Service) CadastrarPneu(ctx context.Context, p domain.Pneu) (domain.Pneu, error) {
	if p.Situacao == "" {
		if p.VeiculoID != nil {
			p.Situacao = "montado"
		} else {
			p.Situacao = "estoque"
		}
	}
	var out domain.Pneu
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreatePneu(ctx, tx, p)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "oficina.pneu.cadastrado", "oficina_pneu", out.ID.String(), nil, map[string]any{"numero_fogo": out.NumeroFogo}))
	})
	return out, err
}
