// Command clientes administra os clientes (órgãos) da instalação (ADR 093).
//
//	clientes listar
//	clientes criar   -nome "Prefeitura de X" -host x.scap.gov.br [-host ...] [-emissor https://sso/realms/x]
//	clientes dominio -id <uuid> -host outro.scap.gov.br
//	clientes exportar -id <uuid> -dir /caminho
//	clientes importar -dir /caminho   (recria o cliente exportado; confere os totais)
//	clientes apagar  -id <uuid> -confirmar "<nome exato>"
//
// Precisa do dono das tabelas (as variáveis DB_* do migrate): o papel da
// aplicação não grava no controle. Em produção: make prod-clientes ARGS="listar".
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/config"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/tenancy"
)

// hosts junta os -host repetidos.
type hosts []string

func (h *hosts) String() string     { return strings.Join(*h, ",") }
func (h *hosts) Set(v string) error { *h = append(*h, v); return nil }

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "clientes:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("uso: clientes listar | criar | exportar | apagar (veja o cabeçalho de cmd/clientes)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cfg, err := config.LoadDatabase()
	if err != nil {
		return err
	}
	pool, err := database.New(ctx, cfg, tenancy.PrepararPool)
	if err != nil {
		return err
	}
	defer pool.Close()

	cmd, resto := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	switch cmd {
	case "listar":
		lista, err := tenancy.ListarClientes(ctx, pool)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tNOME\tATIVO\tDOMÍNIOS\tSSO")
		for _, c := range lista {
			fmt.Fprintf(w, "%s\t%s\t%v\t%s\t%s\n", c.ID, c.Nome, c.Ativo, strings.Join(c.Hosts, ","), c.EmissorSSO)
		}
		return w.Flush()

	case "criar":
		var hs hosts
		nome := fs.String("nome", "", "nome do órgão")
		emissor := fs.String("emissor", "", "emissor do SSO (realm do Keycloak); vazio = o da instalação")
		fs.Var(&hs, "host", "domínio do órgão (repita para vários)")
		if err := fs.Parse(resto); err != nil {
			return err
		}
		id, err := tenancy.Provisionar(ctx, pool, *nome, hs, *emissor)
		if err != nil {
			return err
		}
		fmt.Printf("cliente criado: %s (%s)\n", id, *nome)
		return avisarSemDominio(ctx, pool)

	case "dominio":
		id := fs.String("id", "", "id do cliente")
		host := fs.String("host", "", "domínio a ligar ao cliente")
		if err := fs.Parse(resto); err != nil {
			return err
		}
		cliente, err := uuid.Parse(*id)
		if err != nil || *host == "" {
			return errors.New("dominio precisa de -id <uuid> e -host <domínio>")
		}
		if err := tenancy.AdicionarDominio(ctx, pool, cliente, *host); err != nil {
			return err
		}
		fmt.Printf("domínio %s ligado ao cliente %s\n", *host, cliente)
		return nil

	case "exportar":
		id := fs.String("id", "", "id do cliente")
		dir := fs.String("dir", "", "pasta de destino")
		if err := fs.Parse(resto); err != nil {
			return err
		}
		cliente, err := uuid.Parse(*id)
		if err != nil || *dir == "" {
			return errors.New("exportar precisa de -id <uuid> e -dir <pasta>")
		}
		n, err := tenancy.ExportarCliente(ctx, pool, cliente, *dir)
		if err != nil {
			return err
		}
		fmt.Printf("exportado: %d tabelas com linhas em %s\n", n, *dir)
		return nil

	case "importar":
		dir := fs.String("dir", "", "pasta com a exportação (cliente.json e os CSV)")
		if err := fs.Parse(resto); err != nil {
			return err
		}
		if *dir == "" {
			return errors.New("importar precisa de -dir <pasta>")
		}
		totais, err := tenancy.ImportarCliente(ctx, pool, *dir)
		if err != nil {
			return err
		}
		var linhas int64
		for _, n := range totais {
			linhas += n
		}
		fmt.Printf("importado: %d tabelas, %d linhas, totais conferidos\n", len(totais), linhas)
		return nil

	case "apagar":
		id := fs.String("id", "", "id do cliente")
		confirmar := fs.String("confirmar", "", "o nome exato do cliente")
		if err := fs.Parse(resto); err != nil {
			return err
		}
		cliente, err := uuid.Parse(*id)
		if err != nil {
			return errors.New("apagar precisa de -id <uuid> e -confirmar \"<nome exato>\"")
		}
		n, err := tenancy.ApagarCliente(ctx, pool, cliente, *confirmar)
		if err != nil {
			return err
		}
		fmt.Printf("cliente apagado: %d linhas removidas\n", n)
		return nil
	}
	return fmt.Errorf("comando desconhecido %q", cmd)
}

// avisarSemDominio lembra que, com mais de um cliente, quem não tem
// domínio cadastrado fica inalcançável (o host desconhecido dá 404).
func avisarSemDominio(ctx context.Context, pool *pgxpool.Pool) error {
	lista, err := tenancy.ListarClientes(ctx, pool)
	if err != nil {
		return err
	}
	if len(lista) < 2 {
		return nil
	}
	for _, c := range lista {
		if c.Ativo && len(c.Hosts) == 0 {
			fmt.Printf("ATENÇÃO: %s (%s) não tem domínio e deixou de ser alcançável; use: clientes dominio -id %s -host <domínio>\n",
				c.Nome, c.ID, c.ID)
		}
	}
	return nil
}
