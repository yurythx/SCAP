package auth

import (
	"context"

	"github.com/google/uuid"

	apperrors "github.com/yurythx/scap/internal/domain/errors"
)

// Escopo dos módulos operacionais (ADR 013): RH, folha, compras, financeiro,
// patrimônio e frota têm recursos posicionados numa entidade (e, às vezes,
// numa unidade). A decisão sobre um recurso EXISTENTE é do serviço, depois de
// carregá-lo — a rota só garante que a permissão existe em algum escopo.
//
// Chamadas internas (workers, importador, outro módulo) não carregam
// identidade: são do sistema e não são restringidas aqui. Toda rota HTTP
// passa antes por RequirePermission, que exige identidade.

// ExigirEscopo devolve Forbidden quando a identidade do contexto não tem
// permission sobre o alvo t.
func ExigirEscopo(ctx context.Context, permission Permission, t Target) error {
	id, ok := IdentityFromContext(ctx)
	if !ok || Can(id, permission, t) {
		return nil
	}
	return apperrors.Forbidden("sem permissão nesta entidade ou unidade")
}

// EscopoSQL é onde a identidade tem a permissão, no formato de filtro de
// consulta: Todos, ou as entidades e as unidades (já expandidas) cobertas.
// O filtro vai no SQL, antes do LIMIT — filtrar depois esconderia linhas da
// página e quebraria a contagem.
type EscopoSQL struct {
	Todos     bool
	Entidades []uuid.UUID
	Unidades  []uuid.UUID
}

// EscopoDoContexto calcula o EscopoSQL da identidade do contexto. Sem
// identidade (chamada interna) é Todos.
func EscopoDoContexto(ctx context.Context, permission Permission) EscopoSQL {
	id, ok := IdentityFromContext(ctx)
	if !ok {
		return EscopoSQL{Todos: true}
	}
	c := CoverageOf(id, permission)
	e := EscopoSQL{Todos: c.All, Entidades: c.Entidades, Unidades: c.Unidades}
	if e.Entidades == nil {
		e.Entidades = []uuid.UUID{}
	}
	if e.Unidades == nil {
		e.Unidades = []uuid.UUID{}
	}
	return e
}
