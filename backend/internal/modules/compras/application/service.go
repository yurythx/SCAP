package application

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/compras/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/fluxo"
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

// FluxoEngine é o recorte de platform/fluxo usado por Compras para abrir e
// avançar alçadas de aprovação por valor na mesma transação da requisição.
type FluxoEngine interface {
	Iniciar(ctx context.Context, db database.DBTX, req fluxo.IniciarPedido) (fluxo.Instancia, error)
	Decidir(ctx context.Context, db database.DBTX, instanciaID, atorID uuid.UUID, decisao, justificativa string) (fluxo.Instancia, error)
}

type Service struct {
	pool   *pgxpool.Pool
	repo   domain.Repository
	outbox *outbox.Writer
	fluxo  FluxoEngine
}

func NewService(pool *pgxpool.Pool, repo domain.Repository, ob *outbox.Writer) *Service {
	return &Service{pool: pool, repo: repo, outbox: ob}
}

// WithFluxo conecta o motor genérico de fluxo/alçadas (platform/fluxo).
func (s *Service) WithFluxo(f FluxoEngine) *Service {
	s.fluxo = f
	return s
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

func (s *Service) ListRequisicoes(ctx context.Context, f domain.FiltroRequisicoes, p pagination.Params) ([]domain.Requisicao, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermComprasRead)
	return s.repo.ListRequisicoes(ctx, s.pool, f, p)
}

// escopoRequisicao exige permission na entidade/unidade da requisição (ADR 013).
func escopoRequisicao(ctx context.Context, permission auth.Permission, req domain.Requisicao) error {
	return auth.ExigirEscopo(ctx, permission, auth.InEntidade(req.EntidadeID, req.UnidadeID))
}

// escopoOrdem exige permission na entidade/unidade da requisição da ordem.
func (s *Service) escopoOrdem(ctx context.Context, tx pgx.Tx, permission auth.Permission, ordemID uuid.UUID) error {
	ent, un, err := s.repo.AlvoDaOrdem(ctx, tx, ordemID)
	if err != nil {
		return err
	}
	return auth.ExigirEscopo(ctx, permission, auth.InEntidade(ent, un))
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
		if s.fluxo != nil {
			val := out.ValorEstimado
			inst, err := s.fluxo.Iniciar(ctx, tx, fluxo.IniciarPedido{
				Tipo:          domain.TipoFluxoRequisicao,
				ReferenciaID:  out.ID.String(),
				SolicitanteID: out.SolicitanteID,
				UnidadeID:     out.UnidadeID,
				Valor:         &val,
			})
			if err == nil {
				if err := s.repo.VincularFluxoRequisicao(ctx, tx, out.ID, inst.ID); err != nil {
					return err
				}
				out.FluxoInstanciaID = &inst.ID
			} else if !errors.Is(err, fluxo.ErrNaoEncontrado) && !errors.Is(err, fluxo.ErrInvalido) {
				return err
			}
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "compras.requisicao.criada", "compras_requisicao", out.ID.String(), nil, map[string]any{"perfil": out.PerfilContratacao, "valor": out.ValorEstimado})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "compras.requisicao.criada", "compras_requisicao", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "perfil": out.PerfilContratacao})
	})
	return out, err
}

