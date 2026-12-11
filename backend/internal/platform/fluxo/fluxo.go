// Package fluxo implementa o motor genérico de fluxo e aprovação na
// plataforma (ADR 091, entrega 0.5): etapas por papel, prazo em dias úteis,
// alçada por valor, delegação com vigência e decisão na mesma transação do
// módulo consumidor (ADR 016).
package fluxo

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/calendario"
	"github.com/yurythx/scap/internal/platform/database"
)

const (
	AprovadorChefiaImediata = "chefia_imediata"
	AprovadorPerfilUnidade  = "perfil_unidade"
	AprovadorUsuario        = "usuario"

	AoVencerAvisar  = "avisar"
	AoVencerEscalar = "escalar"
	AoVencerSeguir  = "seguir"

	StatusEmAndamento = "em_andamento"
	StatusAprovado    = "aprovado"
	StatusRecusado    = "recusado"
	StatusCancelado   = "cancelado"

	DecisaoAprovado = "aprovado"
	DecisaoRecusado = "recusado"
)

var (
	ErrNaoEncontrado = errors.New("fluxo: registro não encontrado")
	ErrInvalido      = errors.New("fluxo: configuração ou operação inválida")
	ErrNaoAutorizado = errors.New("fluxo: usuário não autorizado a decidir esta etapa")
	ErrEncerrado     = errors.New("fluxo: instância já encerrada")

	tipoRe = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,60}$`)
)

// Etapa define um passo configurável de aprovação.
type Etapa struct {
	ID             uuid.UUID `json:"id,omitempty"`
	Ordem          int       `json:"ordem"`
	Nome           string    `json:"nome"`
	AprovadorTipo  string    `json:"aprovador_tipo"`
	AprovadorRef   string    `json:"aprovador_ref,omitempty"`
	PrazoDiasUteis int       `json:"prazo_dias_uteis"`
	AlcadaValorMin *float64  `json:"alcada_valor_min,omitempty"`
	AoVencer       string    `json:"ao_vencer"`
}

// Definicao é um fluxo configurado por tipo (ex.: "rh.ferias", "almoxarifado.requisicao").
type Definicao struct {
	ID        uuid.UUID `json:"id"`
	Tipo      string    `json:"tipo"`
	Nome      string    `json:"nome"`
	Descricao string    `json:"descricao"`
	Ativo     bool      `json:"ativo"`
	Etapas    []Etapa   `json:"etapas"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Delegacao autoriza outro usuário a decidir em nome do titular durante um período.
type Delegacao struct {
	ID          uuid.UUID `json:"id"`
	DeleganteID uuid.UUID `json:"delegante_id"`
	DelegadoID  uuid.UUID `json:"delegado_id"`
	Tipo        string    `json:"tipo"`
	Inicio      string    `json:"inicio"` // AAAA-MM-DD
	Fim         string    `json:"fim"`    // AAAA-MM-DD
	Ativo       bool      `json:"ativo"`
	CreatedAt   time.Time `json:"created_at"`
}

// DecisaoRegistro registra cada aprovação ou recusa (com delegação, quando houver).
type DecisaoRegistro struct {
	ID                  uuid.UUID  `json:"id"`
	Ordem               int        `json:"ordem"`
	EtapaNome           string     `json:"etapa_nome"`
	AprovadorEsperadoID *uuid.UUID `json:"aprovador_esperado_id,omitempty"`
	DecididoPorID       uuid.UUID  `json:"decidido_por_id"`
	EmNomeDeID          *uuid.UUID `json:"em_nome_de_id,omitempty"`
	Decisao             string     `json:"decisao"`
	Justificativa       string     `json:"justificativa"`
	PrazoEm             *time.Time `json:"prazo_em,omitempty"`
	DecididoEm          time.Time  `json:"decidido_em"`
}

