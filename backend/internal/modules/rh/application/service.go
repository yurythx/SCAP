package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/rh/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/fuso"
	"github.com/yurythx/scap/internal/platform/outbox"
)

// PortariaEmitter emite ato oficial via plataforma de documentos (0.6) na mesma transação.
type PortariaEmitter interface {
	EmitirPortariaAfastamento(ctx context.Context, db database.DBTX, vinculo domain.Vinculo, servidorNome string, afastamento domain.Afastamento) error
}

type Service struct {
	pool      *pgxpool.Pool
	repo      domain.Repository
	outbox    *outbox.Writer
	portarias PortariaEmitter
}

func NewService(pool *pgxpool.Pool, repo domain.Repository, ob *outbox.Writer) *Service {
	return &Service{pool: pool, repo: repo, outbox: ob}
}

func (s *Service) ComPortarias(p PortariaEmitter) { s.portarias = p }

func MapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrNaoEncontrado):
		return apperrors.NotFound(err.Error())
	case errors.Is(err, domain.ErrConflito):
		return apperrors.Conflict(err.Error())
	case errors.Is(err, domain.ErrInvalido):
		return apperrors.Validation(strings.TrimPrefix(err.Error(), domain.ErrInvalido.Error()+": "))
	default:
		return err
	}
}

func (s *Service) registrar(ctx context.Context, tx pgx.Tx, evento, recurso string, id uuid.UUID, antes, depois any) error {
	if s.outbox != nil {
		if err := s.outbox.Write(ctx, tx, evento, recurso, id.String(), uuid.Nil, map[string]string{"id": id.String()}); err != nil {
			return err
		}
	}
	return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, evento, recurso, id.String(), antes, depois))
}

func (s *Service) ListCargos(ctx context.Context) ([]domain.Cargo, error) {
	return s.repo.ListCargos(ctx, s.pool)
}

func (s *Service) CreateCargo(ctx context.Context, c domain.Cargo) (domain.Cargo, error) {
	if err := domain.ValidarCargo(&c); err != nil {
		return domain.Cargo{}, err
	}
	var out domain.Cargo
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateCargo(ctx, tx, c)
		if err != nil {
			return err
		}
		return s.registrar(ctx, tx, "rh.cargo.created", "rh_cargo", out.ID, nil, out)
	})
	return out, err
}

// ListVinculos lista os vínculos que a identidade pode ler (rh:read no
// escopo da entidade/unidade do vínculo), paginado no banco.
func (s *Service) ListVinculos(ctx context.Context, f domain.FiltroVinculos, p pagination.Params) ([]domain.Vinculo, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermRHRead)
	return s.repo.ListVinculos(ctx, s.pool, f, p)
}

func (s *Service) GetVinculo(ctx context.Context, id uuid.UUID) (domain.Vinculo, error) {
	return s.repo.GetVinculo(ctx, s.pool, id)
}

func (s *Service) CreateVinculo(ctx context.Context, v domain.Vinculo) (domain.Vinculo, error) {
	if err := domain.ValidarVinculo(&v); err != nil {
		return domain.Vinculo{}, err
	}
	var out domain.Vinculo
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateVinculo(ctx, tx, v)
		if err != nil {
			return err
		}
		return s.registrar(ctx, tx, "rh.vinculo.created", "rh_vinculo", out.ID, nil, out)
	})
	return out, err
}

// ListAfastamentos lista os afastamentos de vínculos no escopo de rh:read.
func (s *Service) ListAfastamentos(ctx context.Context, f domain.FiltroAfastamentos, p pagination.Params) ([]domain.Afastamento, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermRHRead)
	return s.repo.ListAfastamentos(ctx, s.pool, f, p)
}

