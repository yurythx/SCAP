package tenancy

import (
	"log/slog"
	"net/http"
	"strings"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
	"github.com/yurythx/scap/pkg/httputil"
)

// Middleware descobre o cliente da requisição pelo host e o põe no
// contexto. O host vem do X-Forwarded-Host (o frontend e a Cloudflare
// repassam o do navegador) ou, sem ele, do Host.
//
// O cabeçalho pode ser forjado por quem chama a API direto, e isso é
// aceito de propósito: o cliente escolhido assim só alcança as rotas
// públicas dele, que já são públicas. Nas rotas autenticadas, a sessão
// local precisa ser do mesmo cliente; o SSO é um só por instalação (ADR
// 096).
func Middleware(resolver *Resolver, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			destino, ok := resolver.PorHost(hostDaRequisicao(r))
			if !ok {
				httputil.WriteError(w, r, logger, apperrors.NotFound("nenhum órgão atende neste endereço"))
				return
			}
			ctx := ComInstalacaoDeUmCliente(ComCliente(r.Context(), destino.Cliente), destino.Unico)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func hostDaRequisicao(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
		// Com vários proxies, o primeiro é o do navegador.
		primeiro, _, _ := strings.Cut(fwd, ",")
		return primeiro
	}
	return r.Host
}
