package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// A entidade guarda os dados institucionais completos (identificação
// fiscal, sede, contato e responsáveis). O CNPJ é conferido, os códigos
// ficam só com dígitos, e responsável e contador precisam existir no
// cadastro de pessoas. A leitura pública devolve só o id das pessoas.
func TestEntidadeDadosInstitucionaisHTTP(t *testing.T) {
	h := newHarness(t)
	admin := h.admin()
	sfx := uuid.NewString()[:6]

	resp := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Diretor `+sfx+`"}`))
	cont := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/pessoas", admin,
		`{"tipo":"fisica","documento_tipo":"cpf","documento":"`+gerarCPFValido()+`","nome":"Contador `+sfx+`"}`))

	corpo := func(extra string) string {
		return `{"nome":"Companhia ` + sfx + `","sigla":"CIA` + sfx + `","regime":"empresa_estatal","documento":"11.222.333/0001-81",
			"razao_social":"Companhia de Desenvolvimento ` + sfx + `","nome_fantasia":"CIA","natureza_juridica":"201-1",
			"cnae_principal":"8411-6/00","regime_tributario":"3","data_inicio_atividade":"2018-06-30",
			"registro_junta":"53300012345","cep":"70000-000","logradouro":"Avenida Central","numero":"100",
			"bairro":"Centro","municipio_ibge":"5300108","municipio_nome":"Município Exemplo","uf":"df",
			"telefone":"(66) 3400-0000","email":"contato@exemplo.gov.br","site":"https://exemplo.gov.br",
			"responsavel_pessoa_id":"` + resp.ID + `","responsavel_cargo":"Diretor-presidente",
			"contador_pessoa_id":"` + cont.ID + `","contador_crc":"DF-012345/O-1"` + extra + `}`
	}
	ent := data[idResp](t, h.expect(http.StatusCreated, http.MethodPost, "/api/v1/iam/entidades", admin, corpo("")))

	lista := h.expect(http.StatusOK, http.MethodGet, "/api/v1/iam/entidades", admin, "").Body.String()
	for _, esperado := range []string{
		`"documento":"11222333000181"`, `"natureza_juridica":"2011"`, `"cnae_principal":"8411600"`, `"cep":"70000000"`,
		`"uf":"DF"`, `"data_inicio_atividade":"2018-06-30"`, `"responsavel_pessoa_id":"` + resp.ID + `"`,
		`"contador_crc":"DF-012345/O-1"`, `"municipio_ibge":"5300108"`,
	} {
		if !strings.Contains(lista, esperado) {
			t.Errorf("faltou %s na listagem", esperado)
		}
	}

	// Atualização preserva e troca os campos (PUT substitui o cadastro).
	h.expect(http.StatusOK, http.MethodPut, "/api/v1/iam/entidades/"+ent.ID, admin,
		strings.Replace(corpo(""), `"numero":"100"`, `"numero":"200"`, 1))
	if s := h.expect(http.StatusOK, http.MethodGet, "/api/v1/iam/entidades", admin, "").Body.String(); !strings.Contains(s, `"numero":"200"`) {
		t.Error("PUT não gravou o número novo")
	}

	// Formatos inválidos e pessoas inexistentes: 422, sem gravar nada.
	invalidos := map[string]string{
		"CNPJ":        strings.Replace(corpo(""), "11.222.333/0001-81", "11.222.333/0001-82", 1),
		"CEP":         strings.Replace(corpo(""), "70000-000", "787", 1),
		"UF":          strings.Replace(corpo(""), `"uf":"df"`, `"uf":"m1"`, 1),
		"responsável": strings.Replace(corpo(""), resp.ID, uuid.NewString(), 1),
		"contador":    strings.Replace(corpo(""), cont.ID, uuid.NewString(), 1),
	}
	for nome, c := range invalidos {
		rec := h.expect(http.StatusUnprocessableEntity, http.MethodPut, "/api/v1/iam/entidades/"+ent.ID, admin, c)
		if nome == "responsável" && !strings.Contains(rec.Body.String(), "cadastro de pessoas") {
			t.Errorf("mensagem do responsável inexistente: %s", rec.Body.String())
		}
	}

}
