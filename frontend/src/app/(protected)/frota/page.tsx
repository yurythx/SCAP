"use client";

import { Fuel, Plus, Truck, Users } from "lucide-react";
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
import type { OrgTree, Pessoa } from "@/lib/plataforma/types";

interface Veiculo {
  id: string;
  codigo_frota: string;
  placa?: string;
  tipo: string;
  marca_modelo: string;
  ano_fabricacao: number;
  medidor_tipo: string;
  medidor_atual: number;
  situacao: string;
}

interface Motorista {
  id: string;
  pessoa_id: string;
  cnh_numero: string;
  cnh_categoria: string;
  cnh_validade: string;
  ativo: boolean;
}

interface Abastecimento {
  id: string;
  veiculo_id: string;
  data_hora: string;
  combustivel: string;
  litros: number;
  valor_total: number;
  medidor_leitura: number;
}

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

export default function FrotaPage() {
  const { can } = usePlataforma();
  const canManage = can("frota:manage");
  const { run, pending } = useAction();

  const [aba, setAba] = useState<"veiculos" | "motoristas" | "abastecimentos">("veiculos");
  const [dialog, setDialog] = useState<"veiculo" | "motorista" | "abast" | null>(null);

  const veicQ = useApiQuery<Veiculo[]>("v1/frota/veiculos");
  const motQ = useApiQuery<Motorista[]>("v1/frota/motoristas");
  const abastQ = useApiQuery<Abastecimento[]>("v1/frota/abastecimentos");
  const orgQ = useApiQuery<OrgTree[]>("v1/iam/org-tree");
  const pessoasQ = useApiQuery<Pessoa[]>("v1/pessoas");

  const veiculos = veicQ.data ?? [];
  const motoristas = motQ.data ?? [];
  const abastecimentos = abastQ.data ?? [];
  const entidades = orgQ.data ?? [];
  const pessoas = pessoasQ.data ?? [];

  async function submitVeiculo(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/frota/veiculos", {
          entidade_id: s("entidade_id"),
          codigo_frota: s("codigo_frota"),
          placa: s("placa"),
          tipo: s("tipo") || "leve",
          marca_modelo: s("marca_modelo"),
          ano_fabricacao: Number(s("ano_fabricacao") || "2024"),
          medidor_tipo: s("medidor_tipo") || "hodometro",
          medidor_atual: Number(s("medidor_atual") || "0"),
        }),
      "Veículo cadastrado",
    );
    if (ok) {
      setDialog(null);
      void veicQ.mutate();
    }
  }

  async function submitMotorista(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/frota/motoristas", {
          pessoa_id: s("pessoa_id"),
          cnh_numero: s("cnh_numero"),
          cnh_categoria: s("cnh_categoria"),
          cnh_validade: s("cnh_validade"),
        }),
      "Motorista cadastrado",
    );
    if (ok) {
      setDialog(null);
      void motQ.mutate();
    }
  }

  async function submitAbast(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/frota/abastecimentos", {
          veiculo_id: s("veiculo_id"),
          data_hora: new Date(s("data_hora")).toISOString(),
          combustivel: s("combustivel"),
          litros: Number(s("litros") || "0"),
          valor_total: Number(s("valor_total") || "0"),
          medidor_leitura: Number(s("medidor_leitura") || "0"),
        }),
      "Abastecimento registrado",
    );
    if (ok) {
      setDialog(null);
      void veicQ.mutate();
      void abastQ.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Frota e Maquinário"
        description="Veículos leves, caminhões e máquinas pesadas (hodômetro e horímetro), motoristas e abastecimentos."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("motorista")}>
                <Plus className="h-4 w-4" />
                Motorista
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("abast")}>
                <Plus className="h-4 w-4" />
                Abastecer
              </Button>
              <Button size="sm" onClick={() => setDialog("veiculo")}>
                <Plus className="h-4 w-4" />
                Novo veículo
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist">
        <Button
          size="sm"
          variant={aba === "veiculos" ? "primary" : "secondary"}
          onClick={() => setAba("veiculos")}
        >
          <Truck className="h-4 w-4" />
          Veículos ({veiculos.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "motoristas" ? "primary" : "secondary"}
          onClick={() => setAba("motoristas")}
        >
          <Users className="h-4 w-4" />
          Motoristas ({motoristas.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "abastecimentos" ? "primary" : "secondary"}
          onClick={() => setAba("abastecimentos")}
        >
          <Fuel className="h-4 w-4" />
          Abastecimentos ({abastecimentos.length})
        </Button>
      </div>

      {aba === "veiculos" && (
        <DataState
          loading={veicQ.isLoading}
          error={veicQ.error}
          empty={veiculos.length === 0}
          emptyTitle="Nenhum veículo cadastrado"
        >
          <ul className="grid gap-3">
            {veiculos.map((v) => (
              <li key={v.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {v.codigo_frota} — {v.marca_modelo} {v.placa ? `(${v.placa})` : ""}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      {v.tipo} · Ano {v.ano_fabricacao} · {v.medidor_tipo}: {v.medidor_atual}
                    </div>
                  </div>
                  <Badge tone={v.situacao === "disponivel" ? "success" : "warning"}>
                    {v.situacao}
                  </Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "motoristas" && (
        <DataState
          loading={motQ.isLoading}
          error={motQ.error}
          empty={motoristas.length === 0}
          emptyTitle="Nenhum motorista cadastrado"
        >
          <ul className="grid gap-3">
            {motoristas.map((m) => (
              <li key={m.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      CNH {m.cnh_numero} · Cat. {m.cnh_categoria}
                    </div>
                    <div className="text-xs text-muted-foreground">Validade: {m.cnh_validade}</div>
                  </div>
                  <Badge tone={m.ativo ? "success" : "neutral"}>
                    {m.ativo ? "Ativo" : "Inativo"}
                  </Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "abastecimentos" && (
        <DataState
          loading={abastQ.isLoading}
          error={abastQ.error}
          empty={abastecimentos.length === 0}
          emptyTitle="Nenhum abastecimento registrado"
        >
          <ul className="grid gap-3">
            {abastecimentos.map((a) => (
              <li key={a.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {a.combustivel} · {a.litros} L · {BRL.format(a.valor_total)}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      Leitura: {a.medidor_leitura} · {new Date(a.data_hora).toLocaleString("pt-BR")}
                    </div>
                  </div>
                  <Badge tone="neutral">{a.litros} L</Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      <Dialog
        open={dialog === "veiculo"}
        onClose={() => setDialog(null)}
        title="Novo veículo / máquina"
      >
        <form onSubmit={submitVeiculo} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="v-ent"
              name="entidade_id"
              label="Entidade *"
              options={[
                {
                  value: "",
                  label: entidades.length ? "Selecione uma entidade..." : "Cadastre em Organização",
                },
                ...entidades.map((e) => ({ value: e.id, label: `${e.sigla} — ${e.nome}` })),
              ]}
              required
            />
            <Input id="v-cod" name="codigo_frota" label="Código frota *" required />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="v-mod" name="marca_modelo" label="Marca / Modelo *" required />
            <Input id="v-pla" name="placa" label="Placa" />
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <Select
              id="v-tipo"
              name="tipo"
              label="Tipo"
              options={[
                { value: "leve", label: "Leve" },
                { value: "caminhao", label: "Caminhão" },
                { value: "maquina_pesada", label: "Máquina pesada" },
                { value: "moto", label: "Moto" },
                { value: "onibus", label: "Ônibus" },
                { value: "outro", label: "Outro" },
              ]}
            />
            <Select
              id="v-med"
              name="medidor_tipo"
              label="Medidor"
              options={[
                { value: "hodometro", label: "Hodômetro (km)" },
                { value: "horimetro", label: "Horímetro (h)" },
              ]}
            />
            <Input
              id="v-atu"
              name="medidor_atual"
              label="Leitura atual"
              type="number"
              step="0.1"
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
        open={dialog === "motorista"}
        onClose={() => setDialog(null)}
        title="Cadastrar motorista"
      >
        <form onSubmit={submitMotorista} className="flex flex-col gap-3">
          <Select
            id="mt-pes"
            name="pessoa_id"
            label="Pessoa *"
            options={[
              {
                value: "",
                label: pessoas.length ? "Selecione uma pessoa..." : "Cadastre em /pessoas",
              },
              ...pessoas.map((p) => ({ value: p.id, label: `${p.nome} (${p.documento})` })),
            ]}
            required
          />
          <div className="grid gap-3 sm:grid-cols-3">
            <Input id="mt-cnh" name="cnh_numero" label="CNH *" required />
            <Input id="mt-cat" name="cnh_categoria" label="Categoria *" placeholder="D" required />
            <Input id="mt-val" name="cnh_validade" label="Validade *" type="date" required />
          </div>
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "abast"}
        onClose={() => setDialog(null)}
        title="Registrar abastecimento"
      >
        <form onSubmit={submitAbast} className="flex flex-col gap-3">
          <Select
            id="ab-veic"
            name="veiculo_id"
            label="Veículo *"
            options={veiculos.map((v) => ({
              value: v.id,
              label: `${v.codigo_frota} — ${v.marca_modelo}`,
            }))}
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id="ab-dh"
              name="data_hora"
              label="Data e hora *"
              type="datetime-local"
              required
            />
            <Input
              id="ab-comb"
              name="combustivel"
              label="Combustível *"
              defaultValue="diesel_s10"
              required
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <Input id="ab-lit" name="litros" label="Litros *" type="number" step="0.01" required />
            <Input
              id="ab-val"
              name="valor_total"
              label="Valor total (R$)"
              type="number"
              step="0.01"
              defaultValue="0"
            />
            <Input
              id="ab-med"
              name="medidor_leitura"
              label="Medidor"
              type="number"
              step="0.1"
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
    </div>
  );
}
