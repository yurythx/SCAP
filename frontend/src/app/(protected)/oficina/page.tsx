"use client";

import { CheckCircle2, CircleDot, Plus, Wrench } from "lucide-react";
import { useState, type FormEvent } from "react";

import { DataState } from "@/components/plataforma/DataState";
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

interface OrdemServico {
  id: string;
  veiculo_id: string;
  numero: string;
  tipo: string;
  status: string;
  descricao_problema: string;
  custo_pecas: number;
  custo_mao_obra: number;
}

interface Pneu {
  id: string;
  numero_fogo: string;
  marca_modelo: string;
  medida: string;
  posicao?: string;
  sulco_mm: number;
  recapagens: number;
  situacao: string;
}

interface VeiculoOpt {
  id: string;
  codigo_frota: string;
  marca_modelo: string;
}

interface AlmoxItemOpt {
  id: string;
  codigo: string;
  descricao: string;
  saldo_atual: number;
}

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

export default function OficinaPage() {
  const { can } = usePlataforma();
  const canManage = can("oficina:manage");
  const { run, pending } = useAction();

  const [aba, setAba] = useState<"os" | "pneus">("os");
  const [dialog, setDialog] = useState<"os" | "pneu" | null>(null);
  const [itemOsId, setItemOsId] = useState<string | null>(null);

  const osQ = useApiQuery<OrdemServico[]>("v1/oficina/os");
  const pneusQ = useApiQuery<Pneu[]>("v1/oficina/pneus");
  const veicQ = useApiQuery<VeiculoOpt[]>("v1/frota/veiculos");
  const almoxQ = useApiQuery<AlmoxItemOpt[]>("v1/almoxarifado/itens");

  const ordens = osQ.data ?? [];
  const pneus = pneusQ.data ?? [];
  const veiculos = veicQ.data ?? [];
  const almoxItens = almoxQ.data ?? [];

  async function submitOS(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/oficina/os", {
          veiculo_id: s("veiculo_id"),
          numero: s("numero"),
          tipo: s("tipo") || "corretiva",
          medidor_abertura: Number(s("medidor_abertura") || "0"),
          descricao_problema: s("descricao_problema"),
        }),
      "Ordem de serviço aberta",
    );
    if (ok) {
      setDialog(null);
      void osQ.mutate();
    }
  }

  async function concluirOS(id: string) {
    const ok = await run(() => apiClient.post(`v1/oficina/os/${id}/concluir`, {}), "OS concluída");
    if (ok) void osQ.mutate();
  }

  async function submitItemOS(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!itemOsId) return;
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const almoxId = s("almox_item_id");
    const ok = await run(
      () =>
        apiClient.post(`v1/oficina/os/${itemOsId}/itens`, {
          tipo: s("tipo"),
          almox_item_id: almoxId || null,
          descricao: s("descricao"),
          quantidade: Number(s("quantidade") || "1"),
          valor_unitario: Number(s("valor_unitario") || "0"),
        }),
      "Item apontado na OS",
    );
    if (ok) {
      setItemOsId(null);
      void osQ.mutate();
    }
  }

  async function submitPneu(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/oficina/pneus", {
          numero_fogo: s("numero_fogo"),
          marca_modelo: s("marca_modelo"),
          medida: s("medida"),
          posicao: s("posicao"),
          sulco_mm: Number(s("sulco_mm") || "0"),
          recapagens: Number(s("recapagens") || "0"),
        }),
      "Pneu cadastrado",
    );
    if (ok) {
      setDialog(null);
      void pneusQ.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Oficina Mecânica"
        description="Ordens de serviço preventivas/corretivas, apontamento de peças e mão de obra e controle de pneus."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("pneu")}>
                <Plus className="h-4 w-4" />
                Novo pneu
              </Button>
              <Button size="sm" onClick={() => setDialog("os")}>
                <Plus className="h-4 w-4" />
                Abrir OS
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist">
        <Button
          size="sm"
          variant={aba === "os" ? "primary" : "secondary"}
          onClick={() => setAba("os")}
        >
          <Wrench className="h-4 w-4" />
          Ordens de serviço ({ordens.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "pneus" ? "primary" : "secondary"}
          onClick={() => setAba("pneus")}
        >
          <CircleDot className="h-4 w-4" />
          Pneus ({pneus.length})
        </Button>
      </div>

      {aba === "os" && (
        <DataState
          loading={osQ.isLoading}
          error={osQ.error}
          empty={ordens.length === 0}
          emptyTitle="Nenhuma ordem de serviço aberta"
        >
          <ul className="grid gap-3">
            {ordens.map((o) => (
              <li key={o.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      OS {o.numero} ({o.tipo})
                    </div>
                    <div className="text-xs text-muted-foreground">
                      {o.descricao_problema} · Peças: {BRL.format(o.custo_pecas)} · Mão de obra:{" "}
                      {BRL.format(o.custo_mao_obra)}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={o.status === "concluida" ? "success" : "warning"}>
                      {o.status}
                    </Badge>
                    {canManage && o.status !== "concluida" && o.status !== "cancelada" ? (
                      <>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={pending}
                          onClick={() => setItemOsId(o.id)}
                        >
                          <Plus className="h-4 w-4" />
                          Peça/MO
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={pending}
                          onClick={() => void concluirOS(o.id)}
                        >
                          <CheckCircle2 className="h-4 w-4" />
                          Concluir
                        </Button>
                      </>
                    ) : null}
                  </div>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "pneus" && (
        <DataState
          loading={pneusQ.isLoading}
          error={pneusQ.error}
          empty={pneus.length === 0}
          emptyTitle="Nenhum pneu cadastrado"
        >
          <ul className="grid gap-3">
            {pneus.map((p) => (
              <li key={p.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      Fogo {p.numero_fogo} — {p.marca_modelo} ({p.medida})
                    </div>
                    <div className="text-xs text-muted-foreground">
                      Sulco: {p.sulco_mm} mm · Recapagens: {p.recapagens}
                      {p.posicao ? ` · Posição: ${p.posicao}` : ""}
                    </div>
                  </div>
                  <Badge tone={p.situacao === "montado" ? "success" : "neutral"}>
                    {p.situacao}
                  </Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      <Dialog open={dialog === "os"} onClose={() => setDialog(null)} title="Abrir ordem de serviço">
        <form onSubmit={submitOS} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="os-veic"
              name="veiculo_id"
              label="Veículo *"
              options={[
                {
                  value: "",
                  label: veiculos.length ? "Selecione um veículo..." : "Cadastre em /frota",
                },
                ...veiculos.map((v) => ({
                  value: v.id,
                  label: `${v.codigo_frota} — ${v.marca_modelo}`,
                })),
              ]}
              required
            />
            <Input id="os-num" name="numero" label="Número da OS *" required />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="os-tipo"
              name="tipo"
              label="Tipo"
              options={[
                { value: "corretiva", label: "Corretiva" },
                { value: "preventiva", label: "Preventiva" },
                { value: "revisao", label: "Revisão" },
                { value: "lubrificacao", label: "Lubrificação" },
              ]}
            />
            <Input
              id="os-med"
              name="medidor_abertura"
              label="Medidor abertura"
              type="number"
              step="0.1"
              defaultValue="0"
            />
          </div>
          <Input id="os-desc" name="descricao_problema" label="Descrição do problema *" required />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "pneu"} onClose={() => setDialog(null)} title="Cadastrar pneu">
        <form onSubmit={submitPneu} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="pn-fogo" name="numero_fogo" label="Número de fogo *" required />
            <Input id="pn-med" name="medida" label="Medida *" placeholder="14.00-24" required />
          </div>
          <Input id="pn-mod" name="marca_modelo" label="Marca / Modelo *" required />
          <div className="grid gap-3 sm:grid-cols-3">
            <Input id="pn-pos" name="posicao" label="Posição" />
            <Input
              id="pn-sul"
              name="sulco_mm"
              label="Sulco (mm)"
              type="number"
              step="0.1"
              defaultValue="0"
            />
            <Input
              id="pn-rec"
              name="recapagens"
              label="Recapagens"
              type="number"
              defaultValue="0"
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
        open={itemOsId !== null}
        onClose={() => setItemOsId(null)}
        title="Apontar peça ou mão de obra"
      >
        <form onSubmit={submitItemOS} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="osi-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "peca", label: "Peça (baixa almoxarifado)" },
                { value: "mao_obra", label: "Mão de obra" },
              ]}
            />
            <Select
              id="osi-almox"
              name="almox_item_id"
              label="Item almoxarifado (opcional)"
              options={[
                { value: "", label: "Nenhum / avulso" },
                ...almoxItens.map((it) => ({
                  value: it.id,
                  label: `${it.codigo} — ${it.descricao} (saldo ${it.saldo_atual})`,
                })),
              ]}
            />
          </div>
          <Input id="osi-desc" name="descricao" label="Descrição *" required />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id="osi-qtd"
              name="quantidade"
              label="Quantidade *"
              type="number"
              step="0.01"
              defaultValue="1"
              required
            />
            <Input
              id="osi-val"
              name="valor_unitario"
              label="Valor unitário (R$)"
              type="number"
              step="0.01"
              defaultValue="0"
            />
          </div>
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Apontar
            </Button>
          </div>
        </form>
      </Dialog>
    </div>
  );
}
