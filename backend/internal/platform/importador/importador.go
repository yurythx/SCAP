// Package importador implementa a área de preparação (staging), validação,
// quarentena auditável e efetivação idempotente de migrações de sistemas
// legados (entrega 0.8, ADR 099).
package importador

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/database"
)

const (
	StatusValidado     = "validado"
	StatusEfetivado    = "efetivado"
	StatusFalhou       = "falhou"
	ItemValido         = "valido"
	ItemQuarentena     = "quarentena"
	ItemEfetivado      = "efetivado"
	AnoMinimoPlausivel = 1900
	AnoMaximoPlausivel = 2100
)

var (
	ErrNaoEncontrado = errors.New("importador: lote não encontrado")
	ErrInvalido      = errors.New("importador: lote inválido")
)

// Lote agrega as estatísticas e o estado de uma migração em staging.
type Lote struct {
	ID              uuid.UUID       `json:"id"`
	Origem          string          `json:"origem"`
	EntidadeDestino string          `json:"entidade_destino"`
	Status          string          `json:"status"`
	TotalLinhas     int             `json:"total_linhas"`
	TotalValidas    int             `json:"total_validas"`
	TotalQuarentena int             `json:"total_quarentena"`
	TotalEfetivadas int             `json:"total_efetivadas"`
	Resumo          json.RawMessage `json:"resumo"`
	CriadoPor       *uuid.UUID      `json:"criado_por,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// Item representa uma linha individual em staging ou quarentena.
type Item struct {
	ID               uuid.UUID       `json:"id"`
	LoteID           uuid.UUID       `json:"lote_id"`
	Linha            int             `json:"linha"`
	ChaveOrigem      string          `json:"chave_origem"`
	Payload          json.RawMessage `json:"payload"`
	Normalizado      json.RawMessage `json:"normalizado"`
	Status           string          `json:"status"`
	MotivoQuarentena string          `json:"motivo_quarentena,omitempty"`
	DestinoID        string          `json:"destino_id,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
}

// ItemBruto é uma linha enviada para preparação.
type ItemBruto struct {
	ChaveOrigem string         `json:"chave_origem"`
	Dados       map[string]any `json:"dados"`
}

// PrepararPedido descreve um novo lote de migração.
type PrepararPedido struct {
	Origem          string
	EntidadeDestino string
	CriadoPor       *uuid.UUID
	Itens           []ItemBruto
}

// Executor aplica um item validado no módulo de destino e devolve o ID gerado.
type Executor func(ctx context.Context, tx pgx.Tx, entidadeDestino string, normalizado map[string]any) (string, error)

// Store gerencia lotes, quarentena e efetivação idempotente.
type Store struct {
	pool       *pgxpool.Pool
	db         database.DBTX // leituras avulsas (o pool, em produção)
	executores map[string]Executor
}

// NewStore cria o serviço.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, db: pool, executores: map[string]Executor{}}
}

// RegisterExecutor registra um executor idempotente para uma entidade de destino.
func (s *Store) RegisterExecutor(entidadeDestino string, exec Executor) {
	if exec == nil {
		return
	}
	s.executores[strings.ToLower(strings.TrimSpace(entidadeDestino))] = exec
}

// ApenasDigitos remove pontuação e espaços de documentos.
func ApenasDigitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidarCPFOuCNPJ confere o dígito verificador de CPF (11) ou CNPJ (14).
func ValidarCPFOuCNPJ(raw string) (string, bool) {
	d := ApenasDigitos(raw)
	switch len(d) {
	case 11:
		return d, validarCPF(d)
	case 14:
		return d, validarCNPJ(d)
	default:
		return d, false
	}
}

func todosIguais(d string) bool {
	for i := 1; i < len(d); i++ {
		if d[i] != d[0] {
			return false
		}
	}
	return true
}

func validarCPF(d string) bool {
	if len(d) != 11 || todosIguais(d) {
		return false
	}
	for pos := 9; pos < 11; pos++ {
		sum := 0
		for i := 0; i < pos; i++ {
			sum += int(d[i]-'0') * (pos + 1 - i)
		}
		rem := (sum * 10) % 11
		if rem == 10 {
			rem = 0
		}
		if rem != int(d[pos]-'0') {
			return false
		}
	}
	return true
}