// exigirEscopoServidor decide o escopo de operações por servidor (pessoa),
// como dependentes: basta um vínculo da pessoa no escopo da permissão. Pessoa
// sem vínculo só é acessível com a permissão em escopo global.
func (s *Service) exigirEscopoServidor(ctx context.Context, db database.DBTX, perm auth.Permission, pessoaID uuid.UUID) error {
	id, ok := auth.IdentityFromContext(ctx)
	if !ok || auth.CanGlobal(id, perm) {
		return nil
	}
	vincs, err := s.repo.ListVinculosDaPessoa(ctx, db, pessoaID)
	if err != nil {
		return err
	}
	for _, v := range vincs {
		if auth.Can(id, perm, auth.InEntidade(v.EntidadeID, v.UnidadeID)) {
			return nil
		}
	}
	return apperrors.Forbidden("sem permissão sobre este servidor")
}

func (s *Service) SolicitarAfastamento(ctx context.Context, a domain.Afastamento) (domain.Afastamento, error) {
	if err := domain.ValidarAfastamento(&a); err != nil {
		return domain.Afastamento{}, err
	}
	var out domain.Afastamento
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		vinc, err := s.repo.GetVinculo(ctx, tx, a.VinculoID)
		if err != nil {
			return err
		}
		if err := auth.ExigirEscopo(ctx, auth.PermRHManage, auth.InEntidade(vinc.EntidadeID, vinc.UnidadeID)); err != nil {
			return err
		}
		if vinc.Situacao == domain.SituacaoDesligado {
			return fmt.Errorf("%w: vínculo desligado não pode solicitar afastamento", domain.ErrInvalido)
		}
		sobreposto, err := s.repo.HasAfastamentoSobreposto(ctx, tx, a.VinculoID, a.Inicio, a.Fim)
		if err != nil {
			return err
		}
		if sobreposto {
			return fmt.Errorf("%w: já existe afastamento solicitado ou aprovado sobreposto neste período", domain.ErrConflito)
		}
		out, err = s.repo.CreateAfastamento(ctx, tx, a)
		if err != nil {
			return err
		}
		return s.registrar(ctx, tx, "rh.afastamento.solicitado", "rh_afastamento", out.ID, nil, out)
	})
	return out, err
}

func (s *Service) DecidirAfastamento(ctx context.Context, id uuid.UUID, status, obs string) (domain.Afastamento, error) {
	if status != domain.AfastamentoAprovado && status != domain.AfastamentoRecusado && status != domain.AfastamentoCancelado {
		return domain.Afastamento{}, fmt.Errorf("%w: status de decisão inválido", domain.ErrInvalido)
	}
	var out domain.Afastamento
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		atual, err := s.repo.GetAfastamento(ctx, tx, id)
		if err != nil {
			return err
		}
		vincAtual, err := s.repo.GetVinculo(ctx, tx, atual.VinculoID)
		if err != nil {
			return err
		}
		if err := auth.ExigirEscopo(ctx, auth.PermRHManage, auth.InEntidade(vincAtual.EntidadeID, vincAtual.UnidadeID)); err != nil {
			return err
		}
		out, err = s.repo.DecidirAfastamento(ctx, tx, id, status, strings.TrimSpace(obs))
		if err != nil {
			return err
		}
		if status == domain.AfastamentoAprovado {
			// A situação só muda imediatamente se o período já está em curso
			// (fuso da instalação). Afastamento futuro é aplicado na data de
			// início e devolvido a 'ativo' no fim pelo worker rh_afastamentos_sync.
			if domain.PeriodoEmCurso(out.Inicio, out.Fim, fuso.Hoje(time.Now())) {
				novaSit := domain.SituacaoAfastado
				if out.Tipo == "ferias" {
					novaSit = domain.SituacaoFerias
				}
				if err := s.repo.UpdateVinculoSituacao(ctx, tx, out.VinculoID, novaSit); err != nil {
					return err
				}
			}
			if s.portarias != nil {
				nome, err := s.repo.GetPessoaNome(ctx, tx, vincAtual.PessoaID)
				if err != nil {
					return err
				}
				if err := s.portarias.EmitirPortariaAfastamento(ctx, tx, vincAtual, nome, out); err != nil {
					return err
				}
			}
		}
		return s.registrar(ctx, tx, "rh.afastamento.decidido", "rh_afastamento", out.ID, nil, out)
	})
	return out, err
}

