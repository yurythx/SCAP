package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPessoasHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	readerID, reader := h.user("nova-user")
	sfx := uuid.NewString()[:6]

	// Sem permissão: 403 em leitura e escrita.
	h.expect(http.StatusForbidden, http.MethodGet, "/api/v1/pessoas", reader, "")
	h.expect(http.StatusForbidden, http.MethodPost, "/api/v1/pessoas", reader, `{"tipo":"fisica"}`)

	// Concede apenas pessoas:read ao usuário leitor (documento deve vir mascarado).
	perfil := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/perfis", admin,
		`{"nome":"Leitor Pessoas `+sfx+`","permissoes":["pessoas:read"]}`))
	lot := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/users/"+readerID.String()+"/lotacoes", admin,
		`{"perfil_id":"`+perfil.ID+`","principal":true}`))
	t.Cleanup(func() {
		h.expect(http.StatusNoContent, http.MethodDelete, "/api/v1/users/"+readerID.String()+"/lotacoes/"+lot.ID, admin, "")
		h.expect(http.StatusNoContent, http.MethodDelete, "/api/v1/iam/perfis/"+perfil.ID, admin, "")
	})

	// CPF inválido => 422.
	h.expect(http.StatusUnprocessableEntity, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"11111111111","nome":"Teste"}`)

	// Gera CPF válido único para o teste usando o dígito verificador padrão.
	cpf := gerarCPFValido()
	created := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+cpf+`","nome":"Maria `+sfx+`","email":"maria.`+sfx+`@exemplo.org","enderecos":[{"cep":"78720300","logradouro":"Av Principal","numero":"100","bairro":"Centro","municipio_ibge":"5107602","uf":"MT","principal":true}]}`))

	// Documento duplicado => 409.
	h.expect(http.StatusConflict, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+cpf+`","nome":"Duplicada"}`)

	// Admin (pessoas:manage) vê documento completo; leitor (pessoas:read) vê mascarado (LGPD).
	bodyAdmin := h.expect(http.StatusOK, http.MethodGet, "/api/v1/pessoas/"+created.ID, admin, "").Body.String()
	if !strings.Contains(bodyAdmin, `"documento":"`+cpf+`"`) {
		t.Fatalf("admin deveria ver CPF completo, veio: %s", bodyAdmin)
	}
	bodyReader := h.expect(http.StatusOK, http.MethodGet, "/api/v1/pessoas/"+created.ID, reader, "").Body.String()
	if strings.Contains(bodyReader, cpf) || !strings.Contains(bodyReader, "***") {
		t.Fatalf("leitor deveria ver CPF mascarado, veio: %s", bodyReader)
	}

	// Encontrar por documento e busca paginada.
	found := h.expect(http.StatusOK, http.MethodGet, "/api/v1/pessoas/documento?tipo=cpf&numero="+cpf, admin, "").Body.String()
	if !strings.Contains(found, created.ID) {
		t.Fatalf("encontrar por documento deveria achar %s: %s", created.ID, found)
	}
	list := h.expect(http.StatusOK, http.MethodGet, "/api/v1/pessoas?q=Maria+"+sfx, reader, "").Body.String()
	if !strings.Contains(list, created.ID) {
		t.Fatalf("busca deveria listar %s: %s", created.ID, list)
	}

	// Alterar (pessoas:manage) e ID inválido (400).
	updated := h.expect(http.StatusOK, http.MethodPut, "/api/v1/pessoas/"+created.ID, admin,
		`{"nome":"Maria Alterada `+sfx+`","email":"nova.`+sfx+`@exemplo.org"}`).Body.String()
	if !strings.Contains(updated, "Maria Alterada "+sfx) {
		t.Fatalf("alteração deveria atualizar nome: %s", updated)
	}
	h.expect(http.StatusBadRequest, http.MethodGet, "/api/v1/pessoas/nao-e-uuid", admin, "")
	h.expect(http.StatusBadRequest, http.MethodPut, "/api/v1/pessoas/nao-e-uuid", admin, `{"nome":"X"}`)
	h.expect(http.StatusNotFound, http.MethodGet, "/api/v1/pessoas/documento?tipo=cpf&numero=52998224725", admin, "")
}

func gerarCPFValido() string {
	raw := uuid.New()
	d := make([]int, 11)
	for i := 0; i < 9; i++ {
		d[i] = int(raw[i]) % 10
	}
	// Evita todos os dígitos iguais.
	allEq := true
	for i := 1; i < 9; i++ {
		if d[i] != d[0] {
			allEq = false
			break
		}
	}
	if allEq {
		d[8] = (d[0] + 1) % 10
	}
	for pos := 9; pos < 11; pos++ {
		sum := 0
		for i := 0; i < pos; i++ {
			sum += d[i] * (pos + 1 - i)
		}
		rem := (sum * 10) % 11
		if rem == 10 {
			rem = 0
		}
		d[pos] = rem
	}
	buf := make([]byte, 11)
	for i, v := range d {
		buf[i] = byte('0' + v)
	}
	return string(buf)
}
