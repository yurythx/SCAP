package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/modules/iam/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/auth"
)

// ------------------------------------------------------------ chefias (ADR 090)

// Ausencias diz se a pessoa está afastada no dia (férias, licença). O dado
// é da Fase 1 (Pessoas); até lá, ninguém está ausente.
type Ausencias interface {
	Ausente(ctx context.Context, userID uuid.UUID, dia time.Time) (bool, error)
}

type semAusencias struct{}

func (semAusencias) Ausente(context.Context, uuid.UUID, time.Time) (bool, error) { return false, nil }

// WithAusencias liga a consulta de afastamentos à substituição automática.
func (s *Service) WithAusencias(a Ausencias) *Service {
	s.ausencias = a
	return s
}

// fusoDoDia é o fuso em que "hoje" é contado. A configuração por cliente
// (entrega 0.2) o substitui; o Brasil não tem mais horário de verão.
var fusoDoDia = time.FixedZone("BRT", -3*60*60)

// Dia reduz um instante ao dia civil (meia-noite em UTC, como o tipo date
// do banco volta).
func Dia(t time.Time) time.Time {
	y, m, d := t.In(fusoDoDia).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// alvoDaPosicao é a posição da chefia para a permissão (todo nível
// conhecido preenchido, como pede auth.Target).
func (s *Service) alvoDaPosicao(ctx context.Context, tx pgx.Tx, p domain.Posicao) (auth.Target, error) {
	if (p.UnidadeID == nil) == (p.DepartamentoID == nil) {
		return auth.Target{}, apperrors.Validation("informe a unidade ou o departamento da chefia (só um dos dois)")
	}
	if p.DepartamentoID != nil {
		d, err := s.repo.GetDepartamento(ctx, tx, *p.DepartamentoID)
		if err != nil {
			return auth.Target{}, err
		}
		return auth.Target{UnidadeID: &d.UnidadeID, DepartamentoID: &d.ID}, nil
	}
	if _, err := s.repo.GetUnidade(ctx, tx, *p.UnidadeID); err != nil {
		return auth.Target{}, err
	}
	return auth.InUnidade(*p.UnidadeID), nil
}

// ListChefias devolve o histórico de designações da posição.
func (s *Service) ListChefias(ctx context.Context, p domain.Posicao) ([]domain.Chefia, error) {
	if (p.UnidadeID == nil) == (p.DepartamentoID == nil) {
		return nil, apperrors.Validation("informe a unidade ou o departamento (só um dos dois)")
	}
	out, err := s.chefias.ListChefias(ctx, s.pool, p)
	return out, MapError(err)
}

// DesignarChefia grava uma designação de titular ou substituto.
func (s *Service) DesignarChefia(ctx context.Context, in domain.Chefia) (domain.Chefia, error) {
	in.Ato = strings.TrimSpace(in.Ato)
	switch {
	case in.Papel != domain.PapelTitular && in.Papel != domain.PapelSubstituto:
		return domain.Chefia{}, apperrors.Validation("o papel é titular ou substituto")
	case in.Inicio.IsZero():
		return domain.Chefia{}, apperrors.Validation("informe o início da designação")
	case in.Fim != nil && in.Fim.Before(in.Inicio):
		return domain.Chefia{}, apperrors.Validation("o fim vem antes do início")
	}
	if in.Papel == domain.PapelTitular || in.Ordem < 1 {
		in.Ordem = 1
	}
	identity, _ := auth.IdentityFromContext(ctx)
	in.CreatedBy = identity.Username
	var out domain.Chefia
	err := s.tx(ctx, false, func(ctx context.Context, tx pgx.Tx) (audit.Entry, error) {
		t, err := s.alvoDaPosicao(ctx, tx, in.Posicao)
		if err != nil {
			return audit.Entry{}, err
		}
		if err := alcanca(ctx, auth.PermChefiasManage, t); err != nil {
			return audit.Entry{}, err
		}
		u, err := s.repo.GetUser(ctx, tx, in.UserID)
		if err != nil {
			return audit.Entry{}, err
		}
		if !u.Active {
			return audit.Entry{}, apperrors.Validation("a conta da pessoa está desativada")
		}
		if out, err = s.chefias.CreateChefia(ctx, tx, in); err != nil {
			return audit.Entry{}, err
		}
		return audit.Meta(ctx, "iam.chefia.designada", "chefia", out.ID.String(), nil, out), nil
	})
	return out, err
}

// EncerrarChefia põe o último dia numa designação. Só antecipa: uma
// designação já encerrada não se estende (designa-se de novo).
func (s *Service) EncerrarChefia(ctx context.Context, id uuid.UUID, fim time.Time) (domain.Chefia, error) {
	identity, _ := auth.IdentityFromContext(ctx)
	var out domain.Chefia
	err := s.tx(ctx, false, func(ctx context.Context, tx pgx.Tx) (audit.Entry, error) {
		prev, err := s.chefias.GetChefia(ctx, tx, id)
		if err != nil {
			return audit.Entry{}, err
		}
		t, err := s.alvoDaPosicao(ctx, tx, prev.Posicao)
		if err != nil {
			return audit.Entry{}, err
		}
		if err := alcanca(ctx, auth.PermChefiasManage, t); err != nil {
			return audit.Entry{}, err
		}
		switch {
		case fim.Before(prev.Inicio):
			return audit.Entry{}, apperrors.Validation("o fim vem antes do início")
		case prev.Fim != nil && fim.After(*prev.Fim):
			return audit.Entry{}, apperrors.Validation("a designação já termina antes dessa data; para estender, designe de novo")
		}
		if out, err = s.chefias.EncerrarChefia(ctx, tx, id, fim, identity.Username); err != nil {
			return audit.Entry{}, err
		}
		return audit.Meta(ctx, "iam.chefia.encerrada", "chefia", id.String(), prev, out), nil
	})
	return out, err
}

// ExcluirChefia apaga uma designação que ainda não começou. Uma que já
// valeu fica no histórico: encerra-se.
func (s *Service) ExcluirChefia(ctx context.Context, id uuid.UUID) error {
	hoje := Dia(s.agora())
	return s.tx(ctx, false, func(ctx context.Context, tx pgx.Tx) (audit.Entry, error) {
		prev, err := s.chefias.GetChefia(ctx, tx, id)
		if err != nil {
			return audit.Entry{}, err
		}
		t, err := s.alvoDaPosicao(ctx, tx, prev.Posicao)
		if err != nil {
			return audit.Entry{}, err
		}
		if err := alcanca(ctx, auth.PermChefiasManage, t); err != nil {
			return audit.Entry{}, err
		}
		if !prev.Inicio.After(hoje) {
			return audit.Entry{}, apperrors.Conflict("a designação já começou: encerre-a em vez de excluir, para o histórico ficar")
		}
		return audit.Meta(ctx, "iam.chefia.excluida", "chefia", id.String(), prev, nil), s.chefias.DeleteChefia(ctx, tx, id)
	})
}

// emExercicio escolhe, entre as designações vigentes da posição (titular
// primeiro), quem responde no dia: o titular presente ou o primeiro
// substituto presente. A própria pessoa nunca é chefia de si mesma.
func (s *Service) emExercicio(ctx context.Context, vigentes []domain.Chefia, pessoa uuid.UUID, dia time.Time) (domain.Chefia, domain.Chefia, bool, error) {
	var titular domain.Chefia
	for _, c := range vigentes {
		if c.Papel == domain.PapelTitular {
			titular = c
		}
		if c.UserID == pessoa {
			continue
		}
		ausente, err := s.ausencias.Ausente(ctx, c.UserID, dia)
		if err != nil {
			return domain.Chefia{}, domain.Chefia{}, false, err
		}
		if !ausente {
			return titular, c, true, nil
		}
	}
	return titular, domain.Chefia{}, false, nil
}

// pessoaChefia reporta se a pessoa é titular vigente na posição: então a
// chefia dela é a de cima, e não um substituto dela mesma.
func pessoaChefia(vigentes []domain.Chefia, pessoa uuid.UUID) bool {
	for _, c := range vigentes {
		if c.Papel == domain.PapelTitular && c.UserID == pessoa {
			return true
		}
	}
	return false
}

// ChefiaImediata resolve a chefia imediata da pessoa no dia (ADR 090): a
// do departamento da lotação principal, ou a da unidade; quando a pessoa
// é a titular, ou ninguém está em exercício ali, sobe para a unidade de
// cima.
func (s *Service) ChefiaImediata(ctx context.Context, pessoa uuid.UUID, dia time.Time) (domain.ChefiaImediata, error) {
	lot, ok, err := s.chefias.LotacaoPrincipal(ctx, s.pool, pessoa)
	if err != nil {
		return domain.ChefiaImediata{}, err
	}
	if !ok {
		return domain.ChefiaImediata{}, apperrors.Validation("a pessoa não tem lotação principal numa unidade")
	}
	pos := domain.Posicao{DepartamentoID: lot.DepartamentoID}
	if pos.DepartamentoID == nil {
		pos.UnidadeID = lot.UnidadeID
	}
	// A hierarquia não tem ciclo (SaveUnidade recusa); o limite protege de
	// um dado corrompido.
	for range 64 {
		vigentes, err := s.chefias.ChefiasVigentes(ctx, s.pool, pos, dia)
		if err != nil {
			return domain.ChefiaImediata{}, err
		}
		if !pessoaChefia(vigentes, pessoa) {
			titular, quem, achou, err := s.emExercicio(ctx, vigentes, pessoa, dia)
			if err != nil {
				return domain.ChefiaImediata{}, err
			}
			if achou {
				return domain.ChefiaImediata{Posicao: pos, Titular: titular, EmExercicio: quem,
					Substituicao: quem.ID != titular.ID}, nil
			}
		}
		var acima *uuid.UUID
		if pos.DepartamentoID != nil {
			acima = lot.UnidadeID
		} else if acima, err = s.chefias.UnidadeAcima(ctx, s.pool, *pos.UnidadeID); err != nil {
			return domain.ChefiaImediata{}, MapError(err)
		}
		if acima == nil {
			break
		}
		pos = domain.Posicao{UnidadeID: acima}
	}
	return domain.ChefiaImediata{}, MapError(domain.ErrSemChefia)
}

// ChefiaDoUsuario é a chefia imediata de uma conta que quem pergunta
// enxerga (users:read na área dela), no dia (nil: hoje).
func (s *Service) ChefiaDoUsuario(ctx context.Context, id uuid.UUID, dia *time.Time) (domain.ChefiaImediata, error) {
	if _, err := s.GetUser(ctx, id); err != nil {
		return domain.ChefiaImediata{}, err
	}
	quando := Dia(s.agora())
	if dia != nil {
		quando = *dia
	}
	return s.ChefiaImediata(ctx, id, quando)
}

// MinhaChefia é a chefia imediata de quem pergunta, hoje.
func (s *Service) MinhaChefia(ctx context.Context) (domain.ChefiaImediata, error) {
	identity, err := auth.Require(ctx)
	if err != nil {
		return domain.ChefiaImediata{}, err
	}
	return s.ChefiaImediata(ctx, identity.UserID, Dia(s.agora()))
}
