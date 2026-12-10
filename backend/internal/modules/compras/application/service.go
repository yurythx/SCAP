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
	"github.com/yurythx/scap/internal/modules/compras/domain"
	"github.com/yurythx/scap/internal/modules/compras/infrastructure"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/numeracao"
	"github.com/yurythx/scap/internal/platform/outbox"
)

func init() {
	numeracao.Registrar(numeracao.Serie{
		Serie:      "compras.ordem",
		Nome:       "Ordens de Fornecimento (Compras)",
		Escopo:     numeracao.EscopoOrgao,
		Formato:    "OF-{seq:5}/{ano}",
		Anual:      true,
		SemUnidade: true,
	})
}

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
	case errors.Is(err, domain.ErrForbidden):
		return apperrors.Forbidden(err.Error())
	case errors.Is(err, domain.ErrInvalid):
		return apperrors.Validation(err.Error())
	default:
		return err
	}
}

func actorIDFrom(ctx context.Context) uuid.UUID {
	if id, ok := auth.IdentityFromContext(ctx); ok {
		return id.UserID
	}
	return uuid.Nil
}

func (s *Service) ListRequisicoes(ctx context.Context) ([]domain.Requisicao, error) {
	return s.repo.ListRequisicoes(ctx, s.pool)
}

func (s *Service) CriarRequisicao(ctx context.Context, req domain.Requisicao) (domain.Requisicao, error) {
	if req.ValorEstimado <= 0 {
		return domain.Requisicao{}, domain.ErrInvalid
	}
	if req.SolicitanteID == uuid.Nil {
		req.SolicitanteID = actorIDFrom(ctx)
	}
	if req.SolicitanteID == uuid.Nil {
		return domain.Requisicao{}, domain.ErrInvalid
	}
	var out domain.Requisicao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateRequisicao(ctx, tx, req)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "compras.requisicao.criada", "compras_requisicao", out.ID.String(), nil, map[string]any{"perfil": out.PerfilContratacao, "valor": out.ValorEstimado})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "compras.requisicao.criada", "compras_requisicao", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "perfil": out.PerfilContratacao})
	})
	return out, err
}

func (s *Service) DecidirRequisicao(ctx context.Context, id uuid.UUID, status string) (domain.Requisicao, error) {
	if status != "aprovada" && status != "recusada" && status != "cancelada" {
		return domain.Requisicao{}, domain.ErrInvalid
	}
	ator := actorIDFrom(ctx)
	var out domain.Requisicao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		atual, err := s.repo.GetRequisicaoForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if atual.Status != "rascunho" && atual.Status != "em_aprovacao" {
			return domain.ErrConflict
		}
		// Segregação de funções: solicitante não pode aprovar a própria
		// requisição (pode cancelar). Sem ator identificado, falha fechado.
		if status == "aprovada" && (ator == uuid.Nil || atual.SolicitanteID == ator) {
			return domain.ErrForbidden
		}
		out, err = s.repo.DecidirRequisicao(ctx, tx, id, status, ator)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "compras.requisicao.decidida", "compras_requisicao", out.ID.String(), nil, map[string]any{"status": out.Status})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "compras.requisicao.decidida", "compras_requisicao", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "status": out.Status})
	})
	return out, err
}

func (s *Service) ListCotacoes(ctx context.Context, reqID *uuid.UUID) ([]domain.Cotacao, error) {
	return s.repo.ListCotacoes(ctx, s.pool, reqID)
}

func (s *Service) RegistrarCotacao(ctx context.Context, c domain.Cotacao) (domain.Cotacao, error) {
	if c.ValorTotal <= 0 || c.PrazoEntregaDias < 0 {
		return domain.Cotacao{}, domain.ErrInvalid
	}
	var out domain.Cotacao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		req, err := s.repo.GetRequisicaoForUpdate(ctx, tx, c.RequisicaoID)
		if err != nil {
			return err
		}
		if req.Status == "recusada" || req.Status == "cancelada" {
			return domain.ErrConflict
		}
		out, err = s.repo.CreateCotacao(ctx, tx, c)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "compras.cotacao.registrada", "compras_cotacao", out.ID.String(), nil, map[string]any{"valor": out.ValorTotal}))
	})
	return out, err
}

func (s *Service) ListOrdens(ctx context.Context) ([]domain.OrdemFornecimento, error) {
	return s.repo.ListOrdens(ctx, s.pool)
}

