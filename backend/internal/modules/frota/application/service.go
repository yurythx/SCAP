package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/frota/domain"
	"github.com/yurythx/scap/internal/modules/frota/infrastructure"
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

func (s *Service) ListVeiculos(ctx context.Context) ([]domain.Veiculo, error) {
	return s.repo.ListVeiculos(ctx, s.pool)
}

func (s *Service) CreateVeiculo(ctx context.Context, v domain.Veiculo) (domain.Veiculo, error) {
	if v.Tipo == "" {
		v.Tipo = "leve"
	}
	if v.MedidorTipo == "" {
		if v.Tipo == "maquina_pesada" {
			v.MedidorTipo = "horimetro"
		} else {
			v.MedidorTipo = "hodometro"
		}
	}
	if v.AnoFabricacao < 1950 || v.AnoFabricacao > time.Now().Year()+1 {
		return domain.Veiculo{}, domain.ErrInvalid
	}
	var out domain.Veiculo
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateVeiculo(ctx, tx, v)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frota.veiculo.criado", "frota_veiculo", out.ID.String(), nil, map[string]any{"codigo": out.CodigoFrota, "tipo": out.Tipo}))
	})
	return out, err
}

func (s *Service) ListMotoristas(ctx context.Context) ([]domain.Motorista, error) {
	return s.repo.ListMotoristas(ctx, s.pool)
}

func cnhCompativel(tipoVeiculo, categoria string) bool {
	cat := strings.ToUpper(strings.TrimSpace(categoria))
	switch tipoVeiculo {
	case "caminhao", "maquina_pesada":
		return strings.ContainsAny(cat, "CDE")
	case "onibus":
		return strings.ContainsAny(cat, "DE")
	case "moto":
		return strings.Contains(cat, "A")
	default:
		return strings.ContainsAny(cat, "BCDE")
	}
}

func (s *Service) CreateMotorista(ctx context.Context, m domain.Motorista) (domain.Motorista, error) {
	val, err := time.Parse("2006-01-02", m.CNHValidade)
	if err != nil || val.Before(time.Now().Truncate(24*time.Hour)) {
		return domain.Motorista{}, domain.ErrInvalid
	}
	var out domain.Motorista
	err = database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateMotorista(ctx, tx, m)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frota.motorista.criado", "frota_motorista", out.ID.String(), nil, map[string]any{"categoria": out.CNHCategoria}))
	})
	return out, err
}

func (s *Service) ListAbastecimentos(ctx context.Context, veiculoID *uuid.UUID) ([]domain.Abastecimento, error) {
	return s.repo.ListAbastecimentos(ctx, s.pool, veiculoID)
}

func (s *Service) RegistrarAbastecimento(ctx context.Context, a domain.Abastecimento) (domain.Abastecimento, error) {
	var out domain.Abastecimento
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		veic, err := s.repo.GetVeiculoForUpdate(ctx, tx, a.VeiculoID)
		if err != nil {
			return err
		}
		if a.MedidorLeitura < veic.MedidorAtual {
			return domain.ErrInvalid
		}
		if a.MotoristaID != nil {
			mot, err := s.repo.GetMotorista(ctx, tx, *a.MotoristaID)
			if err != nil {
				return err
			}
			val, verr := time.Parse("2006-01-02", mot.CNHValidade)
			if verr != nil || val.Before(a.DataHora.Truncate(24*time.Hour)) || !cnhCompativel(veic.Tipo, mot.CNHCategoria) {
				return domain.ErrInvalid
			}
		}
		out, err = s.repo.CreateAbastecimento(ctx, tx, a)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frota.abastecimento.registrado", "frota_abastecimento", out.ID.String(), nil, map[string]any{"litros": out.Litros, "valor": out.ValorTotal})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "frota.abastecimento.registrado", "frota_abastecimento", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "veiculo_id": out.VeiculoID.String()})
	})
	return out, err
}