// ListDependentes lista os dependentes do servidor (pessoa).
func (s *Service) ListDependentes(ctx context.Context, servidorPessoaID uuid.UUID) ([]domain.Dependente, error) {
	if err := s.exigirEscopoServidor(ctx, s.pool, auth.PermRHRead, servidorPessoaID); err != nil {
		return nil, err
	}
	return s.repo.ListDependentes(ctx, s.pool, servidorPessoaID)
}

// CreateDependente cadastra um dependente do servidor para o IRRF. Parentesco
// com limite de idade exige a data de nascimento do dependente no cadastro.
func (s *Service) CreateDependente(ctx context.Context, d domain.Dependente) (domain.Dependente, error) {
	var out domain.Dependente
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := s.exigirEscopoServidor(ctx, tx, auth.PermRHManage, d.ServidorPessoaID); err != nil {
			return err
		}
		nasc, err := s.repo.GetPessoaNascimento(ctx, tx, d.DependentePessoaID)
		if err != nil {
			return err
		}
		if err := domain.ValidarDependente(&d, nasc); err != nil {
			return err
		}
		out, err = s.repo.CreateDependente(ctx, tx, d)
		if err != nil {
			return err
		}
		return s.registrar(ctx, tx, "rh.dependente.created", "rh_dependente", out.ID, nil, out)
	})
	return out, err
}

// EncerrarDependente fecha a vigência do dependente (a partir do mês
// seguinte a fim ele deixa de ser deduzido). O histórico não é apagado.
func (s *Service) EncerrarDependente(ctx context.Context, id uuid.UUID, fim string) (domain.Dependente, error) {
	var out domain.Dependente
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		antes, err := s.repo.GetDependente(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.exigirEscopoServidor(ctx, tx, auth.PermRHManage, antes.ServidorPessoaID); err != nil {
			return err
		}
		f, err1 := time.Parse(time.DateOnly, fim)
		ini, _ := time.Parse(time.DateOnly, antes.Inicio)
		if err1 != nil || f.Before(ini) {
			return fmt.Errorf("%w: fim inválido ou anterior ao início", domain.ErrInvalido)
		}
		out, err = s.repo.EncerrarDependente(ctx, tx, id, fim)
		if err != nil {
			return err
		}
		return s.registrar(ctx, tx, "rh.dependente.encerrado", "rh_dependente", out.ID, antes, out)
	})
	return out, err
}

// SincronizarSituacaoAfastamentos aplica a situação 'ferias'/'afastado' para
// afastamentos aprovados em curso na data de referência e devolve a 'ativo'
// vínculos cujo afastamento já terminou (sem tocar vínculos desligados).
func (s *Service) SincronizarSituacaoAfastamentos(ctx context.Context, hoje time.Time) (int, error) {
	var total int
	dataRef := hoje.Format(time.DateOnly)
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		total, err = s.repo.SincronizarSituacaoAfastamentos(ctx, tx, dataRef)
		if err != nil {
			return err
		}
		if total > 0 {
			return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "rh.afastamentos.sincronizados", "rh_vinculo", dataRef, nil, map[string]any{"data": dataRef, "atualizados": total}))
		}
		return nil
	})
	return total, err
}

// RunSincronizacaoDiaria executa a sincronização de afastamentos na partida
// e periodicamente no intervalo configurado até o contexto ser cancelado.
func (s *Service) RunSincronizacaoDiaria(ctx context.Context, intervalo time.Duration) error {
	_, _ = s.SincronizarSituacaoAfastamentos(ctx, fuso.Hoje(time.Now()))
	tk := time.NewTicker(intervalo)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
			_, _ = s.SincronizarSituacaoAfastamentos(ctx, fuso.Hoje(time.Now()))
		}
	}
}
