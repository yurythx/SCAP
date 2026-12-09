"use client";

import { Briefcase, CalendarCheck2, Check, Plus, UserCheck, X } from "lucide-react";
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

interface Cargo {
  id: string;
  codigo: string;
  nome: string;
  cbo?: string;
  salario_base: number;
  ativo: boolean;
}

interface Vinculo {
  id: string;
  pessoa_id: string;
  entidade_id: string;
  cargo_id: string;
  matricula: string;
  regime_trabalho: string;
  regime_previdencia: string;
  carga_horaria_semanal: number;
  salario_mensal: number;
  data_admissao: string;
  situacao: string;
}

interface Afastamento {
  id: string;
  vinculo_id: string;
  tipo: string;
  inicio: string;
  fim: string;
  status: string;
  observacao?: string;
}

type Aba = "cargos" | "vinculos" | "afastamentos";

const REGIME_TRABALHO: Record<string, string> = {
  estatutario: "Estatutário",
  clt: "CLT",
  comissionado: "Comissionado",
  temporario: "Temporário",
  estagiario: "Estagiário",
};

const AFASTAMENTO_TIPO: Record<string, string> = {
  ferias: "Férias",
  licenca_medica: "Licença médica",
  licenca_premio: "Licença-prêmio",
  licenca_maternidade: "Licença-maternidade",
  licenca_paternidade: "Licença-paternidade",
  outro: "Outro",
};

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

function CargoForm({ onDone }: { onDone: () => void }) {
  const { run, pending } = useAction();

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/rh/cargos", {
          codigo: s("codigo"),
          nome: s("nome"),
          cbo: s("cbo"),
          salario_base: Number(s("salario_base") || "0"),
          ativo: true,
        }),
      "Cargo cadastrado",
    );
    if (ok) onDone();
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <div className="grid gap-3 sm:grid-cols-2">
        <Input id="cargo-codigo" name="codigo" label="Código *" required />
        <Input id="cargo-cbo" name="cbo" label="CBO" placeholder="Ex.: 992225" />
      </div>
      <Input id="cargo-nome" name="nome" label="Nome do cargo *" required />
      <Input
        id="cargo-salario"
        name="salario_base"
        label="Salário-base (R$)"
        type="number"
        step="0.01"
        min="0"
        defaultValue="0"
      />
      <div className="flex justify-end gap-2 pt-2">
        <Button type="submit" disabled={pending}>
          Salvar
        </Button>
      </div>
    </form>
  );
}

function VinculoForm({ cargos, onDone }: { cargos: Cargo[]; onDone: () => void }) {
  const { run, pending } = useAction();
  const [regimeTrab, setRegimeTrab] = useState("clt");
  const [regimePrev, setRegimePrev] = useState("rgps");

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/rh/vinculos", {
          pessoa_id: s("pessoa_id"),
          entidade_id: s("entidade_id"),
          cargo_id: s("cargo_id"),
          matricula: s("matricula"),
          regime_trabalho: regimeTrab,
          regime_previdencia: regimePrev,
          carga_horaria_semanal: Number(s("carga_horaria_semanal") || "40"),
          salario_mensal: Number(s("salario_mensal") || "0"),
          data_admissao: s("data_admissao"),
        }),
      "Vínculo cadastrado",
    );
    if (ok) onDone();
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <div className="grid gap-3 sm:grid-cols-2">
        <Input id="vinc-pessoa" name="pessoa_id" label="ID da pessoa *" required />
        <Input id="vinc-entidade" name="entidade_id" label="ID da entidade *" required />
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <Select
          id="vinc-cargo"
          name="cargo_id"
          label="Cargo *"
          options={cargos.map((c) => ({ value: c.id, label: `${c.codigo} — ${c.nome}` }))}
          required
        />
        <Input id="vinc-matricula" name="matricula" label="Matrícula *" required />
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <Select
          id="vinc-regime-trab"
          name="regime_trabalho"
          label="Regime de trabalho *"
          value={regimeTrab}
          onChange={(e) => {
            const v = e.target.value;
            setRegimeTrab(v);
            setRegimePrev(v === "estatutario" ? "rpps" : "rgps");
          }}
          options={Object.entries(REGIME_TRABALHO).map(([value, label]) => ({ value, label }))}
        />
        <Select
          id="vinc-regime-prev"
          name="regime_previdencia"
          label="Previdência *"
          value={regimePrev}
          onChange={(e) => setRegimePrev(e.target.value)}
          options={[
            { value: "rgps", label: "RGPS (INSS)" },
            { value: "rpps", label: "RPPS (Próprio)" },
          ]}
        />
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        <Input id="vinc-admissao" name="data_admissao" label="Admissão *" type="date" required />
        <Input
          id="vinc-carga"
          name="carga_horaria_semanal"
          label="Carga (h/sem)"
          type="number"
          min="1"
          max="60"
          defaultValue="40"
        />
        <Input
          id="vinc-salario"
          name="salario_mensal"
          label="Salário (R$)"
          type="number"
          step="0.01"
          min="0"
          defaultValue="0"
        />
      </div>
      <div className="flex justify-end gap-2 pt-2">
        <Button type="submit" disabled={pending}>
          Salvar
        </Button>
      </div>
    </form>
  );
}

