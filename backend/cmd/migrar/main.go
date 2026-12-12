// Command migrar prepara e (opcionalmente) efetiva um lote de migração a
// partir de um arquivo JSON, reusando os executores idempotentes e toda a
// validação/auditoria do importador — direto no banco, sem HTTP nem token.
// Uso:
//
//	DB_HOST=... DB_PORT=... DB_NAME=... DB_USER=... DB_PASSWORD=... \
//	  migrar --file lote.json [--efetivar] [--cliente <id>]
//
// Sem --efetivar, só prepara e mostra válidos/quarentena (dry-run). Com
// --efetivar, só efetiva se não houver itens em quarentena, a menos que
// --forcar seja passado.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/yurythx/scap/internal/app"
	"github.com/yurythx/scap/internal/platform/config"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/importador"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

type arquivoLote struct {
	Origem          string                 `json:"origem"`
	EntidadeDestino string                 `json:"entidade_destino"`
	Itens           []importador.ItemBruto `json:"itens"`
}

func main() {
	file := flag.String("file", "", "arquivo JSON do lote (origem, entidade_destino, itens)")
	efetivar := flag.Bool("efetivar", false, "efetivar após preparar (padrão: só dry-run)")
	forcar := flag.Bool("forcar", false, "efetivar mesmo com itens em quarentena")
	cliente := flag.String("cliente", "", "id do cliente; vazio = o único cliente da instalação")
	flag.Parse()
	if *file == "" {
		fmt.Fprintln(os.Stderr, "erro: --file é obrigatório")
		os.Exit(2)
	}
	if err := run(*file, *efetivar, *forcar, *cliente); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func run(file string, efetivar, forcar bool, cliente string) error {
	raw, err := os.ReadFile(filepath.Clean(file)) // #nosec G304 -- CLI local de migração; caminho fornecido pelo operador
	if err != nil {
		return err
	}
	var al arquivoLote
	if err := json.Unmarshal(raw, &al); err != nil {
		return fmt.Errorf("json inválido: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	ctx, err = tenancy.ComClienteDoTexto(ctx, cliente)
	if err != nil {
		return err
	}
	dbCfg, err := config.LoadDatabase()
	if err != nil {
		return fmt.Errorf("config do banco (DB_HOST/DB_PORT/DB_NAME/DB_USER/DB_PASSWORD): %w", err)
	}
	pool, err := database.New(ctx, dbCfg, tenancy.PrepararPool)
	if err != nil {
		return fmt.Errorf("conectar ao banco: %w", err)
	}
	defer pool.Close()

	store := importador.NewStore(pool)
	execs := app.ExecutoresImportador()
	exec := execs[al.EntidadeDestino]
	if exec == nil {
		return fmt.Errorf("sem executor para entidade_destino %q", al.EntidadeDestino)
	}

	lote, err := store.PrepararLote(ctx, importador.PrepararPedido{
		Origem:          al.Origem,
		EntidadeDestino: al.EntidadeDestino,
		Itens:           al.Itens,
	})
	if err != nil {
		return fmt.Errorf("preparar lote: %w", err)
	}
	fmt.Printf("lote=%s destino=%s linhas=%d validas=%d quarentena=%d\n",
		lote.ID, lote.EntidadeDestino, lote.TotalLinhas, lote.TotalValidas, lote.TotalQuarentena)

	if lote.TotalQuarentena > 0 {
		itens, e := store.ListarItens(ctx, lote.ID, "quarentena")
		if e == nil {
			n := len(itens)
			if n > 10 {
				n = 10
			}
			for _, it := range itens[:n] {
				fmt.Printf("  quarentena: chave=%s motivo=%s\n", it.ChaveOrigem, it.MotivoQuarentena)
			}
		}
	}

	if !efetivar {
		fmt.Println("dry-run: lote preparado, não efetivado (use --efetivar)")
		return nil
	}
	if lote.TotalQuarentena > 0 && !forcar {
		return fmt.Errorf("há %d itens em quarentena; corrija ou use --forcar", lote.TotalQuarentena)
	}
	fin, err := store.EfetivarLote(ctx, lote.ID, exec)
	if err != nil {
		return fmt.Errorf("efetivar lote: %w", err)
	}
	fmt.Printf("EFETIVADO lote=%s efetivadas=%d quarentena=%d status=%s\n",
		fin.ID, fin.TotalEfetivadas, fin.TotalQuarentena, fin.Status)
	return nil
}