func validarCNPJ(d string) bool {
	if len(d) != 14 || todosIguais(d) {
		return false
	}
	p1 := []int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	p2 := []int{6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	for idx, pesos := range [][]int{p1, p2} {
		sum := 0
		for i, w := range pesos {
			sum += int(d[i]-'0') * w
		}
		rem := sum % 11
		dig := 0
		if rem >= 2 {
			dig = 11 - rem
		}
		if dig != int(d[12+idx]-'0') {
			return false
		}
	}
	return true
}

// ValidarDataPlausivel verifica se uma data AAAA-MM-DD está na faixa
// plausível [1900-01-01, 2100-12-31] (protege contra datas corrompidas de
// sistemas legados como 1899-12-30 ou anos 3332/9201).
func ValidarDataPlausivel(raw string) bool {
	s := strings.TrimSpace(raw)
	if len(s) >= 10 {
		s = s[:10]
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return false
	}
	return t.Year() >= AnoMinimoPlausivel && t.Year() <= AnoMaximoPlausivel
}

func normalizarEValidar(dados map[string]any) (map[string]any, string) {
	norm := make(map[string]any, len(dados))
	var motivos []string
	for k, v := range dados {
		lk := strings.ToLower(strings.TrimSpace(k))
		if s, ok := v.(string); ok {
			s = strings.TrimSpace(s)
			if lk == "documento" || lk == "cpf" || lk == "cnpj" || lk == "cgccpf" {
				if s != "" {
					dig, valido := ValidarCPFOuCNPJ(s)
					norm[k] = dig
					if !valido {
						motivos = append(motivos, fmt.Sprintf("%s inválido (%q)", k, s))
					}
					continue
				}
			}
			if lk == "data" || lk == "nascimento" || strings.HasPrefix(lk, "data_") || strings.HasPrefix(lk, "dt_") {
				if s != "" && !ValidarDataPlausivel(s) {
					motivos = append(motivos, fmt.Sprintf("%s fora da faixa plausível (%q)", k, s))
				}
			}
			norm[k] = s
			continue
		}
		norm[k] = v
	}
	return norm, strings.Join(motivos, "; ")
}

// PrepararLote grava os itens em staging, aplica normalização e separa
// inconsistências em quarentena auditável.
func (s *Store) PrepararLote(ctx context.Context, req PrepararPedido) (Lote, error) {
	origem := strings.TrimSpace(req.Origem)
	destino := strings.TrimSpace(req.EntidadeDestino)
	if origem == "" || destino == "" || len(req.Itens) == 0 {
		return Lote{}, fmt.Errorf("%w: origem, entidade_destino e itens são obrigatórios", ErrInvalido)
	}

	var lote Lote
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		lote, err = prepararTx(ctx, tx, origem, destino, req)
		return err
	})
	return lote, err
}

