package application

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/frequencia/domain"
	"github.com/yurythx/scap/internal/modules/frequencia/infrastructure"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/fuso"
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

func actorFrom(ctx context.Context) string {
	if id, ok := auth.IdentityFromContext(ctx); ok && id.Username != "" {
		return id.Username
	}
	return "sistema"
}

func (s *Service) ListMarcacoes(ctx context.Context, vinculoID *uuid.UUID) ([]domain.Marcacao, error) {
	return s.repo.ListMarcacoes(ctx, s.pool, vinculoID)
}

func (s *Service) RegistrarMarcacao(ctx context.Context, m domain.Marcacao) (domain.Marcacao, error) {
	if m.Origem == "" {
		m.Origem = "web"
	}
	now := time.Now().UTC()
	if m.Origem == "web" {
		// Portaria 671: registro via web usa sempre o relógio do servidor.
		m.DataHora = now
	} else if m.DataHora.Before(now.AddDate(-1, 0, 0)) || m.DataHora.After(now.Add(24*time.Hour)) {
		return domain.Marcacao{}, domain.ErrInvalid
	}
	// Competência no fuso da instalação (marcação 23h do dia 31 é do mês corrente).
	comp := m.DataHora.In(fuso.Local()).Format("2006-01")
	var out domain.Marcacao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		hom, err := s.repo.CompetenciaHomologada(ctx, tx, m.VinculoID, comp)
		if err != nil {
			return err
		}
		if hom {
			return domain.ErrConflict
		}
		out, err = s.repo.CreateMarcacao(ctx, tx, m)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frequencia.marcacao.registrada", "frequencia_marcacao", out.ID.String(), nil, map[string]any{"tipo": out.Tipo, "origem": out.Origem})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "frequencia.marcacao.registrada", "frequencia_marcacao", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "tipo": out.Tipo})
	})
	return out, err
}

func (s *Service) ListAbonos(ctx context.Context, vinculoID *uuid.UUID) ([]domain.Abono, error) {
	return s.repo.ListAbonos(ctx, s.pool, vinculoID)
}

func (s *Service) SolicitarAbono(ctx context.Context, a domain.Abono) (domain.Abono, error) {
	if len(a.DataReferencia) < 7 {
		return domain.Abono{}, domain.ErrInvalid
	}
	comp := a.DataReferencia[:7]
	var out domain.Abono
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		hom, err := s.repo.CompetenciaHomologada(ctx, tx, a.VinculoID, comp)
		if err != nil {
			return err
		}
		if hom {
			return domain.ErrConflict
		}
		out, err = s.repo.CreateAbono(ctx, tx, a)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frequencia.abono.solicitado", "frequencia_abono", out.ID.String(), nil, map[string]any{"minutos": out.MinutosAbonados})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "frequencia.abono.solicitado", "frequencia_abono", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String()})
	})
	return out, err
}

func (s *Service) DecidirAbono(ctx context.Context, id uuid.UUID, status, obs string) (domain.Abono, error) {
	var out domain.Abono
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.DecidirAbono(ctx, tx, id, status, obs)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frequencia.abono.decidido", "frequencia_abono", out.ID.String(), nil, map[string]any{"status": out.Status})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "frequencia.abono.decidido", "frequencia_abono", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "status": out.Status})
	})
	return out, err
}

func (s *Service) ListEspelhos(ctx context.Context, vinculoID *uuid.UUID) ([]domain.Espelho, error) {
	return s.repo.ListEspelhos(ctx, s.pool, vinculoID)
}

func calcularHorasMarcacoes(marcs []domain.Marcacao) float64 {
	var total time.Duration
	var inicio *time.Time
	for _, m := range marcs {
		switch m.Tipo {
		case "entrada", "retorno_intervalo":
			t := m.DataHora
			inicio = &t
		case "saida_intervalo", "saida":
			if inicio != nil && m.DataHora.After(*inicio) {
				total += m.DataHora.Sub(*inicio)
				inicio = nil
			}
		}
	}
	return math.Round((total.Hours())*100) / 100
}

// apurar calcula horas trabalhadas (marcações + abonos aprovados) e o
// saldo extra/falta contra as horas previstas da competência.
func (s *Service) apurar(ctx context.Context, tx pgx.Tx, e domain.Espelho) (domain.Espelho, error) {
	marcs, err := s.repo.ListMarcacoesCompetencia(ctx, tx, e.VinculoID, e.Competencia)
	if err != nil {
		return e, err
	}
	abonoMin, err := s.repo.SumAbonosAprovadosMinutos(ctx, tx, e.VinculoID, e.Competencia)
	if err != nil {
		return e, err
	}
	trabalhadas := math.Round((calcularHorasMarcacoes(marcs)+float64(abonoMin)/60.0)*100) / 100
	e.HorasTrabalhadas = trabalhadas
	e.HorasExtras, e.HorasFalta = 0, 0
	if e.HorasPrevistas > 0 {
		diff := math.Round((trabalhadas-e.HorasPrevistas)*100) / 100
		if diff > 0 {
			e.HorasExtras = diff
		} else {
			e.HorasFalta = math.Abs(diff)
		}
	}
	return e, nil
}

func (s *Service) AbrirEspelho(ctx context.Context, e domain.Espelho) (domain.Espelho, error) {
	if err := domain.ValidarCompetencia(e.Competencia); err != nil {
		return domain.Espelho{}, err
	}
	if e.HorasPrevistas < 0 || e.HorasPrevistas > 744 {
		return domain.Espelho{}, domain.ErrInvalid
	}
	var out domain.Espelho
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		if e, err = s.apurar(ctx, tx, e); err != nil {
			return err
		}
		out, err = s.repo.CreateEspelho(ctx, tx, e)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frequencia.espelho.aberto", "frequencia_espelho", out.ID.String(), nil, map[string]any{"competencia": out.Competencia}))
	})
	return out, err
}

func (s *Service) HomologarEspelho(ctx context.Context, id uuid.UUID) (domain.Espelho, error) {
	var out domain.Espelho
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		// Recalcula antes de homologar: marcações/abonos aprovados depois da
		// abertura do espelho entram na apuração (2ª auditoria, B7).
		atual, err := s.repo.GetEspelhoForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if atual.Status != "aberto" {
			return domain.ErrConflict
		}
		atual, err = s.apurar(ctx, tx, atual)
		if err != nil {
			return err
		}
		if err := s.repo.AtualizarHorasEspelho(ctx, tx, atual); err != nil {
			return err
		}
		out, err = s.repo.HomologarEspelho(ctx, tx, id, actorFrom(ctx))
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frequencia.espelho.homologado", "frequencia_espelho", out.ID.String(), nil, map[string]any{"competencia": out.Competencia})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "frequencia.espelho.homologado", "frequencia_espelho", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "competencia": out.Competencia})
	})
	return out, err
}