// Instancia representa um fluxo em execução ou concluído para um fato de negócio.
type Instancia struct {
	ID            uuid.UUID         `json:"id"`
	DefinicaoID   uuid.UUID         `json:"definicao_id"`
	Tipo          string            `json:"tipo"`
	ReferenciaID  string            `json:"referencia_id"`
	SolicitanteID uuid.UUID         `json:"solicitante_id"`
	UnidadeID     *uuid.UUID        `json:"unidade_id,omitempty"`
	Valor         *float64          `json:"valor,omitempty"`
	EtapaAtual    int               `json:"etapa_atual"`
	Status        string            `json:"status"`
	Decisoes      []DecisaoRegistro `json:"decisoes"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// IniciarPedido traz os dados do módulo consumidor ao abrir um fluxo.
type IniciarPedido struct {
	Tipo          string
	ReferenciaID  string
	SolicitanteID uuid.UUID
	UnidadeID     *uuid.UUID
	Valor         *float64
}

// ResolvedorChefia resolve a chefia imediata de um usuário (ADR 090).
type ResolvedorChefia func(ctx context.Context, solicitanteID uuid.UUID) (uuid.UUID, error)

// Store gerencia definições, delegações e instâncias do motor de fluxo.
type Store struct {
	pool           *pgxpool.Pool
	db             database.DBTX // leituras avulsas (o pool, em produção)
	resolverChefia ResolvedorChefia
}

// NewStore cria o motor de fluxo.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool, db: pool} }

// WithChefia injeta o resolvedor de chefia imediata (porta da 0.12).
func (s *Store) WithChefia(fn ResolvedorChefia) *Store {
	s.resolverChefia = fn
	return s
}

func validarEtapa(e Etapa) error {
	if strings.TrimSpace(e.Nome) == "" {
		return fmt.Errorf("%w: nome da etapa obrigatório", ErrInvalido)
	}
	switch e.AprovadorTipo {
	case AprovadorChefiaImediata, AprovadorPerfilUnidade, AprovadorUsuario:
	default:
		return fmt.Errorf("%w: aprovador_tipo inválido %q", ErrInvalido, e.AprovadorTipo)
	}
	if e.AprovadorTipo != AprovadorChefiaImediata && strings.TrimSpace(e.AprovadorRef) == "" {
		return fmt.Errorf("%w: aprovador_ref obrigatório para %s", ErrInvalido, e.AprovadorTipo)
	}
	if e.PrazoDiasUteis < 0 {
		return fmt.Errorf("%w: prazo negativo", ErrInvalido)
	}
	switch e.AoVencer {
	case "", AoVencerAvisar, AoVencerEscalar, AoVencerSeguir:
	default:
		return fmt.Errorf("%w: ao_vencer inválido %q", ErrInvalido, e.AoVencer)
	}
	return nil
}

// SalvarDefinicao cria ou substitui a definição de fluxo e suas etapas.
func (s *Store) SalvarDefinicao(ctx context.Context, def Definicao) (Definicao, error) {
	def.Tipo = strings.TrimSpace(def.Tipo)
	def.Nome = strings.TrimSpace(def.Nome)
	if !tipoRe.MatchString(def.Tipo) {
		return Definicao{}, fmt.Errorf("%w: tipo inválido %q", ErrInvalido, def.Tipo)
	}
	if def.Nome == "" {
		return Definicao{}, fmt.Errorf("%w: nome obrigatório", ErrInvalido)
	}
	if len(def.Etapas) == 0 {
		return Definicao{}, fmt.Errorf("%w: informe ao menos uma etapa", ErrInvalido)
	}
	for i := range def.Etapas {
		if err := validarEtapa(def.Etapas[i]); err != nil {
			return Definicao{}, err
		}
		if def.Etapas[i].AoVencer == "" {
			def.Etapas[i].AoVencer = AoVencerAvisar
		}
		def.Etapas[i].Ordem = i + 1
	}

	var out Definicao
	err := database.WithTx(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = salvarDefinicaoTx(ctx, tx, def)
		return err
	})
	return out, err
}

// salvarDefinicaoTx grava a definição e troca as etapas na transação recebida.
func salvarDefinicaoTx(ctx context.Context, tx database.DBTX, def Definicao) (Definicao, error) {
	var out Definicao
	if err := tx.QueryRow(ctx, `
		INSERT INTO public.fluxo_definicoes (tipo, nome, descricao, ativo)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (cliente_id, tipo) DO UPDATE SET
			nome = EXCLUDED.nome,
			descricao = EXCLUDED.descricao,
			ativo = EXCLUDED.ativo,
			updated_at = now()
		RETURNING id, tipo, nome, descricao, ativo, created_at, updated_at`,
		def.Tipo, def.Nome, strings.TrimSpace(def.Descricao), def.Ativo).
		Scan(&out.ID, &out.Tipo, &out.Nome, &out.Descricao, &out.Ativo, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return Definicao{}, fmt.Errorf("fluxo: salvar definição: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.fluxo_etapas WHERE definicao_id = $1`, out.ID); err != nil {
		return Definicao{}, fmt.Errorf("fluxo: limpar etapas: %w", err)
	}
	out.Etapas = make([]Etapa, 0, len(def.Etapas))
	for _, et := range def.Etapas {
		var saved Etapa
		if err := tx.QueryRow(ctx, `
			INSERT INTO public.fluxo_etapas (definicao_id, ordem, nome, aprovador_tipo, aprovador_ref, prazo_dias_uteis, alcada_valor_min, ao_vencer)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id, ordem, nome, aprovador_tipo, aprovador_ref, prazo_dias_uteis, alcada_valor_min, ao_vencer`,
			out.ID, et.Ordem, strings.TrimSpace(et.Nome), et.AprovadorTipo, strings.TrimSpace(et.AprovadorRef),
			et.PrazoDiasUteis, et.AlcadaValorMin, et.AoVencer).
			Scan(&saved.ID, &saved.Ordem, &saved.Nome, &saved.AprovadorTipo, &saved.AprovadorRef,
				&saved.PrazoDiasUteis, &saved.AlcadaValorMin, &saved.AoVencer); err != nil {
			return Definicao{}, fmt.Errorf("fluxo: gravar etapa %d: %w", et.Ordem, err)
		}
		out.Etapas = append(out.Etapas, saved)
	}
	return out, nil
}

