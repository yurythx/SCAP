// Package parametros guarda os valores de negócio que variam por órgão
// (entrega 0.2, ADR 095): prazos, limites e contagens que o código fixava.
// Cada módulo registra os seus com o padrão legal e a faixa aceita; o
// órgão muda pela tela Configuração > Parâmetros, com auditoria. Sem linha
// no banco, vale o padrão.
package parametros

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/audit"
	"github.com/yurythx/scap/internal/platform/database"
)

var (
	// ErrDesconhecido é o parâmetro que nenhum módulo registrou.
	ErrDesconhecido = errors.New("parametros: parâmetro desconhecido")
	// ErrForaDaFaixa é o valor fora do mínimo e do máximo do parâmetro.
	ErrForaDaFaixa = errors.New("parametros: valor fora da faixa")
)

// Parametro é um valor inteiro de negócio, com o padrão e a faixa.
type Parametro struct {
	Chave     string     `json:"chave"`
	Modulo    string     `json:"modulo"`
	Nome      string     `json:"nome"`
	Descricao string     `json:"descricao"`
	Unidade   string     `json:"unidade"` // "dias", "faltas"...
	Padrao    int        `json:"padrao"`
	Minimo    int        `json:"minimo"`
	Maximo    int        `json:"maximo"`
	Valor     int        `json:"valor"`
	Alterado  bool       `json:"alterado"` // o órgão mudou o padrão
	Em        *time.Time `json:"alterado_em,omitempty"`
}

var (
	mu          sync.RWMutex
	registrados = map[string]Parametro{}
	formato     = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.]*$`)
)

// Registrar declara um parâmetro de um módulo. A chave começa pelo módulo
// (protocolos.faltas_para_bloquear).
func Registrar(p Parametro) {
	if !formato.MatchString(p.Chave) || !strings.HasPrefix(p.Chave, p.Modulo+".") ||
		strings.TrimSpace(p.Nome) == "" || p.Minimo > p.Padrao || p.Padrao > p.Maximo {
		panic(fmt.Sprintf("parametros: registro inválido de %q", p.Chave))
	}
	p.Valor, p.Alterado, p.Em = p.Padrao, false, nil
	mu.Lock()
	registrados[p.Chave] = p
	mu.Unlock()
}

// Registrado devolve o parâmetro com o padrão.
func Registrado(chave string) (Parametro, bool) {
	mu.RLock()
	defer mu.RUnlock()
	p, ok := registrados[chave]
	return p, ok
}

// Registrados devolve todos, por módulo e chave.
func Registrados() []Parametro {
	mu.RLock()
	out := make([]Parametro, 0, len(registrados))
	for _, p := range registrados {
		out = append(out, p)
	}
	mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Chave < out[j].Chave })
	return out
}

// Padrao é o valor padrão de um parâmetro registrado (para quem lê sem
// banco, como os testes de domínio). Chave desconhecida é erro de programa.
func Padrao(chave string) int {
	p, ok := Registrado(chave)
	if !ok {
		panic(fmt.Sprintf("parametros: %q não registrado", chave))
	}
	return p.Padrao
}

func ler(ctx context.Context, db database.DBTX, chave string) (Parametro, error) {
	p, ok := Registrado(chave)
	if !ok {
		return Parametro{}, fmt.Errorf("%w: %s", ErrDesconhecido, chave)
	}
	var em time.Time
	err := db.QueryRow(ctx, `SELECT valor, updated_at FROM parametros WHERE chave = $1`, chave).Scan(&p.Valor, &em)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return p, nil
	case err != nil:
		return Parametro{}, fmt.Errorf("parametros: ler %s: %w", chave, err)
	}
	p.Alterado, p.Em = true, &em
	return p, nil
}

// Leitor lê os parâmetros do órgão da requisição.
type Leitor struct{ db database.DBTX }

// NoBanco cria o leitor sobre o pool.
func NoBanco(db database.DBTX) Leitor { return Leitor{db: db} }

// Inteiro devolve o valor do parâmetro: o do órgão ou o padrão.
func (l Leitor) Inteiro(ctx context.Context, chave string) (int, error) {
	p, err := ler(ctx, l.db, chave)
	return p.Valor, err
}

// Store lista e grava os parâmetros pela tela.
type Store struct {
	pool *pgxpool.Pool
	db   database.DBTX // leituras avulsas (o pool, em produção)
}

// NewStore cria o store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool, db: pool} }

// Listar devolve os registrados com o valor do órgão.
func (st *Store) Listar(ctx context.Context) ([]Parametro, error) {
	out := Registrados()
	for i, p := range out {
		v, err := ler(ctx, st.db, p.Chave)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// Salvar grava o valor do órgão; nil volta ao padrão. Com auditoria.
func (st *Store) Salvar(ctx context.Context, chave string, valor *int, ator *uuid.UUID) (Parametro, error) {
	p, ok := Registrado(chave)
	if !ok {
		return Parametro{}, fmt.Errorf("%w: %s", ErrDesconhecido, chave)
	}
	if valor != nil && (*valor < p.Minimo || *valor > p.Maximo) {
		return Parametro{}, fmt.Errorf("%w: %s vai de %d a %d", ErrForaDaFaixa, p.Nome, p.Minimo, p.Maximo)
	}
	var out Parametro
	err := database.WithTx(ctx, st.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = salvar(ctx, tx, chave, valor, ator)
		return err
	})
	return out, err
}

func salvar(ctx context.Context, tx database.DBTX, chave string, valor *int, ator *uuid.UUID) (Parametro, error) {
	antes, err := ler(ctx, tx, chave)
	if err != nil {
		return Parametro{}, err
	}
	if valor == nil {
		_, err = tx.Exec(ctx, `DELETE FROM parametros WHERE chave = $1`, chave)
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO parametros (chave, valor, updated_by) VALUES ($1, $2, $3)
			ON CONFLICT (cliente_id, chave) DO UPDATE SET valor = EXCLUDED.valor, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			chave, *valor, ator)
	}
	if err != nil {
		return Parametro{}, fmt.Errorf("parametros: salvar %s: %w", chave, err)
	}
	depois, err := ler(ctx, tx, chave)
	if err != nil {
		return Parametro{}, err
	}
	return depois, audit.NewWriter(tx).Record(ctx, audit.Meta(ctx, "parametro.salvo", "parametro", chave,
		map[string]int{"valor": antes.Valor}, map[string]int{"valor": depois.Valor}))
}
