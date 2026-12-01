"use client";

import { Trash2 } from "lucide-react";
import { type FormEvent, useState } from "react";

import { UnidadeDonaSelect } from "@/components/iam/UnidadeDonaSelect";
import { DataState } from "@/components/plataforma/DataState";
import { PageHeader } from "@/components/plataforma/PageHeader";
import { useAction } from "@/components/plataforma/useAction";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { Input } from "@/components/ui/Input";
import { Select } from "@/components/ui/Select";
import { apiClient } from "@/lib/api/client";
import { useApiQuery, withQuery } from "@/lib/api/swr";
import { usePlataforma } from "@/lib/plataforma/PlataformaProvider";

export interface FeriadoDoAno {
  id?: string;
  data: string;
  nome: string;
  tipo: "nacional" | "estadual" | "municipal" | "ponto_facultativo";
  origem: "nacional" | "orgao" | "unidade";
  unidade_id?: string;
  unidade_nome?: string;
}

const TIPOS = [
  { value: "municipal", label: "Municipal" },
  { value: "estadual", label: "Estadual" },
  { value: "ponto_facultativo", label: "Ponto facultativo" },
];

const ROTULO_TIPO: Record<FeriadoDoAno["tipo"], string> = {
  nacional: "Nacional",
  estadual: "Estadual",
  municipal: "Municipal",
  ponto_facultativo: "Ponto facultativo",
};

/** 2026-04-21 → "ter, 21/04". */
export function diaDaSemana(data: string): string {
  const [a, m, d] = data.split("-").map(Number);
  const dia = new Date(Date.UTC(a!, m! - 1, d!));
  const semana = dia.toLocaleDateString("pt-BR", { weekday: "short", timeZone: "UTC" });
  return `${semana.replace(".", "")}, ${String(d).padStart(2, "0")}/${String(m).padStart(2, "0")}`;
}

function alcance(f: FeriadoDoAno): string {
  if (f.origem === "nacional") return "Calculado";
  if (f.origem === "orgao") return "Todo o órgão";
  return f.unidade_nome || "Unidade";
}

export default function FeriadosPage() {
  const { can } = usePlataforma();
  const gerir = can("feriados:manage");
  const atual = new Date().getFullYear();
  const [ano, setAno] = useState(atual);
  const lista = useApiQuery<FeriadoDoAno[]>(withQuery("v1/feriados", { ano: String(ano) }));
  const { run, pending } = useAction();

  async function cadastrar(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const fd = new FormData(form);
    const unidade = String(fd.get("unidade_id") ?? "");
    const ok = await run(
      () =>
        apiClient.post("v1/feriados", {
          data: String(fd.get("data") ?? ""),
          nome: String(fd.get("nome") ?? "").trim(),
          tipo: String(fd.get("tipo") ?? "municipal"),
          unidade_id: unidade || null,
        }),
      "Feriado cadastrado",
    );
    if (ok) {
      form.reset();
      void lista.mutate();
    }
  }

  async function excluir(f: FeriadoDoAno) {
    const ok = await run(() => apiClient.delete(`v1/feriados/${f.id}`), "Feriado excluído");
    if (ok) void lista.mutate();
  }

  const anos = [atual - 1, atual, atual + 1].map((a) => ({ value: String(a), label: String(a) }));

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        eyebrow="Configurações"
        title="Feriados"
        description="O calendário único do órgão: não conta como dia útil nos prazos (protocolo, atendimento e fluxos) nem abre horário de atendimento. Os nacionais vêm calculados; cadastre os estaduais, os municipais e os pontos facultativos, para todo o órgão ou para uma unidade (vale também para as unidades abaixo dela)."
      />
      {gerir && (
        <Card>
          <CardHeader>
            <CardTitle as="h2">Cadastrar feriado</CardTitle>
          </CardHeader>
          <CardContent>
            <form
              aria-label="Cadastrar feriado"
              onSubmit={cadastrar}
              className="grid gap-4 sm:grid-cols-2"
            >
              <Input id="feriado-data" name="data" type="date" label="Data *" required />
              <Input
                id="feriado-nome"
                name="nome"
                label="Nome *"
                required
                minLength={2}
                maxLength={160}
              />
              <Select id="feriado-tipo" name="tipo" label="Tipo" options={TIPOS} />
              <UnidadeDonaSelect
                id="feriado-unidade"
                permission="feriados:manage"
                label="Vale para"
                placeholder="Todo o órgão"
              />
              <div>
                <Button type="submit" disabled={pending}>
                  Cadastrar
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      )}
      <Card>
        <CardHeader className="flex flex-row items-center justify-between gap-2">
          <CardTitle as="h2">Feriados de {ano}</CardTitle>
          <div className="w-28">
            <Select
              id="feriados-ano"
              label="Ano"
              value={String(ano)}
              onChange={(e) => setAno(Number(e.target.value))}
              options={anos}
            />
          </div>
        </CardHeader>
        <CardContent>
          <DataState
            loading={lista.isLoading}
            error={lista.error}
            onRetry={() => void lista.mutate()}
            empty={(lista.data ?? []).length === 0}
            emptyTitle="Nenhum feriado neste ano"
            rows={6}
          >
            <ul className="divide-y divide-surface-border">
              {(lista.data ?? []).map((f) => (
                <li
                  key={f.id ?? `${f.data}-${f.nome}`}
                  className="flex flex-wrap items-center justify-between gap-2 py-2"
                >
                  <div className="flex flex-col">
                    <span className="font-medium text-foreground">
                      <span className="font-mono">{diaDaSemana(f.data)}</span> · {f.nome}
                    </span>
                    <span className="text-sm text-muted">{alcance(f)}</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={f.tipo === "ponto_facultativo" ? "warning" : "neutral"}>
                      {ROTULO_TIPO[f.tipo]}
                    </Badge>
                    {gerir && f.id && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        aria-label={`Excluir ${f.nome}`}
                        disabled={pending}
                        onClick={() => void excluir(f)}
                      >
                        <Trash2 className="h-4 w-4" />
                      </Button>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          </DataState>
        </CardContent>
      </Card>
    </div>
  );
}
