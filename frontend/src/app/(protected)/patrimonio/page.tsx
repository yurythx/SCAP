"use client";

import { ArrowRightLeft, Landmark, Plus } from "lucide-react";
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
import type { OrgTree } from "@/lib/plataforma/types";

interface Bem {
  id: string;
  entidade_id: string;
  tombamento: string;
  descricao: string;
  categoria: string;
  padrao_contabil: string;
  data_aquisicao: string;
  valor_aquisicao: number;
  valor_atual: number;
  situacao: string;
}

interface Movimentacao {
  id: string;
  bem_id: string;
  tipo: string;
  valor_ajuste: number;
  motivo?: string;
  data_movimento: string;
}

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

export default function PatrimonioPage() {
  const { can } = usePlataforma();
  const canManage = can("patrimonio:manage");
  const { run, pending } = useAction();

  const [situacaoBem, setSituacaoBem] = useState("");
  const [aba, setAba] = useState<"bens" | "movs">("bens");
  const [dialog, setDialog] = useState<"bem" | "mov" | null>(null);
  const [entidadeId, setEntidadeId] = useState("");
  const [padraoContabil, setPadraoContabil] = useState("mcasp");

  const bensQ = useBuscaPaginada<Bem>("v1/patrimonio/bens", { situacao: situacaoBem });
  const movsQ = useBuscaPaginada<Movimentacao>("v1/patrimonio/movimentacoes");
  const orgQ = useApiQuery<OrgTree[]>("v1/iam/org-tree");

  const bens = bensQ.itens;
  const movs = movsQ.itens;
  const entidades = orgQ.data ?? [];

  function handleEntidadeChange(id: string) {
    setEntidadeId(id);
    const ent = entidades.find((e) => e.id === id);
    if (!ent) return;
    setPadraoContabil(
      ent.regime === "empresa_estatal" || ent.regime === "organizacao_privada" ? "cpc" : "mcasp",
    );
  }

  async function submitBem(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/patrimonio/bens", {
          entidade_id: entidadeId || s("entidade_id"),
          tombamento: s("tombamento"),
          descricao: s("descricao"),
          categoria: s("categoria") || "moveis_equipamentos",
          padrao_contabil: padraoContabil,
          data_aquisicao: s("data_aquisicao"),
          valor_aquisicao: Number(s("valor_aquisicao") || "0"),
          taxa_depreciacao_anual: Number(s("taxa_depreciacao_anual") || "10"),
        }),
      "Bem tombado",
    );
    if (ok) {
      setDialog(null);
      void bensQ.lista.mutate();
    }
  }

  async function submitMov(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/patrimonio/movimentacoes", {
          bem_id: s("bem_id"),
          tipo: s("tipo"),
          valor_ajuste: Number(s("valor_ajuste") || "0"),
          motivo: s("motivo"),
          data_movimento: s("data_movimento"),
        }),
      "Movimentação registrada",
    );
    if (ok) {
      setDialog(null);
      void bensQ.lista.mutate();
      void movsQ.lista.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Patrimônio"
        description="Tombamento (MCASP ou CPC), depreciação, transferências, inventário e baixa de bens."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("mov")}>
                <Plus className="h-4 w-4" />
                Movimentar bem
              </Button>
              <Button size="sm" onClick={() => setDialog("bem")}>
                <Plus className="h-4 w-4" />
                Tombar bem
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist">
        <Button
          size="sm"
          variant={aba === "bens" ? "primary" : "secondary"}
          onClick={() => setAba("bens")}
        >
          <Landmark className="h-4 w-4" />
          Bens ({bensQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "movs" ? "primary" : "secondary"}
          onClick={() => setAba("movs")}
        >
          <ArrowRightLeft className="h-4 w-4" />
          Movimentações ({movsQ.total})
        </Button>
      </div>

      {aba === "bens" && (
        <>
          <BarraBusca
            valor={bensQ.texto}
            onChange={bensQ.setTexto}
            placeholder="Buscar por tombamento ou descrição..."
          >
            <Select
              aria-label="Situação"
              value={situacaoBem}
              onChange={(e) => setSituacaoBem(e.target.value)}
              options={[
                { value: "", label: "Situação: todas" },
                { value: "em_uso", label: "Em uso" },
                { value: "ocioso", label: "Ocioso" },
                { value: "manutencao", label: "Manutenção" },
                { value: "baixado", label: "Baixado" },
              ]}
            />
          </BarraBusca>
          <DataState
            loading={bensQ.lista.isLoading}
            error={bensQ.lista.error}
            empty={bens.length === 0}
            emptyTitle="Nenhum bem tombado"
          >
            <ul className="grid gap-3">
              {bens.map((b) => (
                <li key={b.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        {b.tombamento} — {b.descricao}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Padrão: {b.padrao_contabil.toUpperCase()} · Aquisição: {b.data_aquisicao} (
                        {BRL.format(b.valor_aquisicao)}) · Atual: {BRL.format(b.valor_atual)}
                      </div>
                    </div>
                    <Badge
                      tone={
                        b.situacao === "em_uso"
                          ? "success"
                          : b.situacao === "baixado"
                            ? "danger"
                            : "warning"
                      }
                    >
                      {b.situacao}
                    </Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={bensQ.meta} onPage={bensQ.setPage} />
        </>
      )}

      {aba === "movs" && (
        <>
          <DataState
            loading={movsQ.lista.isLoading}
            error={movsQ.lista.error}
            empty={movs.length === 0}
            emptyTitle="Nenhuma movimentação patrimonial"
          >
            <ul className="grid gap-3">
              {movs.map((m) => (
                <li key={m.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        {m.tipo} · {m.data_movimento}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {m.motivo || "Sem observação"} · Ajuste: {BRL.format(m.valor_ajuste)}
                      </div>
                    </div>
                    <Badge tone="neutral">{m.tipo}</Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={movsQ.meta} onPage={movsQ.setPage} />
        </>
      )}

      <Dialog
        open={dialog === "bem"}
        onClose={() => setDialog(null)}
        title="Tombar bem patrimonial"
      >
        <form onSubmit={submitBem} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="b-ent"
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
            <Input id="b-tomb" name="tombamento" label="Tombamento *" required />
          </div>
          <Input id="b-desc" name="descricao" label="Descrição *" required />
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="b-pad"
              name="padrao_contabil"
              label="Padrão contábil"
              value={padraoContabil}
              onChange={(e) => setPadraoContabil(e.target.value)}
              options={[
                { value: "mcasp", label: "MCASP (Público)" },
                { value: "cpc", label: "CPC (Societário/Estatal)" },
              ]}
            />
            <Input
              id="b-data"
              name="data_aquisicao"
              label="Data aquisição *"
              type="date"
              required
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id="b-val"
              name="valor_aquisicao"
              label="Valor aquisição (R$)"
              type="number"
              step="0.01"
              defaultValue="0"
            />
            <Input
              id="b-dep"
              name="taxa_depreciacao_anual"
              label="Depreciação (%/ano)"
              type="number"
              step="0.1"
              defaultValue="10"
            />
          </div>
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "mov"} onClose={() => setDialog(null)} title="Movimentar bem">
        <form onSubmit={submitMov} className="flex flex-col gap-3">
          <BuscaSelect<Bem>
            id="pm-bem"
            name="bem_id"
            label="Bem *"
            path="v1/patrimonio/bens"
            rotulo={(b) => `${b.tombamento} — ${b.descricao}`}
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="pm-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "transferencia", label: "Transferência" },
                { value: "depreciacao", label: "Depreciação" },
                { value: "reavaliacao", label: "Reavaliação" },
                { value: "inventario", label: "Inventário" },
                { value: "baixa", label: "Baixa" },
              ]}
            />
            <Input id="pm-data" name="data_movimento" label="Data *" type="date" required />
          </div>
          <Input
            id="pm-val"
            name="valor_ajuste"
            label="Valor ajuste (R$)"
            type="number"
            step="0.01"
            defaultValue="0"
          />
          <Input id="pm-mot" name="motivo" label="Motivo" />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>
    </div>
  );
}
