package app

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yurythx/scap/internal/platform/relatorios"
)

// registrarRelatoriosOperacionais registra no motor de relatórios (entrega 0.7)
// os relatórios gerenciais nativos dos módulos operacionais (exportação CSV/JSON
// respeitando estritamente o RLS do cliente autenticado).
func registrarRelatoriosOperacionais(eng *relatorios.Engine, pool *pgxpool.Pool) {
	if eng == nil || pool == nil {
		return
	}

	eng.Registrar(relatorios.Definicao{
		Chave:     "rh.vinculos_ativos",
		Modulo:    "rh",
		Permissao: "rh:read",
		Titulo:    "Quadro de Vínculos Funcionais",
		Descricao: "Relação de vínculos ativos/férias com matrícula, pessoa, cargo, regime e remuneração.",
		Colunas: []relatorios.Coluna{
			{Chave: "matricula", Rotulo: "Matrícula"},
			{Chave: "nome", Rotulo: "Nome"},
			{Chave: "cargo", Rotulo: "Cargo"},
			{Chave: "regime_trabalho", Rotulo: "Regime Trabalho"},
			{Chave: "regime_previdencia", Rotulo: "Previdência"},
			{Chave: "salario_mensal", Rotulo: "Salário Mensal"},
			{Chave: "situacao", Rotulo: "Situação"},
		},
	}, func(ctx context.Context, _ map[string]string) ([]map[string]any, error) {
		rows, err := pool.Query(ctx, `
			SELECT v.matricula, p.nome, c.nome, v.regime_trabalho, v.regime_previdencia, v.salario_mensal::float8, v.situacao
			FROM public.rh_vinculos v
			JOIN public.pessoas p ON p.id = v.pessoa_id
			JOIN public.rh_cargos c ON c.id = v.cargo_id
			WHERE v.situacao IN ('ativo', 'ferias', 'afastado')
			ORDER BY p.nome LIMIT 5000`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var mat, nome, cargo, rt, rp, sit string
			var sal float64
			if err := rows.Scan(&mat, &nome, &cargo, &rt, &rp, &sal, &sit); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{
				"matricula": mat, "nome": nome, "cargo": cargo,
				"regime_trabalho": rt, "regime_previdencia": rp,
				"salario_mensal": fmt.Sprintf("%.2f", sal), "situacao": sit,
			})
		}
		return out, rows.Err()
	})

	eng.Registrar(relatorios.Definicao{
		Chave:     "almox.posicao_estoque",
		Modulo:    "almoxarifado",
		Permissao: "almoxarifado:read",
		Titulo:    "Posição de Estoque e Custo Médio",
		Descricao: "Itens de almoxarifado e EPIs com saldo atual, estoque mínimo e custo médio ponderado.",
		Colunas: []relatorios.Coluna{
			{Chave: "codigo", Rotulo: "Código"},
			{Chave: "descricao", Rotulo: "Descrição"},
			{Chave: "categoria", Rotulo: "Categoria"},
			{Chave: "eh_epi", Rotulo: "EPI"},
			{Chave: "ca_numero", Rotulo: "CA"},
			{Chave: "saldo_atual", Rotulo: "Saldo Atual"},
			{Chave: "custo_medio", Rotulo: "Custo Médio"},
		},
	}, func(ctx context.Context, _ map[string]string) ([]map[string]any, error) {
		rows, err := pool.Query(ctx, `
			SELECT codigo, descricao, categoria, eh_epi, ca_numero, saldo_atual::float8, custo_medio::float8
			FROM public.almox_itens
			WHERE ativo = true
			ORDER BY saldo_atual DESC, codigo LIMIT 5000`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var cod, desc, cat, ca string
			var epi bool
			var saldo, cm float64
			if err := rows.Scan(&cod, &desc, &cat, &epi, &ca, &saldo, &cm); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{
				"codigo": cod, "descricao": desc, "categoria": cat,
				"eh_epi": epi, "ca_numero": ca,
				"saldo_atual": fmt.Sprintf("%.3f", saldo), "custo_medio": fmt.Sprintf("%.4f", cm),
			})
		}
		return out, rows.Err()
	})

	eng.Registrar(relatorios.Definicao{
		Chave:     "frota.veiculos_ativos",
		Modulo:    "frota",
		Permissao: "frota:read",
		Titulo:    "Frota de Veículos e Maquinário",
		Descricao: "Relação de veículos e máquinas com placa, tipo, medidor atual e situação.",
		Colunas: []relatorios.Coluna{
			{Chave: "codigo_frota", Rotulo: "Código"},
			{Chave: "placa", Rotulo: "Placa"},
			{Chave: "tipo", Rotulo: "Tipo"},
			{Chave: "marca_modelo", Rotulo: "Marca/Modelo"},
			{Chave: "medidor_tipo", Rotulo: "Medidor"},
			{Chave: "medidor_atual", Rotulo: "Leitura Atual"},
			{Chave: "situacao", Rotulo: "Situação"},
		},
	}, func(ctx context.Context, _ map[string]string) ([]map[string]any, error) {
		rows, err := pool.Query(ctx, `
			SELECT codigo_frota, placa, tipo, marca_modelo, medidor_tipo, medidor_atual::float8, situacao
			FROM public.frota_veiculos
			ORDER BY codigo_frota LIMIT 5000`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var cod, placa, tipo, mod, mt, sit string
			var med float64
			if err := rows.Scan(&cod, &placa, &tipo, &mod, &mt, &med, &sit); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{
				"codigo_frota": cod, "placa": placa, "tipo": tipo,
				"marca_modelo": mod, "medidor_tipo": mt,
				"medidor_atual": fmt.Sprintf("%.2f", med), "situacao": sit,
			})
		}
		return out, rows.Err()
	})

	eng.Registrar(relatorios.Definicao{
		Chave:     "oficina.ordens_servico",
		Modulo:    "oficina",
		Permissao: "oficina:read",
		Titulo:    "Ordens de Serviço de Oficina",
		Descricao: "Ordens de manutenção vinculadas à frota com status, abertura e custos acumulados.",
		Colunas: []relatorios.Coluna{
			{Chave: "numero", Rotulo: "Número OS"},
			{Chave: "placa", Rotulo: "Placa"},
			{Chave: "tipo", Rotulo: "Tipo"},
			{Chave: "status", Rotulo: "Status"},
			{Chave: "descricao_problema", Rotulo: "Descrição"},
			{Chave: "custo_total", Rotulo: "Custo Total"},
		},
	}, func(ctx context.Context, _ map[string]string) ([]map[string]any, error) {
		rows, err := pool.Query(ctx, `
			SELECT o.numero, v.placa, o.tipo, o.status, o.descricao_problema, (o.custo_pecas + o.custo_mao_obra)::float8
			FROM public.oficina_ordens_servico o
			JOIN public.frota_veiculos v ON v.id = o.veiculo_id
			ORDER BY o.aberta_em DESC LIMIT 5000`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var num, placa, tipo, st, desc string
			var custo float64
			if err := rows.Scan(&num, &placa, &tipo, &st, &desc, &custo); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{
				"numero": num, "placa": placa, "tipo": tipo,
				"status": st, "descricao_problema": desc,
				"custo_total": fmt.Sprintf("%.2f", custo),
			})
		}
		return out, rows.Err()
	})

	eng.Registrar(relatorios.Definicao{
		Chave:     "financeiro.titulos_abertos",
		Modulo:    "financeiro",
		Permissao: "financeiro:read",
		Titulo:    "Títulos Financeiros a Pagar e Receber",
		Descricao: "Relação de títulos em aberto ou parciais com pessoa, vencimento e saldo.",
		Colunas: []relatorios.Coluna{
			{Chave: "tipo", Rotulo: "Tipo"},
			{Chave: "numero_documento", Rotulo: "Documento"},
			{Chave: "pessoa", Rotulo: "Pessoa"},
			{Chave: "valor_original", Rotulo: "Valor Original"},
			{Chave: "valor_pago", Rotulo: "Valor Pago"},
			{Chave: "data_vencimento", Rotulo: "Vencimento"},
			{Chave: "status", Rotulo: "Status"},
		},
	}, func(ctx context.Context, _ map[string]string) ([]map[string]any, error) {
		rows, err := pool.Query(ctx, `
			SELECT t.tipo, t.numero_documento, p.nome, t.valor_original::float8, t.valor_pago::float8,
			       to_char(t.data_vencimento, 'YYYY-MM-DD'), t.status
			FROM public.fin_titulos t
			JOIN public.pessoas p ON p.id = t.pessoa_id
			WHERE t.status IN ('aberto', 'parcial')
			ORDER BY t.data_vencimento ASC LIMIT 5000`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var tipo, doc, pes, venc, st string
			var orig, pago float64
			if err := rows.Scan(&tipo, &doc, &pes, &orig, &pago, &venc, &st); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{
				"tipo": tipo, "numero_documento": doc, "pessoa": pes,
				"valor_original": fmt.Sprintf("%.2f", orig), "valor_pago": fmt.Sprintf("%.2f", pago),
				"data_vencimento": venc, "status": st,
			})
		}
		return out, rows.Err()
	})

	eng.Registrar(relatorios.Definicao{
		Chave:     "folha.resumo_competencias",
		Modulo:    "folha",
		Permissao: "folha:read",
		Titulo:    "Resumo de Competências da Folha",
		Descricao: "Totais consolidados (bruto, descontos, líquido e FGTS) por competência.",
		Colunas: []relatorios.Coluna{
			{Chave: "competencia", Rotulo: "Competência"},
			{Chave: "tipo", Rotulo: "Tipo"},
			{Chave: "status", Rotulo: "Status"},
			{Chave: "total_bruto", Rotulo: "Total Bruto"},
			{Chave: "total_descontos", Rotulo: "Descontos"},
			{Chave: "total_liquido", Rotulo: "Total Líquido"},
			{Chave: "total_fgts", Rotulo: "FGTS"},
		},
	}, func(ctx context.Context, _ map[string]string) ([]map[string]any, error) {
		rows, err := pool.Query(ctx, `
			SELECT ano, mes, tipo, status, total_bruto::float8, total_descontos::float8, total_liquido::float8, total_fgts::float8
			FROM public.folha_competencias
			ORDER BY ano DESC, mes DESC LIMIT 500`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var ano, mes int
			var tipo, st string
			var br, ds, lq, fg float64
			if err := rows.Scan(&ano, &mes, &tipo, &st, &br, &ds, &lq, &fg); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{
				"competencia": fmt.Sprintf("%02d/%04d", mes, ano), "tipo": tipo, "status": st,
				"total_bruto": fmt.Sprintf("%.2f", br), "total_descontos": fmt.Sprintf("%.2f", ds),
				"total_liquido": fmt.Sprintf("%.2f", lq), "total_fgts": fmt.Sprintf("%.2f", fg),
			})
		}
		return out, rows.Err()
	})
}
