package application

import (
	"context"
	"encoding/json"
	"errors"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/events"
	"github.com/yurythx/scap/internal/modules/sesmt/domain"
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
	case errors.Is(err, domain.ErrInvalid):
		return apperrors.Validation(err.Error())
	default:
		return err
	}
}

func (s *Service) ListASOs(ctx context.Context, vinculoID *uuid.UUID) ([]domain.ASO, error) {
	return s.repo.ListASOs(ctx, s.pool, vinculoID)
}

func (s *Service) RegistrarASO(ctx context.Context, a domain.ASO) (domain.ASO, error) {
	var out domain.ASO
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateASO(ctx, tx, a)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "sesmt.aso.registrado", "sesmt_aso", out.ID.String(), nil, map[string]any{"tipo": out.Tipo, "resultado": out.Resultado})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "sesmt.aso.registrado", "sesmt_aso", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "tipo": out.Tipo, "resultado": out.Resultado})
	})
	return out, err
}

func (s *Service) ListCATs(ctx context.Context, vinculoID *uuid.UUID) ([]domain.CAT, error) {
	return s.repo.ListCATs(ctx, s.pool, vinculoID)
}

func (s *Service) RegistrarCAT(ctx context.Context, c domain.CAT) (domain.CAT, error) {
	var out domain.CAT
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateCAT(ctx, tx, c)
		if err != nil {
			return err
		}
		if err := audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "sesmt.cat.registrada", "sesmt_cat", out.ID.String(), nil, map[string]any{"tipo": out.Tipo})); err != nil {
			return err
		}
		return s.outbox.Write(ctx, tx, "sesmt.cat.registrada", "sesmt_cat", out.ID.String(), uuid.Nil, map[string]any{"id": out.ID.String(), "tipo": out.Tipo})
	})
	return out, err
}

func (s *Service) ListRiscos(ctx context.Context) ([]domain.AmbienteRisco, error) {
	return s.repo.ListRiscos(ctx, s.pool)
}

func (s *Service) RegistrarRisco(ctx context.Context, ar domain.AmbienteRisco) (domain.AmbienteRisco, error) {
	var out domain.AmbienteRisco
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateRisco(ctx, tx, ar)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "sesmt.risco.registrado", "sesmt_risco", out.ID.String(), nil, map[string]any{"codigo": out.AgenteCodigo}))
	})
	return out, err
}

func (s *Service) ListEPIEntregas(ctx context.Context, vinculoID *uuid.UUID) ([]domain.EPIEntrega, error) {
	return s.repo.ListEPIEntregas(ctx, s.pool, vinculoID)
}

func (s *Service) RegistrarEPIEntrega(ctx context.Context, e domain.EPIEntrega) (domain.EPIEntrega, error) {
	if e.Quantidade <= 0 {
		e.Quantidade = 1
	}
	var out domain.EPIEntrega
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateEPIEntrega(ctx, tx, e)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "sesmt.epi.entregue", "sesmt_epi_entrega", out.ID.String(), nil, map[string]any{"ca": out.CANumero, "qtd": out.Quantidade}))
	})
	return out, err
}

func (s *Service) ListTreinamentos(ctx context.Context, vinculoID *uuid.UUID) ([]domain.Treinamento, error) {
	return s.repo.ListTreinamentos(ctx, s.pool, vinculoID)
}

func (s *Service) RegistrarTreinamento(ctx context.Context, t domain.Treinamento) (domain.Treinamento, error) {
	if t.NRCodigo == "" || t.Titulo == "" || t.CargaHoraria <= 0 || t.DataRealizacao == "" {
		return domain.Treinamento{}, domain.ErrInvalid
	}
	var out domain.Treinamento
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = s.repo.CreateTreinamento(ctx, tx, t)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "sesmt.treinamento.registrado", "sesmt_treinamento", out.ID.String(), nil, map[string]any{"nr": out.NRCodigo, "carga_horaria": out.CargaHoraria}))
	})
	return out, err
}

type almoxEPIEvent struct {
	EntregaID    string  `json:"entrega_id"`
	PessoaID     string  `json:"pessoa_id"`
	DescricaoEPI string  `json:"descricao_epi"`
	CANumero     string  `json:"ca_numero"`
	CAValidade   *string `json:"ca_validade"`
	DataEntrega  string  `json:"data_entrega"`
	Quantidade   float64 `json:"quantidade"`
}

// HandleAlmoxarifadoEPIEvent consome eventos almoxarifado.epi.entregue e espelha
// automaticamente a entrega no prontuário ocupacional do SESMT (ADR 099).
func (s *Service) HandleAlmoxarifadoEPIEvent(ctx context.Context, ev events.Event) error {
	var p almoxEPIEvent
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return nil
	}
	refID, err := uuid.Parse(p.EntregaID)
	if err != nil {
		return nil
	}
	pessoaID, err := uuid.Parse(p.PessoaID)
	if err != nil {
		return nil
	}
	existe, err := s.repo.ExistsEPIByReferencia(ctx, s.pool, refID)
	if err != nil || existe {
		return err
	}
	vinculoID, err := s.repo.FindVinculoAtivoByPessoa(ctx, s.pool, pessoaID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	qtd := int(math.Round(p.Quantidade))
	if qtd <= 0 {
		qtd = 1
	}
	desc := p.DescricaoEPI
	if desc == "" {
		desc = "EPI CA " + p.CANumero
	}
	_, err = s.RegistrarEPIEntrega(ctx, domain.EPIEntrega{
		VinculoID:                vinculoID,
		CANumero:                 p.CANumero,
		DescricaoEPI:             desc,
		Quantidade:               qtd,
		DataEntrega:              p.DataEntrega,
		ValidadeCA:               p.CAValidade,
		ReferenciaAlmoxarifadoID: &refID,
	})
	return err
}
