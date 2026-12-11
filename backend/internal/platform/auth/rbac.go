package auth

import "strings"

// Roles de realm reconhecidos diretamente no token. O Keycloak é a fonte
// da verdade para roles; o controle fino é feito por Perfis (permissões
// "recurso:ação") resolvidos pelo IAM a partir das lotações e do
// mapeamento de grupos do AD. scap-admin é o único role com efeito
// próprio (equivale à permissão "*"), para que um administrador nunca
// fique trancado fora da plataforma por um mapeamento mal configurado.
//
// Os nomes herdados do Nova (nova-admin, nova-user) seguem aceitos como
// sinônimos (ComSinonimos): o realm e as contas locais migram sem pressa.
const (
	RoleAdmin RoleName = "scap-admin"
	RoleUser  RoleName = "scap-user"
	// RoleOperador opera a plataforma (SSO, envio para SIEM, módulos) numa
	// instalação com vários clientes; com um cliente só, o administrador
	// dele já opera (ADR 093).
	RoleOperador RoleName = "scap-plataforma"
)

type RoleName = string

// sinonimos liga cada role ao seu nome herdado do Nova, nos dois sentidos.
var sinonimos = map[string]string{
	"scap-admin": "nova-admin", "nova-admin": "scap-admin",
	"scap-user": "nova-user", "nova-user": "scap-user",
}

// ContemRole informa se a lista de roles (de uma identidade ou gravada na
// conta) tem role, por qualquer dos seus nomes.
func ContemRole(roles []string, role string) bool {
	for _, r := range ComSinonimos(roles) {
		if r == role {
			return true
		}
	}
	return false
}

