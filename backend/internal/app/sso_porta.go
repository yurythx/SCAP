package app

import (
	"context"
	"errors"

	iamapp "github.com/yurythx/scap/internal/modules/iam/application"
	iamdomain "github.com/yurythx/scap/internal/modules/iam/domain"
	"github.com/yurythx/scap/internal/platform/keycloakadmin"
)

// portaSSO liga a sincronização do IAM (ADR 077) à API de administração do
// Keycloak, com o client e o segredo da configuração do SSO (a da tela,
// ou o .env).
type portaSSO struct {
	cli         *keycloakadmin.Cliente
	credenciais func(ctx context.Context) (issuer, client, secret string)
}

var _ iamapp.DiretorioSSO = portaSSO{}

// Configurado: com issuer, client e segredo, a leitura pode começar.
func (p portaSSO) Configurado(ctx context.Context) bool {
	issuer, client, secret := p.credenciais(ctx)
	return issuer != "" && client != "" && secret != ""
}

// Ativo confirma na fonte se a pessoa está ativa.
func (p portaSSO) Ativo(ctx context.Context, subject string) (bool, error) {
	issuer, client, secret := p.credenciais(ctx)
	return p.cli.Ativo(ctx, keycloakadmin.Config{IssuerURL: issuer, ClientID: client, ClientSecret: secret}, subject)
}

func (p portaSSO) Usuarios(ctx context.Context, lote func([]iamdomain.UsuarioSSO) error) error {
	issuer, client, secret := p.credenciais(ctx)
	err := p.cli.Usuarios(ctx, keycloakadmin.Config{IssuerURL: issuer, ClientID: client, ClientSecret: secret}, func(pessoas []keycloakadmin.Usuario) error {
		out := make([]iamdomain.UsuarioSSO, len(pessoas))
		for i, u := range pessoas {
			out[i] = iamdomain.UsuarioSSO{Subject: u.ID, Username: u.Username, Email: u.Email, Nome: u.Nome(), Ativo: u.Enabled, Grupos: u.Grupos}
		}
		return lote(out)
	})
	if errors.Is(err, keycloakadmin.ErrNaoConfigurado) {
		return iamapp.ErrSemSSO
	}
	return err
}
