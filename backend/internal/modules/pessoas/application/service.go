// Package application contém os casos de uso do cadastro de pessoas.
package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/modules/pessoas/domain"
	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/outbox"
)

// Eventos (via Outbox). O payload leva só o id e o papel: dado pessoal não
// circula na mensageria nem vai para a difusão em tempo real.
const (
	EventPessoaCriada    = "pessoas.pessoa.criada"
	EventPessoaAlterada  = "pessoas.pessoa.alterada"
	EventPapelAdicionado = "pessoas.papel.adicionado"
)

// Service guarda as regras do cadastro.
type Service struct {
	pool   *pgxpool.Pool
	repo   domain.Repository
	outbox *outbox.Writer
	logger *slog.Logger
	agora  func() time.Time
}

// NewService cria o serviço.
func NewService(pool *pgxpool.Pool, repo domain.Repository, ob *outbox.Writer, logger *slog.Logger) *Service {
	return &Service{pool: pool, repo: repo, outbox: ob, logger: logger, agora: func() time.Time { return time.Now().UTC() }}
}

// MapError traduz os erros de domínio para erros de aplicação (HTTP).
func MapError(err error) error {
	switch {
	case errors.Is(err, domain.ErrNaoEncontrada):
		return apperrors.NotFound("pessoa não encontrada")
	case errors.Is(err, domain.ErrDocumentoRepetido):
		return apperrors.Conflict("já há pessoa com este documento")
	case errors.Is(err, domain.ErrInvalida):
		return apperrors.Validation(strings.TrimPrefix(err.Error(), domain.ErrInvalida.Error()+": "))
	}
	return err
}

func (s *Service) registrar(ctx context.Context, tx pgx.Tx, evento string, id uuid.UUID, antes, depois any, papel string) error {
	payload := map[string]string{"id": id.String()}
	if papel != "" {
		payload["papel"] = papel
	}
	if err := s.outbox.Write(ctx, tx, evento, "pessoa", id.String(), uuid.Nil, payload); err != nil {
		return err
	}
	return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, evento, "pessoa", id.String(), antes, depois))
}

// Cadastrar cria a pessoa. O documento é conferido antes: repetido é 409.
func (s *Service) Cadastrar(ctx context.Context, d domain.Dados) (domain.Pessoa, error) {
	p, err := domain.NovaPessoa(d, s.agora())
	if err != nil {
		return domain.Pessoa{}, err
	}
	err = database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		return s.inserir(ctx, tx, p)
	})
	if err != nil {
		return domain.Pessoa{}, err
	}
	return p, nil
}

func (s *Service) inserir(ctx context.Context, tx pgx.Tx, p domain.Pessoa) error {
	if err := s.repo.Inserir(ctx, tx, p); err != nil {
		return err
	}
	return s.registrar(ctx, tx, EventPessoaCriada, p.ID, nil, p, "")
}

// Alterar troca os dados e os endereços (o tipo e o documento não mudam).
func (s *Service) Alterar(ctx context.Context, id uuid.UUID, d domain.Dados) (domain.Pessoa, error) {
	var out domain.Pessoa
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		antes, err := s.repo.Obter(ctx, tx, id)
		if err != nil {
			return err
		}
		depois, err := antes.Alterar(d, s.agora())
		if err != nil {
			return err
		}
		if err := s.repo.Atualizar(ctx, tx, depois); err != nil {
			return err
		}
		out = depois
		return s.registrar(ctx, tx, EventPessoaAlterada, id, antes, depois, "")
	})
	if err != nil {
		return domain.Pessoa{}, err
	}
	return out, nil
}

// Obter devolve a pessoa; sem completo, com o documento mascarado.
func (s *Service) Obter(ctx context.Context, id uuid.UUID, completo bool) (domain.Pessoa, error) {
	p, err := s.repo.Obter(ctx, s.pool, id)
	if err != nil || completo {
		return p, err
	}
	return p.Mascarada(), nil
}

// Encontrar acha a pessoa pelo documento digitado ("encontrar antes de
// criar"); sem completo, com o documento mascarado.
func (s *Service) Encontrar(ctx context.Context, tipo, documento string, completo bool) (domain.Pessoa, error) {
	doc, err := domain.NormalizarDocumento(tipo, documento)
	if err != nil {
		return domain.Pessoa{}, err
	}
	p, err := s.repo.PorDocumento(ctx, s.pool, tipo, doc)
	if err != nil || completo {
		return p, err
	}
	return p.Mascarada(), nil
}

// Buscar pagina a busca; sem completo, com os documentos mascarados.
func (s *Service) Buscar(ctx context.Context, f domain.Filtro, p pagination.Params, completo bool) ([]domain.Pessoa, int64, error) {
	if f.Papel != "" {
		if _, ok := domain.BaseLegal[f.Papel]; !ok {
			return nil, 0, fmt.Errorf("%w: papel desconhecido: %s", domain.ErrInvalida, f.Papel)
		}
	}
	lista, total, err := s.repo.Buscar(ctx, s.pool, f, p)
	if err != nil || completo {
		return lista, total, err
	}
	for i := range lista {
		lista[i] = lista[i].Mascarada()
	}
	return lista, total, nil
}

// Garantir é a porta dos outros módulos (ADR 098): na transação de quem
// chama, acha a pessoa pelo documento ou a cria com os dados, e lhe dá o
// papel. Repetir não duplica nem a pessoa nem o papel.
func (s *Service) Garantir(ctx context.Context, tx pgx.Tx, d domain.Dados, papel, origem string) (domain.Pessoa, error) {
	agora := s.agora()
	x, err := domain.NovoPapel(papel, origem, agora)
	if err != nil {
		return domain.Pessoa{}, err
	}
	nova, err := domain.NovaPessoa(d, agora)
	if err != nil {
		return domain.Pessoa{}, err
	}
	p, err := s.repo.PorDocumento(ctx, tx, nova.DocumentoTipo, nova.Documento)
	switch {
	case errors.Is(err, domain.ErrNaoEncontrada):
		if err := s.inserir(ctx, tx, nova); err != nil {
			return domain.Pessoa{}, err
		}
		p = nova
	case err != nil:
		return domain.Pessoa{}, err
	}
	novo, err := s.repo.AdicionarPapel(ctx, tx, p.ID, x)
	if err != nil {
		return domain.Pessoa{}, err
	}
	if novo {
		p.Papeis = append(p.Papeis, x)
		if err := s.registrar(ctx, tx, EventPapelAdicionado, p.ID, nil, x, papel); err != nil {
			return domain.Pessoa{}, err
		}
	}
	return p, nil
}
