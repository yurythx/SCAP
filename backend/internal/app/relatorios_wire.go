package app

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/auth"
	"github.com/yurythx/scap/internal/platform/database"
	"github.com/yurythx/scap/internal/platform/kernel"
	"github.com/yurythx/scap/internal/platform/relatorios"
)

func registrarRelatoriosPlataforma(eng *relatorios.Engine, pool *pgxpool.Pool) {
	eng.Registrar(relatorios.Definicao{
		Chave:     "plataforma.entidades",
		Modulo:    "iam",
		Permissao: string(auth.PermIAMManage),
		Titulo:    "Entidades cadastradas",
		Descricao: "Relação de entidades, siglas, documentos e regimes jurídicos (ADR 099).",
		Colunas: []relatorios.Coluna{
			{Chave: "nome", Rotulo: "Nome"},
			{Chave: "sigla", Rotulo: "Sigla"},
			{Chave: "documento", Rotulo: "Documento"},
			{Chave: "regime", Rotulo: "Regime"},
			{Chave: "ativo", Rotulo: "Ativo"},
		},
	}, gerarConsulta(pool, `SELECT nome, sigla, documento, regime, ativo FROM public.entidades ORDER BY nome`, func() ([]any, func() map[string]any) {
		var nome, sigla, doc, regime string
		var ativo bool
		return []any{&nome, &sigla, &doc, &regime, &ativo}, func() map[string]any {
			return map[string]any{"nome": nome, "sigla": sigla, "documento": doc, "regime": regime, "ativo": ativo}
		}
	}))
}

// gerarConsulta monta o gerador de um relatório a partir da consulta SQL e
// de uma função que, a cada linha, dá os destinos do Scan e o mapa da linha.
func gerarConsulta(db database.DBTX, sql string, linha func() ([]any, func() map[string]any)) relatorios.GeradorFunc {
	return func(ctx context.Context, _ map[string]string) ([]map[string]any, error) {
		rows, err := db.Query(ctx, sql)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			destinos, montar := linha()
			if err := rows.Scan(destinos...); err != nil {
				return nil, err
			}
			out = append(out, montar())
		}
		return out, rows.Err()
	}
}

// ligarRelatoriosAoKernel faz o relatório de um módulo desligado sumir do
// catálogo e não ser gerado (2ª auditoria, achado A1).
func ligarRelatoriosAoKernel(eng *relatorios.Engine, k *kernel.Kernel) {
	if eng == nil || k == nil {
		return
	}
	eng.ComModulos(func(modulo string) bool {
		for _, st := range k.Status() {
			if st.Key == modulo {
				return st.Core || st.Enabled
			}
		}
		return true // módulo de plataforma, não é plug-in
	})
}
