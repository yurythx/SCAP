"use client";

import { AlertTriangle, GraduationCap, HardHat, Plus, Shield, Stethoscope } from "lucide-react";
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

interface ASO {
  id: string;
  vinculo_id: string;
  tipo: string;
  data_exame: string;
  validade?: string;
  resultado: string;
  medico_crm?: string;
}

interface CAT {
  id: string;
  vinculo_id: string;
  data_ocorrencia: string;
  tipo: string;
  numero_cat?: string;
  cid?: string;
  descricao: string;
}

interface Risco {
  id: string;
  agente_codigo: string;
  agente_descricao: string;
  intensidade?: string;
  epi_eficaz: boolean;
  vigencia_inicio: string;
}

interface EPIEntrega {
  id: string;
  vinculo_id: string;
  ca_numero: string;
  descricao_epi: string;
  quantidade: number;
  data_entrega: string;
}

interface Treinamento {
  id: string;
  vinculo_id: string;
  nr_codigo: string;
  titulo: string;
  carga_horaria: number;
  data_realizacao: string;
  validade?: string;
  ministrante?: string;
  certificado_numero?: string;
}

interface VinculoOpt {
  pessoa_nome?: string;
  id: string;
  matricula: string;
  regime_trabalho: string;
}

type Aba = "asos" | "cats" | "riscos" | "epis" | "treinamentos";

