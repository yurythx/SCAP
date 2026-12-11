"use client";

import { Briefcase, CalendarCheck2, Check, Plus, UserCheck, Users, X } from "lucide-react";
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
import type { Entidade, OrgTree, Pessoa } from "@/lib/plataforma/types";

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
  pessoa_nome?: string;
  pessoa_documento?: string;
}

function rotuloVinculo(v: Vinculo): string {
  return `${v.pessoa_nome ? `${v.pessoa_nome} — ` : ""}Matrícula ${v.matricula} (${v.regime_trabalho.toUpperCase()})`;
}

interface Afastamento {
  id: string;
  vinculo_id: string;
  tipo: string;
  inicio: string;
  fim: string;
  status: string;
  observacao?: string;
  vinculo_matricula?: string;
  pessoa_nome?: string;
}

interface Dependente {
  id: string;
  servidor_pessoa_id: string;
  dependente_pessoa_id: string;
  dependente_nome?: string;
  parentesco: string;
  deduz_irrf: boolean;
  universitario: boolean;
  incapaz: boolean;
  inicio: string;
  fim?: string;
}

type Aba = "cargos" | "vinculos" | "afastamentos" | "dependentes";

// Lei 9.250/1995, art. 35: quem pode ser dependente para o IRRF.
const PARENTESCO: Record<string, string> = {
  conjuge: "Cônjuge",
  companheiro: "Companheiro(a)",
  filho: "Filho(a)",
  enteado: "Enteado(a)",
  pais: "Pai/Mãe",
  avos: "Avô/Avó",
  menor_guarda: "Menor sob guarda judicial",
  irmao_neto: "Irmão(ã), neto(a) ou bisneto(a)",
  incapaz_tutela: "Incapaz sob tutela/curatela",
};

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

function VinculoForm({
  cargos,
  entidades,
  onDone,
}: {
  cargos: Cargo[];
  entidades: Entidade[];
  onDone: () => void;
}) {
  const { run, pending } = useAction();
  const [entidadeId, setEntidadeId] = useState(entidades[0]?.id ?? "");
  const [regimeTrab, setRegimeTrab] = useState("clt");
  const [regimePrev, setRegimePrev] = useState("rgps");

  function handleEntidadeChange(id: string) {
    setEntidadeId(id);
    const ent = entidades.find((e) => e.id === id);
    if (!ent) return;
    if (ent.regime === "empresa_estatal" || ent.regime === "organizacao_privada") {
      setRegimeTrab("clt");
      setRegimePrev("rgps");
    } else {
      setRegimeTrab("estatutario");
      setRegimePrev("rpps");
    }
  }

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/rh/vinculos", {
          pessoa_id: s("pessoa_id"),
          entidade_id: entidadeId || s("entidade_id"),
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
        <BuscaSelect<Pessoa>
          id="vinc-pessoa"
          name="pessoa_id"
          label="Pessoa *"
          path="v1/pessoas"
          rotulo={(p) => `${p.nome} (${p.documento})`}
          required
        />
        <Select
          id="vinc-entidade"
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

function AfastamentoForm({ onDone }: { onDone: () => void }) {
  const { run, pending } = useAction();

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/rh/afastamentos", {
          vinculo_id: s("vinculo_id"),
          tipo: s("tipo"),
          inicio: s("inicio"),
          fim: s("fim"),
          observacao: s("observacao"),
        }),
      "Afastamento solicitado",
    );
    if (ok) onDone();
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <BuscaSelect<Vinculo>
        id="af-vinc"
        name="vinculo_id"
        label="Vínculo *"
        path="v1/rh/vinculos"
        params={{ situacao: "ativo" }}
        rotulo={rotuloVinculo}
        required
      />
      <Select
        id="af-tipo"
        name="tipo"
        label="Tipo *"
        options={Object.entries(AFASTAMENTO_TIPO).map(([value, label]) => ({ value, label }))}
      />
      <div className="grid gap-3 sm:grid-cols-2">
        <Input id="af-ini" name="inicio" label="Início *" type="date" required />
        <Input id="af-fim" name="fim" label="Fim *" type="date" required />
      </div>
      <Input id="af-obs" name="observacao" label="Observação" />
      <div className="flex justify-end">
        <Button type="submit" disabled={pending}>
          Solicitar
        </Button>
      </div>
    </form>
  );
}

