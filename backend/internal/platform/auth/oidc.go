package auth

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/yurythx/scap/internal/platform/config"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

// esperaRealmFora é quanto tempo um realm de cliente que falhou no
// discovery fica sem nova tentativa: um realm fora do ar não segura cada
// requisição do cliente pelos 10s do discovery.
var esperaRealmFora = 30 * time.Second

// discoveryTimeout limita quanto tempo NewVerifier espera pelo documento
// de discovery OIDC. Sem um teto, um issuer configurado errado (DNS que
// nunca resolve, uma rota que faz o pacote cair no buraco negro) faria o
// processo travar indefinidamente no startup, em vez de "falhar rápido"
// como o restante deste construtor promete.
const discoveryTimeout = 10 * time.Second

// verifierState é o que muda a cada Reload — deliberadamente separado de
// Verifier para poder ser trocado atomicamente (atomic.Pointer) sem lock:
// um Reload em andamento nunca deixa uma requisição concorrente ver um
// estado parcialmente construído, e Verify nunca bloqueia esperando um
// Reload terminar (lê o ponteiro antigo até o novo ser publicado).
type verifierState struct {
	idTokenVerifier *oidc.IDTokenVerifier
	clientID        string
	issuer          string
	audience        string
}

// realmDoCliente é o verificador do realm de um cliente (ADR 093), ou a
// falha do discovery dele com a hora em que pode ser tentado de novo.
type realmDoCliente struct {
	verifier *oidc.IDTokenVerifier
	falha    error
	ate      time.Time
}

// Verifier valida access tokens contra o realm do Keycloak configurado
// e, opcionalmente, contra tokens locais assinados pelo próprio backend
// (§ Sistema de Login Local — sempre um caminho ADICIONAL, nunca um
// substituto do Keycloak). Faz o discovery OIDC no startup e mantém o
// JWKS em cache no próprio processo (só é atualizado quando aparece um
// key id desconhecido, conforme a implementação de remote key set do
// go-oidc) — sem nenhuma chamada ao Keycloak por requisição (§29).
//
// O lado Keycloak é recarregável em tempo de execução via Reload —
// usado por internal/platform/keycloakconfig quando um administrador
// salva uma nova configuração pelo menu Configurações > Keycloak, para
// que a mudança valha imediatamente, sem reiniciar o processo. localSigner
// nunca muda depois de NewVerifier (o login local não faz parte deste
// recurso de configuração dinâmica).
type Verifier struct {
	state       atomic.Pointer[verifierState]
	localSigner *LocalSigner

	// realms guarda os verificadores dos realms dos clientes. O emissor vem
	// sempre do controle (o middleware de cliente põe no contexto), nunca
	// do iss do token: um token não escolhe contra quem é validado.
	realmsMu sync.Mutex
	realms   map[string]realmDoCliente
}

// buildState faz o discovery OIDC contra cfg.IssuerURL e monta o
// verifierState correspondente. cfg.IssuerURL vazio é um estado válido
// (nenhum verifier Keycloak — só o local, se localSigner existir), nunca
// um erro por si só; ver a checagem de "Keycloak inalcançável" mais
// abaixo, feita por quem chama (NewVerifier no boot, Reload em runtime).
func buildState(ctx context.Context, cfg config.KeycloakConfig, maxAttempts int) (*verifierState, error) {
	if cfg.IssuerURL == "" {
		return &verifierState{idTokenVerifier: nil, clientID: cfg.ClientID, audience: cfg.Audience}, nil
	}

	if maxAttempts <= 0 {
		maxAttempts = 1
	}

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		discoveryCtx, cancel := context.WithTimeout(ctx, discoveryTimeout)
		provider, err := oidc.NewProvider(discoveryCtx, cfg.IssuerURL)
		cancel()

		if err == nil {
			return &verifierState{idTokenVerifier: verificadorDo(ctx, provider, cfg.Audience),
				clientID: cfg.ClientID, issuer: cfg.IssuerURL, audience: cfg.Audience}, nil
		}

		lastErr = err

		if ctx.Err() != nil {
			return nil, fmt.Errorf("auth: OIDC discovery aborted: %w", ctx.Err())
		}

		if attempt < maxAttempts {
			// Espera crescente: 2s, 4s, etc.
			backoff := time.Duration(attempt*2) * time.Second
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return nil, fmt.Errorf("auth: OIDC discovery aborted during backoff: %w", ctx.Err())
			}
		}
	}

	return nil, fmt.Errorf("auth: OIDC discovery failed for issuer %q: %w", cfg.IssuerURL, lastErr)
}

// verificadorDo monta o verificador de um provedor OIDC já descoberto.
func verificadorDo(ctx context.Context, provider *oidc.Provider, audience string) *oidc.IDTokenVerifier {
	return provider.VerifierContext(ctx, &oidc.Config{
		ClientID:             audience,
		SupportedSigningAlgs: []string{oidc.RS256, oidc.RS384, oidc.RS512, oidc.ES256},
	})
}

