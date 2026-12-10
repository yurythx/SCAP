// Package relatorios implementa o gerador de relatórios parametrizados da
// plataforma (entrega 0.7): cada módulo registra suas definições e
// consultas; a plataforma cuida da exportação (CSV UTF-8/Excel e JSON) e
// do histórico auditado de execuções.
package relatorios

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/database"
)

const (
	FormatoCSV  = "csv"
	FormatoJSON = "json"
)

var (
	ErrNaoEncontrado   = errors.New("relatorios: relatório não encontrado")
	ErrFormatoInvalido = errors.New("relatorios: formato não suportado")
)

// Coluna descreve uma coluna exportada.
type Coluna struct {
	Chave  string `json:"chave"`
	Rotulo string `json:"rotulo"`
}

// Definicao descreve um relatório registrado por um módulo.
type Definicao struct {
	Chave     string   `json:"chave"`
	Modulo    string   `json:"modulo"`
	Titulo    string   `json:"titulo"`
	Descricao string   `json:"descricao"`
	Colunas   []Coluna `json:"colunas"`
	Formatos  []string `json:"formatos"`
	// Permissao exigida para ver, gerar e consultar o histórico do
	// relatório (ex.: "rh:read"). Obrigatória: relatório expõe dados de
	// negócio e não pode herdar só o "estar autenticado".
	Permissao string `json:"permissao"`
}

