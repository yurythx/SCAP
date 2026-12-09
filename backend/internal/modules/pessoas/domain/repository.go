package domain

import (
	"context"

	"github.com/google/uuid"

	"github.com/yurythx/scap/internal/domain/pagination"
	"github.com/yurythx/scap/internal/platform/database"
)

// Filtro da busca: texto (nome ou começo do documento) e papel.
type Filtro struct {
	Texto string
	Papel string
}

// Repository é a porta de persistência do cadastro. Cada método recebe o
// executor (database.DBTX): o pool numa leitura, a transação de negócio
// numa escrita — o repositório nunca abre transação própria, para que a
// pessoa, o evento do outbox e a auditoria commitem ou revertam juntos.
type Repository interface {
	// Inserir grava a pessoa com os endereços; documento repetido no
	// cliente é ErrDocumentoRepetido.
	Inserir(ctx context.Context, db database.DBTX, p Pessoa) error
	// Atualizar grava os dados e troca os endereços.
	Atualizar(ctx context.Context, db database.DBTX, p Pessoa) error
	// Obter devolve a pessoa com endereços e papéis.
	Obter(ctx context.Context, db database.DBTX, id uuid.UUID) (Pessoa, error)
	// PorDocumento acha a pessoa pelo documento normalizado.
	PorDocumento(ctx context.Context, db database.DBTX, tipo, documento string) (Pessoa, error)
	// Buscar pagina por nome (sem diferença de caixa) ou começo do
	// documento, com os papéis e sem os endereços.
	Buscar(ctx context.Context, db database.DBTX, f Filtro, p pagination.Params) ([]Pessoa, int64, error)
	// AdicionarPapel dá o papel à pessoa; false se ela já o tinha.
	AdicionarPapel(ctx context.Context, db database.DBTX, id uuid.UUID, papel Papel) (bool, error)
}
