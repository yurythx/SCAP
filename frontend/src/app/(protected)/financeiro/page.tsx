"use client";

import { BookOpen, Landmark, Plus, Receipt, Scale, Wallet } from "lucide-react";
import { useState, type FormEvent } from "react";

import { DataState } from "@/components/plataforma/DataState";
import { BarraBusca } from "@/components/plataforma/BarraBusca";
import { BuscaSelect } from "@/components/plataforma/BuscaSelect";
import { Pagination } from "@/components/plataforma/Pagination";
import { useBuscaPaginada } from "@/components/plataforma/useBuscaPaginada";
import { PageHeader } from "@/components/plataforma/PageHeader";
import { useAction } from "@/components/plataforma/useAction";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import { Dialog } from "@/components/ui/Dialog";
import { Input } from "@/components/ui/Input";
import { Select } from "@/components/ui/Select";
import { apiClient } from "@/lib/api/client";
import { useApiQuery } from "@/lib/api/swr";
import { usePlataforma } from "@/lib/plataforma/PlataformaProvider";
import type { OrgTree, Pessoa } from "@/lib/plataforma/types";

interface ContaBancaria {
  id: string;
  codigo: string;
  nome: string;
  banco_codigo?: string;
  saldo_atual: number;
  ativo: boolean;
}

interface ContaContabil {
  id: string;
  padrao: string;
  codigo: string;
  nome: string;
  tipo: string;
  natureza: string;
  aceita_lancamento: boolean;
}

interface Titulo {
  id: string;
  tipo: string;
  numero_documento?: string;
  numero_empenho?: string;
  descricao: string;
  valor_original: number;
  valor_pago: number;
  data_vencimento: string;
  status: string;
  origem?: string;
  pessoa_nome?: string;
  pessoa_documento?: string;
}

// Títulos gerados por outros módulos (o credor fica na descrição: Receita
// Federal, RPPS, FGTS Digital, servidores).
const ORIGEM_TITULO: Record<string, string> = {
  compras: "Compras (medição)",
  folha_liquido: "Folha — líquido",
  folha_prev_rgps: "Folha — INSS retido",
  folha_prev_rpps: "Folha — RPPS retido",
  folha_irrf: "Folha — IRRF retido",
  folha_fgts: "Folha — FGTS",
  folha_inss_patronal: "Folha — INSS patronal",
  folha_rpps_patronal: "Folha — RPPS patronal",
  importacao: "Sistema anterior (histórico)",
};

interface Lancamento {
  id: string;
  data_lancamento: string;
  historico: string;
  valor_total: number;
}

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

