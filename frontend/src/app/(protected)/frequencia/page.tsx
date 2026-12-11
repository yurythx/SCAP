"use client";

import { Check, Clock, FileCheck2, Plus, X } from "lucide-react";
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

interface Marcacao {
  id: string;
  vinculo_id: string;
  data_hora: string;
  tipo: string;
  origem: string;
  nsr?: string;
  justificativa?: string;
}

interface Abono {
  id: string;
  vinculo_id: string;
  data_referencia: string;
  minutos_abonados: number;
  motivo: string;
  status: string;
}

interface Espelho {
  id: string;
  vinculo_id: string;
  competencia: string;
  horas_previstas: number;
  horas_trabalhadas: number;
  horas_extras: number;
  horas_falta: number;
  status: string;
  homologado_por?: string;
}

interface VinculoOpt {
  pessoa_nome?: string;
  id: string;
  matricula: string;
  regime_trabalho: string;
}

type Aba = "marcacoes" | "abonos" | "espelhos";

export default function FrequenciaPage() {
  const { can } = usePlataforma();
  const canManage = can("frequencia:manage");
  const { run, pending } = useAction();

  const [aba, setAba] = useState<Aba>("marcacoes");
  const [dialog, setDialog] = useState<"marcacao" | "abono" | "espelho" | null>(null);

  const marcQ = useApiQuery<Marcacao[]>("v1/frequencia/marcacoes");
  const abonosQ = useApiQuery<Abono[]>("v1/frequencia/abonos");
  const espelhosQ = useApiQuery<Espelho[]>("v1/frequencia/espelhos");

  const marcacoes = marcQ.data ?? [];
  const abonos = abonosQ.data ?? [];
  const espelhos = espelhosQ.data ?? [];

  async function submitMarcacao(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/frequencia/marcacoes", {
          vinculo_id: s("vinculo_id"),
          data_hora: new Date(s("data_hora")).toISOString(),
          tipo: s("tipo"),
          origem: s("origem") || "web",
          nsr: s("nsr"),
          justificativa: s("justificativa"),
        }),
      "Marcação registrada",
    );
    if (ok) {
      setDialog(null);
      void marcQ.mutate();
    }
  }

  async function submitAbono(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/frequencia/abonos", {
          vinculo_id: s("vinculo_id"),
          data_referencia: s("data_referencia"),
          minutos_abonados: Number(s("minutos_abonados") || "60"),
          motivo: s("motivo"),
        }),
      "Abono solicitado",
    );
    if (ok) {
      setDialog(null);
      void abonosQ.mutate();
    }
  }

  async function submitEspelho(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/frequencia/espelhos", {
          vinculo_id: s("vinculo_id"),
          competencia: s("competencia"),
          horas_previstas: Number(s("horas_previstas") || "0"),
          horas_trabalhadas: Number(s("horas_trabalhadas") || "0"),
          horas_extras: Number(s("horas_extras") || "0"),
          horas_falta: Number(s("horas_falta") || "0"),
        }),
      "Espelho aberto",
    );
    if (ok) {
      setDialog(null);
      void espelhosQ.mutate();
    }
  }

  async function decidirAbono(id: string, status: "aprovado" | "recusado") {
    const ok = await run(
      () => apiClient.post(`v1/frequencia/abonos/${id}/decidir`, { status, observacao: "" }),
      status === "aprovado" ? "Abono aprovado" : "Abono recusado",
    );
    if (ok) void abonosQ.mutate();
  }

  async function homologar(id: string) {
    const ok = await run(
      () => apiClient.post(`v1/frequencia/espelhos/${id}/homologar`, {}),
      "Espelho homologado",
    );
    if (ok) void espelhosQ.mutate();
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Frequência e Ponto"
        description="Registro de ponto (Portaria 671), abonos e homologação mensal de espelhos."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("marcacao")}>
                <Plus className="h-4 w-4" />
                Nova marcação
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("abono")}>
                <Plus className="h-4 w-4" />
                Solicitar abono
              </Button>
              <Button size="sm" onClick={() => setDialog("espelho")}>
                <Plus className="h-4 w-4" />
                Abrir espelho
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist">
        <Button
          size="sm"
          variant={aba === "marcacoes" ? "primary" : "secondary"}
          onClick={() => setAba("marcacoes")}
        >
          <Clock className="h-4 w-4" />
          Marcações ({marcacoes.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "abonos" ? "primary" : "secondary"}
          onClick={() => setAba("abonos")}
        >
          Abonos ({abonos.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "espelhos" ? "primary" : "secondary"}
          onClick={() => setAba("espelhos")}
        >
          <FileCheck2 className="h-4 w-4" />
          Espelhos ({espelhos.length})
        </Button>
      </div>

      {aba === "marcacoes" && (
        <DataState
          loading={marcQ.isLoading}
          error={marcQ.error}
          empty={marcacoes.length === 0}
          emptyTitle="Nenhuma marcação registrada"
        >
          <ul className="grid gap-3">
            {marcacoes.map((m) => (
              <li key={m.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {m.tipo} · {new Date(m.data_hora).toLocaleString("pt-BR")}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      Origem: {m.origem}
                      {m.nsr ? ` · NSR ${m.nsr}` : ""}
                      {m.justificativa ? ` · ${m.justificativa}` : ""}
                    </div>
                  </div>
                  <Badge tone="neutral">{m.origem}</Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "abonos" && (
        <DataState
          loading={abonosQ.isLoading}
          error={abonosQ.error}
          empty={abonos.length === 0}
          emptyTitle="Nenhum abono registrado"
        >
          <ul className="grid gap-3">
            {abonos.map((a) => (
              <li key={a.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {a.data_referencia} · {a.minutos_abonados} min
                    </div>
                    <div className="text-xs text-muted-foreground">{a.motivo}</div>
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
                          onClick={() => void decidirAbono(a.id, "aprovado")}
                        >
                          <Check className="h-4 w-4" />
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={pending}
                          onClick={() => void decidirAbono(a.id, "recusado")}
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

      {aba === "espelhos" && (
        <DataState
          loading={espelhosQ.isLoading}
          error={espelhosQ.error}
          empty={espelhos.length === 0}
          emptyTitle="Nenhum espelho aberto"
        >
          <ul className="grid gap-3">
            {espelhos.map((e) => (
              <li key={e.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">Competência {e.competencia}</div>
                    <div className="text-xs text-muted-foreground">
                      Previstas: {e.horas_previstas}h · Trabalhadas: {e.horas_trabalhadas}h ·
                      Extras: {e.horas_extras}h · Faltas: {e.horas_falta}h
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={e.status === "homologado" ? "success" : "warning"}>
                      {e.status}
                    </Badge>
                    {canManage && e.status === "aberto" ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        disabled={pending}
                        onClick={() => void homologar(e.id)}
                      >
                        Homologar
                      </Button>
                    ) : null}
                  </div>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      <Dialog open={dialog === "marcacao"} onClose={() => setDialog(null)} title="Nova marcação">
        <form onSubmit={submitMarcacao} className="flex flex-col gap-3">
          <BuscaSelect<VinculoOpt>
            id="m-vinc"
            name="vinculo_id"
            label="Vínculo *"
            path="v1/rh/vinculos"
            params={{ situacao: "ativo" }}
            rotulo={(v) =>
              `${v.pessoa_nome ? `${v.pessoa_nome} — ` : ""}Matrícula ${v.matricula} (${v.regime_trabalho.toUpperCase()})`
            }
            required
          />
          <Input id="m-dh" name="data_hora" label="Data e hora *" type="datetime-local" required />
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="m-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "entrada", label: "Entrada" },
                { value: "saida_intervalo", label: "Saída intervalo" },
                { value: "retorno_intervalo", label: "Retorno intervalo" },
                { value: "saida", label: "Saída" },
              ]}
            />
            <Select
              id="m-orig"
              name="origem"
              label="Origem"
              options={[
                { value: "web", label: "Web" },
                { value: "rep_p", label: "REP-P" },
                { value: "rep_c", label: "REP-C" },
                { value: "manual", label: "Manual" },
                { value: "ajuste", label: "Ajuste" },
              ]}
            />
          </div>
          <Input id="m-nsr" name="nsr" label="NSR" />
          <Input id="m-just" name="justificativa" label="Justificativa" />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "abono"} onClose={() => setDialog(null)} title="Solicitar abono">
        <form onSubmit={submitAbono} className="flex flex-col gap-3">
          <BuscaSelect<VinculoOpt>
            id="a-vinc"
            name="vinculo_id"
            label="Vínculo *"
            path="v1/rh/vinculos"
            params={{ situacao: "ativo" }}
            rotulo={(v) =>
              `${v.pessoa_nome ? `${v.pessoa_nome} — ` : ""}Matrícula ${v.matricula} (${v.regime_trabalho.toUpperCase()})`
            }
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="a-data" name="data_referencia" label="Data *" type="date" required />
            <Input
              id="a-min"
              name="minutos_abonados"
              label="Minutos *"
              type="number"
              min="1"
              max="1440"
              defaultValue="60"
              required
            />
          </div>
          <Input id="a-mot" name="motivo" label="Motivo *" required />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "espelho"}
        onClose={() => setDialog(null)}
        title="Abrir espelho mensal"
      >
        <form onSubmit={submitEspelho} className="flex flex-col gap-3">
          <BuscaSelect<VinculoOpt>
            id="e-vinc"
            name="vinculo_id"
            label="Vínculo *"
            path="v1/rh/vinculos"
            params={{ situacao: "ativo" }}
            rotulo={(v) =>
              `${v.pessoa_nome ? `${v.pessoa_nome} — ` : ""}Matrícula ${v.matricula} (${v.regime_trabalho.toUpperCase()})`
            }
            required
          />
          <Input
            id="e-comp"
            name="competencia"
            label="Competência (AAAA-MM) *"
            placeholder="2026-12"
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id="e-prev"
              name="horas_previstas"
              label="Horas previstas"
              type="number"
              step="0.5"
              defaultValue="176"
            />
            <Input
              id="e-trab"
              name="horas_trabalhadas"
              label="Horas trabalhadas"
              type="number"
              step="0.5"
              defaultValue="176"
            />
            <Input
              id="e-ext"
              name="horas_extras"
              label="Horas extras"
              type="number"
              step="0.5"
              defaultValue="0"
            />
            <Input
              id="e-fal"
              name="horas_falta"
              label="Horas falta"
              type="number"
              step="0.5"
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