// verificadorDoRealm devolve o verificador do realm de um cliente (ADR
// 093), descoberto na primeira vez e guardado. O realm usa o mesmo client
// e a mesma audiência da instalação. Um discovery que falha fica guardado
// por esperaRealmFora.
func (v *Verifier) verificadorDoRealm(ctx context.Context, emissor, audience string) (*oidc.IDTokenVerifier, error) {
	v.realmsMu.Lock()
	defer v.realmsMu.Unlock()
	if r, ok := v.realms[emissor]; ok && (r.verifier != nil || time.Now().Before(r.ate)) {
		return r.verifier, r.falha
	}
	if v.realms == nil {
		v.realms = map[string]realmDoCliente{}
	}
	discovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), discoveryTimeout)
	defer cancel()
	provider, err := oidc.NewProvider(discovery, emissor)
	if err != nil {
		falha := fmt.Errorf("auth: discovery do realm do cliente %q: %w", emissor, err)
		v.realms[emissor] = realmDoCliente{falha: falha, ate: time.Now().Add(esperaRealmFora)}
		return nil, falha
	}
	r := realmDoCliente{verifier: verificadorDo(context.WithoutCancel(ctx), provider, audience)}
	v.realms[emissor] = r
	return r.verifier, nil
}

// NewVerifier faz o discovery OIDC contra cfg.IssuerURL. Falha rápido
// (retorna um erro) se o issuer estiver inalcançável ou malformado, para
// que uma configuração errada apareça no startup em vez de na primeira
// requisição que precisar validar um token. localSigner pode ser nil —
// nesse caso Verify nunca tenta o caminho local, só Keycloak, exatamente
// como antes deste recurso existir. Note que localSigner é *outra* chave,
// independente de qualquer coisa relacionada a cfg (Keycloak): os dois
// caminhos de autenticação nunca compartilham material criptográfico.
func NewVerifier(ctx context.Context, cfg config.KeycloakConfig, localSigner *LocalSigner) (*Verifier, error) {
	if cfg.IssuerURL == "" && localSigner == nil {
		return nil, fmt.Errorf("auth: Keycloak IssuerURL is empty and LocalAuth is disabled")
	}

	// 5 tentativas com backoff crescente (2s, 4s, 6s, 8s) para tolerar
	// o tempo de boot do Keycloak em orquestrações de contêineres.
	state, err := buildState(ctx, cfg, 5)
	if err != nil {
		return nil, err
	}

	v := &Verifier{localSigner: localSigner}
	v.state.Store(state)
	return v, nil
}

// Reload refaz o discovery OIDC contra a nova cfg e, se bem-sucedido,
// substitui atomicamente o verifier Keycloak em uso — toda requisição em
// andamento termina de validar contra o estado antigo (nunca um valor
// parcialmente trocado), e toda requisição nova já vê o estado novo.
// Chamado por internal/platform/keycloakconfig depois que um admin salva
// uma configuração nova (só depois que ela já passou por um teste de
// conexão bem-sucedido — ver keycloakconfig.TestConnection) — um Reload
// que falhasse deixaria o processo sem verificar tokens Keycloak
// nenhuns, então o chamador nunca troca a configuração persistida sem
// primeiro confirmar, por este mesmo caminho, que o novo issuer responde.
func (v *Verifier) Reload(ctx context.Context, cfg config.KeycloakConfig) error {
	// Reload testa exatamente 1 vez para feedback imediato na UI de admin.
	state, err := buildState(ctx, cfg, 1)
	if err != nil {
		return err
	}
	v.state.Store(state)
	return nil
}

// Verify valida a assinatura, o issuer, a audiência, a expiração e o
// algoritmo de rawToken, e então extrai a Identity da plataforma a partir
// das suas claims. Nunca chama o Keycloak — a verificação é inteiramente
// local, contra o JWKS em cache.
//
// Tenta primeiro o Keycloak (o caminho principal e sempre ativo); se isso
// falhar e o login local estiver habilitado, tenta a verificação RS256
// local (com a chave própria de LocalSigner) antes de desistir. Um token
// de verdade do Keycloak nunca passa na verificação local por acidente, e
// vice-versa — as duas chaves RSA são inteiramente independentes (uma
// pertence ao realm do Keycloak, a outra só existe neste processo), então
// não há ambiguidade possível sobre qual token "pertence" a qual caminho.
func (v *Verifier) Verify(ctx context.Context, rawToken string) (Identity, error) {
	// Lido uma única vez no início da chamada: mesmo que um Reload troque
	// v.state entre esta leitura e o fim da função, esta requisição
	// termina de validar contra um estado inteiro e consistente (nunca um
	// idTokenVerifier de uma geração com o clientID de outra).
	state := v.state.Load()

	// Cliente com realm próprio (o emissor vem do controle, pelo contexto):
	// o token do Keycloak é validado contra o realm dele, não o da instalação.
	verifier := state.idTokenVerifier
	var keycloakErr error
	if emissor := tenancy.Emissor(ctx); emissor != "" && emissor != state.issuer {
		verifier, keycloakErr = v.verificadorDoRealm(ctx, emissor, state.audience)
	}
	if verifier != nil {
		token, err := verifier.Verify(ctx, rawToken)
		if err == nil {
			var claims accessTokenClaims
			if err := token.Claims(&claims); err != nil {
				return Identity{}, fmt.Errorf("auth: decode token claims: %w", err)
			}
			identity := claims.toIdentity(state.clientID)
			identity.Emissor = token.Issuer
			return identity, nil
		}
		keycloakErr = err
	}

	if v.localSigner == nil {
		if keycloakErr != nil {
			return Identity{}, fmt.Errorf("auth: token verification failed: %w", keycloakErr)
		}
		return Identity{}, fmt.Errorf("auth: no token verifiers available")
	}

	identity, localErr := v.localSigner.verifyToken(rawToken)
	if localErr != nil {
		if keycloakErr != nil {
			return Identity{}, fmt.Errorf("auth: token verification failed (keycloak: %v, local: %w)", keycloakErr, localErr)
		}
		return Identity{}, fmt.Errorf("auth: local token verification failed: %w", localErr)
	}
	return identity, nil
}