// Execucao registra uma geração de relatório no histórico.
type Execucao struct {
	ID            uuid.UUID       `json:"id"`
	Chave         string          `json:"chave"`
	Formato       string          `json:"formato"`
	Parametros    json.RawMessage `json:"parametros"`
	TotalLinhas   int             `json:"total_linhas"`
	SolicitadoPor *uuid.UUID      `json:"solicitado_por,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
}

// GeradorFunc executa a consulta do módulo e devolve linhas como mapas.
type GeradorFunc func(ctx context.Context, params map[string]string) ([]map[string]any, error)

type registro struct {
	def Definicao
	fn  GeradorFunc
}

// Resultado carrega o conteúdo exportado pronto para resposta HTTP.
type Resultado struct {
	ContentType string
	Filename    string
	Dados       []byte
	TotalLinhas int
}

// Engine mantém o catálogo de relatórios e grava o histórico no Postgres.
type Engine struct {
	db   database.DBTX // o pool, em produção; nil = sem histórico (testes unitários)
	mu   sync.RWMutex
	regs map[string]registro
	// moduloAtivo diz se o módulo dono do relatório está ligado (Kernel).
	// Nil = todos ativos (testes unitários).
	moduloAtivo func(modulo string) bool
}

// ComModulos liga o motor ao estado dos módulos: relatório de módulo
// desligado some do catálogo e não é gerado.
func (e *Engine) ComModulos(fn func(modulo string) bool) {
	e.mu.Lock()
	e.moduloAtivo = fn
	e.mu.Unlock()
}

// Disponivel informa se o relatório existe e o módulo dono está ativo.
func (e *Engine) Disponivel(chave string) (Definicao, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	reg, ok := e.regs[chave]
	if !ok {
		return Definicao{}, false
	}
	if e.moduloAtivo != nil && !e.moduloAtivo(reg.def.Modulo) {
		return Definicao{}, false
	}
	return reg.def, true
}

// NewEngine cria o motor de relatórios.
func NewEngine(pool *pgxpool.Pool) *Engine {
	e := &Engine{regs: map[string]registro{}}
	if pool != nil {
		e.db = pool
	}
	return e
}

// Registrar adiciona um relatório ao catálogo da plataforma.
func (e *Engine) Registrar(def Definicao, fn GeradorFunc) {
	if strings.TrimSpace(def.Permissao) == "" {
		panic("relatorios: relatório " + def.Chave + " registrado sem Permissao")
	}
	if len(def.Formatos) == 0 {
		def.Formatos = []string{FormatoCSV, FormatoJSON}
	}
	e.mu.Lock()
	e.regs[def.Chave] = registro{def: def, fn: fn}
	e.mu.Unlock()
}

// Catalogo devolve todas as definições registradas ordenadas por chave.
func (e *Engine) Catalogo() []Definicao {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Definicao, 0, len(e.regs))
	for _, r := range e.regs {
		if e.moduloAtivo != nil && !e.moduloAtivo(r.def.Modulo) {
			continue
		}
		out = append(out, r.def)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Chave < out[j].Chave })
	return out
}

// Gerar executa o relatório, serializa no formato pedido e registra no histórico.
func (e *Engine) Gerar(ctx context.Context, chave, formato string, params map[string]string, atorID *uuid.UUID) (Resultado, error) {
	if formato == "" {
		formato = FormatoCSV
	}
	if formato != FormatoCSV && formato != FormatoJSON {
		return Resultado{}, ErrFormatoInvalido
	}
	if _, ok := e.Disponivel(chave); !ok {
		return Resultado{}, ErrNaoEncontrado
	}
	e.mu.RLock()
	reg := e.regs[chave]
	e.mu.RUnlock()

	linhas, err := reg.fn(ctx, params)
	if err != nil {
		return Resultado{}, fmt.Errorf("relatorios: gerar %s: %w", chave, err)
	}

	var res Resultado
	res.TotalLinhas = len(linhas)
	switch formato {
	case FormatoJSON:
		b, err := json.Marshal(linhas)
		if err != nil {
			return Resultado{}, err
		}
		res.ContentType = "application/json; charset=utf-8"
		res.Filename = chave + ".json"
		res.Dados = b
	case FormatoCSV:
		var buf bytes.Buffer
		buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM para abertura limpa no Excel
		w := csv.NewWriter(&buf)
		w.Comma = ';'
		header := make([]string, len(reg.def.Colunas))
		for i, c := range reg.def.Colunas {
			header[i] = c.Rotulo
		}
		_ = w.Write(header)
		for _, row := range linhas {
			rec := make([]string, len(reg.def.Colunas))
			for i, c := range reg.def.Colunas {
				if v, ok := row[c.Chave]; ok && v != nil {
					rec[i] = fmt.Sprint(v)
				}
			}
			_ = w.Write(rec)
		}
		w.Flush()
		res.ContentType = "text/csv; charset=utf-8"
		res.Filename = chave + ".csv"
		res.Dados = buf.Bytes()
	}

	if e.db != nil {
		pjson, _ := json.Marshal(params)
		if len(pjson) == 0 || string(pjson) == "null" {
			pjson = []byte("{}")
		}
		// Falha fechada: exportação sem trilha no histórico não é entregue
		// (quem gerou o quê precisa ficar registrado).
		if _, err := e.db.Exec(ctx, `
			INSERT INTO public.relatorios_execucoes (chave, formato, parametros, total_linhas, solicitado_por)
			VALUES ($1, $2, $3, $4, $5)`,
			chave, formato, pjson, len(linhas), atorID); err != nil {
			return Resultado{}, fmt.Errorf("relatorios: registrar execução de %s: %w", chave, err)
		}
	}
	return res, nil
}

// Historico lista as últimas execuções de relatórios do cliente atual.
func (e *Engine) Historico(ctx context.Context) ([]Execucao, error) {
	rows, err := e.db.Query(ctx, `
		SELECT id, chave, formato, parametros, total_linhas, solicitado_por, created_at
		FROM public.relatorios_execucoes
		ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		return nil, fmt.Errorf("relatorios: listar histórico: %w", err)
	}
	defer rows.Close()
	out := []Execucao{}
	for rows.Next() {
		var ex Execucao
		if err := rows.Scan(&ex.ID, &ex.Chave, &ex.Formato, &ex.Parametros, &ex.TotalLinhas, &ex.SolicitadoPor, &ex.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ex)
	}
	return out, rows.Err()
}
