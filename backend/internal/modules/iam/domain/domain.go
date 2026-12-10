// Package domain define o modelo do módulo núcleo IAM & Usuários: a
// estrutura organizacional multi-escopo, os Perfis de permissão, o
// mapeamento de grupos do AD e as lotações de cada usuário.
package domain

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/platform/database"
)

var (
	ErrNotFound         = errors.New("iam: registro não encontrado")
	ErrConflict         = errors.New("iam: registro duplicado")
	ErrSystemProfile    = errors.New("iam: perfil de sistema não pode ser removido")
	ErrInvalidPermision = errors.New("iam: permissão inválida")
	ErrInvalidScope     = errors.New("iam: escopo organizacional inconsistente")
	ErrInUse            = errors.New("iam: registro em uso")
)

// Regimes jurídicos de entidade (ADR 099).
const (
	RegimeAdministracaoDireta = "administracao_direta"
	RegimeAutarquiaFundacao   = "autarquia_fundacao"
	RegimeEmpresaEstatal      = "empresa_estatal"
	RegimeOrganizacaoPrivada  = "organizacao_privada"
)

// ValidRegime reporta se r é um regime jurídico aceito (ADR 099).
func ValidRegime(r string) bool {
	switch r {
	case RegimeAdministracaoDireta, RegimeAutarquiaFundacao, RegimeEmpresaEstatal, RegimeOrganizacaoPrivada:
		return true
	default:
		return false
	}
}

