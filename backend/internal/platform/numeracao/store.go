package numeracao

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/fuso"
)

// configurada lê a série salva pelo órgão; sem ela, vale o padrão do módulo.
func configurada(ctx context.Context, db database.DBTX, serie string) (Serie, error) {
	padrao, ok := Padrao(serie)
	if !ok {
		return Serie{}, fmt.Errorf("%w: %s", ErrSerieDesconhecida, serie)
	}
	s := padrao
	err := db.QueryRow(ctx, `SELECT escopo, formato, anual FROM numeracao_series WHERE serie = $1`, serie).
		Scan(&s.Escopo, &s.Formato, &s.Anual)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return padrao, nil
	case err != nil:
		return Serie{}, fmt.Errorf("numeracao: ler a série %s: %w", serie, err)
	}
	s.Configurada = true
	return s, nil
}

// Proximo reserva e formata o próximo número da série, na transação de
// quem numera (db). unidade é a unidade dona do documento; nil só serve a
// séries de todo o órgão. O exercício é o ano de quando, no fuso da
// instalação.
func Proximo(ctx context.Context, db database.DBTX, serie string, unidade *uuid.UUID, quando time.Time) (string, error) {
	s, err := configurada(ctx, db, serie)
	if err != nil {
		return "", err
	}
	var entidadeID, unidadeID uuid.UUID
	var siglaEntidade, siglaUnidade string
	if unidade != nil {
		err := db.QueryRow(ctx, `SELECT e.id, e.sigla, u.id, u.sigla FROM unidades u JOIN entidades e ON e.id = u.entidade_id WHERE u.id = $1`,
			*unidade).Scan(&entidadeID, &siglaEntidade, &unidadeID, &siglaUnidade)
		if err != nil {
			return "", fmt.Errorf("numeracao: a unidade %s: %w", *unidade, err)
		}
	}
	// O contador separa os escopos pela coluna entidade_id de numeracao:
	// nula para todo o órgão, a entidade ou a unidade.
	var escopo *uuid.UUID
	switch s.Escopo {
	case EscopoEntidade, EscopoUnidade:
		if unidade == nil {
			return "", fmt.Errorf("%w (%s)", ErrSemUnidade, serie)
		}
		escopo = &entidadeID
		if s.Escopo == EscopoUnidade {
			escopo = &unidadeID
		}
	}
	ano := quando.In(fuso.Local()).Year()
	exercicio := 0
	if s.Anual {
		exercicio = ano
	}
	var seq int64
	if err := db.QueryRow(ctx, `SELECT proximo_numero($1, $2, $3)`, serie, exercicio, escopo).Scan(&seq); err != nil {
		return "", fmt.Errorf("numeracao: reservar %s: %w", serie, err)
	}
	return Formatar(s.Formato, seq, ano, siglaEntidade, siglaUnidade), nil
}

// Store lista e salva a configuração das séries do órgão.
type Store struct {
	pool *pgxpool.Pool
	db   database.DBTX // leituras avulsas (o pool, em produção)
}

// NewStore cria o store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool, db: pool} }

// Listar devolve as séries registradas, com a configuração do órgão por cima.
func (st *Store) Listar(ctx context.Context) ([]Serie, error) {
	out := Registradas()
	for i, s := range out {
		c, err := configurada(ctx, st.db, s.Serie)
		if err != nil {
			return nil, err
		}
		out[i] = c
	}
	return out, nil
}

// Salvar grava o escopo, o formato e o reinício anual de uma série
// registrada, com a auditoria.
func (st *Store) Salvar(ctx context.Context, in Serie, ator *uuid.UUID) (Serie, error) {
	padrao, ok := Padrao(in.Serie)
	if !ok {
		return Serie{}, fmt.Errorf("%w: %s", ErrSerieDesconhecida, in.Serie)
	}
	s := padrao
	s.Escopo, s.Formato, s.Anual, s.Configurada = in.Escopo, in.Formato, in.Anual, true
	if err := Validar(s); err != nil {
		return Serie{}, err
	}
	err := database.WithTx(ctx, st.pool, func(ctx context.Context, tx pgx.Tx) error {
		return salvar(ctx, tx, s, ator)
	})
	if err != nil {
		return Serie{}, err
	}
	return s, nil
}

func salvar(ctx context.Context, tx database.DBTX, s Serie, ator *uuid.UUID) error {
	antes, err := configurada(ctx, tx, s.Serie)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO numeracao_series (serie, escopo, formato, anual, updated_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (cliente_id, serie) DO UPDATE SET escopo = EXCLUDED.escopo, formato = EXCLUDED.formato,
			anual = EXCLUDED.anual, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		s.Serie, s.Escopo, s.Formato, s.Anual, ator); err != nil {
		return fmt.Errorf("numeracao: salvar %s: %w", s.Serie, err)
	}
	return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "numeracao.serie.salva", "numeracao_serie", s.Serie, antes, s))
}