// prepararTx grava o lote e os itens na transação recebida.
func prepararTx(ctx context.Context, tx database.DBTX, origem, destino string, req PrepararPedido) (Lote, error) {
	var lote Lote
	if err := tx.QueryRow(ctx, `
		INSERT INTO public.importador_lotes (origem, entidade_destino, status, total_linhas, criado_por)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, origem, entidade_destino, status, total_linhas, total_validas, total_quarentena, total_efetivadas, resumo, criado_por, created_at, updated_at`,
		origem, destino, StatusValidado, len(req.Itens), req.CriadoPor).
		Scan(&lote.ID, &lote.Origem, &lote.EntidadeDestino, &lote.Status,
			&lote.TotalLinhas, &lote.TotalValidas, &lote.TotalQuarentena, &lote.TotalEfetivadas,
			&lote.Resumo, &lote.CriadoPor, &lote.CreatedAt, &lote.UpdatedAt); err != nil {
		return Lote{}, fmt.Errorf("importador: criar lote: %w", err)
	}

	vistas := map[string]bool{}
	validas, quarentena := 0, 0
	for i, item := range req.Itens {
		chave := strings.TrimSpace(item.ChaveOrigem)
		norm, motivo := normalizarEValidar(item.Dados)
		if chave != "" {
			if vistas[chave] {
				if motivo != "" {
					motivo += "; "
				}
				motivo += fmt.Sprintf("chave duplicada no lote (%s)", chave)
			}
			vistas[chave] = true
		}
		st := ItemValido
		if motivo != "" {
			st = ItemQuarentena
			quarentena++
		} else {
			validas++
		}
		rawJSON, _ := json.Marshal(item.Dados)
		normJSON, _ := json.Marshal(norm)
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.importador_itens (lote_id, linha, chave_origem, payload, normalizado, status, motivo_quarentena)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			lote.ID, i+1, chave, rawJSON, normJSON, st, motivo); err != nil {
			return Lote{}, fmt.Errorf("importador: gravar linha %d: %w", i+1, err)
		}
	}

	resumo, _ := json.Marshal(map[string]any{
		"total_linhas":     len(req.Itens),
		"total_validas":    validas,
		"total_quarentena": quarentena,
	})
	err := tx.QueryRow(ctx, `
		UPDATE public.importador_lotes
		SET total_validas = $2, total_quarentena = $3, resumo = $4, updated_at = now()
		WHERE id = $1
		RETURNING id, origem, entidade_destino, status, total_linhas, total_validas, total_quarentena, total_efetivadas, resumo, criado_por, created_at, updated_at`,
		lote.ID, validas, quarentena, resumo).
		Scan(&lote.ID, &lote.Origem, &lote.EntidadeDestino, &lote.Status,
			&lote.TotalLinhas, &lote.TotalValidas, &lote.TotalQuarentena, &lote.TotalEfetivadas,
			&lote.Resumo, &lote.CriadoPor, &lote.CreatedAt, &lote.UpdatedAt)
	return lote, err
}

// EfetivarLote aplica os itens válidos de forma idempotente (itens em
// quarentena nunca são carregados; itens já efetivados não são duplicados).
// Recusa efetivação sem executor registrado para a entidade de destino.
func (s *Store) EfetivarLote(ctx context.Context, loteID uuid.UUID, exec Executor) (Lote, error) {
	var lote Lote
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		lote, err = s.efetivarTx(ctx, tx, loteID, exec)
		return err
	})
	return lote, err
}

