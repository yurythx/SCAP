package application

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
	"github.com/yurythx/scap/internal/modules/patrimonio/infrastructure"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/outbox"
)

type Service struct {
	pool   *pgxpool.Pool
	repo   *infrastructure.Repository
	outbox *outbox.Writer
}

func NewService(pool *pgxpool.Pool, repo *infrastructure.Repository, ob *outbox.Writer) *Service {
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

func (s *Service) ListBens(ctx context.Context) ([]domain.Bem, error) {
	return s.repo.ListBens(ctx, s.pool)
}

func (s *Service) GetBem(ctx context.Context, id uuid.UUID) (domain.Bem, error) {
	return s.repo.GetBem(ctx, s.pool, id, false)
}

func (s *Service) TombarBem(ctx context.Context, b domain.Bem, valorAtualInformado bool) (domain.Bem, error) {
	if b.ValorAquisicao <= 0 || b.ValorAtual < 0 || b.TaxaDepreciacaoAnual < 0 {
		return domain.Bem{}, domain.ErrInvalid
	}
	if b.Categoria == "" {
		b.Categoria = "moveis_equipamentos"
	}
	if b.PadraoContabil == "" {
		b.PadraoContabil = "mcasp"
	}
	if !valorAtualInformado {
		b.ValorAtual = b.ValorAquisicao
	}
	var out domain.Bem
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateBem(ctx, tx, b)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "patrimonio.bem.tombado", "patrimonio_bem", out.ID.String(), nil, map[string]any{"tombamento": out.Tombamento, "padrao": out.PadraoContabil})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "patrimonio.bem.tombado", "patrimonio_bem", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "tombamento": out.Tombamento})
	})
	return out, err
}

func (s *Service) ListMovimentacoes(ctx context.Context, bemID *uuid.UUID) ([]domain.Movimentacao, error) {
	return s.repo.ListMovimentacoes(ctx, s.pool, bemID)
}

func (s *Service) RegistrarMovimentacao(ctx context.Context, m domain.Movimentacao) (domain.Movimentacao, error) {
	var out domain.Movimentacao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		bem, err := s.repo.GetBem(ctx, tx, m.BemID, true)
		if err != nil {
			return err
		}
		if bem.Situacao == "baixado" {
			return domain.ErrConflict
		}
		switch m.Tipo {
		case "transferencia":
			if m.UnidadeDestinoID != nil {
				bem.UnidadeID = m.UnidadeDestinoID
			}
			if m.ResponsavelDestinoID != nil {
				bem.ResponsavelPessoaID = m.ResponsavelDestinoID
			}
		case "depreciacao":
			// Uma quota por bem por mês (2ª auditoria, C2).
			ja, err := s.repo.DepreciacaoNoMes(ctx, tx, bem.ID, m.DataMovimento)
			if err != nil {
				return err
			}
			if ja {
				return fmt.Errorf("%w: bem já possui depreciação lançada neste mês", domain.ErrConflict)
			}
			if m.ValorAjuste == 0 && bem.TaxaDepreciacaoAnual > 0 {
				quota := math.Round((bem.ValorAquisicao*(bem.TaxaDepreciacaoAnual/100.0)/12.0)*100) / 100
				if quota > bem.ValorAtual {
					quota = bem.ValorAtual
				}
				m.ValorAjuste = quota
			}
			if m.ValorAjuste <= 0 || bem.ValorAtual-m.ValorAjuste < 0 {
				return domain.ErrInvalid
			}
			bem.ValorAtual = math.Round((bem.ValorAtual-m.ValorAjuste)*100) / 100
		case "reavaliacao":
			if m.ValorAjuste < 0 {
				return domain.ErrInvalid
			}
			bem.ValorAtual = m.ValorAjuste
		case "baixa":
			m.ValorAjuste = bem.ValorAtual
			bem.Situacao = "baixado"
			bem.ValorAtual = 0
		case "inventario":
			// apenas registra conferência
		default:
			return domain.ErrInvalid
		}
		if err := s.repo.UpdateBemEstado(ctx, tx, bem); err != nil {
			return err
		}
		out, err = s.repo.CreateMovimentacao(ctx, tx, m)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "patrimonio.movimentacao.registrada", "patrimonio_movimentacao", out.ID.String(), nil, map[string]any{"tipo": out.Tipo})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "patrimonio.movimentacao.registrada", "patrimonio_movimentacao", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "bem_id": out.BemID.String(), "tipo": out.Tipo})
	})
	return out, err
}
