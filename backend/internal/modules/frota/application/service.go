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
	"github.com/yurythx/scap/internal/modules/frota/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/fuso"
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

func (s *Service) ListVeiculos(ctx context.Context, f domain.FiltroVeiculos, p pagination.Params) ([]domain.Veiculo, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermFrotaRead)
	return s.repo.ListVeiculos(ctx, s.pool, f, p)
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

func (s *Service) ListMotoristas(ctx context.Context, texto string, p pagination.Params) ([]domain.Motorista, int64, error) {
	return s.repo.ListMotoristas(ctx, s.pool, texto, p)
}

// categoriasCNH interpreta a categoria da CNH (CTB art. 143): "A" habilita
// motocicleta; B < C < D < E é cumulativo para veículos de 4+ rodas; "ACC"
// (ciclomotor) não habilita motocicleta nem nada mais. Letras desconhecidas
// tornam a categoria inválida (2ª auditoria, C3: antes "ACC" contava como C).
func categoriasCNH(categoria string) (moto bool, nivel int, ok bool) {
	cat := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(categoria), " ", ""))
	cat = strings.ReplaceAll(cat, "ACC", "")
	for _, r := range cat {
		switch r {
		case 'A':
			moto = true
		case 'B', 'C', 'D', 'E':
			if n := int(r-'B') + 1; n > nivel {
				nivel = n
			}
		case '/', ',', '-':
		default:
			return false, 0, false
		}
	}
	return moto, nivel, true
}

func cnhCompativel(tipoVeiculo, categoria string) bool {
	moto, nivel, ok := categoriasCNH(categoria)
	if !ok {
		return false
	}
	switch tipoVeiculo {
	case "caminhao", "maquina_pesada":
		return nivel >= 2 // C
	case "onibus":
		return nivel >= 3 // D
	case "moto":
		return moto
	default:
		return nivel >= 1 // B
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

func (s *Service) ListAbastecimentos(ctx context.Context, f domain.FiltroRegistros, p pagination.Params) ([]domain.Abastecimento, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermFrotaRead)
	return s.repo.ListAbastecimentos(ctx, s.pool, f, p)
}

// veiculoParaRegistro carrega o veículo travado e exige frota:manage na
// entidade dele (ADR 013). Pela RLS, veículo de outro cliente não existe.
func (s *Service) veiculoParaRegistro(ctx context.Context, tx pgx.Tx, id uuid.UUID) (domain.Veiculo, error) {
	v, err := s.repo.GetVeiculoForUpdate(ctx, tx, id)
	if err != nil {
		return v, err
	}
	return v, auth.ExigirEscopo(ctx, auth.PermFrotaManage, auth.InEntidade(v.EntidadeID))
}

// motoristaApto exige quem dirige ativo, com a CNH válida no dia (no fuso
// da instituição) e da categoria do veículo (CTB art. 143).
func (s *Service) motoristaApto(ctx context.Context, tx pgx.Tx, id uuid.UUID, veic domain.Veiculo, quando time.Time) error {
	mot, err := s.repo.GetMotorista(ctx, tx, id)
	if err != nil {
		return err
	}
	if !mot.Ativo {
		return fmt.Errorf("%w: motorista inativo", domain.ErrInvalid)
	}
	if mot.CNHValidade < quando.In(fuso.Local()).Format(time.DateOnly) {
		return fmt.Errorf("%w: CNH vencida na data", domain.ErrInvalid)
	}
	if !cnhCompativel(veic.Tipo, mot.CNHCategoria) {
		return fmt.Errorf("%w: categoria da CNH incompatível com o veículo", domain.ErrInvalid)
	}
	return nil
}

func (s *Service) RegistrarAbastecimento(ctx context.Context, a domain.Abastecimento) (domain.Abastecimento, error) {
	var out domain.Abastecimento
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		veic, err := s.veiculoParaRegistro(ctx, tx, a.VeiculoID)
		if err != nil {
			return err
		}
		if veic.Situacao == "baixado" {
			return fmt.Errorf("%w: veículo baixado", domain.ErrInvalid)
		}
		if a.MedidorLeitura < veic.MedidorAtual {
			return domain.ErrInvalid
		}
		if a.MotoristaID != nil {
			if err := s.motoristaApto(ctx, tx, *a.MotoristaID, veic, a.DataHora); err != nil {
				return err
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

func (s *Service) ListMultas(ctx context.Context, f domain.FiltroRegistros, p pagination.Params) ([]domain.Multa, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermFrotaRead)
	return s.repo.ListMultas(ctx, s.pool, f, p)
}

// RegistrarMulta aceita veículo baixado (a notificação chega depois) e não
// exige CNH válida do condutor — a infração pode ser justamente essa.
func (s *Service) RegistrarMulta(ctx context.Context, m domain.Multa) (domain.Multa, error) {
	if m.Status == "" {
		m.Status = "aberta"
	}
	if m.Valor <= 0 || m.Pontos < 0 || strings.TrimSpace(m.Descricao) == "" {
		return domain.Multa{}, domain.ErrInvalid
	}
	var out domain.Multa
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := s.veiculoParaRegistro(ctx, tx, m.VeiculoID); err != nil {
			return err
		}
		if m.MotoristaID != nil {
			if _, err := s.repo.GetMotorista(ctx, tx, *m.MotoristaID); err != nil {
				return err
			}
		}
		var err error
		out, err = s.repo.CreateMulta(ctx, tx, m)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frota.multa.registrada", "frota_multa", out.ID.String(), nil, map[string]any{"valor": out.Valor, "pontos": out.Pontos}))
	})
	return out, err
}

func (s *Service) ListTaxas(ctx context.Context, f domain.FiltroRegistros, p pagination.Params) ([]domain.Taxa, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermFrotaRead)
	return s.repo.ListTaxas(ctx, s.pool, f, p)
}

