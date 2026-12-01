"use client";

import { type FormEvent, useState } from "react";

import { DataState } from "@/components/plataforma/DataState";
import { PageHeader } from "@/components/plataforma/PageHeader";
import { useAction } from "@/components/plataforma/useAction";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { Input } from "@/components/ui/Input";
import { Select } from "@/components/ui/Select";
import { Toggle } from "@/components/ui/Toggle";
import { apiClient } from "@/lib/api/client";
import { useApiQuery } from "@/lib/api/swr";

export type Escopo = "orgao" | "entidade" | "unidade";

export interface SerieNumeracao {
  serie: string;
  nome: string;
  escopo: Escopo;
  formato: string;
  anual: boolean;
  sem_unidade: boolean;
  configurada: boolean;
}

const ESCOPOS: { value: Escopo; label: string }[] = [
  { value: "orgao", label: "Todo o órgão" },
  { value: "entidade", label: "Cada entidade (prefeitura, fundo, RPPS…)" },
  { value: "unidade", label: "Cada unidade" },
];

/** Prévia do número com siglas de exemplo, como o backend monta. */
export function previa(formato: string, ano = new Date().getFullYear()): string {
  return formato.replace(/\{[^{}]*\}/g, (t) => {
    if (t === "{seq}") return "42";
    const dig = /^\{seq:(\d+)\}$/.exec(t);
    if (dig) return "42".padStart(Number(dig[1]), "0");
    if (t === "{ano}") return String(ano);
    if (t === "{entidade}") return "FMS";
    if (t === "{unidade}") return "SEC";
    return t;
  });
}

function SerieCard({ serie, onSalva }: { serie: SerieNumeracao; onSalva: () => void }) {
  const { run, pending } = useAction();
  const [escopo, setEscopo] = useState<Escopo>(serie.escopo);
  const [formato, setFormato] = useState(serie.formato);
  const [anual, setAnual] = useState(serie.anual);

  async function salvar(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const ok = await run(
      () =>
        apiClient.put<SerieNumeracao>(`v1/numeracao/series/${encodeURIComponent(serie.serie)}`, {
          escopo,
          formato: formato.trim(),
          anual,
        }),
      "Numeração salva",
    );
    if (ok) onSalva();
  }

  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between gap-2">
        <CardTitle as="h2">{serie.nome}</CardTitle>
        <Badge tone={serie.configurada ? "success" : "neutral"}>
          {serie.configurada ? "Configurada" : "Padrão do módulo"}
        </Badge>
      </CardHeader>
      <CardContent>
        <form aria-label={serie.nome} onSubmit={salvar} className="flex flex-col gap-4">
          <Select
            id={`escopo-${serie.serie}`}
            label="Conta para"
            value={escopo}
            disabled={serie.sem_unidade}
            onChange={(e) => setEscopo(e.target.value as Escopo)}
            options={ESCOPOS}
          />
          <Input
            id={`formato-${serie.serie}`}
            label="Formato"
            value={formato}
            onChange={(e) => setFormato(e.target.value)}
            maxLength={80}
            required
          />
          <Toggle checked={anual} onChange={setAnual} label="Recomeçar a contagem a cada ano" />
          <p className="text-sm text-muted">
            Exemplo: <span className="font-mono text-foreground">{previa(formato)}</span>
          </p>
          <div>
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}

export default function NumeracaoPage() {
  const lista = useApiQuery<SerieNumeracao[]>("v1/numeracao/series");
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        eyebrow="Configurações"
        title="Numeração"
        description={
          <>
            Como o órgão numera os processos e documentos. Marcadores do formato:{" "}
            <code className="font-mono">{"{seq}"}</code> (ou{" "}
            <code className="font-mono">{"{seq:6}"}</code> com zeros à esquerda),{" "}
            <code className="font-mono">{"{ano}"}</code>,{" "}
            <code className="font-mono">{"{entidade}"}</code> e{" "}
            <code className="font-mono">{"{unidade}"}</code> (as siglas). Contando por entidade ou
            unidade, a sigla dela precisa estar no formato. Mudar a numeração no meio do ano pode
            repetir um número já usado: prefira a virada do ano.
          </>
        }
      />
      <DataState
        loading={lista.isLoading}
        error={lista.error}
        onRetry={() => void lista.mutate()}
        empty={(lista.data ?? []).length === 0}
        emptyTitle="Nenhuma série de numeração"
        rows={3}
      >
        <div className="flex flex-col gap-4">
          {(lista.data ?? []).map((s) => (
            <SerieCard
              key={`${s.serie}-${s.escopo}-${s.formato}-${s.anual}`}
              serie={s}
              onSalva={() => void lista.mutate()}
            />
          ))}
        </div>
      </DataState>
    </div>
  );
}
