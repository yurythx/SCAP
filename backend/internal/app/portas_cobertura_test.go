package app

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	ativosmod "github.com/yurythx/scap/internal/modules/ativos"
	contratosapp "github.com/yurythx/scap/internal/modules/contratos/application"
	"github.com/yurythx/scap/internal/platform/database/dbtest"
)

func TestPortaProgramasDoAtivo(t *testing.T) {
	ctx := context.Background()
	off := func() bool { return false }
	ligado := func() bool { return true }

	if _, err := (programasDoAtivo{}).Contar(ctx, nil, false, nil, "chrome"); !errors.Is(err, contratosapp.ErrProgramasIndisponiveis) {
		t.Fatalf("programas sem módulo: %v", err)
	}
	if _, err := (programasDoAtivo{mod: &ativosmod.Module{}, ativo: off}).Contar(ctx, nil, false, nil, "chrome"); err == nil {
		t.Fatal("programas desligados")
	}
	mod := &ativosmod.Module{}
	if _, err := (programasDoAtivo{mod: mod, ativo: ligado}).Contar(ctx, dbtest.Fail{}, false, nil, "chrome"); err == nil {
		t.Fatal("contagem")
	}
	uso, err := (programasDoAtivo{mod: mod, ativo: ligado}).Contar(ctx, contaDB{}, false, nil, "chrome")
	if err != nil || uso.Instalados != 2 || uso.ComInventario != 3 || !uso.Parcial {
		t.Fatalf("uso: %+v %v", uso, err)
	}
}

type contaDB struct{}

func (contaDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (contaDB) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (contaDB) QueryRow(context.Context, string, ...any) pgx.Row        { return contaRow{} }

type contaRow struct{}

func (contaRow) Scan(dest ...any) error {
	*dest[0].(*int) = 3
	*dest[1].(*int) = 2
	*dest[2].(*bool) = true
	return nil
}
