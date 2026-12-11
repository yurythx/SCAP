"use client";

import { AlertTriangle, ClipboardList, FileText, Fuel, Plus, Truck, Users } from "lucide-react";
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
  pessoa_nome?: string;
}

// Placa, código e motorista que o servidor devolve junto com cada registro.
interface RotuloVeiculo {
  veiculo_placa?: string;
  veiculo_codigo?: string;
  motorista_nome?: string;
}

function rotuloVeiculo(r: RotuloVeiculo): string {
  const v = [r.veiculo_codigo, r.veiculo_placa].filter(Boolean).join(" · ");
  return r.motorista_nome ? `${v} — ${r.motorista_nome}` : v;
}

interface Abastecimento extends RotuloVeiculo {
  id: string;
  veiculo_id: string;
  data_hora: string;
  combustivel: string;
  litros: number;
  valor_total: number;
  medidor_leitura: number;
}

interface Multa extends RotuloVeiculo {
  id: string;
  veiculo_id: string;
  auto_infracao?: string;
  data_infracao: string;
  vencimento?: string;
  descricao: string;
  local_infracao?: string;
  pontos: number;
  valor: number;
  status: string;
}

interface Taxa extends RotuloVeiculo {
  id: string;
  veiculo_id: string;
  tipo: string;
  exercicio: number;
  vencimento: string;
  valor: number;
  status: string;
  observacao?: string;
}

interface DiarioBordo extends RotuloVeiculo {
  id: string;
  veiculo_id: string;
  saida_em: string;
  chegada_em?: string;
  medidor_inicial: number;
  medidor_final?: number;
  origem?: string;
  destino?: string;
  observacao?: string;
}

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

