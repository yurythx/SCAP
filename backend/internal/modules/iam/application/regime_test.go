package application_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/modules/iam/domain"
)

func TestSaveEntidadeRegime(t *testing.T) {
	e := newEnv(t)
	svc := e.real()

	if _, err := svc.SaveEntidade(e.ctx, domain.Entidade{Nome: "Invalida", Regime: "invalido"}); !errors.Is(err, domain.ErrInvalidScope) {
		t.Fatalf("esperava ErrInvalidScope para regime inválido, veio %v", err)
	}

	sfx := uuid.NewString()[:6]
	created, err := svc.SaveEntidade(e.ctx, domain.Entidade{Nome: "Entidade " + sfx, Sigla: "E" + sfx, Ativo: true})
	if err != nil {
		t.Fatalf("criar entidade: %v", err)
	}
	t.Cleanup(func() { _ = svc.DeleteEntidade(e.ctx, created.ID) })
	if created.Regime != domain.RegimeAdministracaoDireta {
		t.Fatalf("regime padrão esperado %q, veio %q", domain.RegimeAdministracaoDireta, created.Regime)
	}

	updated, err := svc.SaveEntidade(e.ctx, domain.Entidade{
		ID: created.ID, Nome: created.Nome, Sigla: created.Sigla, Slug: created.Slug,
		Regime: domain.RegimeEmpresaEstatal, Ativo: true,
	})
	if err != nil {
		t.Fatalf("atualizar regime: %v", err)
	}
	if updated.Regime != domain.RegimeEmpresaEstatal {
		t.Fatalf("esperava %q, veio %q", domain.RegimeEmpresaEstatal, updated.Regime)
	}

	preserved, err := svc.SaveEntidade(e.ctx, domain.Entidade{
		ID: created.ID, Nome: created.Nome + " v2", Sigla: created.Sigla, Slug: created.Slug, Ativo: true,
	})
	if err != nil {
		t.Fatalf("atualizar sem informar regime: %v", err)
	}
	if preserved.Regime != domain.RegimeEmpresaEstatal {
		t.Fatalf("omitir regime deveria preservar %q, veio %q", domain.RegimeEmpresaEstatal, preserved.Regime)
	}
}