export default function RHPage() {
  const { can } = usePlataforma();
  const canManage = can("rh:manage");
  const { run, pending } = useAction();

  const [aba, setAba] = useState<Aba>("cargos");
  const [dialog, setDialog] = useState<"cargo" | "vinculo" | null>(null);

  const cargosQ = useApiQuery<Cargo[]>("v1/rh/cargos");
  const vinculosQ = useApiQuery<Vinculo[]>("v1/rh/vinculos");
  const afastQ = useApiQuery<Afastamento[]>("v1/rh/afastamentos");

  const cargos = cargosQ.data ?? [];
  const vinculos = vinculosQ.data ?? [];
  const afastamentos = afastQ.data ?? [];

  async function decidir(id: string, status: "aprovado" | "recusado") {
    const ok = await run(
      () => apiClient.post(`v1/rh/afastamentos/${id}/decidir`, { status, observacao: "" }),
      status === "aprovado" ? "Afastamento aprovado" : "Afastamento recusado",
    );
    if (ok) void afastQ.mutate();
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Gestão de Pessoas (RH)"
        description="Cargos com CBO, vínculos funcionais (RPPS/Estatutário e RGPS/CLT) e afastamentos."
        actions={
          canManage ? (
            <div className="flex gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("cargo")}>
                <Plus className="h-4 w-4" />
                Novo cargo
              </Button>
              <Button size="sm" onClick={() => setDialog("vinculo")}>
                <Plus className="h-4 w-4" />
                Novo vínculo
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist" aria-label="Seções de RH">
        <Button
          size="sm"
          variant={aba === "cargos" ? "primary" : "secondary"}
          role="tab"
          aria-selected={aba === "cargos"}
          onClick={() => setAba("cargos")}
        >
          <Briefcase className="h-4 w-4" />
          Cargos ({cargos.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "vinculos" ? "primary" : "secondary"}
          role="tab"
          aria-selected={aba === "vinculos"}
          onClick={() => setAba("vinculos")}
        >
          <UserCheck className="h-4 w-4" />
          Vínculos ({vinculos.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "afastamentos" ? "primary" : "secondary"}
          role="tab"
          aria-selected={aba === "afastamentos"}
          onClick={() => setAba("afastamentos")}
        >
          <CalendarCheck2 className="h-4 w-4" />
          Afastamentos ({afastamentos.length})
        </Button>
      </div>

      {aba === "cargos" && (
        <DataState
          loading={cargosQ.isLoading}
          error={cargosQ.error}
          empty={cargos.length === 0}
          emptyTitle="Nenhum cargo cadastrado"
        >
          <ul className="grid gap-3">
            {cargos.map((c) => (
              <li key={c.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {c.codigo} — {c.nome}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      {c.cbo ? `CBO ${c.cbo} · ` : ""}
                      Salário-base: {BRL.format(c.salario_base)}
                    </div>
                  </div>
                  <Badge tone={c.ativo ? "success" : "neutral"}>{c.ativo ? "Ativo" : "Inativo"}</Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "vinculos" && (
        <DataState
          loading={vinculosQ.isLoading}
          error={vinculosQ.error}
          empty={vinculos.length === 0}
          emptyTitle="Nenhum vínculo cadastrado"
        >
          <ul className="grid gap-3">
            {vinculos.map((v) => (
              <li key={v.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">Matrícula {v.matricula}</div>
                    <div className="text-xs text-muted-foreground">
                      {REGIME_TRABALHO[v.regime_trabalho] ?? v.regime_trabalho} ·{" "}
                      {v.regime_previdencia.toUpperCase()} · {v.carga_horaria_semanal}h/sem ·{" "}
                      {BRL.format(v.salario_mensal)} · Admissão {v.data_admissao}
                    </div>
                  </div>
                  <Badge tone={v.situacao === "ativo" ? "success" : "warning"}>{v.situacao}</Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "afastamentos" && (
        <DataState
          loading={afastQ.isLoading}
          error={afastQ.error}
          empty={afastamentos.length === 0}
          emptyTitle="Nenhum afastamento registrado"
        >
          <ul className="grid gap-3">
            {afastamentos.map((a) => (
              <li key={a.id}>
                <Card className="flex flex-wrap items-center justify-between gap-3 p-4">
                  <div>
                    <div className="font-medium">
                      {AFASTAMENTO_TIPO[a.tipo] ?? a.tipo} · {a.inicio} a {a.fim}
                    </div>
                    {a.observacao ? <div className="text-xs text-muted-foreground">{a.observacao}</div> : null}
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={a.status === "aprovado" ? "success" : a.status === "recusado" ? "danger" : "warning"}>
                      {a.status}
                    </Badge>
                    {canManage && a.status === "solicitado" ? (
                      <>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={pending}
                          aria-label={`Aprovar afastamento ${a.id}`}
                          onClick={() => void decidir(a.id, "aprovado")}
                        >
                          <Check className="h-4 w-4" />
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={pending}
                          aria-label={`Recusar afastamento ${a.id}`}
                          onClick={() => void decidir(a.id, "recusado")}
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
      )}

      <Dialog open={dialog === "cargo"} onClose={() => setDialog(null)} title="Novo cargo">
        <CargoForm
          onDone={() => {
            setDialog(null);
            void cargosQ.mutate();
          }}
        />
      </Dialog>

      <Dialog open={dialog === "vinculo"} onClose={() => setDialog(null)} title="Novo vínculo">
        <VinculoForm
          cargos={cargos}
          onDone={() => {
            setDialog(null);
            void vinculosQ.mutate();
          }}
        />
      </Dialog>
    </div>
  );
}