function DependenteForm({
  servidorPessoaId,
  onDone,
}: {
  servidorPessoaId: string;
  onDone: () => void;
}) {
  const { run, pending } = useAction();

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/rh/dependentes", {
          servidor_pessoa_id: servidorPessoaId,
          dependente_pessoa_id: s("dependente_pessoa_id"),
          parentesco: s("parentesco"),
          deduz_irrf: fd.get("deduz_irrf") === "on",
          universitario: fd.get("universitario") === "on",
          incapaz: fd.get("incapaz") === "on",
          inicio: s("inicio"),
        }),
      "Dependente cadastrado",
    );
    if (ok) onDone();
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <BuscaSelect<Pessoa>
        id="dep-pessoa"
        name="dependente_pessoa_id"
        label="Dependente (cadastro de pessoas) *"
        path="v1/pessoas"
        rotulo={(p) => `${p.nome} (${p.documento})`}
        required
      />
      <Select
        id="dep-parentesco"
        name="parentesco"
        label="Parentesco *"
        options={Object.entries(PARENTESCO).map(([value, label]) => ({ value, label }))}
      />
      <Input id="dep-inicio" name="inicio" label="Dependente desde *" type="date" required />
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" name="deduz_irrf" defaultChecked /> Deduzir do IRRF
      </label>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" name="universitario" /> Cursa ensino superior ou técnico (até 24
        anos)
      </label>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" name="incapaz" /> Incapaz física ou mentalmente para o trabalho
      </label>
      <p className="text-xs text-muted-foreground">
        Filho, enteado, neto e menor sob guarda precisam da data de nascimento no cadastro de
        pessoas: contam até o ano em que completam 21 anos (24 se cursam ensino superior).
      </p>
      <div className="flex justify-end">
        <Button type="submit" disabled={pending}>
          Salvar
        </Button>
      </div>
    </form>
  );
}

