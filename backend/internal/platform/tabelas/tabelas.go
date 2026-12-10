// Package tabelas é o serviço da plataforma para tabelas nacionais
// versionadas por exercício (entrega 0.4): UFs e municípios do IBGE, CBO,
// CNAE, PCASP, naturezas de receita/despesa e bancos (Febraban).
package tabelas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/database"
)

// Chaves oficiais das tabelas nacionais suportadas.
const (
	TabelaUF              = "uf"
	TabelaMunicipioIBGE   = "municipio_ibge"
	TabelaCBO             = "cbo"
	TabelaCNAE            = "cnae"
	TabelaPCASP           = "pcasp"
	TabelaNaturezaReceita = "natureza_receita"
	TabelaNaturezaDespesa = "natureza_despesa"
	TabelaBanco           = "banco"
)

var (
	ErrTabelaInvalida = errors.New("tabelas: tabela nacional desconhecida")
	ErrItemInvalido   = errors.New("tabelas: item inválido")
	ErrNaoEncontrado  = errors.New("tabelas: código não encontrado")
)

// TabelaValida reporta se o identificador pertence ao catálogo oficial.
func TabelaValida(t string) bool {
	switch t {
	case TabelaUF, TabelaMunicipioIBGE, TabelaCBO, TabelaCNAE,
		TabelaPCASP, TabelaNaturezaReceita, TabelaNaturezaDespesa, TabelaBanco:
		return true
	default:
		return false
	}
}

