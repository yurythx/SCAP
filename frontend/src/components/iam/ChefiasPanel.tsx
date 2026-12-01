"use client";

import { Trash2 } from "lucide-react";
import { useState, type FormEvent } from "react";

import { ConfirmButton } from "@/components/plataforma/ConfirmButton";
import { DataState } from "@/components/plataforma/DataState";
import { useAction } from "@/components/plataforma/useAction";
import { UserPicker, type PickedUser } from "@/components/iam/UserPicker";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import { Select } from "@/components/ui/Select";
import { apiClient } from "@/lib/api/client";
import { useApiQuery, withQuery } from "@/lib/api/swr";
import type { Chefia } from "@/lib/plataforma/types";

/** Posição da chefia: a unidade ou o departamento (só um). */
export interface PosicaoChefia {
  unidade_id?: string;
  departamento_id?: string;
}

/** Hoje no fuso de quem usa, como AAAA-MM-DD. */
export function hojeISO(agora = new Date()): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${agora.getFullYear()}-${p(agora.getMonth() + 1)}-${p(agora.getDate())}`;
}

/** AAAA-MM-DD → DD/MM/AAAA, sem passar por fuso. */
export function diaBR(iso?: string): string {
  if (!iso) return "";
  const [a, m, d] = iso.split("-");
  return `${d}/${m}/${a}`;
}

type Situacao = "vigente" | "agendada" | "encerrada";

export function situacao(c: Pick<Chefia, "inicio" | "fim">, hoje: string): Situacao {
  if (c.inicio > hoje) return "agendada";
  if (c.fim && c.fim < hoje) return "encerrada";
  return "vigente";
}

const TOM: Record<Situacao, "success" | "info" | "neutral"> = {
  vigente: "success",
  agendada: "info",
  encerrada: "neutral",
};
const ROTULO: Record<Situacao, string> = {
  vigente: "Vigente",
  agendada: "Agendada",
  encerrada: "Encerrada",
};

function Encerrar({ chefia, onDone }: { chefia: Chefia; onDone: () => void }) {
  const { run, pending } = useAction();
  const [aberto, setAberto] = useState(false);
  if (!aberto)
    return (
      <Button variant="ghost" size="sm" onClick={() => setAberto(true)}>
        Encerrar
      </Button>
    );
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fim = String(new FormData(e.currentTarget).get("fim") ?? "");
    const ok = await run(
      () => apiClient.post(`v1/iam/chefias/${chefia.id}/encerrar`, { fim }),
      "Designação encerrada",
    );
    if (ok) onDone();
  }
  return (
    <form onSubmit={submit} className="flex items-end gap-2">
      <Input
        id={`fim-${chefia.id}`}
        name="fim"
        type="date"
        label={`Último dia de ${chefia.nome}`}
        required
        min={chefia.inicio}
        max={chefia.fim}
        defaultValue={hojeISO() < chefia.inicio ? chefia.inicio : hojeISO()}
      />
      <Button type="submit" size="sm" loading={pending}>
        Confirmar
      </Button>
    </form>
  );
}

function Designar({ posicao, onDone }: { posicao: PosicaoChefia; onDone: () => void }) {
  const { run, pending } = useAction();
  const [pessoa, setPessoa] = useState<PickedUser[]>([]);
  const [papel, setPapel] = useState<Chefia["papel"]>("titular");

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const fd = new FormData(form);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/iam/chefias", {
          ...posicao,
          user_id: pessoa[0]?.id,
          papel,
          ordem: papel === "substituto" ? Number(s("ordem") || 1) : 1,
          inicio: s("inicio"),
          fim: s("fim") || undefined,
          ato: s("ato"),
        }),
      "Chefia designada",
    );
    if (ok) {
      setPessoa([]);
      form.reset();
      onDone();
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3 border-t border-surface-border pt-4">
      <h3 className="text-sm font-semibold">Nova designação</h3>
      <UserPicker
        idPrefix="chefia-pessoa"
        label="Pessoa *"
        value={pessoa}
        onChange={(v) => setPessoa(v.slice(-1))}
      />
      <div className="grid gap-3 sm:grid-cols-2">
        <Select
          id="chefia-papel"
          label="Papel"
          value={papel}
          onChange={(e) => setPapel(e.target.value as Chefia["papel"])}
          options={[
            { value: "titular", label: "Titular" },
            { value: "substituto", label: "Substituto" },
          ]}
        />
        {papel === "substituto" && (
          <Input
            id="chefia-ordem"
            name="ordem"
            type="number"
            label="Ordem na substituição"
            min={1}
            max={99}
            defaultValue={1}
          />
        )}
        <Input
          id="chefia-inicio"
          name="inicio"
          type="date"
          label="Início *"
          required
          defaultValue={hojeISO()}
        />
        <Input id="chefia-fim" name="fim" type="date" label="Fim (opcional)" />
      </div>
      <Input
        id="chefia-ato"
        name="ato"
        label="Ato de designação"
        maxLength={300}
        placeholder="Portaria nº 123/2026"
      />
      <div className="flex justify-end">
        <Button type="submit" loading={pending} disabled={pessoa.length === 0}>
          Designar
        </Button>
      </div>
    </form>
  );
}

/** Chefias de uma unidade ou de um departamento (ADR 090): o histórico de
 * designações, com encerrar e excluir, e o formulário de designação. */
export function ChefiasPanel({ posicao }: { posicao: PosicaoChefia }) {
  const { data, error, isLoading, mutate } = useApiQuery<Chefia[]>(
    withQuery("v1/iam/chefias", { ...posicao }),
  );
  const { run } = useAction();
  const hoje = hojeISO();
  const lista = data ?? [];
  const atualizar = () => void mutate();

  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-muted">
        A chefia imediata de quem está lotado aqui é o titular vigente. Nas férias e afastamentos
        dele, responde o substituto de menor ordem. Sem chefia designada, vale a da unidade de cima.
      </p>
      <DataState
        loading={isLoading}
        error={error}
        onRetry={atualizar}
        empty={lista.length === 0}
        emptyTitle="Nenhuma chefia designada"
        emptyDescription="Designe o titular e, se houver, os substitutos."
      >
        <ul className="flex flex-col divide-y divide-surface-border">
          {lista.map((c) => {
            const sit = situacao(c, hoje);
            return (
              <li key={c.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
                <div className="min-w-0">
                  <p className="text-sm font-medium">
                    {c.nome}{" "}
                    <span className="text-muted">
                      · {c.papel === "titular" ? "Titular" : `Substituto ${c.ordem}`}
                    </span>
                    <Badge tone={TOM[sit]} className="ml-2">
                      {ROTULO[sit]}
                    </Badge>
                  </p>
                  <p className="text-xs text-muted">
                    {c.fim ? `${diaBR(c.inicio)} a ${diaBR(c.fim)}` : `Desde ${diaBR(c.inicio)}`}
                    {c.ato && ` · ${c.ato}`}
                  </p>
                </div>
                <span className="flex items-center gap-1">
                  {sit !== "encerrada" && <Encerrar chefia={c} onDone={atualizar} />}
                  {sit === "agendada" && (
                    <ConfirmButton
                      aria-label={`Excluir designação de ${c.nome}`}
                      title={`Excluir a designação de ${c.nome}?`}
                      description="Só a designação que ainda não começou pode ser excluída. A que já valeu se encerra, para o histórico ficar."
                      confirmLabel="Excluir"
                      onConfirm={() =>
                        run(
                          () => apiClient.delete(`v1/iam/chefias/${c.id}`),
                          "Designação excluída",
                        ).then(atualizar)
                      }
                    >
                      <Trash2 size={14} aria-hidden="true" />
                    </ConfirmButton>
                  )}
                </span>
              </li>
            );
          })}
        </ul>
      </DataState>
      <Designar posicao={posicao} onDone={atualizar} />
    </div>
  );
}
