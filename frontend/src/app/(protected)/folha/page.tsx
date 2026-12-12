"use client";

import { Banknote, Calculator, FileCheck2, ListChecks, Lock, Plus, Sliders } from "lucide-react";
import { useState, type FormEvent } from "react";

import { DataState } from "@/components/plataforma/DataState";
import { BuscaSelect } from "@/components/plataforma/BuscaSelect";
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
import type { OrgTree } from "@/lib/plataforma/types";

// 13º: mês 1 a 11 é a 1ª parcela (adiantamento); 12 ou 13, a parcela final.
function rotuloTipo(c: { tipo: string; mes: number }): string {
  if (c.tipo === "decimo_terceiro") return c.mes <= 11 ? "13º — 1ª parcela" : "13º — parcela final";
  if (c.tipo === "ferias") return "Férias";
  return c.tipo;
}

interface Rubrica {
  id: string;
  codigo: string;
  nome: string;
  natureza: string;
  codigo_esocial?: string;
  incide_inss: boolean;
  incide_irrf: boolean;
  incide_fgts: boolean;
  automatica: boolean;
  ativo: boolean;
}

interface Competencia {
  id: string;
  entidade_id: string;
  ano: number;
  mes: number;
  tipo: string;
  status: string;
  total_bruto: number;
  total_descontos: number;
  total_liquido: number;
  total_fgts: number;
  total_inss_patronal?: number;
  total_rpps_patronal?: number;
}

interface Contracheque {
  id: string;
  matricula: string;
  pessoa_nome: string;
  regime_trabalho: string;
  regime_previdencia: string;
  salario_base: number;
  total_proventos: number;
  total_descontos: number;
  valor_liquido: number;
  valor_inss: number;
  valor_irrf: number;
  valor_fgts: number;
}

interface EventoESocial {
  id: string;
  tipo_evento: string;
  status: string;
  protocolo?: string;
  created_at: string;
}

interface VinculoRH {
  pessoa_nome?: string;
  id: string;
  matricula: string;
  regime_trabalho: string;
  regime_previdencia: string;
}

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

