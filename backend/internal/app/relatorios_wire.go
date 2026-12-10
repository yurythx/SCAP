package app

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/auth"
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
	}, func(ctx context.Context, _ map[string]string) ([]map[string]any, error) {
		rows, err := pool.Query(ctx, `SELECT nome, sigla, documento, regime, ativo FROM public.entidades ORDER BY nome`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var nome, sigla, doc, regime string
			var ativo bool
			if err := rows.Scan(&nome, &sigla, &doc, &regime, &ativo); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{
				"nome": nome, "sigla": sigla, "documento": doc, "regime": regime, "ativo": ativo,
			})
		}
		return out, rows.Err()
	})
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
