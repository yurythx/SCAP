package application

import (
	"context"
	"errors"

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
	if v.AnoFabricacao == 0 {
		v.AnoFabricacao = 2020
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

func (s *Service) CreateMotorista(ctx context.Context, m domain.Motorista) (domain.Motorista, error) {
	var out domain.Motorista
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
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
		var err error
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