func (s *Service) RegistrarTaxa(ctx context.Context, t domain.Taxa) (domain.Taxa, error) {
	if t.Status == "" {
		t.Status = "aberta"
	}
	if t.Valor < 0 || t.Exercicio < 1990 || t.Exercicio > 2100 {
		return domain.Taxa{}, domain.ErrInvalid
	}
	var out domain.Taxa
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := s.veiculoParaRegistro(ctx, tx, t.VeiculoID); err != nil {
			return err
		}
		var err error
		out, err = s.repo.CreateTaxa(ctx, tx, t)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frota.taxa.registrada", "frota_taxa", out.ID.String(), nil, map[string]any{"tipo": out.Tipo, "exercicio": out.Exercicio, "valor": out.Valor}))
	})
	return out, err
}

func (s *Service) ListDiarios(ctx context.Context, f domain.FiltroRegistros, p pagination.Params) ([]domain.DiarioBordo, int64, error) {
	f.Escopo = auth.EscopoDoContexto(ctx, auth.PermFrotaRead)
	return s.repo.ListDiarios(ctx, s.pool, f, p)
}

// RegistrarDiario exige o veículo em uso (não baixado), o medidor inicial a
// partir do atual e, com motorista, CNH válida e compatível na saída.
func (s *Service) RegistrarDiario(ctx context.Context, d domain.DiarioBordo) (domain.DiarioBordo, error) {
	if d.MedidorInicial < 0 || (d.MedidorFinal != nil && *d.MedidorFinal < d.MedidorInicial) {
		return domain.DiarioBordo{}, domain.ErrInvalid
	}
	if d.ChegadaEm != nil && d.ChegadaEm.Before(d.SaidaEm) {
		return domain.DiarioBordo{}, domain.ErrInvalid
	}
	var out domain.DiarioBordo
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		veic, err := s.veiculoParaRegistro(ctx, tx, d.VeiculoID)
		if err != nil {
			return err
		}
		if veic.Situacao == "baixado" {
			return fmt.Errorf("%w: veículo baixado", domain.ErrInvalid)
		}
		if d.MedidorInicial < veic.MedidorAtual {
			return fmt.Errorf("%w: medidor inicial abaixo do atual do veículo", domain.ErrInvalid)
		}
		if d.MotoristaID != nil {
			if err := s.motoristaApto(ctx, tx, *d.MotoristaID, veic, d.SaidaEm); err != nil {
				return err
			}
		}
		out, err = s.repo.CreateDiario(ctx, tx, d)
		if err != nil {
			return err
		}
		return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "frota.diario.registrado", "frota_diario", out.ID.String(), nil, map[string]any{"veiculo_id": out.VeiculoID.String(), "medidor_inicial": out.MedidorInicial}))
	})
	return out, err
}