func (s *Service) DecidirRequisicao(ctx context.Context, id uuid.UUID, status string, justificativa ...string) (domain.Requisicao, error) {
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
		if err := escopoRequisicao(ctx, auth.PermComprasAprovar, atual); err != nil {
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
		// Alçada por valor via platform/fluxo (quando há definição ativa).
		if atual.FluxoInstanciaID != nil && s.fluxo != nil && (status == "aprovada" || status == "recusada") {
			dec := fluxo.DecisaoAprovado
			just := ""
			if len(justificativa) > 0 {
				just = strings.TrimSpace(justificativa[0])
			}
			if status == "recusada" {
				dec = fluxo.DecisaoRecusado
				if just == "" {
					just = "Recusada em Compras"
				}
			}
			inst, err := s.fluxo.Decidir(ctx, tx, *atual.FluxoInstanciaID, ator, dec, just)
			if err != nil {
				switch {
				case errors.Is(err, fluxo.ErrNaoAutorizado):
					return domain.ErrForbidden
				case errors.Is(err, fluxo.ErrEncerrado):
					return domain.ErrConflict
				default:
					return err
				}
			}
			if inst.Status == fluxo.StatusEmAndamento {
				out = atual
				return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "compras.requisicao.etapa_aprovada", "compras_requisicao", out.ID.String(), nil, map[string]any{"etapa_atual": inst.EtapaAtual}))
			}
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

func (s *Service) ListCotacoes(ctx context.Context, f domain.FiltroCompras, p pagination.Params) ([]domain.Cotacao, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermComprasRead)
	return s.repo.ListCotacoes(ctx, s.pool, f, p)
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
		if err := escopoRequisicao(ctx, auth.PermComprasManage, req); err != nil {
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

func (s *Service) ListOrdens(ctx context.Context, f domain.FiltroCompras, p pagination.Params) ([]domain.OrdemFornecimento, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermComprasRead)
	return s.repo.ListOrdens(ctx, s.pool, f, p)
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
		if err := escopoRequisicao(ctx, auth.PermComprasManage, req); err != nil {
			return err
		}
		if req.Status != "aprovada" {
			return domain.ErrConflict
		}
		// Efeito real de perfil_contratacao (B5): regimes públicos acima do
		// limite de dispensa (art. 75, II da Lei 14.133) exigem pesquisa de
		// preços com no mínimo 3 cotações registradas.
		if (req.PerfilContratacao == "lei_14133" || req.PerfilContratacao == "lei_13303") && req.ValorEstimado > domain.LimiteDispensaPesquisa {
			n, err := s.repo.CountCotacoes(ctx, tx, req.ID)
			if err != nil {
				return err
			}
			if n < 3 {
				return fmt.Errorf("%w: perfil %s acima de R$ %.2f exige pesquisa com no mínimo 3 cotações", domain.ErrInvalid, req.PerfilContratacao, domain.LimiteDispensaPesquisa)
			}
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

func (s *Service) ListMedicoes(ctx context.Context, f domain.FiltroCompras, p pagination.Params) ([]domain.Medicao, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermComprasRead)
	return s.repo.ListMedicoes(ctx, s.pool, f, p)
}

func (s *Service) RegistrarMedicao(ctx context.Context, m domain.Medicao) (domain.Medicao, error) {
	if m.ValorMedido <= 0 {
		return domain.Medicao{}, domain.ErrInvalid
	}
	ator := actorIDFrom(ctx)
	if ator == uuid.Nil {
		return domain.Medicao{}, domain.ErrForbidden
	}
	m.RegistradorID = &ator
	var out domain.Medicao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		ord, err := s.repo.GetOrdemForUpdate(ctx, tx, m.OrdemID)
		if err != nil {
			return err
		}
		if err := s.escopoOrdem(ctx, tx, auth.PermComprasManage, ord.ID); err != nil {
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
		out, err = s.repo.CreateMedicao(ctx, tx, m)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "compras.medicao.registrada", "compras_medicao", out.ID.String(), nil, map[string]any{"valor": out.ValorMedido, "nf": out.NotaFiscal, "status": out.Status}))
	})
	return out, err
}

// AtestarMedicao implementa o atesto do fiscal do contrato (art. 117 da
// Lei 14.133/2021): quem registrou a medição não pode atestá-la. Somente
// após o atesto aprovado o saldo da ordem é consumido e o evento
// compras.medicao.aprovada é publicado para o Financeiro gerar o título.
func (s *Service) AtestarMedicao(ctx context.Context, id uuid.UUID, status string) (domain.Medicao, error) {
	if status != "aprovada" && status != "recusada" {
		return domain.Medicao{}, domain.ErrInvalid
	}
	ator := actorIDFrom(ctx)
	if ator == uuid.Nil {
		return domain.Medicao{}, domain.ErrForbidden
	}
	var out domain.Medicao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		med, err := s.repo.GetMedicaoForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.escopoOrdem(ctx, tx, auth.PermComprasAprovar, med.OrdemID); err != nil {
			return err
		}
		if med.Status != "aguardando_atesto" {
			return domain.ErrConflict
		}
		if med.RegistradorID != nil && *med.RegistradorID == ator {
			return domain.ErrForbidden
		}
		var ord domain.OrdemFornecimento
		var novoStatusOrdem string
		var novoAcumulado float64
		if status == "aprovada" {
			ord, err = s.repo.GetOrdemForUpdate(ctx, tx, med.OrdemID)
			if err != nil {
				return err
			}
			if ord.Status == "concluida" || ord.Status == "cancelada" {
				return domain.ErrConflict
			}
			novoAcumulado = math.Round((ord.ValorMedido+med.ValorMedido)*100) / 100
			if novoAcumulado > ord.ValorTotal {
				return domain.ErrInvalid
			}
			novoStatusOrdem = "em_execucao"
			if novoAcumulado == ord.ValorTotal {
				novoStatusOrdem = "concluida"
			}
		}
		out, err = s.repo.AtestarMedicao(ctx, tx, id, status, ator, med.OrdemID, novoStatusOrdem, novoAcumulado)
		if err != nil {
			return err
		}
		acao := "compras.medicao.recusada"
		if status == "aprovada" {
			acao = "compras.medicao.atestada"
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, acao, "compras_medicao", out.ID.String(), nil, map[string]any{"status": out.Status, "valor": out.ValorMedido})); err != nil {
			return err
		}
		if status != "aprovada" {
			return nil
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