export default function FinanceiroPage() {
  const { can } = usePlataforma();
  const canManage = can("financeiro:manage");
  const canPagar = can("financeiro:pagar");
  const { run, pending } = useAction();

  const [aba, setAba] = useState<"titulos" | "contas" | "plano" | "lancamentos">("titulos");
  const [dialog, setDialog] = useState<"titulo" | "conta" | "plano" | "lancamento" | null>(null);
  // Por padrão, só o que ainda está a pagar/receber (o histórico liquidado
  // importado tem dezenas de milhares de títulos).
  const [statusTit, setStatusTit] = useState("aberto,parcial");
  const [tipoTit, setTipoTit] = useState("");
  const [vencDe, setVencDe] = useState("");
  const [vencAte, setVencAte] = useState("");
  const [baixarTituloId, setBaixarTituloId] = useState<string | null>(null);

  const titQ = useBuscaPaginada<Titulo>("v1/financeiro/titulos", {
    status: statusTit,
    tipo: tipoTit,
    vencimento_de: vencDe,
    vencimento_ate: vencAte,
  });
  const conQ = useApiQuery<ContaBancaria[]>("v1/financeiro/contas");
  const plaQ = useApiQuery<ContaContabil[]>("v1/financeiro/plano-contas");
  const lanQ = useBuscaPaginada<Lancamento>("v1/financeiro/lancamentos");
  const orgQ = useApiQuery<OrgTree[]>("v1/iam/org-tree");

  const titulos = titQ.itens;
  const contas = conQ.data ?? [];
  const plano = plaQ.data ?? [];
  const lancamentos = lanQ.itens;
  const entidades = orgQ.data ?? [];

  const entOpts = [
    {
      value: "",
      label: entidades.length ? "Selecione uma entidade..." : "Cadastre em Organização",
    },
    ...entidades.map((e) => ({ value: e.id, label: `${e.sigla} — ${e.nome}` })),
  ];
  const analiticasOpts = plano
    .filter((c) => c.aceita_lancamento)
    .map((c) => ({ value: c.id, label: `${c.codigo} — ${c.nome} (${c.padrao.toUpperCase()})` }));

  async function submitTitulo(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/financeiro/titulos", {
          entidade_id: s("entidade_id"),
          pessoa_id: s("pessoa_id"),
          tipo: s("tipo"),
          numero_documento: s("numero_documento"),
          numero_empenho: s("numero_empenho"),
          descricao: s("descricao"),
          valor_original: Number(s("valor_original") || "0"),
          data_emissao: s("data_emissao"),
          data_vencimento: s("data_vencimento"),
        }),
      "Título cadastrado",
    );
    if (ok) {
      setDialog(null);
      void titQ.lista.mutate();
    }
  }

  async function submitBaixa(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!baixarTituloId) return;
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post(`v1/financeiro/titulos/${baixarTituloId}/baixar`, {
          conta_bancaria_id: s("conta_bancaria_id"),
          data_baixa: s("data_baixa"),
          valor: Number(s("valor") || "0"),
          observacao: s("observacao"),
        }),
      "Baixa efetuada",
    );
    if (ok) {
      setBaixarTituloId(null);
      void titQ.lista.mutate();
      void conQ.mutate();
    }
  }

  async function submitConta(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/financeiro/contas", {
          entidade_id: s("entidade_id"),
          codigo: s("codigo"),
          nome: s("nome"),
          banco_codigo: s("banco_codigo"),
          saldo_atual: Number(s("saldo_atual") || "0"),
        }),
      "Conta bancária criada",
    );
    if (ok) {
      setDialog(null);
      void conQ.mutate();
    }
  }

  async function submitPlano(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/financeiro/plano-contas", {
          padrao: s("padrao"),
          codigo: s("codigo"),
          nome: s("nome"),
          tipo: s("tipo"),
          natureza: s("natureza"),
          aceita_lancamento: s("aceita_lancamento") !== "false",
        }),
      "Conta contábil cadastrada",
    );
    if (ok) {
      setDialog(null);
      void plaQ.mutate();
    }
  }

  async function submitLancamento(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const val = Number(s("valor") || "0");
    const ok = await run(
      () =>
        apiClient.post("v1/financeiro/lancamentos", {
          entidade_id: s("entidade_id"),
          data_lancamento: s("data_lancamento"),
          historico: s("historico"),
          itens: [
            { conta_id: s("conta_debito"), tipo: "debito", valor: val },
            { conta_id: s("conta_credito"), tipo: "credito", valor: val },
          ],
        }),
      "Lançamento contábil registrado",
    );
    if (ok) {
      setDialog(null);
      void lanQ.lista.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Financeiro e Contabilidade"
        description="Contas a pagar/receber, tesouraria, plano de contas (PCASP/CPC) e lançamentos por partidas dobradas."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("conta")}>
                <Plus className="h-4 w-4" />
                Conta
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("plano")}>
                <Plus className="h-4 w-4" />
                Plano
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("lancamento")}>
                <Plus className="h-4 w-4" />
                Lançamento
              </Button>
              <Button size="sm" onClick={() => setDialog("titulo")}>
                <Plus className="h-4 w-4" />
                Novo título
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist">
        <Button
          size="sm"
          variant={aba === "titulos" ? "primary" : "secondary"}
          onClick={() => setAba("titulos")}
        >
          <Receipt className="h-4 w-4" />
          Títulos ({titQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "contas" ? "primary" : "secondary"}
          onClick={() => setAba("contas")}
        >
          <Landmark className="h-4 w-4" />
          Contas ({contas.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "plano" ? "primary" : "secondary"}
          onClick={() => setAba("plano")}
        >
          <BookOpen className="h-4 w-4" />
          Plano de Contas ({plano.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "lancamentos" ? "primary" : "secondary"}
          onClick={() => setAba("lancamentos")}
        >
          <Scale className="h-4 w-4" />
          Lançamentos ({lanQ.total})
        </Button>
      </div>

      {aba === "titulos" && (
        <>
          <BarraBusca
            valor={titQ.texto}
            onChange={titQ.setTexto}
            placeholder="Buscar por credor, CPF/CNPJ, documento, empenho ou descrição..."
          >
            <Select
              aria-label="Situação"
              value={statusTit}
              onChange={(e) => setStatusTit(e.target.value)}
              options={[
                { value: "aberto,parcial", label: "Em aberto" },
                { value: "liquidado", label: "Liquidados" },
                { value: "cancelado", label: "Cancelados" },
                { value: "todos", label: "Todos" },
              ]}
            />
            <Select
              aria-label="Tipo"
              value={tipoTit}
              onChange={(e) => setTipoTit(e.target.value)}
              options={[
                { value: "", label: "Pagar e receber" },
                { value: "pagar", label: "A pagar" },
                { value: "receber", label: "A receber" },
              ]}
            />
            <Input
              aria-label="Vencimento de"
              type="date"
              value={vencDe}
              onChange={(e) => setVencDe(e.target.value)}
            />
            <Input
              aria-label="Vencimento até"
              type="date"
              value={vencAte}
              onChange={(e) => setVencAte(e.target.value)}
            />
          </BarraBusca>
          <DataState
            loading={titQ.lista.isLoading}
            error={titQ.lista.error}
            empty={titulos.length === 0}
            emptyTitle="Nenhum título cadastrado"
          >
            <ul className="grid gap-3">
              {titulos.map((t) => (
                <li key={t.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        {t.tipo === "pagar" ? "Pagar" : "Receber"} · {t.descricao}
                      </div>
                      {t.pessoa_nome && (
                        <div className="text-xs font-medium text-primary">
                          {t.pessoa_nome}
                          {t.pessoa_documento ? ` (${t.pessoa_documento})` : ""}
                        </div>
                      )}
                      <div className="text-xs text-muted-foreground">
                        Venc.: {t.data_vencimento} · Original: {BRL.format(t.valor_original)} ·
                        Pago: {BRL.format(t.valor_pago)}
                        {t.numero_documento ? ` · Doc. ${t.numero_documento}` : ""}
                        {t.numero_empenho ? ` · NE ${t.numero_empenho}` : ""}
                        {t.origem && ORIGEM_TITULO[t.origem]
                          ? ` · Origem: ${ORIGEM_TITULO[t.origem]}`
                          : ""}
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge
                        tone={
                          t.status === "liquidado"
                            ? "success"
                            : t.status === "cancelado"
                              ? "danger"
                              : "warning"
                        }
                      >
                        {t.status}
                      </Badge>
                      {canPagar && (t.status === "aberto" || t.status === "parcial") ? (
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={pending}
                          onClick={() => setBaixarTituloId(t.id)}
                        >
                          <Wallet className="h-4 w-4" />
                          Baixar
                        </Button>
                      ) : null}
                    </div>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={titQ.meta} onPage={titQ.setPage} />
        </>
      )}

      {aba === "contas" && (
        <DataState
          loading={conQ.isLoading}
          error={conQ.error}
          empty={contas.length === 0}
          emptyTitle="Nenhuma conta bancária cadastrada"
        >
          <ul className="grid gap-3">
            {contas.map((c) => (
              <li key={c.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {c.codigo} — {c.nome}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      Saldo atual: {BRL.format(c.saldo_atual)}
                    </div>
                  </div>
                  <Badge tone={c.ativo ? "success" : "neutral"}>
                    {c.ativo ? "Ativa" : "Inativa"}
                  </Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "plano" && (
        <DataState
          loading={plaQ.isLoading}
          error={plaQ.error}
          empty={plano.length === 0}
          emptyTitle="Nenhuma conta contábil cadastrada"
        >
          <ul className="grid gap-3">
            {plano.map((c) => (
              <li key={c.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {c.codigo} — {c.nome}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      {c.padrao.toUpperCase()} · {c.tipo} · {c.natureza}
                    </div>
                  </div>
                  <Badge tone={c.aceita_lancamento ? "success" : "neutral"}>
                    {c.aceita_lancamento ? "Analítica" : "Sintética"}
                  </Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "lancamentos" && (
        <>
          <DataState
            loading={lanQ.lista.isLoading}
            error={lanQ.lista.error}
            empty={lancamentos.length === 0}
            emptyTitle="Nenhum lançamento contábil"
          >
            <ul className="grid gap-3">
              {lancamentos.map((l) => (
                <li key={l.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        {l.data_lancamento} · {l.historico}
                      </div>
                    </div>
                    <Badge tone="success">{BRL.format(l.valor_total)}</Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={lanQ.meta} onPage={lanQ.setPage} />
        </>
      )}

      <Dialog open={dialog === "titulo"} onClose={() => setDialog(null)} title="Novo título">
        <form onSubmit={submitTitulo} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Select id="ft-ent" name="entidade_id" label="Entidade *" options={entOpts} required />
            <BuscaSelect<Pessoa>
              id="ft-pes"
              name="pessoa_id"
              label="Pessoa / Credor *"
              path="v1/pessoas"
              rotulo={(p) => `${p.nome} (${p.documento})`}
              required
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="ft-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "pagar", label: "A pagar" },
                { value: "receber", label: "A receber" },
              ]}
            />
            <Input
              id="ft-val"
              name="valor_original"
              label="Valor (R$) *"
              type="number"
              step="0.01"
              required
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="ft-doc" name="numero_documento" label="Documento / NF" />
            <Input
              id="ft-ne"
              name="numero_empenho"
              label="Nº Empenho (órgão público)"
              placeholder="2026NE00001"
            />
          </div>
          <Input id="ft-desc" name="descricao" label="Descrição *" required />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="ft-emi" name="data_emissao" label="Emissão *" type="date" required />
            <Input id="ft-ven" name="data_vencimento" label="Vencimento *" type="date" required />
          </div>
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={baixarTituloId !== null}
        onClose={() => setBaixarTituloId(null)}
        title="Baixar título"
      >
        <form onSubmit={submitBaixa} className="flex flex-col gap-3">
          <Select
            id="fb-con"
            name="conta_bancaria_id"
            label="Conta bancária *"
            options={contas.map((c) => ({
              value: c.id,
              label: `${c.codigo} — ${c.nome} (${BRL.format(c.saldo_atual)})`,
            }))}
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="fb-data" name="data_baixa" label="Data *" type="date" required />
            <Input
              id="fb-val"
              name="valor"
              label="Valor (R$) *"
              type="number"
              step="0.01"
              required
            />
          </div>
          <Input id="fb-obs" name="observacao" label="Observação" />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Confirmar baixa
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "conta"} onClose={() => setDialog(null)} title="Nova conta bancária">
        <form onSubmit={submitConta} className="flex flex-col gap-3">
          <Select id="fc-ent" name="entidade_id" label="Entidade *" options={entOpts} required />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="fc-cod" name="codigo" label="Código *" required />
            <Input id="fc-bco" name="banco_codigo" label="Banco (Febraban)" placeholder="001" />
          </div>
          <Input id="fc-nome" name="nome" label="Nome da conta *" required />
          <Input
            id="fc-sal"
            name="saldo_atual"
            label="Saldo inicial (R$)"
            type="number"
            step="0.01"
            defaultValue="0"
          />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "plano"} onClose={() => setDialog(null)} title="Nova conta contábil">
        <form onSubmit={submitPlano} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="fp-pad"
              name="padrao"
              label="Padrão *"
              options={[
                { value: "pcasp", label: "PCASP" },
                { value: "cpc", label: "CPC / Societário" },
              ]}
            />
            <Input id="fp-cod" name="codigo" label="Código *" required />
          </div>
          <Input id="fp-nome" name="nome" label="Nome *" required />
          <div className="grid gap-3 sm:grid-cols-3">
            <Select
              id="fp-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "ativo", label: "Ativo" },
                { value: "passivo", label: "Passivo" },
                { value: "patrimonio_liquido", label: "Patrimônio líquido" },
                { value: "receita", label: "Receita" },
                { value: "despesa", label: "Despesa" },
              ]}
            />
            <Select
              id="fp-nat"
              name="natureza"
              label="Natureza *"
              options={[
                { value: "devedora", label: "Devedora" },
                { value: "credora", label: "Credora" },
              ]}
            />
            <Select
              id="fp-ac"
              name="aceita_lancamento"
              label="Tipo conta"
              options={[
                { value: "true", label: "Analítica" },
                { value: "false", label: "Sintética" },
              ]}
            />
          </div>
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "lancamento"}
        onClose={() => setDialog(null)}
        title="Lançamento contábil (Partidas Dobradas)"
      >
        <form onSubmit={submitLancamento} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Select id="fl-ent" name="entidade_id" label="Entidade *" options={entOpts} required />
            <Input id="fl-data" name="data_lancamento" label="Data *" type="date" required />
          </div>
          <Input id="fl-hist" name="historico" label="Histórico *" required />
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="fl-deb"
              name="conta_debito"
              label="Conta Débito *"
              options={analiticasOpts}
              required
            />
            <Select
              id="fl-cred"
              name="conta_credito"
              label="Conta Crédito *"
              options={analiticasOpts}
              required
            />
          </div>
          <Input id="fl-val" name="valor" label="Valor (R$) *" type="number" step="0.01" required />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Registrar
            </Button>
          </div>
        </form>
      </Dialog>
    </div>
  );
}