export default function FolhaPage() {
  const { can } = usePlataforma();
  const canManage = can("folha:manage");
  const canFechar = can("folha:fechar");
  const { run, pending } = useAction();

  const [aba, setAba] = useState<"competencias" | "contracheques" | "rubricas" | "esocial">(
    "competencias",
  );
  const [compSelecionada, setCompSelecionada] = useState<string>("");
  const [dialog, setDialog] = useState<
    "competencia" | "rubrica" | "lancamento" | "parametros" | null
  >(null);
  const [paramEntId, setParamEntId] = useState<string>("");

  const compQ = useApiQuery<Competencia[]>("v1/folha/competencias");
  const rubQ = useApiQuery<Rubrica[]>("v1/folha/rubricas");
  const orgQ = useApiQuery<OrgTree[]>("v1/iam/org-tree");

  const competencias = compQ.data ?? [];
  const rubricas = rubQ.data ?? [];
  const entidades = orgQ.data ?? [];

  const activeCompId = compSelecionada || competencias[0]?.id || "";
  const activeComp = competencias.find((c) => c.id === activeCompId);

  const ccQ = useApiQuery<Contracheque[]>(
    activeCompId ? `v1/folha/competencias/${activeCompId}/contracheques` : null,
  );
  const esQ = useApiQuery<EventoESocial[]>(
    activeCompId ? `v1/folha/competencias/${activeCompId}/esocial` : null,
  );

  const contracheques = ccQ.data ?? [];
  const eventosESocial = esQ.data ?? [];

  const entOpts = [
    {
      value: "",
      label: entidades.length ? "Selecione uma entidade..." : "Cadastre em Organização",
    },
    ...entidades.map((e) => ({ value: e.id, label: `${e.sigla} — ${e.nome}` })),
  ];
  const compOpts = [
    {
      value: "",
      label: competencias.length ? "Selecione a competência..." : "Nenhuma competência",
    },
    ...competencias.map((c) => ({
      value: c.id,
      label: `${String(c.mes).padStart(2, "0")}/${c.ano} (${rotuloTipo(c)}) — ${c.status}`,
    })),
  ];
  const rubManuaisOpts = [
    { value: "", label: rubricas.length ? "Selecione a rubrica..." : "Cadastre uma rubrica" },
    ...rubricas
      .filter((r) => !r.automatica && r.ativo)
      .map((r) => ({ value: r.id, label: `${r.codigo} — ${r.nome} (${r.natureza})` })),
  ];

  async function submitCompetencia(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const ok = await run(
      () =>
        apiClient.post("v1/folha/competencias", {
          entidade_id: String(fd.get("entidade_id") ?? ""),
          ano: Number(fd.get("ano") ?? 2026),
          mes: Number(fd.get("mes") ?? 12),
          tipo: String(fd.get("tipo") ?? "mensal"),
        }),
      "Competência aberta com sucesso.",
    );
    if (ok) {
      setDialog(null);
      await compQ.mutate();
    }
  }

  async function submitRubrica(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const ok = await run(
      () =>
        apiClient.post("v1/folha/rubricas", {
          codigo: String(fd.get("codigo") ?? "").trim(),
          nome: String(fd.get("nome") ?? "").trim(),
          natureza: String(fd.get("natureza") ?? "provento"),
          codigo_esocial: String(fd.get("codigo_esocial") ?? "").trim(),
          incide_inss: fd.get("incide_inss") === "on",
          incide_irrf: fd.get("incide_irrf") === "on",
          incide_fgts: fd.get("incide_fgts") === "on",
        }),
      "Rubrica cadastrada com sucesso.",
    );
    if (ok) {
      setDialog(null);
      await rubQ.mutate();
    }
  }

  async function submitLancamento(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!activeCompId) return;
    const fd = new FormData(e.currentTarget);
    const ok = await run(
      () =>
        apiClient.post(`v1/folha/competencias/${activeCompId}/lancamentos`, {
          vinculo_id: String(fd.get("vinculo_id") ?? ""),
          rubrica_id: String(fd.get("rubrica_id") ?? ""),
          referencia: Number(fd.get("referencia") ?? 1),
          valor: Number(fd.get("valor") ?? 0),
        }),
      "Lançamento manual registrado. Recalcule a competência.",
    );
    if (ok) {
      setDialog(null);
      await ccQ.mutate();
    }
  }

  async function calcular(id: string) {
    const ok = await run(
      () => apiClient.post(`v1/folha/competencias/${id}/calcular`, {}),
      "Folha calculada (INSS/RPPS, IRRF e FGTS atualizados).",
    );
    if (ok) {
      setCompSelecionada(id);
      await Promise.all([compQ.mutate(), ccQ.mutate()]);
    }
  }

  async function fechar(id: string) {
    const ok = await run(
      () => apiClient.post(`v1/folha/competencias/${id}/fechar`, {}),
      "Competência fechada e eventos eSocial (S-1200/S-1202, S-1210 e S-1299) gerados.",
    );
    if (ok) {
      setCompSelecionada(id);
      await Promise.all([compQ.mutate(), esQ.mutate()]);
    }
  }

  async function submitParametros(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const entId = paramEntId || String(fd.get("entidade_id") ?? "");
    if (!entId) return;
    const pct = (k: string, def: number) => Number(fd.get(k) ?? def) / 100;
    const ok = await run(
      () =>
        apiClient.put(`v1/folha/parametros/${entId}`, {
          aliquota_rpps_servidor: pct("aliquota_rpps_servidor", 14),
          aliquota_rpps_patronal: pct("aliquota_rpps_patronal", 14),
          aliquota_inss_patronal: pct("aliquota_inss_patronal", 20),
          aliquota_rat: pct("aliquota_rat", 2),
          fap: Number(fd.get("fap") ?? 1),
          aliquota_terceiros: pct("aliquota_terceiros", 5.8),
        }),
      "Parâmetros previdenciários e patronais salvos.",
    );
    if (ok) setDialog(null);
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Folha de Pagamento e eSocial"
        description="Rubricas parametrizáveis, cálculo progressivo (INSS/RPPS, IRRF e FGTS), contracheques e eventos periódicos do eSocial."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("parametros")}>
                <Sliders className="mr-1 h-4 w-4" /> Alíquotas
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("rubrica")}>
                <Plus className="mr-1 h-4 w-4" /> Nova rubrica
              </Button>
              {activeComp && activeComp.status !== "fechada" ? (
                <Button size="sm" variant="secondary" onClick={() => setDialog("lancamento")}>
                  <ListChecks className="mr-1 h-4 w-4" /> Lançar rubrica
                </Button>
              ) : null}
              <Button size="sm" onClick={() => setDialog("competencia")}>
                <Plus className="mr-1 h-4 w-4" /> Nova competência
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            variant={aba === "competencias" ? "primary" : "secondary"}
            onClick={() => setAba("competencias")}
          >
            <Banknote className="mr-1 h-4 w-4" /> Competências ({competencias.length})
          </Button>
          <Button
            size="sm"
            variant={aba === "contracheques" ? "primary" : "secondary"}
            onClick={() => setAba("contracheques")}
          >
            <Calculator className="mr-1 h-4 w-4" /> Contracheques ({contracheques.length})
          </Button>
          <Button
            size="sm"
            variant={aba === "rubricas" ? "primary" : "secondary"}
            onClick={() => setAba("rubricas")}
          >
            <ListChecks className="mr-1 h-4 w-4" /> Rubricas ({rubricas.length})
          </Button>
          <Button
            size="sm"
            variant={aba === "esocial" ? "primary" : "secondary"}
            onClick={() => setAba("esocial")}
          >
            <FileCheck2 className="mr-1 h-4 w-4" /> eSocial ({eventosESocial.length})
          </Button>
        </div>
        {competencias.length > 0 ? (
          <div className="w-72">
            <Select
              aria-label="Competência ativa"
              options={compOpts}
              value={activeCompId}
              onChange={(e) => setCompSelecionada(e.target.value)}
            />
          </div>
        ) : null}
      </div>

      {aba === "competencias" ? (
        <DataState
          loading={compQ.isLoading}
          error={compQ.error}
          empty={competencias.length === 0}
          emptyTitle="Nenhuma competência aberta"
          emptyDescription="Abra uma competência mensal, complementar ou de 13º salário por entidade."
        >
          <div className="grid gap-3">
            {competencias.map((c) => (
              <Card key={c.id} className="flex flex-wrap items-center justify-between gap-4 p-4">
                <div className="space-y-1">
                  <div className="flex items-center gap-2">
                    <span className="font-semibold">
                      {String(c.mes).padStart(2, "0")}/{c.ano} — {rotuloTipo(c)}
                    </span>
                    <Badge tone={c.status === "fechada" ? "success" : "neutral"}>{c.status}</Badge>
                  </div>
                  <p className="text-sm text-[var(--fg-muted)]">
                    Bruto: {BRL.format(c.total_bruto)} · Descontos: {BRL.format(c.total_descontos)}{" "}
                    · Líquido: {BRL.format(c.total_liquido)} · FGTS: {BRL.format(c.total_fgts)}
                    {(c.total_inss_patronal ?? 0) > 0
                      ? ` · INSS Pat.: ${BRL.format(c.total_inss_patronal ?? 0)}`
                      : ""}
                    {(c.total_rpps_patronal ?? 0) > 0
                      ? ` · RPPS Pat.: ${BRL.format(c.total_rpps_patronal ?? 0)}`
                      : ""}
                  </p>
                </div>
                <div className="flex gap-2">
                  {canManage && c.status !== "fechada" ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={pending}
                      onClick={() => calcular(c.id)}
                    >
                      <Calculator className="mr-1 h-4 w-4" /> Calcular
                    </Button>
                  ) : null}
                  {canFechar && c.status === "calculada" ? (
                    <Button size="sm" disabled={pending} onClick={() => fechar(c.id)}>
                      <Lock className="mr-1 h-4 w-4" /> Fechar e gerar eSocial
                    </Button>
                  ) : null}
                </div>
              </Card>
            ))}
          </div>
        </DataState>
      ) : null}

      {aba === "contracheques" ? (
        <DataState
          loading={ccQ.isLoading}
          error={ccQ.error}
          empty={contracheques.length === 0}
          emptyTitle="Nenhum contracheque calculado"
          emptyDescription="Calcule a competência selecionada para gerar os contracheques dos vínculos ativos."
        >
          <div className="grid gap-3">
            {contracheques.map((cc) => (
              <Card key={cc.id} className="p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="font-semibold">
                    {cc.matricula} — {cc.pessoa_nome}
                  </span>
                  <div className="flex gap-2">
                    <Badge tone="neutral">{cc.regime_trabalho.toUpperCase()}</Badge>
                    <Badge tone="neutral">{cc.regime_previdencia.toUpperCase()}</Badge>
                  </div>
                </div>
                <p className="mt-2 text-sm text-[var(--fg-muted)]">
                  Proventos: {BRL.format(cc.total_proventos)} · INSS/RPPS:{" "}
                  {BRL.format(cc.valor_inss)} · IRRF: {BRL.format(cc.valor_irrf)} · Líquido:{" "}
                  {BRL.format(cc.valor_liquido)} · FGTS: {BRL.format(cc.valor_fgts)}
                </p>
              </Card>
            ))}
          </div>
        </DataState>
      ) : null}

      {aba === "rubricas" ? (
        <DataState
          loading={rubQ.isLoading}
          error={rubQ.error}
          empty={rubricas.length === 0}
          emptyTitle="Nenhuma rubrica cadastrada"
          emptyDescription="Cadastre proventos, descontos e incidências (INSS, IRRF, FGTS) conforme a tabela do eSocial."
        >
          <div className="grid gap-3">
            {rubricas.map((r) => (
              <Card key={r.id} className="flex flex-wrap items-center justify-between gap-3 p-4">
                <div>
                  <span className="font-semibold">
                    {r.codigo} — {r.nome}
                  </span>
                  <p className="text-sm text-[var(--fg-muted)]">
                    eSocial: {r.codigo_esocial || "—"} · INSS: {r.incide_inss ? "Sim" : "Não"} ·
                    IRRF: {r.incide_irrf ? "Sim" : "Não"} · FGTS: {r.incide_fgts ? "Sim" : "Não"}
                  </p>
                </div>
                <Badge tone="neutral">{r.natureza}</Badge>
              </Card>
            ))}
          </div>
        </DataState>
      ) : null}

      {aba === "esocial" ? (
        <DataState
          loading={esQ.isLoading}
          error={esQ.error}
          empty={eventosESocial.length === 0}
          emptyTitle="Nenhum evento eSocial gerado"
          emptyDescription="Feche uma competência calculada para gerar automaticamente os eventos S-1200/S-1202, S-1210 e S-1299."
        >
          <div className="grid gap-3">
            {eventosESocial.map((ev) => (
              <Card key={ev.id} className="flex items-center justify-between p-4">
                <div className="flex items-center gap-3">
                  <Badge tone="neutral">{ev.tipo_evento}</Badge>
                  <span className="text-sm text-[var(--fg-muted)]">
                    Protocolo: {ev.protocolo || "aguardando transmissão"}
                  </span>
                </div>
                <Badge tone={ev.status === "aceito" ? "success" : "neutral"}>{ev.status}</Badge>
              </Card>
            ))}
          </div>
        </DataState>
      ) : null}

      <Dialog
        open={dialog === "competencia"}
        onClose={() => setDialog(null)}
        title="Nova competência de folha"
      >
        <form onSubmit={submitCompetencia} className="space-y-4">
          <Select label="Entidade" name="entidade_id" required options={entOpts} />
          <div className="grid grid-cols-2 gap-3">
            <Input label="Ano" name="ano" type="number" defaultValue="2026" required />
            <Input
              label="Mês (1-13)"
              name="mes"
              type="number"
              min={1}
              max={13}
              defaultValue="12"
              required
            />
          </div>
          <Select
            label="Tipo"
            name="tipo"
            defaultValue="mensal"
            options={[
              { value: "mensal", label: "Mensal" },
              { value: "complementar", label: "Complementar" },
              {
                value: "decimo_terceiro",
                label: "13º Salário (mês 1 a 11: 1ª parcela; 12 ou 13: parcela final)",
              },
              { value: "rescisao", label: "Rescisão" },
            ]}
          />
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={() => setDialog(null)}>
              Cancelar
            </Button>
            <Button type="submit" disabled={pending}>
              Abrir competência
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "rubrica"} onClose={() => setDialog(null)} title="Nova rubrica">
        <form onSubmit={submitRubrica} className="space-y-4">
          <Input label="Código" name="codigo" required placeholder="Ex.: 0105" />
          <Input label="Nome" name="nome" required placeholder="Ex.: Gratificação de Função" />
          <div className="grid grid-cols-2 gap-3">
            <Select
              label="Natureza"
              name="natureza"
              defaultValue="provento"
              options={[
                { value: "provento", label: "Provento" },
                { value: "desconto", label: "Desconto" },
                { value: "informativo", label: "Informativo" },
              ]}
            />
            <Input label="Código eSocial (Tab. 03)" name="codigo_esocial" placeholder="Ex.: 1201" />
          </div>
          <div className="flex flex-wrap gap-4 text-sm">
            <label className="flex items-center gap-2">
              <input type="checkbox" name="incide_inss" defaultChecked /> Incide INSS/RPPS
            </label>
            <label className="flex items-center gap-2">
              <input type="checkbox" name="incide_irrf" defaultChecked /> Incide IRRF
            </label>
            <label className="flex items-center gap-2">
              <input type="checkbox" name="incide_fgts" defaultChecked /> Incide FGTS
            </label>
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={() => setDialog(null)}>
              Cancelar
            </Button>
            <Button type="submit" disabled={pending}>
              Salvar rubrica
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "lancamento"}
        onClose={() => setDialog(null)}
        title="Lançar rubrica manual na competência"
      >
        <form onSubmit={submitLancamento} className="space-y-4">
          <BuscaSelect<VinculoRH>
            name="vinculo_id"
            label="Vínculo (RH)"
            path="v1/rh/vinculos"
            params={{ situacao: "ativo" }}
            rotulo={(v) =>
              `${v.pessoa_nome ? `${v.pessoa_nome} — ` : ""}Matrícula ${v.matricula} (${v.regime_trabalho.toUpperCase()})`
            }
            required
          />
          <Select label="Rubrica" name="rubrica_id" required options={rubManuaisOpts} />
          <div className="grid grid-cols-2 gap-3">
            <Input
              label="Referência"
              name="referencia"
              type="number"
              step="0.01"
              defaultValue="1"
            />
            <Input label="Valor (R$)" name="valor" type="number" step="0.01" min={0} required />
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={() => setDialog(null)}>
              Cancelar
            </Button>
            <Button type="submit" disabled={pending}>
              Lançar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "parametros"}
        onClose={() => setDialog(null)}
        title="Parâmetros previdenciários e patronais por entidade"
      >
        <form onSubmit={submitParametros} className="space-y-4">
          <Select
            label="Entidade"
            name="entidade_id"
            required
            value={paramEntId}
            onChange={(e) => setParamEntId(e.target.value)}
            options={entOpts}
          />
          <div className="grid grid-cols-2 gap-3">
            <Input
              label="RPPS Servidor (%)"
              name="aliquota_rpps_servidor"
              type="number"
              step="0.01"
              min={0}
              max={50}
              defaultValue="14"
              required
            />
            <Input
              label="RPPS Patronal (%)"
              name="aliquota_rpps_patronal"
              type="number"
              step="0.01"
              min={0}
              max={50}
              defaultValue="14"
              required
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Input
              label="INSS Patronal CPP (%)"
              name="aliquota_inss_patronal"
              type="number"
              step="0.01"
              min={0}
              max={50}
              defaultValue="20"
              required
            />
            <Input
              label="RAT / GIIL-RAT (%)"
              name="aliquota_rat"
              type="number"
              step="0.01"
              min={0}
              max={10}
              defaultValue="2"
              required
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Input
              label="FAP (0,50 a 2,00)"
              name="fap"
              type="number"
              step="0.0001"
              min={0.5}
              max={2}
              defaultValue="1"
              required
            />
            <Input
              label="Terceiros / Sistema S (%)"
              name="aliquota_terceiros"
              type="number"
              step="0.01"
              min={0}
              max={20}
              defaultValue="5.8"
              required
            />
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={() => setDialog(null)}>
              Cancelar
            </Button>
            <Button type="submit" disabled={pending}>
              Salvar alíquotas
            </Button>
          </div>
        </form>
      </Dialog>
    </div>
  );
}
