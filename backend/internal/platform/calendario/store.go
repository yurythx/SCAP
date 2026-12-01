package calendario

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/database"
)

// Tipos cadastráveis: os nacionais são calculados.
const (
	TipoEstadual  = "estadual"
	TipoMunicipal = "municipal"
)

// Origens de um feriado na lista do ano.
const (
	OrigemNacional = "nacional" // calculado (Nacionais)
	OrigemOrgao    = "orgao"    // cadastrado para todo o órgão
	OrigemUnidade  = "unidade"  // cadastrado para uma unidade e as de baixo
)

var (
	// ErrInvalido é o cadastro recusado; o motivo vai na mensagem.
	ErrInvalido = errors.New("calendario: feriado inválido")
	// ErrRepetido é a mesma data duas vezes no mesmo alcance.
	ErrRepetido = errors.New("calendario: já há feriado nesta data para o mesmo alcance")
	// ErrNaoEncontrado é o feriado que não existe.
	ErrNaoEncontrado = errors.New("calendario: feriado não encontrado")
)

// Item é um feriado na lista do ano: calculado ou cadastrado.
type Item struct {
	ID          *uuid.UUID `json:"id,omitempty"`
	Data        string     `json:"data"`
	Nome        string     `json:"nome"`
	Tipo        string     `json:"tipo"`
	Origem      string     `json:"origem"`
	UnidadeID   *uuid.UUID `json:"unidade_id,omitempty"`
	UnidadeNome string     `json:"unidade_nome,omitempty"`
}

// Novo é o feriado a cadastrar; sem unidade, vale para todo o órgão.
type Novo struct {
	Data      string     `json:"data"`
	Nome      string     `json:"nome"`
	Tipo      string     `json:"tipo"`
	UnidadeID *uuid.UUID `json:"unidade_id"`
}

func (n Novo) validar() (Novo, error) {
	n.Data, n.Nome = strings.TrimSpace(n.Data), strings.TrimSpace(n.Nome)
	if _, err := time.Parse(time.DateOnly, n.Data); err != nil {
		return n, fmt.Errorf("%w: a data vai no formato AAAA-MM-DD", ErrInvalido)
	}
	if c := utf8.RuneCountInString(n.Nome); c < 2 || c > 160 {
		return n, fmt.Errorf("%w: o nome tem de 2 a 160 caracteres", ErrInvalido)
	}
	switch n.Tipo {
	case TipoEstadual, TipoMunicipal, TipoPontoFacultativo:
	default:
		return n, fmt.Errorf("%w: o tipo é estadual, municipal ou ponto facultativo (os nacionais já são calculados)", ErrInvalido)
	}
	return n, nil
}

// Store lê e grava o calendário único (public.feriados, ADR 095).
type Store struct {
	pool *pgxpool.Pool
	db   database.DBTX // leituras avulsas (o pool, em produção)
}

// NewStore cria o store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool, db: pool} }

// Ano devolve os feriados do ano: os nacionais calculados e os
// cadastrados (de todo o órgão e das unidades), por data.
func (st *Store) Ano(ctx context.Context, ano int) ([]Item, error) {
	de, ate := fmt.Sprintf("%04d-01-01", ano), fmt.Sprintf("%04d-12-31", ano)
	out := []Item{}
	for _, f := range NacionaisEntre(de, ate) {
		out = append(out, Item{Data: f.Data, Nome: f.Nome, Tipo: f.Tipo, Origem: OrigemNacional})
	}
	rows, err := st.db.Query(ctx, `SELECT f.id, to_char(f.data, 'YYYY-MM-DD'), f.nome, f.tipo, f.unidade_id, coalesce(u.nome, '')
		FROM feriados f LEFT JOIN unidades u ON u.id = f.unidade_id
		WHERE f.data BETWEEN $1::date AND $2::date`, de, ate)
	if err != nil {
		return nil, fmt.Errorf("calendario: listar: %w", err)
	}
	cadastrados, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Item, error) {
		var it Item
		var id uuid.UUID
		err := r.Scan(&id, &it.Data, &it.Nome, &it.Tipo, &it.UnidadeID, &it.UnidadeNome)
		it.ID, it.Origem = &id, OrigemOrgao
		if it.UnidadeID != nil {
			it.Origem = OrigemUnidade
		}
		return it, err
	})
	if err != nil {
		return nil, fmt.Errorf("calendario: listar: %w", err)
	}
	out = append(out, cadastrados...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Data != out[j].Data {
			return out[i].Data < out[j].Data
		}
		return out[i].UnidadeNome < out[j].UnidadeNome
	})
	return out, nil
}

// Criar cadastra o feriado, com a auditoria.
func (st *Store) Criar(ctx context.Context, in Novo) (Item, error) {
	in, err := in.validar()
	if err != nil {
		return Item{}, err
	}
	var out Item
	err = database.WithTx(ctx, st.pool, func(ctx context.Context, tx pgx.Tx) error {
		out, err = criar(ctx, tx, in)
		return err
	})
	return out, err
}

func criar(ctx context.Context, tx database.DBTX, in Novo) (Item, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO feriados (unidade_id, data, nome, tipo) VALUES ($1, $2::date, $3, $4) RETURNING id`,
		in.UnidadeID, in.Data, in.Nome, in.Tipo).Scan(&id)
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return Item{}, ErrRepetido
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		return Item{}, fmt.Errorf("%w: a unidade não existe", ErrInvalido)
	case err != nil:
		return Item{}, fmt.Errorf("calendario: cadastrar: %w", err)
	}
	it := Item{ID: &id, Data: in.Data, Nome: in.Nome, Tipo: in.Tipo, Origem: OrigemOrgao, UnidadeID: in.UnidadeID}
	if in.UnidadeID != nil {
		it.Origem = OrigemUnidade
	}
	return it, audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "feriado.criado", "feriado", id.String(), nil, it))
}

// Excluir apaga o feriado cadastrado, com a auditoria.
func (st *Store) Excluir(ctx context.Context, id uuid.UUID) error {
	return database.WithTx(ctx, st.pool, func(ctx context.Context, tx pgx.Tx) error {
		return excluir(ctx, tx, id)
	})
}

func excluir(ctx context.Context, tx database.DBTX, id uuid.UUID) error {
	var antes Item
	antes.ID = &id
	err := tx.QueryRow(ctx, `DELETE FROM feriados WHERE id = $1 RETURNING to_char(data, 'YYYY-MM-DD'), nome, tipo, unidade_id`, id).
		Scan(&antes.Data, &antes.Nome, &antes.Tipo, &antes.UnidadeID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNaoEncontrado
	case err != nil:
		return fmt.Errorf("calendario: excluir: %w", err)
	}
	return audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "feriado.excluido", "feriado", id.String(), antes, nil))
}