// ComSinonimos devolve os roles com o sinônimo de cada um (scap-admin e
// nova-admin, scap-user e nova-user), sem repetir: uma checagem por
// qualquer dos dois nomes vale para quem tem um deles.
func ComSinonimos(roles []string) []string {
	out := make([]string, 0, len(roles)+2)
	visto := make(map[string]bool, len(roles)+2)
	for _, r := range roles {
		for _, n := range []string{r, sinonimos[r]} {
			if n != "" && !visto[n] {
				visto[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// Permission é uma capacidade granular no formato "recurso:ação",
// verificada por RequirePermission ANTES da camada de aplicação (A01).
type Permission string

// Catálogo de permissões da plataforma. Cada plugin declara as suas no
// próprio Manifest (ver internal/platform/kernel); estas constantes
// existem para que as checagens no código não espalhem strings literais.
const (
	PermUsersRead   Permission = "users:read"
	PermUsersManage Permission = "users:manage"
	PermIAMManage   Permission = "iam:manage"
	// PermChefiasManage: designar e encerrar chefias (ADR 090).
	PermChefiasManage  Permission = "chefias:manage"
	PermAuditRead      Permission = "audit:read"
	PermAuditVerify    Permission = "audit:verify"
	PermModulesManage  Permission = "modules:manage"
	PermKeycloakManage Permission = "keycloak:manage"
	PermBrandingManage Permission = "branding:manage"
	// PermNumeracaoManage: escopo e formato das séries de numeração (0.2).
	PermNumeracaoManage Permission = "numeracao:manage"
	// PermFeriadosManage: o calendário de feriados do órgão (0.2).
	PermFeriadosManage Permission = "feriados:manage"
	// PermParametrosManage: os parâmetros de negócio de cada módulo (0.2).
	PermParametrosManage Permission = "parametros:manage"
	PermMonitoringRead   Permission = "monitoring:read"
	// PermMonitoringManage: ações operacionais do painel (reprocessar o outbox).
	PermMonitoringManage Permission = "monitoring:manage"

	PermMercurioManage    Permission = "mercurio:manage"
	PermEgressManage      Permission = "egress:manage"
	PermBlogManage        Permission = "blog:manage"
	PermCatalogManage     Permission = "catalog:manage"
	PermContactRead       Permission = "contact:read"
	PermContactManage     Permission = "contact:manage"
	PermDirectoryManage   Permission = "directory:manage"
	PermCalendarManage    Permission = "calendar:manage"
	PermFilesManage       Permission = "files:manage"
	PermWikiManage        Permission = "wiki:manage"
	PermSignumManage      Permission = "signum:manage"
	PermTramiteCreate     Permission = "tramite:create"
	PermTramiteRoute      Permission = "tramite:route"
	PermTramiteManage     Permission = "tramite:manage"
	PermProdutosRead      Permission = "produtos:read"
	PermProdutosManage    Permission = "produtos:manage"
	PermAtendimentoManage Permission = "atendimento:manage"
	// PermAtendimentoAbrir: o servidor abre e acompanha as próprias solicitações.
	PermAtendimentoAbrir Permission = "atendimento:abrir"
	// PermAtendimentoAtender: a equipe atende a fila da unidade (assume,
	// responde, muda o estado). Cadastrar oferta e equipe é manage.
	PermAtendimentoAtender Permission = "atendimento:atender"
	// Ativos, problemas e mudanças (fases 6 e 7 da gestão de serviços).
	PermAtivosRead      Permission = "ativos:read"
	PermAtivosManage    Permission = "ativos:manage"
	PermAtivosReportar  Permission = "ativos:reportar"
	PermProblemasRead   Permission = "problemas:read"
	PermProblemasManage Permission = "problemas:manage"
	PermMudancasManage  Permission = "mudancas:manage"
	PermMudancasAprovar Permission = "mudancas:aprovar"
	PermProjetosRead    Permission = "projetos:read"
	PermProjetosManage  Permission = "projetos:manage"
	PermContratosManage Permission = "contratos:manage"
	// Cofre de senhas. A lista não devolve o segredo; revelar é outra ação.
	PermCofreRead     Permission = "cofre:read"
	PermCofreReveal   Permission = "cofre:reveal"
	PermCofreManage   Permission = "cofre:manage"
	PermCofreGrant    Permission = "cofre:grant"
	PermExampleManage Permission = "example:manage"
	// PermIAManage: conexões de inteligência artificial (Configurações).
	PermIAManage Permission = "ia:manage"
	// PermCanaisManage: e-mail e WhatsApp dos avisos (ADR 078).
	PermCanaisManage Permission = "canais:manage"
	// Integrações (ADR 076): migrar de outra ferramenta. A do conector é
	// só do token de máquina, nunca de um perfil.
	PermIntegracoesManage   Permission = "integracoes:manage"
	PermIntegracoesConector Permission = "integracoes:conector"
	// Protocolo da Fazenda (ADR 084). A consulta pública do QR não tem permissão.
	PermFazendaProtocolar Permission = "fazenda:protocolar"
	PermFazendaAnalisar   Permission = "fazenda:analisar"
	PermFazendaDecidir    Permission = "fazenda:decidir"
	// Protocolo de serviços (ADR 085). A carta e a consulta pelo número não têm permissão.
	PermProtocolosGerir  Permission = "protocolos:gerir"
	PermProtocolosTratar Permission = "protocolos:tratar"
	PermProtocolosAbrir  Permission = "protocolos:abrir"
	// Módulos operacionais (ADR 099, escopo por entidade/unidade — ADR 013).
	PermRHRead           Permission = "rh:read"
	PermRHManage         Permission = "rh:manage"
	PermFolhaRead        Permission = "folha:read"
	PermFolhaManage      Permission = "folha:manage"
	PermFolhaFechar      Permission = "folha:fechar"
	PermComprasRead      Permission = "compras:read"
	PermComprasManage    Permission = "compras:manage"
	PermComprasAprovar   Permission = "compras:aprovar"
	PermFinanceiroRead   Permission = "financeiro:read"
	PermFinanceiroManage Permission = "financeiro:manage"
	PermFinanceiroPagar  Permission = "financeiro:pagar"
	PermPatrimonioRead   Permission = "patrimonio:read"
	PermPatrimonioManage Permission = "patrimonio:manage"
	PermFrotaRead        Permission = "frota:read"
	PermFrotaManage      Permission = "frota:manage"
)

// HasPermission reporta se identity possui permission, considerando os
// curingas "*" (tudo) e "recurso:*" (toda ação do recurso). O role
// nova-admin equivale a "*".
func HasPermission(identity Identity, permission Permission) bool {
	if identity.HasRole(RoleAdmin) {
		return true
	}
	return MatchPermission(identity.Permissions, string(permission))
}

// MatchPermission aplica a regra de curingas sobre uma lista de
// permissões concedidas.
func MatchPermission(granted []string, want string) bool {
	resource, _, _ := strings.Cut(want, ":")
	for _, g := range granted {
		switch {
		case g == "*":
			return true
		case g == want:
			return true
		case strings.HasSuffix(g, ":*") && strings.TrimSuffix(g, ":*") == resource:
			return true
		}
	}
	return false
}