// efetivarTx aplica os itens válidos do lote na transação recebida.
func (s *Store) efetivarTx(ctx context.Context, tx pgx.Tx, loteID uuid.UUID, exec Executor) (Lote, error) {
	var lote Lote
	if err := tx.QueryRow(ctx, `
		SELECT id, origem, entidade_destino, status, total_linhas, total_validas, total_quarentena, total_efetivadas, resumo, criado_por, created_at, updated_at
		FROM public.importador_lotes WHERE id = $1 FOR UPDATE`, loteID).
		Scan(&lote.ID, &lote.Origem, &lote.EntidadeDestino, &lote.Status,
			&lote.TotalLinhas, &lote.TotalValidas, &lote.TotalQuarentena, &lote.TotalEfetivadas,
			&lote.Resumo, &lote.CriadoPor, &lote.CreatedAt, &lote.UpdatedAt); err != nil {
		if database.IsNoRows(err) {
			return Lote{}, ErrNaoEncontrado
		}
		return Lote{}, fmt.Errorf("importador: obter lote: %w", err)
	}
	if exec == nil {
		exec = s.executores[strings.ToLower(strings.TrimSpace(lote.EntidadeDestino))]
	}
	if exec == nil {
		return Lote{}, fmt.Errorf("%w: nenhum executor registrado para efetivar a entidade %q", ErrInvalido, lote.EntidadeDestino)
	}

	rows, err := tx.Query(ctx, `
		SELECT id, normalizado FROM public.importador_itens
		WHERE lote_id = $1 AND status = $2
		ORDER BY linha`, loteID, ItemValido)
	if err != nil {
		return Lote{}, fmt.Errorf("importador: listar válidos: %w", err)
	}
	type pendente struct {
		id   uuid.UUID
		norm map[string]any
	}
	var lista []pendente
	for rows.Next() {
		var pid uuid.UUID
		var raw []byte
		if err := rows.Scan(&pid, &raw); err != nil {
			rows.Close()
			return Lote{}, err
		}
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		lista = append(lista, pendente{id: pid, norm: m})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Lote{}, err
	}

	novos := 0
	for _, p := range lista {
		destID, err := exec(ctx, tx, lote.EntidadeDestino, p.norm)
		if err != nil {
			return Lote{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public.importador_itens SET status = $2, destino_id = $3 WHERE id = $1`,
			p.id, ItemEfetivado, destID); err != nil {
			return Lote{}, err
		}
		novos++
	}

	err = tx.QueryRow(ctx, `
		UPDATE public.importador_lotes
		SET status = $2, total_efetivadas = total_efetivadas + $3, updated_at = now()
		WHERE id = $1
		RETURNING id, origem, entidade_destino, status, total_linhas, total_validas, total_quarentena, total_efetivadas, resumo, criado_por, created_at, updated_at`,
		loteID, StatusEfetivado, novos).
		Scan(&lote.ID, &lote.Origem, &lote.EntidadeDestino, &lote.Status,
			&lote.TotalLinhas, &lote.TotalValidas, &lote.TotalQuarentena, &lote.TotalEfetivadas,
			&lote.Resumo, &lote.CriadoPor, &lote.CreatedAt, &lote.UpdatedAt)
	return lote, err
}

// ListarLotes devolve os lotes do cliente atual.
func (s *Store) ListarLotes(ctx context.Context) ([]Lote, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, origem, entidade_destino, status, total_linhas, total_validas, total_quarentena, total_efetivadas, resumo, criado_por, created_at, updated_at
		FROM public.importador_lotes ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		return nil, fmt.Errorf("importador: listar lotes: %w", err)
	}
	defer rows.Close()
	out := []Lote{}
	for rows.Next() {
		var l Lote
		if err := rows.Scan(&l.ID, &l.Origem, &l.EntidadeDestino, &l.Status,
			&l.TotalLinhas, &l.TotalValidas, &l.TotalQuarentena, &l.TotalEfetivadas,
			&l.Resumo, &l.CriadoPor, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ObterLote busca um lote pelo ID.
func (s *Store) ObterLote(ctx context.Context, id uuid.UUID) (Lote, error) {
	var l Lote
	err := s.db.QueryRow(ctx, `
		SELECT id, origem, entidade_destino, status, total_linhas, total_validas, total_quarentena, total_efetivadas, resumo, criado_por, created_at, updated_at
		FROM public.importador_lotes WHERE id = $1`, id).
		Scan(&l.ID, &l.Origem, &l.EntidadeDestino, &l.Status,
			&l.TotalLinhas, &l.TotalValidas, &l.TotalQuarentena, &l.TotalEfetivadas,
			&l.Resumo, &l.CriadoPor, &l.CreatedAt, &l.UpdatedAt)
	if database.IsNoRows(err) {
		return Lote{}, ErrNaoEncontrado
	}
	return l, err
}

// ListarItens lista itens de um lote (filtrável por status, ex.: "quarentena").
func (s *Store) ListarItens(ctx context.Context, loteID uuid.UUID, status string) ([]Item, error) {
	if _, err := s.ObterLote(ctx, loteID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, lote_id, linha, chave_origem, payload, normalizado, status, motivo_quarentena, destino_id, created_at
		FROM public.importador_itens
		WHERE lote_id = $1 AND ($2 = '' OR status = $2)
		ORDER BY linha LIMIT 500`, loteID, strings.TrimSpace(status))
	if err != nil {
		return nil, fmt.Errorf("importador: listar itens: %w", err)
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.LoteID, &it.Linha, &it.ChaveOrigem,
			&it.Payload, &it.Normalizado, &it.Status, &it.MotivoQuarentena, &it.DestinoID, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
