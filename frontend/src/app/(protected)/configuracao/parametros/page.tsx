"use client";

import { type FormEvent } from "react";

import { DataState } from "@/components/plataforma/DataState";
import { PageHeader } from "@/components/plataforma/PageHeader";
import { useAction } from "@/components/plataforma/useAction";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { Input } from "@/components/ui/Input";
import { apiClient } from "@/lib/api/client";
import { useApiQuery } from "@/lib/api/swr";
import type { Parametro } from "@/lib/plataforma/types";

/** Nome do módulo para o título do grupo. */
const MODULOS: Record<string, string> = {
  protocolos: "Protocolo e agendamento",
};

export function agrupar(lista: Parametro[]): [string, Parametro[]][] {
  const grupos = new Map<string, Parametro[]>();
  for (const p of lista) grupos.set(p.modulo, [...(grupos.get(p.modulo) ?? []), p]);
  return [...grupos.entries()].sort(([a], [b]) => a.localeCompare(b));
}

function ParametroForm({ p, onSalvo }: { p: Parametro; onSalvo: () => void }) {
  const { run, pending } = useAction();

  async function salvar(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const valor = Number(new FormData(e.currentTarget).get("valor"));
    const ok = await run(
      () => apiClient.put(`v1/parametros/${encodeURIComponent(p.chave)}`, { valor }),
      "Parâmetro salvo",
    );
    if (ok) onSalvo();
  }

  async function restaurar() {
    const ok = await run(
      () => apiClient.put(`v1/parametros/${encodeURIComponent(p.chave)}`, { valor: null }),
      "Padrão restaurado",
    );
    if (ok) onSalvo();
  }

  return (
    <form
      aria-label={p.nome}
      onSubmit={salvar}
      className="flex flex-col gap-2 border-b border-surface-border py-4 last:border-b-0"
    >
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium text-foreground">{p.nome}</span>
        <Badge tone={p.alterado ? "info" : "neutral"}>
          {p.alterado ? "Definido pelo órgão" : "Padrão"}
        </Badge>
      </div>
      <p className="text-sm text-muted">
        {p.descricao} Padrão: {p.padrao} {p.unidade}; de {p.minimo} a {p.maximo}.
      </p>
      <div className="flex flex-wrap items-end gap-2">
        <div className="w-40">
          <Input
            id={`param-${p.chave}`}
            name="valor"
            type="number"
            label={`Valor (${p.unidade})`}
            defaultValue={p.valor}
            min={p.minimo}
            max={p.maximo}
            required
          />
        </div>
        <Button type="submit" disabled={pending}>
          Salvar
        </Button>
        {p.alterado && (
          <Button
            type="button"
            variant="secondary"
            disabled={pending}
            onClick={() => void restaurar()}
          >
            Restaurar padrão
          </Button>
        )}
      </div>
    </form>
  );
}

export default function ParametrosPage() {
  const lista = useApiQuery<Parametro[]>("v1/parametros");
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        eyebrow="Configurações"
        title="Parâmetros"
        description="Prazos, limites e contagens de cada módulo que variam de um órgão para outro. Cada um vem com o padrão legal ou usual; a mudança vale na hora e fica na auditoria."
      />
      <DataState
        loading={lista.isLoading}
        error={lista.error}
        onRetry={() => void lista.mutate()}
        empty={(lista.data ?? []).length === 0}
        emptyTitle="Nenhum parâmetro"
        rows={3}
      >
        <div className="flex flex-col gap-4">
          {agrupar(lista.data ?? []).map(([modulo, itens]) => (
            <Card key={modulo}>
              <CardHeader>
                <CardTitle as="h2">{MODULOS[modulo] ?? modulo}</CardTitle>
              </CardHeader>
              <CardContent>
                {itens.map((p) => (
                  <ParametroForm
                    key={`${p.chave}-${p.valor}-${p.alterado}`}
                    p={p}
                    onSalvo={() => void lista.mutate()}
                  />
                ))}
              </CardContent>
            </Card>
          ))}
        </div>
      </DataState>
    </div>
  );
}
