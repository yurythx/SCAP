package app

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Chefia na estrutura (ADR 090): designar, consultar a chefia imediata,
// encerrar e excluir pelas rotas.
func TestChefiasHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	servidorID, servidor := h.user("scap-user")
	chefeID, _ := h.user("scap-user")
	sfx := uuid.NewString()[:6]

	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin, `{"nome":"Órgão `+sfx+`"}`))
	un := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/unidades", admin,
		`{"entidade_id":"`+ent.ID+`","nome":"Unidade `+sfx+`"}`))
	dep := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/departamentos", admin,
		`{"unidade_id":"`+un.ID+`","nome":"Depto `+sfx+`"}`))
	perfil := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/perfis", admin,
		`{"nome":"Servidor `+sfx+`","permissoes":["catalog:manage"]}`))
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/users/"+servidorID.String()+"/lotacoes", admin,
		`{"perfil_id":"`+perfil.ID+`","departamento_id":"`+dep.ID+`","principal":true}`)

	// Sem chefia designada.
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/me/chefia", servidor, "")

	// Designar exige chefias:manage; datas no formato AAAA-MM-DD.
	corpo := `{"departamento_id":"` + dep.ID + `","user_id":"` + chefeID.String() + `","papel":"titular","inicio":"2026-01-01","ato":"Portaria 12"}`
	h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/iam/chefias", servidor, corpo)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/iam/chefias", admin, `{"papel":"chefe"}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/iam/chefias", admin,
		strings.Replace(corpo, "2026-01-01", "01/01/2026", 1))
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/iam/chefias", admin,
		strings.Replace(corpo, `"ato"`, `"fim":"31/12/2026","ato"`, 1))
	c := data[struct {
		ID     string `json:"id"`
		Inicio string `json:"inicio"`
		Nome   string `json:"nome"`
	}](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/chefias", admin, corpo))
	if c.Inicio != "2026-01-01" || c.Nome == "" {
		t.Fatalf("designação: %+v", c)
	}
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/iam/chefias", admin,
		strings.Replace(corpo, chefeID.String(), servidorID.String(), 1))

	// A chefia imediata: de quem pergunta e de uma conta, num dia.
	me := h.expect(http.StatusOK, http.MethodGet, "/api/v1/me/chefia", servidor, "").Body.String()
	if !strings.Contains(me, chefeID.String()) || !strings.Contains(me, `"substituicao":false`) {
		t.Fatalf("minha chefia: %s", me)
	}
	h.expect(http.StatusOK, http.MethodGet, "/api/v1/users/"+servidorID.String()+"/chefia?data=2026-02-01", admin, "")
	h.expect(http.StatusOK, http.MethodGet, "/api/v1/users/"+servidorID.String()+"/chefia", admin, "")
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/users/"+servidorID.String()+"/chefia?data=2025-01-01", admin, "")
	h.expect(http.StatusUnprocessableEntity, http.MethodGet, "/api/v1/users/"+servidorID.String()+"/chefia?data=ontem", admin, "")
	h.expect(http.StatusBadRequest, http.MethodGet, "/api/v1/users/x/chefia", admin, "")
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/users/"+servidorID.String()+"/chefia", servidor, "")

	// O histórico da posição, para qualquer autenticado.
	lista := h.expect(http.StatusOK, http.MethodGet, "/api/v1/iam/chefias?departamento_id="+dep.ID, servidor, "").Body.String()
	if !strings.Contains(lista, `"ato":"Portaria 12"`) {
		t.Fatalf("histórico: %s", lista)
	}
	h.expect(http.StatusUnprocessableEntity, http.MethodGet, "/api/v1/iam/chefias", servidor, "")
	h.expect(http.StatusBadRequest, http.MethodGet, "/api/v1/iam/chefias?unidade_id=x", servidor, "")
	h.expect(http.StatusBadRequest, http.MethodGet, "/api/v1/iam/chefias?departamento_id=x", servidor, "")

	// Encerrar e excluir.
	h.expect(http.StatusBadRequest, http.MethodPost, "/api/v1/iam/chefias/x/encerrar", admin, `{"fim":"2026-06-30"}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/iam/chefias/"+c.ID+"/encerrar", admin, `{}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/iam/chefias/"+c.ID+"/encerrar", admin, `{"fim":"30/06/2026"}`)
	h.expect(http.StatusNotFound, http.MethodPost, "/api/v1/iam/chefias/"+uuid.NewString()+"/encerrar", admin, `{"fim":"2026-06-30"}`)
	fim := h.expect(http.StatusOK, http.MethodPost, "/api/v1/iam/chefias/"+c.ID+"/encerrar", admin, `{"fim":"2026-06-30"}`).Body.String()
	if !strings.Contains(fim, `"fim":"2026-06-30"`) {
		t.Fatalf("encerrada: %s", fim)
	}
	h.expect(http.StatusConflict, http.MethodDelete, "/api/v1/iam/chefias/"+c.ID, admin, "")
	futura := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/chefias", admin,
		`{"unidade_id":"`+un.ID+`","user_id":"`+chefeID.String()+`","papel":"substituto","ordem":2,"inicio":"`+
			time.Now().AddDate(0, 1, 0).Format("2006-01-02")+`"}`))
	h.expect(http.StatusBadRequest, http.MethodDelete, "/api/v1/iam/chefias/x", admin, "")
	h.expect(http.StatusNoContent, http.MethodDelete, "/api/v1/iam/chefias/"+futura.ID, admin, "")
}