func (s *Service) EmitirOrdem(ctx context.Context, o domain.OrdemFornecimento) (domain.OrdemFornecimento, error) {
	if o.ValorTotal <= 0 {
		return domain.OrdemFornecimento{}, domain.ErrInvalid
	}
	var out domain.OrdemFornecimento
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		req, err := s.repo.GetRequisicaoForUpdate(ctx, tx, o.RequisicaoID)
		if err != nil {
			return err
		}
		if req.Status != "aprovada" {
			return domain.ErrConflict
		}
		// 2ª auditoria, A3: a ordem nasce da cotação vencedora e não passa
		// do valor aprovado. Fornecedor sem cotação, valor acima da cotação
		// ou soma acima do aprovado são recusados; acréscimo exige nova
		// requisição/aditivo aprovado.
		cotID, valorCot, err := s.repo.CotacaoDoFornecedor(ctx, tx, req.ID, o.FornecedorPessoaID)
		if errors.Is(err, domain.ErrNotFound) {
			return fmt.Errorf("%w: fornecedor sem cotação registrada nesta requisição", domain.ErrInvalid)
		}
		if err != nil {
			return err
		}
		if outra, err := s.repo.OutraVencedora(ctx, tx, req.ID, o.FornecedorPessoaID); err != nil {
			return err
		} else if outra {
			return fmt.Errorf("%w: outra cotação já é a vencedora desta requisição", domain.ErrConflict)
		}
		if o.ValorTotal > valorCot {
			return fmt.Errorf("%w: valor da ordem (%.2f) acima da cotação (%.2f)", domain.ErrInvalid, o.ValorTotal, valorCot)
		}
		soma, err := s.repo.SomaOrdensAtivas(ctx, tx, req.ID)
		if err != nil {
			return err
		}
		if math.Round((soma+o.ValorTotal)*100) > math.Round(req.ValorEstimado*100) {
			return fmt.Errorf("%w: ordens (%.2f) ultrapassam o valor aprovado (%.2f)", domain.ErrInvalid, soma+o.ValorTotal, req.ValorEstimado)
		}
		if err := s.repo.MarcarVencedora(ctx, tx, cotID); err != nil {
			return err
		}
		num, err := numeracao.Proximo(ctx, tx, "compras.ordem", nil, time.Now())
		if err != nil {
			return err
		}
		o.Numero = num
		out, err = s.repo.CreateOrdem(ctx, tx, o)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "compras.ordem.emitida", "compras_ordem", out.ID.String(), nil, map[string]any{"numero": out.Numero, "valor": out.ValorTotal})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "compras.ordem.emitida", "compras_ordem", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "numero": out.Numero, "valor": out.ValorTotal})
	})
	return out, err
}

func (s *Service) ListMedicoes(ctx context.Context, ordemID *uuid.UUID) ([]domain.Medicao, error) {
	return s.repo.ListMedicoes(ctx, s.pool, ordemID)
}

func (s *Service) RegistrarMedicao(ctx context.Context, m domain.Medicao) (domain.Medicao, error) {
	if m.ValorMedido <= 0 {
		return domain.Medicao{}, domain.ErrInvalid
	}
	var out domain.Medicao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		ord, err := s.repo.GetOrdemForUpdate(ctx, tx, m.OrdemID)
		if err != nil {
			return err
		}
		if ord.Status == "concluida" || ord.Status == "cancelada" {
			return domain.ErrConflict
		}
		novoAcumulado := math.Round((ord.ValorMedido+m.ValorMedido)*100) / 100
		if novoAcumulado > ord.ValorTotal {
			return domain.ErrInvalid
		}
		num, err := s.repo.NextNumeroMedicao(ctx, tx, m.OrdemID)
		if err != nil {
			return err
		}
		m.NumeroMedicao = num
		novoStatus := "em_execucao"
		if novoAcumulado == ord.ValorTotal {
			novoStatus = "concluida"
		}
		out, err = s.repo.CreateMedicao(ctx, tx, m, novoStatus, novoAcumulado)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "compras.medicao.registrada", "compras_medicao", out.ID.String(), nil, map[string]any{"valor": out.ValorMedido, "nf": out.NotaFiscal})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "compras.medicao.aprovada", "compras_medicao", out.ID.String(), uuid.Nil, map[string]any{
			"medicao_id":           out.ID.String(),
			"ordem_id":             ord.ID.String(),
			"fornecedor_pessoa_id": ord.FornecedorPessoaID.String(),
			"valor_medido":         out.ValorMedido,
			"nota_fiscal":          out.NotaFiscal,
		})
	})
	return out, err
}
