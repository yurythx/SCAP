package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/iam"
	iamapp "github.com/yurythx/scap/internal/modules/iam/application"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/keycloakadmin"
)

// keycloakDeTeste: uma pessoa, com um grupo.
func keycloakDeTeste(t *testing.T, sub string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/realms/x/protocol/openid-connect/token":
			_, _ = w.Write([]byte(`{"access_token":"tk"}`))
		case "/admin/realms/x/users/count":
			_, _ = w.Write([]byte(`1`))
		case "/admin/realms/x/users/" + sub:
			_, _ = w.Write([]byte(`{"id":"` + sub + `","enabled":true}`))
		case "/admin/realms/x/users":
			_, _ = w.Write([]byte(`[{"id":"` + sub + `","username":"` + sub + `","firstName":"Ana","enabled":true}]`))
		default:
			_, _ = w.Write([]byte(`[{"name":"Administrators"}]`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSincronizacaoSSOHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	_, comum := h.user("nova-user")
	var mod *iam.Module
	for _, p := range h.d.Kernel.Plugins() {
		if m, ok := p.(*iam.Module); ok {
			mod = m
		}
	}
	if mod == nil {
		t.Fatal("IAM sem registro")
	}
	if ws := mod.Workers(); len(ws) != 1 || ws[0].Process != kernel.ProcessWorker {
		t.Fatalf("worker: %+v", ws)
	}
	sub := "kc-" + uuid.NewString()
	srv := keycloakDeTeste(t, sub)
	porta := portaSSO{cli: keycloakadmin.Novo(), credenciais: func(context.Context) (string, string, string) {
		return srv.URL + "/realms/x", "projeto-nova", "s"
	}}
	mod.Servico().WithDiretorio(porta, slog.New(slog.DiscardHandler))

	if _, err := h.d.DB.Exec(context.Background(), `DELETE FROM iam_sso_sincronizacoes`); err != nil {
		t.Fatal(err)
	}
	h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/iam/sso/sincronizar", comum, "")
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/iam/sso/sincronizacao", comum, "")
	h.expect(http.StatusAccepted, http.MethodPost, "/api/v1/iam/sso/sincronizar", admin, "")
	mod.Servico().AguardarSSO()
	estado := data[iamapp.EstadoSSO](t, h.expect(http.StatusOK, http.MethodGet, "/api/v1/iam/sso/sincronizacao", admin, ""))
	var rel iamapp.RelatorioSSO
	if estado.Andamento || estado.Ultima == nil || json.Unmarshal(estado.Ultima.Relatorio, &rel) != nil || rel.Criados != 1 {
		t.Fatalf("estado: %+v %+v", estado, rel)
	}
	t.Cleanup(func() { _, _ = h.d.DB.Exec(context.Background(), `DELETE FROM users WHERE keycloak_subject = $1`, sub) })

	// Sem client e segredo, a sincronização pede a configuração.
	mod.Servico().WithDiretorio(portaSSO{cli: keycloakadmin.Novo(), credenciais: func(context.Context) (string, string, string) { return "", "", "" }},
		slog.New(slog.DiscardHandler))
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/iam/sso/sincronizar", admin, "")
	semConfig := portaSSO{cli: keycloakadmin.Novo(), credenciais: func(context.Context) (string, string, string) { return "", "", "" }}
	if ok, err := porta.Ativo(context.Background(), sub); err != nil || !ok {
		t.Fatalf("confirmar na fonte: %v %v", ok, err)
	}
	if err := semConfig.Usuarios(context.Background(), nil); !errors.Is(err, iamapp.ErrSemSSO) {
		t.Fatalf("sem configuração: %v", err)
	}
	if err := (portaSSO{cli: keycloakadmin.Novo(), credenciais: func(context.Context) (string, string, string) {
		return "http://127.0.0.1:1/realms/x", "p", "s"
	}}).Usuarios(context.Background(), nil); err == nil || errors.Is(err, iamapp.ErrSemSSO) {
		t.Fatalf("Keycloak fora do ar: %v", err)
	}
}