export default function FrotaPage() {
  const { can } = usePlataforma();
  const canManage = can("frota:manage");
  const { run, pending } = useAction();

  const [aba, setAba] = useState<
    "veiculos" | "motoristas" | "abastecimentos" | "multas" | "taxas" | "diarios"
  >("veiculos");
  const [situacaoVeic, setSituacaoVeic] = useState("");
  const [statusMulta, setStatusMulta] = useState("");
  const [statusTaxa, setStatusTaxa] = useState("");
  const [dialog, setDialog] = useState<
    "veiculo" | "motorista" | "abast" | "multa" | "taxa" | "diario" | null
  >(null);

  const veicQ = useBuscaPaginada<Veiculo>("v1/frota/veiculos", { situacao: situacaoVeic });
  const motQ = useBuscaPaginada<Motorista>("v1/frota/motoristas");
  const abastQ = useBuscaPaginada<Abastecimento>("v1/frota/abastecimentos");
  const multasQ = useBuscaPaginada<Multa>("v1/frota/multas", { status: statusMulta });
  const taxasQ = useBuscaPaginada<Taxa>("v1/frota/taxas", { status: statusTaxa });
  const diariosQ = useBuscaPaginada<DiarioBordo>("v1/frota/diarios");
  const orgQ = useApiQuery<OrgTree[]>("v1/iam/org-tree");

  const veiculos = veicQ.itens;
  const motoristas = motQ.itens;
  const abastecimentos = abastQ.itens;
  const multas = multasQ.itens;
  const taxas = taxasQ.itens;
  const diarios = diariosQ.itens;
  const entidades = orgQ.data ?? [];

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
      void veicQ.lista.mutate();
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
      void motQ.lista.mutate();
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
      void veicQ.lista.mutate();
      void abastQ.lista.mutate();
    }
  }

  async function submitMulta(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/frota/multas", {
          veiculo_id: s("veiculo_id"),
          auto_infracao: s("auto_infracao"),
          data_infracao: s("data_infracao"),
          vencimento: s("vencimento") || null,
          descricao: s("descricao"),
          local_infracao: s("local_infracao"),
          pontos: Number(s("pontos") || "0"),
          valor: Number(s("valor") || "0"),
          status: s("status") || "aberta",
        }),
      "Multa registrada",
    );
    if (ok) {
      setDialog(null);
      void multasQ.lista.mutate();
    }
  }

  async function submitTaxa(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/frota/taxas", {
          veiculo_id: s("veiculo_id"),
          tipo: s("tipo") || "licenciamento",
          exercicio: Number(s("exercicio") || new Date().getFullYear()),
          vencimento: s("vencimento"),
          valor: Number(s("valor") || "0"),
          status: s("status") || "aberta",
          observacao: s("observacao"),
        }),
      "Taxa / licenciamento registrado",
    );
    if (ok) {
      setDialog(null);
      void taxasQ.lista.mutate();
    }
  }

  async function submitDiario(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ch = s("chegada_em");
    const mf = s("medidor_final");
    const ok = await run(
      () =>
        apiClient.post("v1/frota/diarios", {
          veiculo_id: s("veiculo_id"),
          saida_em: new Date(s("saida_em")).toISOString(),
          chegada_em: ch ? new Date(ch).toISOString() : null,
          medidor_inicial: Number(s("medidor_inicial") || "0"),
          medidor_final: mf ? Number(mf) : null,
          origem: s("origem"),
          destino: s("destino"),
          observacao: s("observacao"),
        }),
      "Diário de bordo registrado",
    );
    if (ok) {
      setDialog(null);
      void veicQ.lista.mutate();
      void diariosQ.lista.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Frota e Maquinário"
        description="Veículos leves, caminhões e máquinas pesadas, motoristas, abastecimentos, multas, licenciamento e diário de bordo."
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
              <Button size="sm" variant="secondary" onClick={() => setDialog("diario")}>
                <Plus className="h-4 w-4" />
                Diário
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("multa")}>
                <Plus className="h-4 w-4" />
                Multa
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("taxa")}>
                <Plus className="h-4 w-4" />
                Taxa / IPVA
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
          Veículos ({veicQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "motoristas" ? "primary" : "secondary"}
          onClick={() => setAba("motoristas")}
        >
          <Users className="h-4 w-4" />
          Motoristas ({motQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "abastecimentos" ? "primary" : "secondary"}
          onClick={() => setAba("abastecimentos")}
        >
          <Fuel className="h-4 w-4" />
          Abastecimentos ({abastQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "multas" ? "primary" : "secondary"}
          onClick={() => setAba("multas")}
        >
          <AlertTriangle className="h-4 w-4" />
          Multas ({multasQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "taxas" ? "primary" : "secondary"}
          onClick={() => setAba("taxas")}
        >
          <FileText className="h-4 w-4" />
          Taxas / IPVA ({taxasQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "diarios" ? "primary" : "secondary"}
          onClick={() => setAba("diarios")}
        >
          <ClipboardList className="h-4 w-4" />
          Diário de bordo ({diariosQ.total})
        </Button>
      </div>

      {aba === "veiculos" && (
        <>
          <BarraBusca
            valor={veicQ.texto}
            onChange={veicQ.setTexto}
            placeholder="Buscar por placa, código ou modelo..."
          >
            <Select
              aria-label="Situação"
              value={situacaoVeic}
              onChange={(e) => setSituacaoVeic(e.target.value)}
              options={[
                { value: "", label: "Situação: todas" },
                { value: "disponivel", label: "Disponível" },
                { value: "em_viagem", label: "Em viagem" },
                { value: "manutencao", label: "Manutenção" },
                { value: "baixado", label: "Baixado" },
              ]}
            />
          </BarraBusca>
          <DataState
            loading={veicQ.lista.isLoading}
            error={veicQ.lista.error}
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
          <Pagination meta={veicQ.meta} onPage={veicQ.setPage} />
        </>
      )}

      {aba === "motoristas" && (
        <>
          <BarraBusca
            valor={motQ.texto}
            onChange={motQ.setTexto}
            placeholder="Buscar por nome, CPF ou CNH..."
          ></BarraBusca>
          <DataState
            loading={motQ.lista.isLoading}
            error={motQ.lista.error}
            empty={motoristas.length === 0}
            emptyTitle="Nenhum motorista cadastrado"
          >
            <ul className="grid gap-3">
              {motoristas.map((m) => (
                <li key={m.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        {m.pessoa_nome ? `${m.pessoa_nome} · ` : ""}CNH {m.cnh_numero} · Cat.{" "}
                        {m.cnh_categoria}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Validade: {m.cnh_validade}
                      </div>
                    </div>
                    <Badge tone={m.ativo ? "success" : "neutral"}>
                      {m.ativo ? "Ativo" : "Inativo"}
                    </Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={motQ.meta} onPage={motQ.setPage} />
        </>
      )}

      {aba === "abastecimentos" && (
        <>
          <BarraBusca
            valor={abastQ.texto}
            onChange={abastQ.setTexto}
            placeholder="Buscar por placa ou código do veículo..."
          ></BarraBusca>
          <DataState
            loading={abastQ.lista.isLoading}
            error={abastQ.lista.error}
            empty={abastecimentos.length === 0}
            emptyTitle="Nenhum abastecimento registrado"
          >
            <ul className="grid gap-3">
              {abastecimentos.map((a) => (
                <li key={a.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="text-xs font-medium text-primary">{rotuloVeiculo(a)}</div>
                      <div className="font-medium">
                        {a.combustivel} · {a.litros} L · {BRL.format(a.valor_total)}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Leitura: {a.medidor_leitura} ·{" "}
                        {new Date(a.data_hora).toLocaleString("pt-BR")}
                      </div>
                    </div>
                    <Badge tone="neutral">{a.litros} L</Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={abastQ.meta} onPage={abastQ.setPage} />
        </>
      )}

      {aba === "multas" && (
        <>
          <BarraBusca
            valor={multasQ.texto}
            onChange={multasQ.setTexto}
            placeholder="Buscar por placa, auto de infração ou descrição..."
          >
            <Select
              aria-label="Status"
              value={statusMulta}
              onChange={(e) => setStatusMulta(e.target.value)}
              options={[
                { value: "", label: "Status: todas" },
                { value: "aberta", label: "Aberta" },
                { value: "paga", label: "Paga" },
                { value: "recorrida", label: "Recorrida" },
                { value: "cancelada", label: "Cancelada" },
              ]}
            />
          </BarraBusca>
          <DataState
            loading={multasQ.lista.isLoading}
            error={multasQ.lista.error}
            empty={multas.length === 0}
            emptyTitle="Nenhuma multa registrada"
          >
            <ul className="grid gap-3">
              {multas.map((m) => (
                <li key={m.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="text-xs font-medium text-primary">{rotuloVeiculo(m)}</div>
                      <div className="font-medium">
                        {m.auto_infracao ? `${m.auto_infracao} · ` : ""}
                        {m.descricao}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Data: {m.data_infracao} · {m.pontos} pts · {BRL.format(m.valor)}
                        {m.vencimento ? ` · Venc.: ${m.vencimento}` : ""}
                        {m.local_infracao ? ` · ${m.local_infracao}` : ""}
                      </div>
                    </div>
                    <Badge tone={m.status === "paga" ? "success" : "warning"}>{m.status}</Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={multasQ.meta} onPage={multasQ.setPage} />
        </>
      )}

      {aba === "taxas" && (
        <>
          <BarraBusca
            valor={taxasQ.texto}
            onChange={taxasQ.setTexto}
            placeholder="Buscar por placa ou código do veículo..."
          >
            <Select
              aria-label="Status"
              value={statusTaxa}
              onChange={(e) => setStatusTaxa(e.target.value)}
              options={[
                { value: "", label: "Status: todas" },
                { value: "aberta", label: "Aberta" },
                { value: "paga", label: "Paga" },
                { value: "isenta", label: "Isenta" },
              ]}
            />
          </BarraBusca>
          <DataState
            loading={taxasQ.lista.isLoading}
            error={taxasQ.lista.error}
            empty={taxas.length === 0}
            emptyTitle="Nenhuma taxa ou licenciamento registrado"
          >
            <ul className="grid gap-3">
              {taxas.map((t) => (
                <li key={t.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="text-xs font-medium text-primary">{rotuloVeiculo(t)}</div>
                      <div className="font-medium">
                        {t.tipo.toUpperCase()} {t.exercicio} · {BRL.format(t.valor)}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Vencimento: {t.vencimento}
                        {t.observacao ? ` · ${t.observacao}` : ""}
                      </div>
                    </div>
                    <Badge
                      tone={t.status === "paga" || t.status === "isenta" ? "success" : "warning"}
                    >
                      {t.status}
                    </Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={taxasQ.meta} onPage={taxasQ.setPage} />
        </>
      )}

      {aba === "diarios" && (
        <>
          <BarraBusca
            valor={diariosQ.texto}
            onChange={diariosQ.setTexto}
            placeholder="Buscar por placa, código, origem ou destino..."
          ></BarraBusca>
          <DataState
            loading={diariosQ.lista.isLoading}
            error={diariosQ.lista.error}
            empty={diarios.length === 0}
            emptyTitle="Nenhum diário de bordo registrado"
          >
            <ul className="grid gap-3">
              {diarios.map((d) => (
                <li key={d.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="text-xs font-medium text-primary">{rotuloVeiculo(d)}</div>
                      <div className="font-medium">
                        {d.origem || "Origem"} → {d.destino || "Destino"}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Saída: {new Date(d.saida_em).toLocaleString("pt-BR")}
                        {d.chegada_em
                          ? ` · Chegada: ${new Date(d.chegada_em).toLocaleString("pt-BR")}`
                          : ""}
                        {" · "}Medidor: {d.medidor_inicial}
                        {d.medidor_final != null ? ` → ${d.medidor_final}` : ""}
                      </div>
                    </div>
                    <Badge tone="neutral">
                      {d.medidor_final != null
                        ? `+${(d.medidor_final - d.medidor_inicial).toFixed(1)}`
                        : "em curso"}
                    </Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={diariosQ.meta} onPage={diariosQ.setPage} />
        </>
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
          <BuscaSelect<Pessoa>
            id="mt-pes"
            name="pessoa_id"
            label="Pessoa *"
            path="v1/pessoas"
            rotulo={(p) => `${p.nome} (${p.documento})`}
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
          <BuscaSelect<Veiculo>
            id="ab-veic"
            name="veiculo_id"
            label="Veículo *"
            path="v1/frota/veiculos"
            rotulo={(v) => `${v.codigo_frota}${v.placa ? ` (${v.placa})` : ""} — ${v.marca_modelo}`}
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

      <Dialog open={dialog === "multa"} onClose={() => setDialog(null)} title="Registrar multa">
        <form onSubmit={submitMulta} className="flex flex-col gap-3">
          <BuscaSelect<Veiculo>
            id="ml-veic"
            name="veiculo_id"
            label="Veículo *"
            path="v1/frota/veiculos"
            rotulo={(v) => `${v.codigo_frota}${v.placa ? ` (${v.placa})` : ""} — ${v.marca_modelo}`}
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="ml-auto" name="auto_infracao" label="Auto de infração" />
            <Input id="ml-dt" name="data_infracao" label="Data infração *" type="date" required />
          </div>
          <Input id="ml-desc" name="descricao" label="Descrição *" required />
          <Input id="ml-loc" name="local_infracao" label="Local" />
          <div className="grid gap-3 sm:grid-cols-3">
            <Input
              id="ml-pts"
              name="pontos"
              label="Pontos"
              type="number"
              defaultValue="0"
              min={0}
            />
            <Input
              id="ml-val"
              name="valor"
              label="Valor (R$) *"
              type="number"
              step="0.01"
              required
            />
            <Input id="ml-venc" name="vencimento" label="Vencimento" type="date" />
          </div>
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "taxa"}
        onClose={() => setDialog(null)}
        title="Registrar taxa / licenciamento"
      >
        <form onSubmit={submitTaxa} className="flex flex-col gap-3">
          <BuscaSelect<Veiculo>
            id="tx-veic"
            name="veiculo_id"
            label="Veículo *"
            path="v1/frota/veiculos"
            rotulo={(v) => `${v.codigo_frota}${v.placa ? ` (${v.placa})` : ""} — ${v.marca_modelo}`}
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="tx-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "licenciamento", label: "Licenciamento" },
                { value: "ipva", label: "IPVA" },
                { value: "seguro", label: "Seguro" },
                { value: "tacografo", label: "Tacógrafo" },
                { value: "dpvat", label: "DPVAT" },
                { value: "outro", label: "Outro" },
              ]}
            />
            <Input
              id="tx-ex"
              name="exercicio"
              label="Exercício *"
              type="number"
              defaultValue={String(new Date().getFullYear())}
              required
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="tx-venc" name="vencimento" label="Vencimento *" type="date" required />
            <Input
              id="tx-val"
              name="valor"
              label="Valor (R$) *"
              type="number"
              step="0.01"
              required
            />
          </div>
          <Input id="tx-obs" name="observacao" label="Observação" />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "diario"}
        onClose={() => setDialog(null)}
        title="Registrar diário de bordo"
      >
        <form onSubmit={submitDiario} className="flex flex-col gap-3">
          <BuscaSelect<Veiculo>
            id="db-veic"
            name="veiculo_id"
            label="Veículo *"
            path="v1/frota/veiculos"
            rotulo={(v) => `${v.codigo_frota}${v.placa ? ` (${v.placa})` : ""} — ${v.marca_modelo}`}
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="db-sai" name="saida_em" label="Saída *" type="datetime-local" required />
            <Input id="db-che" name="chegada_em" label="Chegada" type="datetime-local" />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id="db-mi"
              name="medidor_inicial"
              label="Medidor inicial *"
              type="number"
              step="0.1"
              required
            />
            <Input id="db-mf" name="medidor_final" label="Medidor final" type="number" step="0.1" />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="db-ori" name="origem" label="Origem" />
            <Input id="db-dst" name="destino" label="Destino" />
          </div>
          <Input id="db-obs" name="observacao" label="Observação / ocorrências" />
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