// Item é um registro de tabela nacional.
type Item struct {
	Tabela    string          `json:"tabela"`
	Exercicio int             `json:"exercicio"`
	Codigo    string          `json:"codigo"`
	Descricao string          `json:"descricao"`
	UF        string          `json:"uf,omitempty"`
	Metadados json.RawMessage `json:"metadados,omitempty"`
	Ativo     bool            `json:"ativo"`
	Versao    string          `json:"versao"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// ItemEntrada é o registro aceito numa carga versionada em lote.
type ItemEntrada struct {
	Codigo    string          `json:"codigo"`
	Descricao string          `json:"descricao"`
	UF        string          `json:"uf,omitempty"`
	Metadados json.RawMessage `json:"metadados,omitempty"`
	Ativo     *bool           `json:"ativo,omitempty"`
}

// Resumo agrega a situação de uma tabela por exercício.
type Resumo struct {
	Tabela    string    `json:"tabela"`
	Exercicio int       `json:"exercicio"`
	Versao    string    `json:"versao"`
	Total     int       `json:"total"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Filtro restringe a busca de itens de uma tabela.
type Filtro struct {
	Exercicio int
	Query     string
	UF        string
	Limit     int
}

// Store acessa e atualiza public.tabelas_nacionais.
type Store struct {
	pool *pgxpool.Pool
	db   database.DBTX // leituras avulsas (o pool, em produção)
}

// NewStore cria o serviço.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool, db: pool} }

// Resumos devolve o inventário de tabelas/exercícios carregados.
func (s *Store) Resumos(ctx context.Context) ([]Resumo, error) {
	rows, err := s.db.Query(ctx, `
		SELECT tabela, exercicio, MAX(versao) AS versao, COUNT(*)::int AS total, MAX(updated_at) AS updated_at
		FROM public.tabelas_nacionais
		WHERE ativo
		GROUP BY tabela, exercicio
		ORDER BY tabela, exercicio DESC`)
	if err != nil {
		return nil, fmt.Errorf("tabelas: listar resumos: %w", err)
	}
	defer rows.Close()
	out := []Resumo{}
	for rows.Next() {
		var r Resumo
		if err := rows.Scan(&r.Tabela, &r.Exercicio, &r.Versao, &r.Total, &r.UpdatedAt); err != nil {
			return nil, fmt.Errorf("tabelas: ler resumo: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Buscar consulta registros ativos de uma tabela por código, descrição ou UF.
func (s *Store) Buscar(ctx context.Context, tabela string, f Filtro) ([]Item, error) {
	if !TabelaValida(tabela) {
		return nil, ErrTabelaInvalida
	}
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := strings.TrimSpace(f.Query)
	uf := strings.ToUpper(strings.TrimSpace(f.UF))
	rows, err := s.db.Query(ctx, `
		SELECT tabela, exercicio, codigo, descricao, uf, metadados, ativo, versao, updated_at
		FROM public.tabelas_nacionais
		WHERE tabela = $1
		  AND exercicio = $2
		  AND ativo
		  AND ($3 = '' OR uf = $3)
		  AND ($4 = '' OR codigo ILIKE $4 || '%' OR lower(descricao) LIKE '%' || lower($4) || '%')
		ORDER BY codigo
		LIMIT $5`, tabela, f.Exercicio, uf, q, limit)
	if err != nil {
		return nil, fmt.Errorf("tabelas: buscar %s: %w", tabela, err)
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Tabela, &it.Exercicio, &it.Codigo, &it.Descricao, &it.UF,
			&it.Metadados, &it.Ativo, &it.Versao, &it.UpdatedAt); err != nil {
			return nil, fmt.Errorf("tabelas: ler item: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Obter busca um código exato numa tabela e exercício.
func (s *Store) Obter(ctx context.Context, tabela string, exercicio int, codigo string) (Item, error) {
	if !TabelaValida(tabela) {
		return Item{}, ErrTabelaInvalida
	}
	var it Item
	err := s.db.QueryRow(ctx, `
		SELECT tabela, exercicio, codigo, descricao, uf, metadados, ativo, versao, updated_at
		FROM public.tabelas_nacionais
		WHERE tabela = $1 AND exercicio = $2 AND codigo = $3`,
		tabela, exercicio, strings.TrimSpace(codigo)).
		Scan(&it.Tabela, &it.Exercicio, &it.Codigo, &it.Descricao, &it.UF,
			&it.Metadados, &it.Ativo, &it.Versao, &it.UpdatedAt)
	if database.IsNoRows(err) {
		return Item{}, ErrNaoEncontrado
	}
	if err != nil {
		return Item{}, fmt.Errorf("tabelas: obter %s/%s: %w", tabela, codigo, err)
	}
	return it, nil
}

// CarregarLote faz upsert idempotente de um lote versionado numa transação.
func (s *Store) CarregarLote(ctx context.Context, tabela string, exercicio int, versao string, itens []ItemEntrada) (int, error) {
	if !TabelaValida(tabela) {
		return 0, ErrTabelaInvalida
	}
	if exercicio < 0 || exercicio > 2100 {
		return 0, fmt.Errorf("%w: exercício fora da faixa", ErrItemInvalido)
	}
	versao = strings.TrimSpace(versao)
	if versao == "" {
		return 0, fmt.Errorf("%w: versão obrigatória", ErrItemInvalido)
	}
	if len(itens) == 0 {
		return 0, fmt.Errorf("%w: lote vazio", ErrItemInvalido)
	}

	var count int
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		count, err = gravarLote(ctx, tx, tabela, exercicio, versao, itens)
		return err
	})
	return count, err
}

// gravarLote faz o upsert de cada item na transação recebida.
func gravarLote(ctx context.Context, tx database.DBTX, tabela string, exercicio int, versao string, itens []ItemEntrada) (int, error) {
	count := 0
	for _, in := range itens {
		cod := strings.TrimSpace(in.Codigo)
		desc := strings.TrimSpace(in.Descricao)
		if cod == "" || len(cod) > 40 || desc == "" || len(desc) > 300 {
			return 0, fmt.Errorf("%w: código ou descrição inválidos (%q)", ErrItemInvalido, cod)
		}
		uf := strings.ToUpper(strings.TrimSpace(in.UF))
		meta := in.Metadados
		if len(meta) == 0 {
			meta = json.RawMessage(`{}`)
		}
		ativo := true
		if in.Ativo != nil {
			ativo = *in.Ativo
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.tabelas_nacionais (tabela, exercicio, codigo, descricao, uf, metadados, ativo, versao)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (tabela, exercicio, codigo) DO UPDATE SET
				descricao = EXCLUDED.descricao,
				uf = EXCLUDED.uf,
				metadados = EXCLUDED.metadados,
				ativo = EXCLUDED.ativo,
				versao = EXCLUDED.versao,
				updated_at = now()`,
			tabela, exercicio, cod, desc, uf, meta, ativo, versao); err != nil {
			return 0, fmt.Errorf("tabelas: gravar %s/%s: %w", tabela, cod, err)
		}
		count++
	}
	return count, nil
}