function DependentesAba({ canManage }: { canManage: boolean }) {
  const { run, pending } = useAction();
  const [servidor, setServidor] = useState("");
  const [novo, setNovo] = useState(false);
  const depsQ = useApiQuery<Dependente[]>(
    servidor ? `v1/rh/pessoas/${servidor}/dependentes` : null,
  );
  const deps = depsQ.data ?? [];

  const [encerrando, setEncerrando] = useState<Dependente | null>(null);

  async function encerrar(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!encerrando) return;
    const fim = String(new FormData(e.currentTarget).get("fim") ?? "").trim();
    const ok = await run(
      () => apiClient.post(`v1/rh/dependentes/${encerrando.id}/encerrar`, { fim }),
      "Dependente encerrado",
    );
    if (ok) {
      setEncerrando(null);
      void depsQ.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-3">
      <BuscaSelect<Vinculo>
        id="dep-servidor"
        name="servidor_vinculo"
        label="Servidor"
        path="v1/rh/vinculos"
        rotulo={rotuloVinculo}
        onChange={(_, v) => setServidor(v?.pessoa_id ?? "")}
      />
      {servidor ? (
        <DataState
          loading={depsQ.isLoading}
          error={depsQ.error}
          empty={deps.length === 0}
          emptyTitle="Nenhum dependente cadastrado"
        >
          <ul className="grid gap-3">
            {deps.map((d) => (
              <li key={d.id}>
                <Card className="flex flex-wrap items-center justify-between gap-3 p-4">
                  <div>
                    <div className="font-medium">
                      {d.dependente_nome ?? d.dependente_pessoa_id} ·{" "}
                      {PARENTESCO[d.parentesco] ?? d.parentesco}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      Desde {d.inicio}
                      {d.fim ? ` até ${d.fim}` : ""}
                      {d.universitario ? " · universitário" : ""}
                      {d.incapaz ? " · incapaz" : ""}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={d.deduz_irrf ? "success" : "neutral"}>
                      {d.deduz_irrf ? "Deduz IRRF" : "Sem dedução"}
                    </Badge>
                    {canManage && !d.fim ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        disabled={pending}
                        aria-label={`Encerrar dependente ${d.dependente_nome ?? d.id}`}
                        onClick={() => setEncerrando(d)}
                      >
                        Encerrar
                      </Button>
                    ) : null}
                  </div>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      ) : null}
      {canManage && servidor ? (
        <div>
          <Button size="sm" onClick={() => setNovo(true)}>
            <Plus className="h-4 w-4" />
            Novo dependente
          </Button>
        </div>
      ) : null}
      <Dialog
        open={encerrando !== null}
        onClose={() => setEncerrando(null)}
        title="Encerrar dependente"
      >
        <form onSubmit={encerrar} className="flex flex-col gap-3">
          <Input
            id="dep-fim"
            name="fim"
            label="Último dia como dependente *"
            type="date"
            required
          />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Encerrar
            </Button>
          </div>
        </form>
      </Dialog>
      <Dialog open={novo} onClose={() => setNovo(false)} title="Novo dependente">
        <DependenteForm
          servidorPessoaId={servidor}
          onDone={() => {
            setNovo(false);
            void depsQ.mutate();
          }}
        />
      </Dialog>
    </div>
  );
}

export default function RHPage() {
  const { can } = usePlataforma();
  const canManage = can("rh:manage");
  const { run, pending } = useAction();

  const [situacaoVinc, setSituacaoVinc] = useState("");
  const [statusAfast, setStatusAfast] = useState("");
  const [aba, setAba] = useState<Aba>("cargos");
  const [dialog, setDialog] = useState<"cargo" | "vinculo" | "afastamento" | null>(null);

  const cargosQ = useApiQuery<Cargo[]>("v1/rh/cargos");
  const vinculosQ = useBuscaPaginada<Vinculo>("v1/rh/vinculos", { situacao: situacaoVinc });
  const afastQ = useBuscaPaginada<Afastamento>("v1/rh/afastamentos", { status: statusAfast });
  const orgQ = useApiQuery<OrgTree[]>("v1/iam/org-tree");

  const cargos = cargosQ.data ?? [];
  const vinculos = vinculosQ.itens;
  const afastamentos = afastQ.itens;
  const entidades = orgQ.data ?? [];

  async function decidir(id: string, status: "aprovado" | "recusado") {
    const ok = await run(
      () => apiClient.post(`v1/rh/afastamentos/${id}/decidir`, { status, observacao: "" }),
      status === "aprovado" ? "Afastamento aprovado (portaria emitida)" : "Afastamento recusado",
    );
    if (ok) void afastQ.lista.mutate();
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Gestão de Pessoas (RH)"
        description="Cargos com CBO, vínculos funcionais (RPPS/Estatutário e RGPS/CLT) e afastamentos com emissão de portaria."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("cargo")}>
                <Plus className="h-4 w-4" />
                Novo cargo
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("afastamento")}>
                <Plus className="h-4 w-4" />
                Afastamento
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
          Vínculos ({vinculosQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "afastamentos" ? "primary" : "secondary"}
          role="tab"
          aria-selected={aba === "afastamentos"}
          onClick={() => setAba("afastamentos")}
        >
          <CalendarCheck2 className="h-4 w-4" />
          Afastamentos ({afastQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "dependentes" ? "primary" : "secondary"}
          role="tab"
          aria-selected={aba === "dependentes"}
          onClick={() => setAba("dependentes")}
        >
          <Users className="h-4 w-4" />
          Dependentes
        </Button>
      </div>

      {aba === "dependentes" && <DependentesAba canManage={canManage} />}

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
                      {c.cbo ? `CBO ${c.cbo} · ` : ""}Salário-base: {BRL.format(c.salario_base)}
                    </div>
                  </div>
                  <Badge tone={c.ativo ? "success" : "neutral"}>
                    {c.ativo ? "Ativo" : "Inativo"}
                  </Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "vinculos" && (
        <>
          <BarraBusca
            valor={vinculosQ.texto}
            onChange={vinculosQ.setTexto}
            placeholder="Buscar por nome, CPF ou matrícula..."
          >
            <Select
              aria-label="Situação"
              value={situacaoVinc}
              onChange={(e) => setSituacaoVinc(e.target.value)}
              options={[
                { value: "", label: "Situação: todas" },
                { value: "ativo", label: "Ativo" },
                { value: "afastado", label: "Afastado" },
                { value: "ferias", label: "Férias" },
                { value: "desligado", label: "Desligado" },
              ]}
            />
          </BarraBusca>
          <DataState
            loading={vinculosQ.lista.isLoading}
            error={vinculosQ.lista.error}
            empty={vinculos.length === 0}
            emptyTitle="Nenhum vínculo cadastrado"
          >
            <ul className="grid gap-3">
              {vinculos.map((v) => (
                <li key={v.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">{rotuloVinculo(v)}</div>
                      <div className="text-xs text-muted-foreground">
                        {REGIME_TRABALHO[v.regime_trabalho] ?? v.regime_trabalho} ·{" "}
                        {v.regime_previdencia.toUpperCase()} · {v.carga_horaria_semanal}h/sem ·{" "}
                        {BRL.format(v.salario_mensal)} · Admissão {v.data_admissao}
                      </div>
                    </div>
                    <Badge tone={v.situacao === "ativo" ? "success" : "warning"}>
                      {v.situacao}
                    </Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={vinculosQ.meta} onPage={vinculosQ.setPage} />
        </>
      )}

      {aba === "afastamentos" && (
        <>
          <div className="flex gap-3">
            <Select
              aria-label="Status"
              value={statusAfast}
              onChange={(e) => setStatusAfast(e.target.value)}
              options={[
                { value: "", label: "Status: todos" },
                { value: "solicitado", label: "Solicitado" },
                { value: "aprovado", label: "Aprovado" },
                { value: "recusado", label: "Recusado" },
                { value: "cancelado", label: "Cancelado" },
              ]}
            />
          </div>

          <DataState
            loading={afastQ.lista.isLoading}
            error={afastQ.lista.error}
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
                      {a.pessoa_nome ? (
                        <div className="text-xs font-medium text-primary">
                          {a.pessoa_nome} — Matrícula {a.vinculo_matricula}
                        </div>
                      ) : null}
                      {a.observacao ? (
                        <div className="text-xs text-muted-foreground">{a.observacao}</div>
                      ) : null}
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge
                        tone={
                          a.status === "aprovado"
                            ? "success"
                            : a.status === "recusado"
                              ? "danger"
                              : "warning"
                        }
                      >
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
          <Pagination meta={afastQ.meta} onPage={afastQ.setPage} />
        </>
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
          entidades={entidades}
          onDone={() => {
            setDialog(null);
            void vinculosQ.lista.mutate();
          }}
        />
      </Dialog>

      <Dialog
        open={dialog === "afastamento"}
        onClose={() => setDialog(null)}
        title="Solicitar afastamento"
      >
        <AfastamentoForm
          onDone={() => {
            setDialog(null);
            void afastQ.lista.mutate();
          }}
        />
      </Dialog>
    </div>
  );
}