export default function SESMTPage() {
  const { can } = usePlataforma();
  const canManage = can("sesmt:manage");
  const { run, pending } = useAction();

  const [aba, setAba] = useState<Aba>("asos");
  const [dialog, setDialog] = useState<"aso" | "cat" | "risco" | "treinamento" | null>(null);

  const asosQ = useApiQuery<ASO[]>("v1/sesmt/asos");
  const catsQ = useApiQuery<CAT[]>("v1/sesmt/cats");
  const riscosQ = useApiQuery<Risco[]>("v1/sesmt/riscos");
  const episQ = useApiQuery<EPIEntrega[]>("v1/sesmt/epis-entregas");
  const treinamentosQ = useApiQuery<Treinamento[]>("v1/sesmt/treinamentos");

  const asos = asosQ.data ?? [];
  const cats = catsQ.data ?? [];
  const riscos = riscosQ.data ?? [];
  const epis = episQ.data ?? [];
  const treinamentos = treinamentosQ.data ?? [];

  async function submitASO(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/sesmt/asos", {
          vinculo_id: s("vinculo_id"),
          tipo: s("tipo"),
          data_exame: s("data_exame"),
          validade: s("validade") || null,
          resultado: s("resultado"),
          medico_crm: s("medico_crm"),
        }),
      "ASO registrado",
    );
    if (ok) {
      setDialog(null);
      void asosQ.mutate();
    }
  }

  async function submitCAT(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/sesmt/cats", {
          vinculo_id: s("vinculo_id"),
          data_ocorrencia: new Date(s("data_ocorrencia")).toISOString(),
          tipo: s("tipo"),
          numero_cat: s("numero_cat"),
          cid: s("cid"),
          descricao: s("descricao"),
          houve_afastamento: false,
        }),
      "CAT registrada",
    );
    if (ok) {
      setDialog(null);
      void catsQ.mutate();
    }
  }

  async function submitRisco(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/sesmt/riscos", {
          agente_codigo: s("agente_codigo"),
          agente_descricao: s("agente_descricao"),
          intensidade: s("intensidade"),
          epi_eficaz: true,
          epc_eficaz: false,
          vigencia_inicio: s("vigencia_inicio"),
        }),
      "Agente nocivo registrado",
    );
    if (ok) {
      setDialog(null);
      void riscosQ.mutate();
    }
  }

  async function submitTreinamento(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/sesmt/treinamentos", {
          vinculo_id: s("vinculo_id"),
          nr_codigo: s("nr_codigo"),
          titulo: s("titulo"),
          carga_horaria: Number(s("carga_horaria") || "0"),
          data_realizacao: s("data_realizacao"),
          validade: s("validade") || null,
          ministrante: s("ministrante"),
          certificado_numero: s("certificado_numero"),
        }),
      "Treinamento NR registrado",
    );
    if (ok) {
      setDialog(null);
      void treinamentosQ.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="SESMT"
        description="Saúde e segurança do trabalho: ASO (S-2220), CAT (S-2210), agentes nocivos (S-2240), EPIs e treinamentos NR."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="secondary" onClick={() => setDialog("aso")}>
                <Plus className="h-4 w-4" />
                Novo ASO
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("cat")}>
                <Plus className="h-4 w-4" />
                Nova CAT
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("treinamento")}>
                <Plus className="h-4 w-4" />
                Novo treinamento NR
              </Button>
              <Button size="sm" onClick={() => setDialog("risco")}>
                <Plus className="h-4 w-4" />
                Novo risco
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist">
        <Button
          size="sm"
          variant={aba === "asos" ? "primary" : "secondary"}
          onClick={() => setAba("asos")}
        >
          <Stethoscope className="h-4 w-4" />
          ASOs ({asos.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "cats" ? "primary" : "secondary"}
          onClick={() => setAba("cats")}
        >
          <AlertTriangle className="h-4 w-4" />
          CATs ({cats.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "riscos" ? "primary" : "secondary"}
          onClick={() => setAba("riscos")}
        >
          <Shield className="h-4 w-4" />
          Agentes nocivos ({riscos.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "epis" ? "primary" : "secondary"}
          onClick={() => setAba("epis")}
        >
          <HardHat className="h-4 w-4" />
          Prontuário EPIs ({epis.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "treinamentos" ? "primary" : "secondary"}
          onClick={() => setAba("treinamentos")}
        >
          <GraduationCap className="h-4 w-4" />
          Treinamentos NR ({treinamentos.length})
        </Button>
      </div>

      {aba === "asos" && (
        <DataState
          loading={asosQ.isLoading}
          error={asosQ.error}
          empty={asos.length === 0}
          emptyTitle="Nenhum ASO registrado"
        >
          <ul className="grid gap-3">
            {asos.map((a) => (
              <li key={a.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {a.tipo} · Exame em {a.data_exame}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      {a.validade ? `Validade: ${a.validade}` : "Sem validade"}
                      {a.medico_crm ? ` · ${a.medico_crm}` : ""}
                    </div>
                  </div>
                  <Badge
                    tone={
                      a.resultado === "apto"
                        ? "success"
                        : a.resultado === "inapto"
                          ? "danger"
                          : "warning"
                    }
                  >
                    {a.resultado}
                  </Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "cats" && (
        <DataState
          loading={catsQ.isLoading}
          error={catsQ.error}
          empty={cats.length === 0}
          emptyTitle="Nenhuma CAT registrada"
        >
          <ul className="grid gap-3">
            {cats.map((c) => (
              <li key={c.id}>
                <Card className="p-4">
                  <div className="font-medium">
                    {c.tipo} {c.numero_cat ? `· CAT ${c.numero_cat}` : ""}{" "}
                    {c.cid ? `· CID ${c.cid}` : ""}
                  </div>
                  <div className="text-xs text-muted-foreground">{c.descricao}</div>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "riscos" && (
        <DataState
          loading={riscosQ.isLoading}
          error={riscosQ.error}
          empty={riscos.length === 0}
          emptyTitle="Nenhum agente nocivo cadastrado"
        >
          <ul className="grid gap-3">
            {riscos.map((r) => (
              <li key={r.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {r.agente_codigo} — {r.agente_descricao}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      Vigência: {r.vigencia_inicio}
                      {r.intensidade ? ` · ${r.intensidade}` : ""}
                    </div>
                  </div>
                  <Badge tone={r.epi_eficaz ? "success" : "warning"}>
                    {r.epi_eficaz ? "EPI eficaz" : "Sem EPI eficaz"}
                  </Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "epis" && (
        <DataState
          loading={episQ.isLoading}
          error={episQ.error}
          empty={epis.length === 0}
          emptyTitle="Nenhuma entrega de EPI no prontuário"
        >
          <ul className="grid gap-3">
            {epis.map((e) => (
              <li key={e.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {e.descricao_epi} (CA {e.ca_numero})
                    </div>
                    <div className="text-xs text-muted-foreground">
                      Entrega: {e.data_entrega} · Quantidade: {e.quantidade}
                    </div>
                  </div>
                  <Badge tone="neutral">CA {e.ca_numero}</Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      {aba === "treinamentos" && (
        <DataState
          loading={treinamentosQ.isLoading}
          error={treinamentosQ.error}
          empty={treinamentos.length === 0}
          emptyTitle="Nenhum treinamento NR registrado"
        >
          <ul className="grid gap-3">
            {treinamentos.map((tr) => (
              <li key={tr.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    <div className="font-medium">
                      {tr.nr_codigo} · {tr.titulo}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      Realizado em {tr.data_realizacao} · {tr.carga_horaria}h
                      {tr.validade ? ` · Validade: ${tr.validade}` : ""}
                      {tr.ministrante ? ` · ${tr.ministrante}` : ""}
                      {tr.certificado_numero ? ` · Cert. ${tr.certificado_numero}` : ""}
                    </div>
                  </div>
                  <Badge tone="neutral">{tr.nr_codigo}</Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      <Dialog open={dialog === "aso"} onClose={() => setDialog(null)} title="Registrar ASO">
        <form onSubmit={submitASO} className="flex flex-col gap-3">
          <BuscaSelect<VinculoOpt>
            id="aso-vinc"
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
            <Select
              id="aso-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "admissional", label: "Admissional" },
                { value: "periodico", label: "Periódico" },
                { value: "retorno_trabalho", label: "Retorno ao trabalho" },
                { value: "mudanca_risco", label: "Mudança de risco" },
                { value: "demissional", label: "Demissional" },
              ]}
            />
            <Select
              id="aso-res"
              name="resultado"
              label="Resultado *"
              options={[
                { value: "apto", label: "Apto" },
                { value: "apto_com_restricao", label: "Apto com restrição" },
                { value: "inapto", label: "Inapto" },
              ]}
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="aso-data" name="data_exame" label="Data do exame *" type="date" required />
            <Input id="aso-val" name="validade" label="Validade" type="date" />
          </div>
          <Input id="aso-crm" name="medico_crm" label="Médico / CRM" />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "cat"} onClose={() => setDialog(null)} title="Registrar CAT">
        <form onSubmit={submitCAT} className="flex flex-col gap-3">
          <BuscaSelect<VinculoOpt>
            id="cat-vinc"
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
            <Input
              id="cat-dh"
              name="data_ocorrencia"
              label="Data/hora *"
              type="datetime-local"
              required
            />
            <Select
              id="cat-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "tipico", label: "Típico" },
                { value: "trajeto", label: "Trajeto" },
                { value: "doenca_ocupacional", label: "Doença ocupacional" },
              ]}
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="cat-num" name="numero_cat" label="Número CAT" />
            <Input id="cat-cid" name="cid" label="CID" />
          </div>
          <Input id="cat-desc" name="descricao" label="Descrição *" required />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "risco"}
        onClose={() => setDialog(null)}
        title="Registrar agente nocivo"
      >
        <form onSubmit={submitRisco} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id="r-cod"
              name="agente_codigo"
              label="Código eSocial *"
              placeholder="02.01.001"
              required
            />
            <Input
              id="r-vig"
              name="vigencia_inicio"
              label="Início vigência *"
              type="date"
              required
            />
          </div>
          <Input id="r-desc" name="agente_descricao" label="Descrição *" required />
          <Input id="r-int" name="intensidade" label="Intensidade" placeholder="Ex.: 87 dB(A)" />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "treinamento"}
        onClose={() => setDialog(null)}
        title="Registrar treinamento NR"
      >
        <form onSubmit={submitTreinamento} className="flex flex-col gap-3">
          <BuscaSelect<VinculoOpt>
            id="tr-vinc"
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
            <Input id="tr-nr" name="nr_codigo" label="Norma (NR) *" placeholder="NR-35" required />
            <Input
              id="tr-ch"
              name="carga_horaria"
              label="Carga horária (h) *"
              type="number"
              min={1}
              required
            />
          </div>
          <Input
            id="tr-tit"
            name="titulo"
            label="Título *"
            placeholder="Trabalho em Altura"
            required
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id="tr-dt"
              name="data_realizacao"
              label="Data de realização *"
              type="date"
              required
            />
            <Input id="tr-val" name="validade" label="Validade" type="date" />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <Input id="tr-min" name="ministrante" label="Instrutor / Entidade" />
            <Input id="tr-cert" name="certificado_numero" label="Nº Certificado" />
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
