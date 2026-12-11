package auth

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
)

func TestExigirEscopo(t *testing.T) {
	entA, entB, unidA := uuid.New(), uuid.New(), uuid.New()
	naA := WithIdentity(context.Background(), Identity{Scopes: []Scope{grant([]string{"financeiro:pagar"}, &entA, nil, nil, unidA)}})

	if err := ExigirEscopo(context.Background(), PermFinanceiroPagar, InEntidade(entB)); err != nil {
		t.Fatalf("chamada interna (sem identidade) é do sistema: %v", err)
	}
	if err := ExigirEscopo(naA, PermFinanceiroPagar, InEntidade(entA)); err != nil {
		t.Fatalf("na própria entidade: %v", err)
	}
	if err := ExigirEscopo(naA, PermFinanceiroPagar, InEntidade(entA, &unidA)); err != nil {
		t.Fatalf("em unidade da própria entidade: %v", err)
	}
	err := ExigirEscopo(naA, PermFinanceiroPagar, InEntidade(entB))
	var ae *apperrors.Error
	if !errors.As(err, &ae) || ae.Status != 403 {
		t.Fatalf("outra entidade deveria ser 403, veio %v", err)
	}
	if err := ExigirEscopo(naA, PermFinanceiroManage, InEntidade(entA)); err == nil {
		t.Fatal("permissão que a concessão não tem deveria ser negada")
	}
}

func TestEscopoDoContexto(t *testing.T) {
	entA, unidA, unidB := uuid.New(), uuid.New(), uuid.New()

	if e := EscopoDoContexto(context.Background(), PermFrotaRead); !e.Todos {
		t.Fatalf("sem identidade é Todos: %+v", e)
	}
	global := WithIdentity(context.Background(), Identity{Scopes: []Scope{grant([]string{"frota:read"}, nil, nil, nil)}})
	if e := EscopoDoContexto(global, PermFrotaRead); !e.Todos {
		t.Fatalf("concessão global é Todos: %+v", e)
	}
	nada := WithIdentity(context.Background(), Identity{Scopes: []Scope{grant([]string{"blog:manage"}, &entA, nil, nil)}})
	e := EscopoDoContexto(nada, PermFrotaRead)
	if e.Todos || e.Entidades == nil || e.Unidades == nil || len(e.Entidades)+len(e.Unidades) != 0 {
		t.Fatalf("sem a permissão: nada, com slices vazios (não nil, para o SQL): %#v", e)
	}
	misto := WithIdentity(context.Background(), Identity{Scopes: []Scope{
		grant([]string{"frota:read"}, &entA, nil, nil, unidA),
		grant([]string{"frota:read"}, &entA, &unidB, nil, unidB),
	}})
	e = EscopoDoContexto(misto, PermFrotaRead)
	if e.Todos || !slices.Equal(e.Entidades, []uuid.UUID{entA}) || !slices.Contains(e.Unidades, unidA) || !slices.Contains(e.Unidades, unidB) {
		t.Fatalf("entidade e unidades cobertas: %#v", e)
	}
}
