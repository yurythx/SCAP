"use client";

import {
  Check,
  ClipboardList,
  FileSpreadsheet,
  Plus,
  Receipt,
  ShoppingCart,
  X,
} from "lucide-react";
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

interface Requisicao {
  id: string;
  entidade_id: string;
  perfil_contratacao: string;
  objeto: string;
  valor_estimado: number;
  status: string;
}

interface Cotacao {
  fornecedor_nome?: string;
  id: string;
  requisicao_id: string;
  fornecedor_pessoa_id: string;
  valor_total: number;
  prazo_entrega_dias: number;
  vencedora: boolean;
}

interface Ordem {
  fornecedor_nome?: string;
  id: string;
  requisicao_id: string;
  fornecedor_pessoa_id: string;
  numero: string;
  valor_total: number;
  valor_medido: number;
  status: string;
}

interface Medicao {
  id: string;
  ordem_id: string;
  numero_medicao: number;
  data_medicao: string;
  valor_medido: number;
  nota_fiscal?: string;
  status: string;
}

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

const PERFIL_LABEL: Record<string, string> = {
  lei_14133: "Lei 14.133/2021",
  lei_13303: "Lei 13.303/2016 (Estatal)",
  privado: "Compras Privadas",
};

export default function ComprasPage() {
  const { can } = usePlataforma();
  const canManage = can("compras:manage");
  const canAprovar = can("compras:aprovar");
  const { run, pending } = useAction();

  const [statusReq, setStatusReq] = useState("");
  const [aba, setAba] = useState<"requisicoes" | "cotacoes" | "ordens" | "medicoes">("requisicoes");
  const [dialog, setDialog] = useState<"req" | "cot" | "ord" | "med" | null>(null);
  const [entidadeId, setEntidadeId] = useState("");
  const [perfil, setPerfil] = useState("lei_14133");

  const reqQ = useBuscaPaginada<Requisicao>("v1/compras/requisicoes", { status: statusReq });
  const cotQ = useBuscaPaginada<Cotacao>("v1/compras/cotacoes");
  const ordQ = useBuscaPaginada<Ordem>("v1/compras/ordens");
  const medQ = useBuscaPaginada<Medicao>("v1/compras/medicoes");
  const orgQ = useApiQuery<OrgTree[]>("v1/iam/org-tree");

  const requisicoes = reqQ.itens;
  const cotacoes = cotQ.itens;
  const ordens = ordQ.itens;
  const medicoes = medQ.itens;
  const entidades = orgQ.data ?? [];

  function handleEntidadeChange(id: string) {
    setEntidadeId(id);
    const ent = entidades.find((e) => e.id === id);
    if (!ent) return;
    if (ent.regime === "empresa_estatal") setPerfil("lei_13303");
    else if (ent.regime === "organizacao_privada") setPerfil("privado");
    else setPerfil("lei_14133");
  }

  async function submitReq(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/compras/requisicoes", {
          entidade_id: entidadeId || s("entidade_id"),
          perfil_contratacao: perfil,
          objeto: s("objeto"),
          justificativa: s("justificativa"),
          valor_estimado: Number(s("valor_estimado") || "0"),
        }),
      "Requisição criada",
    );
    if (ok) {
      setDialog(null);
      void reqQ.lista.mutate();
    }
  }

  async function decidirReq(id: string, status: "aprovada" | "recusada") {
    const ok = await run(
      () => apiClient.post(`v1/compras/requisicoes/${id}/decidir`, { status }),
      status === "aprovada" ? "Requisição aprovada" : "Requisição recusada",
    );
    if (ok) void reqQ.lista.mutate();
  }

  async function submitCot(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/compras/cotacoes", {
          requisicao_id: s("requisicao_id"),
          fornecedor_pessoa_id: s("fornecedor_pessoa_id"),
          valor_total: Number(s("valor_total") || "0"),
          prazo_entrega_dias: Number(s("prazo_entrega_dias") || "0"),
          vencedora: s("vencedora") === "true",
        }),
      "Cotação registrada",
    );
    if (ok) {
      setDialog(null);
      void cotQ.lista.mutate();
    }
  }

  async function submitOrd(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/compras/ordens", {
          requisicao_id: s("requisicao_id"),
          fornecedor_pessoa_id: s("fornecedor_pessoa_id"),
          valor_total: Number(s("valor_total") || "0"),
        }),
      "Ordem de fornecimento emitida",
    );
    if (ok) {
      setDialog(null);
      void ordQ.lista.mutate();
    }
  }

  async function submitMed(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/compras/medicoes", {
          ordem_id: s("ordem_id"),
          data_medicao: s("data_medicao"),
          valor_medido: Number(s("valor_medido") || "0"),
          nota_fiscal: s("nota_fiscal"),
        }),
      "Medição registrada (aguardando atesto do fiscal)",
    );
    if (ok) {
      setDialog(null);
      void ordQ.lista.mutate();
      void medQ.lista.mutate();
    }
  }

  async function atestarMed(id: string, status: "aprovada" | "recusada") {
    const ok = await run(
      () => apiClient.post(`v1/compras/medicoes/${id}/atestar`, { status }),
      status === "aprovada" ? "Medição atestada pelo fiscal" : "Medição recusada",
    );
    if (ok) {
      void medQ.lista.mutate();
      void ordQ.lista.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Compras e Licitações"
        description="Requisições (Lei 14.133, Lei 13.303 e privado), cotações, ordens de fornecimento numeradas e medições."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("cot")}>
                <Plus className="h-4 w-4" />
                Cotação
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("ord")}>
                <Plus className="h-4 w-4" />
                Emitir ordem
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("med")}>
                <Plus className="h-4 w-4" />
                Medição
              </Button>
              <Button size="sm" onClick={() => setDialog("req")}>
                <Plus className="h-4 w-4" />
                Nova requisição
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist">
        <Button
          size="sm"
          variant={aba === "requisicoes" ? "primary" : "secondary"}
          onClick={() => setAba("requisicoes")}
        >
          <ClipboardList className="h-4 w-4" />
          Requisições ({reqQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "cotacoes" ? "primary" : "secondary"}
          onClick={() => setAba("cotacoes")}
        >
          <FileSpreadsheet className="h-4 w-4" />
          Cotações ({cotQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "ordens" ? "primary" : "secondary"}
          onClick={() => setAba("ordens")}
        >
          <ShoppingCart className="h-4 w-4" />
          Ordens ({ordQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "medicoes" ? "primary" : "secondary"}
          onClick={() => setAba("medicoes")}
        >
          <Receipt className="h-4 w-4" />
          Medições ({medQ.total})
        </Button>
      </div>

      {aba === "requisicoes" && (
        <>
          <BarraBusca
            valor={reqQ.texto}
            onChange={reqQ.setTexto}
            placeholder="Buscar pelo objeto ou justificativa..."
          >
            <Select
              aria-label="Situação"
              value={statusReq}
              onChange={(e) => setStatusReq(e.target.value)}
              options={[
                { value: "", label: "Situação: todas" },
                { value: "rascunho", label: "Rascunho" },
                { value: "em_aprovacao", label: "Em aprovação" },
                { value: "aprovada", label: "Aprovada" },
                { value: "recusada", label: "Recusada" },
                { value: "cancelada", label: "Cancelada" },
              ]}
            />
          </BarraBusca>
          <DataState
            loading={reqQ.lista.isLoading}
            error={reqQ.lista.error}
            empty={requisicoes.length === 0}
            emptyTitle="Nenhuma requisição cadastrada"
          >
            <ul className="grid gap-3">
              {requisicoes.map((r) => (
                <li key={r.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">{r.objeto}</div>
                      <div className="text-xs text-muted-foreground">
                        {PERFIL_LABEL[r.perfil_contratacao] ?? r.perfil_contratacao} · Estimado:{" "}
                        {BRL.format(r.valor_estimado)}
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge
                        tone={
                          r.status === "aprovada"
                            ? "success"
                            : r.status === "recusada"
                              ? "danger"
                              : "warning"
                        }
                      >
                        {r.status}
                      </Badge>
                      {canAprovar && (r.status === "em_aprovacao" || r.status === "rascunho") ? (
                        <>
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={pending}
                            onClick={() => void decidirReq(r.id, "aprovada")}
                          >
                            <Check className="h-4 w-4" />
                          </Button>
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={pending}
                            onClick={() => void decidirReq(r.id, "recusada")}
                          >
                            <X className="h-4 w-4" />
                          </Button>
                        </>
                      ) : null}
                    </div>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={reqQ.meta} onPage={reqQ.setPage} />
        </>
      )}

      {aba === "cotacoes" && (
        <>
          <DataState
            loading={cotQ.lista.isLoading}
            error={cotQ.lista.error}
            empty={cotacoes.length === 0}
            emptyTitle="Nenhuma cotação registrada"
          >
            <ul className="grid gap-3">
              {cotacoes.map((c) => (
                <li key={c.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        {BRL.format(c.valor_total)} · Prazo {c.prazo_entrega_dias} dia(s)
                      </div>
                      {c.fornecedor_nome && (
                        <div className="text-xs text-muted-foreground">{c.fornecedor_nome}</div>
                      )}
                    </div>
                    <Badge tone={c.vencedora ? "success" : "neutral"}>
                      {c.vencedora ? "Vencedora" : "Proposta"}
                    </Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={cotQ.meta} onPage={cotQ.setPage} />
        </>
      )}

      {aba === "ordens" && (
        <>
          <DataState
            loading={ordQ.lista.isLoading}
            error={ordQ.lista.error}
            empty={ordens.length === 0}
            emptyTitle="Nenhuma ordem de fornecimento emitida"
          >
            <ul className="grid gap-3">
              {ordens.map((o) => (
                <li key={o.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        {o.numero}
                        {o.fornecedor_nome ? ` · ${o.fornecedor_nome}` : ""}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Total: {BRL.format(o.valor_total)} · Medido: {BRL.format(o.valor_medido)}
                      </div>
                    </div>
                    <Badge tone={o.status === "concluida" ? "success" : "warning"}>
                      {o.status}
                    </Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={ordQ.meta} onPage={ordQ.setPage} />
        </>
      )}

      {aba === "medicoes" && (
        <>
          <DataState
            loading={medQ.lista.isLoading}
            error={medQ.lista.error}
            empty={medicoes.length === 0}
            emptyTitle="Nenhuma medição registrada"
          >
            <ul className="grid gap-3">
              {medicoes.map((m) => (
                <li key={m.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        Medição #{m.numero_medicao} · {BRL.format(m.valor_medido)}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Data: {m.data_medicao}
                        {m.nota_fiscal ? ` · NF ${m.nota_fiscal}` : ""}
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge
                        tone={
                          m.status === "aprovada"
                            ? "success"
                            : m.status === "recusada"
                              ? "danger"
                              : "warning"
                        }
                      >
                        {m.status === "aguardando_atesto" ? "Aguardando atesto" : m.status}
                      </Badge>
                      {canAprovar && m.status === "aguardando_atesto" ? (
                        <>
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={pending}
                            aria-label="Atestar medição"
                            onClick={() => void atestarMed(m.id, "aprovada")}
                          >
                            <Check className="h-4 w-4" />
                          </Button>
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={pending}
                            aria-label="Recusar medição"
                            onClick={() => void atestarMed(m.id, "recusada")}
                          >
                            <X className="h-4 w-4" />
                          </Button>
                        </>
                      ) : null}
                    </div>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={medQ.meta} onPage={medQ.setPage} />
        </>
      )}

      <Dialog
        open={dialog === "req"}
        onClose={() => setDialog(null)}
        title="Nova requisição de compra"
      >
        <form onSubmit={submitReq} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="cr-ent"
              name="entidade_id"
              label="Entidade *"
              value={entidadeId}
              onChange={(e) => handleEntidadeChange(e.target.value)}
              options={[
                {
                  value: "",
                  label: entidades.length ? "Selecione uma entidade..." : "Cadastre em Organização",
                },
                ...entidades.map((e) => ({ value: e.id, label: `${e.sigla} — ${e.nome}` })),
              ]}
              required
            />
            <Select
              id="cr-perf"
              name="perfil_contratacao"
              label="Perfil de contratação *"
              value={perfil}
              onChange={(e) => setPerfil(e.target.value)}
              options={Object.entries(PERFIL_LABEL).map(([value, label]) => ({ value, label }))}
            />
          </div>
          <Input id="cr-obj" name="objeto" label="Objeto *" required />
          <Input id="cr-just" name="justificativa" label="Justificativa" />
          <Input
            id="cr-val"
            name="valor_estimado"
            label="Valor estimado (R$) *"
            type="number"
            step="0.01"
            required
          />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "cot"} onClose={() => setDialog(null)} title="Registrar cotação">
        <form onSubmit={submitCot} className="flex flex-col gap-3">
          <BuscaSelect<Requisicao>
            id="cc-req"
            name="requisicao_id"
            label="Requisição *"
            path="v1/compras/requisicoes"
            rotulo={(r) => r.objeto}
            required
          />
          <BuscaSelect<Pessoa>
            id="cc-forn"
            name="fornecedor_pessoa_id"
            label="Fornecedor *"
            path="v1/pessoas"
            rotulo={(p) => `${p.nome} (${p.documento})`}
            required
          />
          <div className="grid gap-3 sm:grid-cols-3">
            <Input
              id="cc-val"
              name="valor_total"
              label="Valor total (R$) *"
              type="number"
              step="0.01"
              required
            />
            <Input
              id="cc-prz"
              name="prazo_entrega_dias"
              label="Prazo (dias)"
              type="number"
              defaultValue="10"
            />
            <Select
              id="cc-ven"
              name="vencedora"
              label="Vencedora"
              options={[
                { value: "false", label: "Não" },
                { value: "true", label: "Sim" },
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
        open={dialog === "ord"}
        onClose={() => setDialog(null)}
        title="Emitir ordem de fornecimento"
      >
        <form onSubmit={submitOrd} className="flex flex-col gap-3">
          <BuscaSelect<Requisicao>
            id="co-req"
            name="requisicao_id"
            label="Requisição aprovada *"
            path="v1/compras/requisicoes"
            params={{ status: "aprovada" }}
            rotulo={(r) => r.objeto}
            required
          />
          <BuscaSelect<Pessoa>
            id="co-forn"
            name="fornecedor_pessoa_id"
            label="Fornecedor *"
            path="v1/pessoas"
            rotulo={(p) => `${p.nome} (${p.documento})`}
            required
          />
          <Input
            id="co-val"
            name="valor_total"
            label="Valor total (R$) *"
            type="number"
            step="0.01"
            required
          />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Emitir
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "med"} onClose={() => setDialog(null)} title="Registrar medição">
        <form onSubmit={submitMed} className="flex flex-col gap-3">
          <Select
            id="cm-ord"
            name="ordem_id"
            label="Ordem de fornecimento *"
            options={ordens
              .filter((o) => o.status !== "concluida" && o.status !== "cancelada")
              .map((o) => ({
                value: o.id,
                label: `${o.numero} (saldo ${BRL.format(o.valor_total - o.valor_medido)})`,
              }))}
            required
          />
          <div className="grid gap-3 sm:grid-cols-3">
            <Input id="cm-data" name="data_medicao" label="Data *" type="date" required />
            <Input
              id="cm-val"
              name="valor_medido"
              label="Valor medido (R$) *"
              type="number"
              step="0.01"
              required
            />
            <Input id="cm-nf" name="nota_fiscal" label="Nota fiscal" />
          </div>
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
