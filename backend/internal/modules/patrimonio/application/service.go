package application

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/patrimonio/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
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

func (s *Service) ListBens(ctx context.Context, f domain.FiltroBens, p pagination.Params) ([]domain.Bem, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermPatrimonioRead)
	return s.repo.ListBens(ctx, s.pool, f, p)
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
		if err := s.unidadeValida(ctx, tx, b.UnidadeID, b.EntidadeID); err != nil {
			return err
		}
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

func (s *Service) ListMovimentacoes(ctx context.Context, f domain.FiltroMovimentacoes, p pagination.Params) ([]domain.Movimentacao, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermPatrimonioRead)
	return s.repo.ListMovimentacoes(ctx, s.pool, f, p)
}

// unidadeValida exige que a unidade (quando informada) seja da entidade.
func (s *Service) unidadeValida(ctx context.Context, db database.DBTX, unidade *uuid.UUID, entidade uuid.UUID) error {
	if unidade == nil {
		return nil
	}
	ok, err := s.repo.UnidadeDaEntidade(ctx, db, *unidade, entidade)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: a unidade não pertence à entidade do bem", domain.ErrInvalid)
	}
	return nil
}

func (s *Service) RegistrarMovimentacao(ctx context.Context, m domain.Movimentacao) (domain.Movimentacao, error) {
	if _, err := time.Parse(time.DateOnly, m.DataMovimento); err != nil {
		return domain.Movimentacao{}, fmt.Errorf("%w: data_movimento inválida (AAAA-MM-DD)", domain.ErrInvalid)
	}
	var out domain.Movimentacao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		bem, err := s.repo.GetBem(ctx, tx, m.BemID, true)
		if err != nil {
			return err
		}
		if err := auth.ExigirEscopo(ctx, auth.PermPatrimonioManage, auth.InEntidade(bem.EntidadeID, bem.UnidadeID)); err != nil {
			return err
		}
		if bem.Situacao == "baixado" {
			return domain.ErrConflict
		}
		if m.DataMovimento < bem.DataAquisicao {
			return fmt.Errorf("%w: movimentação anterior à aquisição do bem", domain.ErrInvalid)
		}
		switch m.Tipo {
		case "transferencia":
			if m.UnidadeDestinoID == nil && m.ResponsavelDestinoID == nil {
				return fmt.Errorf("%w: transferência exige unidade ou responsável de destino", domain.ErrInvalid)
			}
			if err := s.unidadeValida(ctx, tx, m.UnidadeDestinoID, bem.EntidadeID); err != nil {
				return err
			}
			// Quem transfere precisa de gestão também no destino.
			if err := auth.ExigirEscopo(ctx, auth.PermPatrimonioManage, auth.InEntidade(bem.EntidadeID, m.UnidadeDestinoID)); err != nil {
				return err
			}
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
