package auth

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/internal/platform/logging"
	"github.com/yurythx/scap/internal/platform/tenancy"
	"github.com/yurythx/scap/pkg/httputil"
)

// Enricher completa uma Identity recém-verificada — o IAM resolve ali o
// id interno, as permissões e as lotações efetivas (ver
// internal/platform/iam). Um erro do Enricher recusa a requisição (fail
// closed): sem permissões resolvidas não há como autorizar nada com
// segurança.
type Enricher func(ctx context.Context, identity Identity) (Identity, error)

// Credencial reconhece um bearer que não é JWT. ok false significa que o
// token não é desse tipo e o verificador segue. Um erro recusa a requisição.
type Credencial func(ctx context.Context, token string) (Identity, bool, error)

// RequireAuthentication extrai e verifica o bearer token do header
// Authorization, enriquece a Identity (quando enrich != nil) e a guarda no
// contexto. Precisa rodar antes de RequirePermission. credencial, se
// vier, trata a credencial de máquina antes do JWT e não passa pelo IAM.
func RequireAuthentication(verifier *Verifier, enrich Enricher, logger *slog.Logger, credencial ...Credencial) func(http.Handler) http.Handler {
	var resolver Credencial
	if len(credencial) > 0 {
		resolver = credencial[0]
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawToken, err := bearerToken(r)
			if err != nil {
				httputil.WriteError(w, r, logger, err)
				return
			}

			var identity Identity
			if resolver != nil {
				var ok bool
				identity, ok, err = resolver(r.Context(), rawToken)
				if err != nil {
					httputil.WriteError(w, r, logger, err)
					return
				}
				if ok {
					ctx := WithIdentity(r.Context(), identity)
					ctx = logging.WithUserID(ctx, identity.Subject)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}

			identity, err = verifier.Verify(r.Context(), rawToken)
			if err != nil {
				httputil.WriteError(w, r, logger, apperrors.Unauthorized("invalid or expired access token"))
				return
			}
			if !doCliente(r.Context(), identity) {
				httputil.WriteError(w, r, logger, apperrors.Unauthorized("esta sessão é de outro órgão; entre de novo"))
				return
			}

			if enrich != nil {
				identity, err = enrich(r.Context(), identity)
				if err != nil {
					httputil.WriteError(w, r, logger, err)
					return
				}
			}

			ctx := WithIdentity(r.Context(), identity)
			ctx = logging.WithUserID(ctx, identity.Subject)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// OptionalAuthentication autentica quando há um bearer token válido e
// segue anônimo caso contrário — para rotas públicas que mostram mais
// conteúdo a quem está logado (ex.: catálogo com rascunhos para editores).
func OptionalAuthentication(verifier *Verifier, enrich Enricher) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawToken, err := bearerToken(r)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			identity, err := verifier.Verify(r.Context(), rawToken)
			if err != nil || !doCliente(r.Context(), identity) {
				next.ServeHTTP(w, r)
				return
			}
			if enrich != nil {
				if identity, err = enrich(r.Context(), identity); err != nil {
					next.ServeHTTP(w, r)
					return
				}
			}
			next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), identity)))
		})
	}
}

// doCliente diz se a identidade vale no cliente da requisição (ADR 093,
// item 13). A sessão local leva o cliente no token; a do Keycloak vale se o
// emissor é o realm do cliente (ou, sem realm próprio, o da instalação, que
// é o único que o verificador aceita). Sem cliente no contexto (fora do
// /api/v1), não há o que conferir.
func doCliente(ctx context.Context, identity Identity) bool {
	esperado, ok := tenancy.Cliente(ctx)
	if !ok {
		return true
	}
	switch identity.Source {
	case SourceLocal:
		return identity.Cliente == esperado
	case SourceKeycloak:
		emissor := tenancy.Emissor(ctx)
		return emissor == "" || emissor == identity.Emissor
	}
	return true
}

func bearerToken(r *http.Request) (string, error) {
	header := r.Header.Get("Authorization")
	if header == "" {
		return "", apperrors.Unauthorized("missing Authorization header")
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return "", apperrors.Unauthorized("Authorization header must use the Bearer scheme")
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return "", apperrors.Unauthorized("empty bearer token")
	}
	return token, nil
}

// RequirePermission autoriza a requisição somente se a identidade
// autenticada possuir permission ("recurso:ação"). Validado em middleware,
// antes de qualquer handler/caso de uso (A01).
func RequirePermission(logger *slog.Logger, permission Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity, ok := IdentityFromContext(r.Context())
			if !ok {
				httputil.WriteError(w, r, logger, apperrors.Unauthorized("authentication required"))
				return
			}
			if !HasPermission(identity, permission) {
				httputil.WriteError(w, r, logger, apperrors.Forbidden("insufficient permission: "+string(permission)))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireOperador protege a configuração da plataforma, comum a todos os
// clientes (SSO, envio para SIEM, módulos): vem depois de RequirePermission
// e só deixa passar a instalação de um cliente só (o administrador dele
// opera) ou quem tem o papel RoleOperador (ADR 093).
func RequireOperador(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity, _ := IdentityFromContext(r.Context())
			if !tenancy.InstalacaoDeUmCliente(r.Context()) && !slices.Contains(identity.Roles, RoleOperador) {
				httputil.WriteError(w, r, logger, apperrors.Forbidden(
					"esta configuração vale para todos os órgãos da instalação: só o operador da plataforma a altera"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Require extrai a identidade do contexto dentro de um handler que já
// está atrás de RequireAuthentication; devolve um erro 401 pronto quando
// ela não existe.
func Require(ctx context.Context) (Identity, error) {
	identity, ok := IdentityFromContext(ctx)
	if !ok {
		return Identity{}, apperrors.Unauthorized("authentication required")
	}
	return identity, nil
}