// Entidade é o tenant (órgão/empresa).
type Entidade struct {
	ID        uuid.UUID `json:"id"`
	Nome      string    `json:"nome"`
	Sigla     string    `json:"sigla"`
	Slug      string    `json:"slug"`
	Documento string    `json:"documento"`
	Regime    string    `json:"regime"`
	Ativo     bool      `json:"ativo"`
	DadosInstitucionais
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Unidade pertence a uma Entidade e pode ter unidade-mãe (hierarquia).
type Unidade struct {
	ID         uuid.UUID  `json:"id"`
	EntidadeID uuid.UUID  `json:"entidade_id"`
	ParentID   *uuid.UUID `json:"parent_id,omitempty"`
	Nome       string     `json:"nome"`
	Sigla      string     `json:"sigla"`
	Slug       string     `json:"slug"`
	ADGroup    string     `json:"ad_group"`
	Email      string     `json:"email"`
	Telefone   string     `json:"telefone"`
	Endereco   string     `json:"endereco"`
	Ativo      bool       `json:"ativo"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Departamento pertence a uma Unidade.
type Departamento struct {
	ID        uuid.UUID `json:"id"`
	UnidadeID uuid.UUID `json:"unidade_id"`
	Nome      string    `json:"nome"`
	Sigla     string    `json:"sigla"`
	Slug      string    `json:"slug"`
	ADGroup   string    `json:"ad_group"`
	Email     string    `json:"email"`
	Telefone  string    `json:"telefone"`
	Ativo     bool      `json:"ativo"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Perfil agrega permissões "recurso:ação".
type Perfil struct {
	ID         uuid.UUID `json:"id"`
	Slug       string    `json:"slug"`
	Nome       string    `json:"nome"`
	Descricao  string    `json:"descricao"`
	Permissoes []string  `json:"permissoes"`
	Sistema    bool      `json:"sistema"`
	Ativo      bool      `json:"ativo"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Scope é o escopo organizacional de uma lotação ou mapeamento.
type Scope struct {
	EntidadeID     *uuid.UUID `json:"entidade_id,omitempty"`
	UnidadeID      *uuid.UUID `json:"unidade_id,omitempty"`
	DepartamentoID *uuid.UUID `json:"departamento_id,omitempty"`
}

// ADMapping correlaciona um grupo do AD a um Perfil num escopo.
type ADMapping struct {
	ID         uuid.UUID `json:"id"`
	ADGroup    string    `json:"ad_group"`
	PerfilID   uuid.UUID `json:"perfil_id"`
	PerfilNome string    `json:"perfil_nome"`
	Scope
	ScopeLabel string    `json:"scope_label"`
	Descricao  string    `json:"descricao"`
	CreatedAt  time.Time `json:"created_at"`
	CreatedBy  string    `json:"created_by"`
}

// Lotacao é um perfil atribuído manualmente a um usuário num escopo.
type Lotacao struct {
	ID         uuid.UUID `json:"id"`
	UserID     uuid.UUID `json:"user_id"`
	PerfilID   uuid.UUID `json:"perfil_id"`
	PerfilNome string    `json:"perfil_nome"`
	Scope
	ScopeLabel string    `json:"scope_label"`
	Principal  bool      `json:"principal"`
	CreatedAt  time.Time `json:"created_at"`
	CreatedBy  string    `json:"created_by"`
}

// User é a visão administrativa de uma conta.
type User struct {
	ID          uuid.UUID  `json:"id"`
	Username    string     `json:"username"`
	Email       string     `json:"email"`
	DisplayName string     `json:"display_name"`
	Active      bool       `json:"active"`
	Federated   bool       `json:"federated"` // conta do Keycloak/AD
	LocalLogin  bool       `json:"local_login"`
	Roles       []string   `json:"roles"`
	Groups      []string   `json:"groups"`
	LockedUntil *time.Time `json:"locked_until,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	LastSeenAt  *time.Time `json:"last_seen_at,omitempty"`
	ADSyncedAt  *time.Time `json:"ad_synced_at,omitempty"`
}

// OrgTree é a estrutura organizacional aninhada.
type OrgTree struct {
	Entidade
	Unidades []OrgUnidade `json:"unidades"`
}

// OrgUnidade é uma unidade com seus departamentos.
type OrgUnidade struct {
	Unidade
	Departamentos []Departamento `json:"departamentos"`
}

var permissionPattern = regexp.MustCompile(`^(\*|[a-z_]+:(\*|[a-z_]+))$`)

// ValidPermission reporta se p segue o formato "recurso:ação".
func ValidPermission(p string) bool { return permissionPattern.MatchString(p) }

// UserFilter restringe a listagem de usuários.
type UserFilter struct {
	Query  string
	Active *bool
	// Area: nil = todas as contas (users:read global).
	Area *Area
}

// Area é onde uma administração delegada alcança (ADR 013). Uma conta está
// visível nela se tem alguma lotação (manual ou por grupo do AD) na área —
// ou nenhuma lotação, para poder ser lotada.
type Area struct {
	Entidades, Unidades, Departamentos []uuid.UUID
}

// Repository é a porta de persistência do IAM. Todo método recebe o DBTX
// para rodar dentro da transação que também grava a auditoria.
// UsuarioSSO é uma pessoa do SSO como a sincronização a traz (ADR 077):
// os mesmos dados que o token traria no primeiro login.
type UsuarioSSO struct {
	Subject  string
	Username string
	Email    string
	Nome     string
	Ativo    bool
	Grupos   []string
}

// SincronizacaoSSO é uma sincronização com o SSO: o relatório parcial é
// regravado a cada página, e o final, ao terminar (com o erro, se houve).
type SincronizacaoSSO struct {
	ID          uuid.UUID       `json:"id"`
	Em          time.Time       `json:"em"`
	BatidaEm    time.Time       `json:"batida_em"`
	TerminadaEm *time.Time      `json:"terminada_em,omitempty"`
	Relatorio   json.RawMessage `json:"relatorio"`
	Erro        string          `json:"erro,omitempty"`
}

// SemBatidaSSO é quanto uma sincronização fica sem gravar página antes de
// ser dada como abandonada (o processo caiu). Fica acima do tempo de uma
// chamada ao Keycloak, que pode levar 10 minutos.
const SemBatidaSSO = 20 * time.Minute

// SituacaoSSO é o estado da conta antes de gravar a pessoa do SSO.
type SituacaoSSO struct {
	Existe, Ativa, PeloSSO bool
}

// ResultadoSSO diz o que a gravação de uma pessoa fez.
type ResultadoSSO struct {
	Criado     bool
	Desativado bool
	// Reativado: a conta que o próprio SSO tinha desativado voltou.
	Reativado bool
}

type Repository interface {
	ListEntidades(ctx context.Context, db database.DBTX) ([]Entidade, error)
	GetEntidade(ctx context.Context, db database.DBTX, id uuid.UUID) (Entidade, error)
	UpsertEntidade(ctx context.Context, db database.DBTX, e Entidade) (Entidade, error)
	DeleteEntidade(ctx context.Context, db database.DBTX, id uuid.UUID) error

	ListUnidades(ctx context.Context, db database.DBTX, entidadeID *uuid.UUID) ([]Unidade, error)
	GetUnidade(ctx context.Context, db database.DBTX, id uuid.UUID) (Unidade, error)
	UpsertUnidade(ctx context.Context, db database.DBTX, u Unidade) (Unidade, error)
	UnidadeCreatesCycle(ctx context.Context, db database.DBTX, id, parentID uuid.UUID) (bool, error)
	DeleteUnidade(ctx context.Context, db database.DBTX, id uuid.UUID) error

	ListDepartamentos(ctx context.Context, db database.DBTX, unidadeID *uuid.UUID) ([]Departamento, error)
	GetDepartamento(ctx context.Context, db database.DBTX, id uuid.UUID) (Departamento, error)
	UpsertDepartamento(ctx context.Context, db database.DBTX, d Departamento) (Departamento, error)
	DeleteDepartamento(ctx context.Context, db database.DBTX, id uuid.UUID) error

	ListPerfis(ctx context.Context, db database.DBTX) ([]Perfil, error)
	GetPerfil(ctx context.Context, db database.DBTX, id uuid.UUID) (Perfil, error)
	UpsertPerfil(ctx context.Context, db database.DBTX, p Perfil) (Perfil, error)
	DeletePerfil(ctx context.Context, db database.DBTX, id uuid.UUID) error

	ListMappings(ctx context.Context, db database.DBTX) ([]ADMapping, error)
	GetMapping(ctx context.Context, db database.DBTX, id uuid.UUID) (ADMapping, error)
	CreateMapping(ctx context.Context, db database.DBTX, m ADMapping) (uuid.UUID, error)
	DeleteMapping(ctx context.Context, db database.DBTX, id uuid.UUID) error

	ListLotacoes(ctx context.Context, db database.DBTX, userID uuid.UUID) ([]Lotacao, error)
	GetLotacao(ctx context.Context, db database.DBTX, userID, id uuid.UUID) (Lotacao, error)
	CreateLotacao(ctx context.Context, db database.DBTX, l Lotacao) (uuid.UUID, error)
	DeleteLotacao(ctx context.Context, db database.DBTX, userID, id uuid.UUID) error
	ScopeConsistent(ctx context.Context, db database.DBTX, s Scope) (Scope, error)

	ListUsers(ctx context.Context, db database.DBTX, f UserFilter, p pagination.Params) ([]User, int64, error)
	GetUser(ctx context.Context, db database.DBTX, id uuid.UUID) (User, error)
	// UserPermissions devolve as permissões efetivas de uma conta (lotações,
	// grupos do AD mapeados e o papel nova-admin), como o resolvedor faz.
	UserPermissions(ctx context.Context, db database.DBTX, id uuid.UUID) ([]string, error)
	// UserGrants devolve os escopos de todas as lotações da conta (manuais
	// e por grupo do AD).
	UserGrants(ctx context.Context, db database.DBTX, id uuid.UUID) ([]Scope, error)
	// UserVisible reporta se a conta está visível na área (ver Area).
	UserVisible(ctx context.Context, db database.DBTX, id uuid.UUID, a Area) (bool, error)
	UpdateUser(ctx context.Context, db database.DBTX, id uuid.UUID, displayName string, active bool, roles []string) error
	CreateLocalUser(ctx context.Context, db database.DBTX, username, email, displayName, hash string, roles []string) (uuid.UUID, error)
	SetPassword(ctx context.Context, db database.DBTX, id uuid.UUID, hash string) error
	Unlock(ctx context.Context, db database.DBTX, id uuid.UUID) error
	// UpsertSSO grava a pessoa do SSO pelo keycloak_subject, como o
	// primeiro login. Desativada no SSO, desativa aqui; nunca reativa.
	UpsertSSO(ctx context.Context, db database.DBTX, u UsuarioSSO) (ResultadoSSO, error)
	// IniciarSincronizacaoSSO abre uma sincronização; ErrConflict se outra
	// está em andamento (com batida há menos de SemBatidaSSO).
	IniciarSincronizacaoSSO(ctx context.Context, db database.DBTX) (uuid.UUID, error)
	// AtualizarSincronizacaoSSO grava o relatório e a batida; terminada,
	// também o fim e o erro.
	AtualizarSincronizacaoSSO(ctx context.Context, db database.DBTX, id uuid.UUID, relatorio []byte, terminada bool, erro string) error
	// UltimaSincronizacaoSSO lê a sincronização mais recente, em andamento
	// ou não (ok false: nunca houve).
	UltimaSincronizacaoSSO(ctx context.Context, db database.DBTX) (SincronizacaoSSO, bool, error)
	// SituacaoSSO diz se a conta do SSO existe, se está ativa e se quem a
	// desativou foi a sincronização.
	SituacaoSSO(ctx context.Context, db database.DBTX, subject string) (SituacaoSSO, error)
}
