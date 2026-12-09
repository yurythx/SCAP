package domain_test

import (
	"testing"

	"github.com/yurythx/scap/internal/modules/iam/domain"
)

func TestValidRegime(t *testing.T) {
	for _, r := range []string{
		domain.RegimeAdministracaoDireta,
		domain.RegimeAutarquiaFundacao,
		domain.RegimeEmpresaEstatal,
		domain.RegimeOrganizacaoPrivada,
	} {
		if !domain.ValidRegime(r) {
			t.Fatalf("esperava regime válido: %q", r)
		}
	}
	for _, r := range []string{"", "invalido", "ESTATAL", "prefeitura"} {
		if domain.ValidRegime(r) {
			t.Fatalf("esperava regime inválido: %q", r)
		}
	}
}