func listarEtapas(ctx context.Context, db database.DBTX, defID uuid.UUID) ([]Etapa, error) {
	rows, err := db.Query(ctx, `
		SELECT id, ordem, nome, aprovador_tipo, aprovador_ref, prazo_dias_uteis, alcada_valor_min, ao_vencer
		FROM public.fluxo_etapas
		WHERE definicao_id = $1
		ORDER BY ordem`, defID)
	if err != nil {
		return nil, fmt.Errorf("fluxo: listar etapas: %w", err)
	}
	defer rows.Close()
	out := []Etapa{}
	for rows.Next() {
		var e Etapa
		if err := rows.Scan(&e.ID, &e.Ordem, &e.Nome, &e.AprovadorTipo, &e.AprovadorRef,
			&e.PrazoDiasUteis, &e.AlcadaValorMin, &e.AoVencer); err != nil {
			return nil, fmt.Errorf("fluxo: ler etapa: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListarDefinicoes devolve todas as definições do cliente atual.
func (s *Store) ListarDefinicoes(ctx context.Context) ([]Definicao, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, tipo, nome, descricao, ativo, created_at, updated_at
		FROM public.fluxo_definicoes
		ORDER BY tipo`)
	if err != nil {
		return nil, fmt.Errorf("fluxo: listar definições: %w", err)
	}
	defer rows.Close()
	out := []Definicao{}
	for rows.Next() {
		var d Definicao
		if err := rows.Scan(&d.ID, &d.Tipo, &d.Nome, &d.Descricao, &d.Ativo, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("fluxo: ler definição: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		etapas, err := listarEtapas(ctx, s.db, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Etapas = etapas
	}
	return out, nil
}

// ObterDefinicao busca uma definição ativa pelo tipo.
func (s *Store) ObterDefinicao(ctx context.Context, db database.DBTX, tipo string) (Definicao, error) {
	var d Definicao
	err := db.QueryRow(ctx, `
		SELECT id, tipo, nome, descricao, ativo, created_at, updated_at
		FROM public.fluxo_definicoes
		WHERE tipo = $1`, strings.TrimSpace(tipo)).
		Scan(&d.ID, &d.Tipo, &d.Nome, &d.Descricao, &d.Ativo, &d.CreatedAt, &d.UpdatedAt)
	if database.IsNoRows(err) {
		return Definicao{}, ErrNaoEncontrado
	}
	if err != nil {
		return Definicao{}, fmt.Errorf("fluxo: obter definição: %w", err)
	}
	etapas, err := listarEtapas(ctx, db, d.ID)
	if err != nil {
		return Definicao{}, err
	}
	d.Etapas = etapas
	return d, nil
}

// CriarDelegacao registra uma delegação com vigência.
func (s *Store) CriarDelegacao(ctx context.Context, d Delegacao) (Delegacao, error) {
	if d.DeleganteID == uuid.Nil || d.DelegadoID == uuid.Nil || d.DeleganteID == d.DelegadoID {
		return Delegacao{}, fmt.Errorf("%w: delegante e delegado devem ser usuários distintos", ErrInvalido)
	}
	ini, err1 := time.Parse("2006-01-02", d.Inicio)
	fim, err2 := time.Parse("2006-01-02", d.Fim)
	if err1 != nil || err2 != nil || fim.Before(ini) {
		return Delegacao{}, fmt.Errorf("%w: período de vigência inválido", ErrInvalido)
	}
	var out Delegacao
	var iniDB, fimDB time.Time
	err := s.db.QueryRow(ctx, `
		INSERT INTO public.fluxo_delegacoes (delegante_id, delegado_id, tipo, inicio, fim, ativo)
		VALUES ($1, $2, $3, $4, $5, true)
		RETURNING id, delegante_id, delegado_id, tipo, inicio, fim, ativo, created_at`,
		d.DeleganteID, d.DelegadoID, strings.TrimSpace(d.Tipo), ini, fim).
		Scan(&out.ID, &out.DeleganteID, &out.DelegadoID, &out.Tipo, &iniDB, &fimDB, &out.Ativo, &out.CreatedAt)
	if database.IsForeignKeyViolation(err) {
		return Delegacao{}, fmt.Errorf("%w: delegante ou delegado não é usuário cadastrado", ErrInvalido)
	}
	if err != nil {
		return Delegacao{}, fmt.Errorf("fluxo: criar delegação: %w", err)
	}
	out.Inicio = iniDB.Format("2006-01-02")
	out.Fim = fimDB.Format("2006-01-02")
	return out, nil
}

// ListarDelegacoes lista delegações do usuário (como delegante ou delegado).
func (s *Store) ListarDelegacoes(ctx context.Context, userID uuid.UUID) ([]Delegacao, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, delegante_id, delegado_id, tipo, inicio, fim, ativo, created_at
		FROM public.fluxo_delegacoes
		WHERE delegante_id = $1 OR delegado_id = $1
		ORDER BY inicio DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("fluxo: listar delegações: %w", err)
	}
	defer rows.Close()
	out := []Delegacao{}
	for rows.Next() {
		var d Delegacao
		var iniDB, fimDB time.Time
		if err := rows.Scan(&d.ID, &d.DeleganteID, &d.DelegadoID, &d.Tipo, &iniDB, &fimDB, &d.Ativo, &d.CreatedAt); err != nil {
			return nil, fmt.Errorf("fluxo: ler delegação: %w", err)
		}
		d.Inicio = iniDB.Format("2006-01-02")
		d.Fim = fimDB.Format("2006-01-02")
		out = append(out, d)
	}
	return out, rows.Err()
}

func etapaAplica(e Etapa, valor *float64) bool {
	if e.AlcadaValorMin == nil {
		return true
	}
	if valor == nil {
		return false
	}
	return *valor >= *e.AlcadaValorMin
}

func proximaEtapaAplicavel(etapas []Etapa, aPartirDe int, valor *float64) *Etapa {
	for i := range etapas {
		if etapas[i].Ordem >= aPartirDe && etapaAplica(etapas[i], valor) {
			return &etapas[i]
		}
	}
	return nil
}

// Iniciar abre uma instância de fluxo na mesma transação do módulo consumidor (ADR 016).
func (s *Store) Iniciar(ctx context.Context, db database.DBTX, req IniciarPedido) (Instancia, error) {
	if strings.TrimSpace(req.ReferenciaID) == "" || req.SolicitanteID == uuid.Nil {
		return Instancia{}, fmt.Errorf("%w: referencia_id e solicitante_id são obrigatórios", ErrInvalido)
	}
	def, err := s.ObterDefinicao(ctx, db, req.Tipo)
	if err != nil {
		return Instancia{}, err
	}
	if !def.Ativo {
		return Instancia{}, fmt.Errorf("%w: definição de fluxo inativa", ErrInvalido)
	}
	primeira := proximaEtapaAplicavel(def.Etapas, 1, req.Valor)
	status := StatusEmAndamento
	etapaAtual := 1
	if primeira == nil {
		status = StatusAprovado
		etapaAtual = 0
	} else {
		etapaAtual = primeira.Ordem
	}
	var inst Instancia
	err = db.QueryRow(ctx, `
		INSERT INTO public.fluxo_instancias (definicao_id, tipo, referencia_id, solicitante_id, unidade_id, valor, etapa_atual, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, definicao_id, tipo, referencia_id, solicitante_id, unidade_id, valor, etapa_atual, status, created_at, updated_at`,
		def.ID, def.Tipo, strings.TrimSpace(req.ReferenciaID), req.SolicitanteID, req.UnidadeID, req.Valor, etapaAtual, status).
		Scan(&inst.ID, &inst.DefinicaoID, &inst.Tipo, &inst.ReferenciaID, &inst.SolicitanteID,
			&inst.UnidadeID, &inst.Valor, &inst.EtapaAtual, &inst.Status, &inst.CreatedAt, &inst.UpdatedAt)
	if err != nil {
		return Instancia{}, fmt.Errorf("fluxo: iniciar instância: %w", err)
	}
	inst.Decisoes = []DecisaoRegistro{}
	return inst, nil
}

// Decidir registra aprovação ou recusa na mesma transação do fato (ADR 091 §4),
// resolvendo papel esperado e delegação vigente (ADR 091 §3).
func (s *Store) Decidir(ctx context.Context, db database.DBTX, instanciaID, atorID uuid.UUID, decisao, justificativa string) (Instancia, error) {
	if decisao != DecisaoAprovado && decisao != DecisaoRecusado {
		return Instancia{}, fmt.Errorf("%w: decisão inválida %q", ErrInvalido, decisao)
	}
	if decisao == DecisaoRecusado && strings.TrimSpace(justificativa) == "" {
		return Instancia{}, fmt.Errorf("%w: recusa exige justificativa", ErrInvalido)
	}
	inst, err := s.obterInstancia(ctx, db, instanciaID, true)
	if err != nil {
		return Instancia{}, err
	}
	if inst.Status != StatusEmAndamento {
		return Instancia{}, ErrEncerrado
	}
	if atorID == inst.SolicitanteID {
		return Instancia{}, ErrNaoAutorizado
	}
	etapas, err := listarEtapas(ctx, db, inst.DefinicaoID)
	if err != nil {
		return Instancia{}, err
	}
	etapa := proximaEtapaAplicavel(etapas, inst.EtapaAtual, inst.Valor)
	if etapa == nil {
		return Instancia{}, ErrEncerrado
	}

	var esperado *uuid.UUID
	var emNomeDe *uuid.UUID
	switch etapa.AprovadorTipo {
	case AprovadorUsuario:
		uid, err := uuid.Parse(etapa.AprovadorRef)
		if err != nil {
			return Instancia{}, fmt.Errorf("%w: aprovador_ref inválido", ErrInvalido)
		}
		esperado = &uid
	case AprovadorChefiaImediata:
		if s.resolverChefia == nil {
			return Instancia{}, ErrNaoAutorizado
		}
		cid, err := s.resolverChefia(ctx, inst.SolicitanteID)
		if err != nil || cid == uuid.Nil {
			return Instancia{}, ErrNaoAutorizado
		}
		esperado = &cid
	case AprovadorPerfilUnidade:
		// Resolvido por permissão/perfil no módulo consumidor; registra quem decidiu.
	}

	if esperado != nil && *esperado != atorID {
		// Verifica delegação vigente do titular esperado para o ator.
		var delegou bool
		if err := db.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM public.fluxo_delegacoes
				WHERE delegante_id = $1
				  AND delegado_id = $2
				  AND ativo
				  AND (tipo = '' OR tipo = $3)
				  AND CURRENT_DATE BETWEEN inicio AND fim
			)`, *esperado, atorID, inst.Tipo).Scan(&delegou); err != nil {
			return Instancia{}, fmt.Errorf("fluxo: conferir delegação: %w", err)
		}
		if !delegou {
			return Instancia{}, ErrNaoAutorizado
		}
		emNomeDe = esperado
	}

	var prazoEm *time.Time
	if etapa.PrazoDiasUteis > 0 {
		de := inst.UpdatedAt.AddDate(0, 0, 1).Format(time.DateOnly)
		ate := inst.UpdatedAt.AddDate(0, 0, etapa.PrazoDiasUteis*3+14).Format(time.DateOnly)
		feriados, err := carregarFeriados(ctx, db, inst.UnidadeID, de, ate)
		if err != nil {
			return Instancia{}, fmt.Errorf("fluxo: carregar feriados: %w", err)
		}
		t := somarDiasUteis(inst.UpdatedAt, etapa.PrazoDiasUteis, feriados)
		prazoEm = &t
	}

	if _, err := db.Exec(ctx, `
		INSERT INTO public.fluxo_decisoes (instancia_id, ordem, etapa_nome, aprovador_esperado_id, decidido_por_id, em_nome_de_id, decisao, justificativa, prazo_em)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		inst.ID, etapa.Ordem, etapa.Nome, esperado, atorID, emNomeDe, decisao, strings.TrimSpace(justificativa), prazoEm); err != nil {
		return Instancia{}, fmt.Errorf("fluxo: gravar decisão: %w", err)
	}

	novoStatus := StatusRecusado
	novaEtapa := etapa.Ordem
	if decisao == DecisaoAprovado {
		prox := proximaEtapaAplicavel(etapas, etapa.Ordem+1, inst.Valor)
		if prox == nil {
			novoStatus = StatusAprovado
		} else {
			novoStatus = StatusEmAndamento
			novaEtapa = prox.Ordem
		}
	}
	if _, err := db.Exec(ctx, `
		UPDATE public.fluxo_instancias
		SET status = $2, etapa_atual = $3, updated_at = now()
		WHERE id = $1`, inst.ID, novoStatus, novaEtapa); err != nil {
		return Instancia{}, fmt.Errorf("fluxo: atualizar instância: %w", err)
	}
	return s.ObterInstancia(ctx, db, inst.ID)
}

// ObterInstancia carrega a instância e o histórico completo de decisões.
func (s *Store) ObterInstancia(ctx context.Context, db database.DBTX, id uuid.UUID) (Instancia, error) {
	return s.obterInstancia(ctx, db, id, false)
}

func (s *Store) obterInstancia(ctx context.Context, db database.DBTX, id uuid.UUID, forUpdate bool) (Instancia, error) {
	q := `
		SELECT id, definicao_id, tipo, referencia_id, solicitante_id, unidade_id, valor, etapa_atual, status, created_at, updated_at
		FROM public.fluxo_instancias
		WHERE id = $1`
	if forUpdate {
		q += " FOR UPDATE"
	}
	var inst Instancia
	err := db.QueryRow(ctx, q, id).
		Scan(&inst.ID, &inst.DefinicaoID, &inst.Tipo, &inst.ReferenciaID, &inst.SolicitanteID,
			&inst.UnidadeID, &inst.Valor, &inst.EtapaAtual, &inst.Status, &inst.CreatedAt, &inst.UpdatedAt)
	if database.IsNoRows(err) {
		return Instancia{}, ErrNaoEncontrado
	}
	if err != nil {
		return Instancia{}, fmt.Errorf("fluxo: obter instância: %w", err)
	}
	rows, err := db.Query(ctx, `
		SELECT id, ordem, etapa_nome, aprovador_esperado_id, decidido_por_id, em_nome_de_id, decisao, justificativa, prazo_em, decidido_em
		FROM public.fluxo_decisoes
		WHERE instancia_id = $1
		ORDER BY ordem, decidido_em`, id)
	if err != nil {
		return Instancia{}, fmt.Errorf("fluxo: listar decisões: %w", err)
	}
	defer rows.Close()
	inst.Decisoes = []DecisaoRegistro{}
	for rows.Next() {
		var r DecisaoRegistro
		if err := rows.Scan(&r.ID, &r.Ordem, &r.EtapaNome, &r.AprovadorEsperadoID,
			&r.DecididoPorID, &r.EmNomeDeID, &r.Decisao, &r.Justificativa, &r.PrazoEm, &r.DecididoEm); err != nil {
			return Instancia{}, fmt.Errorf("fluxo: ler decisão: %w", err)
		}
		inst.Decisoes = append(inst.Decisoes, r)
	}
	return inst, rows.Err()
}

// carregarFeriados combina os feriados nacionais calculados (calendario)
// com os feriados cadastrados em public.feriados para o órgão e a unidade
// (e suas unidades superiores na árvore).
func carregarFeriados(ctx context.Context, db database.DBTX, unidadeID *uuid.UUID, de, ate string) (map[string]bool, error) {
	feriados := map[string]bool{}
	for _, f := range calendario.NacionaisEntre(de, ate) {
		feriados[f.Data] = true
	}
	rows, err := db.Query(ctx, `
		WITH RECURSIVE acima (id, nivel) AS (
			SELECT $1::uuid, 0 WHERE $1::uuid IS NOT NULL
			UNION ALL
			SELECT u.parent_id, a.nivel + 1 FROM public.unidades u JOIN acima a ON u.id = a.id
			WHERE u.parent_id IS NOT NULL AND a.nivel < 32
		)
		SELECT to_char(data, 'YYYY-MM-DD')
		FROM public.feriados
		WHERE (unidade_id IS NULL OR unidade_id IN (SELECT id FROM acima))
		  AND data BETWEEN $2::date AND $3::date`, unidadeID, de, ate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var dia string
		if err := rows.Scan(&dia); err != nil {
			return nil, err
		}
		feriados[dia] = true
	}
	return feriados, rows.Err()
}

func somarDiasUteis(inicio time.Time, dias int, feriados map[string]bool) time.Time {
	cur := inicio
	for adicionados := 0; adicionados < dias; {
		cur = cur.AddDate(0, 0, 1)
		if cur.Weekday() == time.Saturday || cur.Weekday() == time.Sunday {
			continue
		}
		if feriados[cur.Format(time.DateOnly)] {
			continue
		}
		adicionados++
	}
	return cur
}
