package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type recursoResp struct {
	ID string `json:"id"`
}

// pessoaEm cria uma pessoa lotada na unidade com um perfil que tem as
// permissões pedidas.
func (h *apiHarness) pessoaEm(t *testing.T, unidade string, permissoes ...string) (uuid.UUID, string) {
	t.Helper()
	admin := h.admin()
	perms, _ := json.Marshal(permissoes)
	perfil := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/perfis", admin,
		`{"nome":"Perfil `+uuid.NewString()[:8]+`","permissoes":`+string(perms)+`}`)).ID
	id, tok := h.user("nova-user")
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/users/"+id.String()+"/lotacoes", admin,
		`{"perfil_id":"`+perfil+`","unidade_id":"`+unidade+`"}`)
	return id, tok
}

// O inventário com escopo por unidade. Sem o cadastro de produtos (que saiu
// do produto na M4), o vínculo com produto é recusado.
func TestAtivosHTTP(t *testing.T) {
	h := newHarness(t)
	o := h.orgEscopo(t)
	_, gestor := h.pessoaEm(t, o.a, "ativos:manage")
	_, gestorB := h.pessoaEm(t, o.b, "ativos:manage")

	serie := "PAT-" + uuid.NewString()[:8]
	ativo := data[recursoResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/ativos", gestor,
		`{"nome":"Switch do 2º andar","tipo":"rede","estado":"em_uso","identificador":"`+serie+`","unidade_id":"`+o.a+`"}`))
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/ativos", gestor,
		`{"nome":"Outro","tipo":"rede","estado":"em_uso","identificador":"`+serie+`","unidade_id":"`+o.a+`"}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/ativos", gestor,
		`{"nome":"Com produto","tipo":"rede","estado":"em_uso","unidade_id":"`+o.a+`","produto_id":"`+uuid.NewString()+`"}`)
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/ativos", gestor, `{"nome":"x","tipo":"nave","estado":"em_uso"}`)
	h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/ativos", gestor, `{"nome":"Institucional","tipo":"rede","estado":"em_uso"}`)
	h.expect(http.StatusBadRequest, http.MethodPost, "/api/v1/ativos", gestor, `{`)

	if lista := h.expect(http.StatusOK, http.MethodGet, "/api/v1/ativos", gestor, "").Body.String(); !strings.Contains(lista, ativo.ID) {
		t.Fatalf("ativos da unidade: %s", lista)
	}
	if outra := h.expect(http.StatusOK, http.MethodGet, "/api/v1/ativos", gestorB, "").Body.String(); strings.Contains(outra, ativo.ID) {
		t.Fatal("B não vê os ativos de A")
	}
	h.expect(http.StatusBadRequest, http.MethodGet, "/api/v1/ativos?produto_id=x", gestor, "")
	h.expect(http.StatusOK, http.MethodGet, "/api/v1/ativos/"+ativo.ID, gestor, "")
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/ativos/"+ativo.ID, gestorB, "")
	h.expect(http.StatusBadRequest, http.MethodGet, "/api/v1/ativos/x", gestor, "")

	edicao := `{"nome":"Switch do 2º andar","tipo":"rede","estado":"manutencao","identificador":"` + serie + `","unidade_id":"` + o.a + `"}`
	h.expect(http.StatusOK, http.MethodPut, "/api/v1/ativos/"+ativo.ID, gestor, edicao)
	h.expect(http.StatusOK, http.MethodPut, "/api/v1/ativos/"+ativo.ID, gestor, edicao)
	if outboxCount(t, h, "ativos.ativo.atualizado", ativo.ID) != 1 {
		t.Fatal("edição vazia não emite evento")
	}
	h.expect(http.StatusForbidden, http.MethodPut, "/api/v1/ativos/"+ativo.ID, gestor, `{"nome":"x","tipo":"rede","estado":"em_uso","unidade_id":"`+o.b+`"}`)
	h.expect(http.StatusNotFound, http.MethodPut, "/api/v1/ativos/"+uuid.NewString(), gestor, edicao)
	h.expect(http.StatusBadRequest, http.MethodPut, "/api/v1/ativos/x", gestor, edicao)
	h.expect(http.StatusBadRequest, http.MethodPut, "/api/v1/ativos/"+ativo.ID, gestor, `{`)

	// A licença com programa conta as instalações pelo inventário (porta
	// programasDoAtivo, ligada em internal/app).
	admin := h.admin()
	forn := data[recursoResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/contratos/fornecedores", admin,
		`{"nome":"Fornecedor `+uuid.NewString()[:6]+`"}`))
	h.expect(http.StatusCreated, http.MethodPost, "/api/v1/contratos/licencas", admin,
		`{"nome":"Navegador","fornecedor_id":"`+forn.ID+`","quantidade":10,"programa":"chrome","unidade_id":"`+o.a+`"}`)
	if lista := h.expect(http.StatusOK, http.MethodGet, "/api/v1/contratos/licencas", admin, "").Body.String(); !strings.Contains(lista, `"uso"`) {
		t.Fatalf("licença com programa mostra o uso: %s", lista)
	}
}
