package tenancy

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// PorCliente transforma uma rotina de segundo plano (um laço que só volta
// quando ctx termina) em uma cópia por cliente ativo, cada uma com o
// contexto do seu cliente: o banco devolve só os dados dele e o que ela
// grava sai com o cliente certo (ADR 093).
//
// A lista de clientes é conferida a cada intervalo: cliente novo ganha a
// sua cópia, cliente que saiu tem a sua cancelada. Se uma cópia falhar (ou
// terminar antes da hora), todas param e a falha volta para quem chamou —
// o supervisor do kernel reinicia com espera crescente.
func PorCliente(clientes func() []uuid.UUID, intervalo time.Duration, rotina func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithCancel(ctx)
		var wg sync.WaitGroup
		parar := func() { cancel(); wg.Wait() }
		falhas := make(chan error, 1)
		rodando := map[uuid.UUID]context.CancelFunc{}

		iniciar := func(c uuid.UUID) {
			cctx, ccancel := context.WithCancel(ComCliente(ctx, c))
			rodando[c] = ccancel
			wg.Add(1)
			go func() {
				defer wg.Done()
				err := rodar(cctx, rotina)
				if cctx.Err() != nil {
					return // parada de propósito
				}
				if err == nil {
					err = errors.New("a rotina terminou antes da hora")
				}
				select {
				case falhas <- fmt.Errorf("cliente %s: %w", c, err):
				default:
				}
			}()
		}
		conferir := func() {
			ativos := map[uuid.UUID]bool{}
			for _, c := range clientes() {
				ativos[c] = true
				if _, ok := rodando[c]; !ok {
					iniciar(c)
				}
			}
			for c, ccancel := range rodando {
				if !ativos[c] {
					ccancel()
					delete(rodando, c)
				}
			}
		}

		conferir()
		t := time.NewTicker(intervalo)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				parar()
				return nil
			case err := <-falhas:
				parar()
				return err
			case <-t.C:
				conferir()
			}
		}
	}
}

// rodar chama a rotina transformando pânico em erro: a cópia de um cliente
// não derruba o processo.
func rodar(ctx context.Context, rotina func(context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return rotina(ctx)
}
