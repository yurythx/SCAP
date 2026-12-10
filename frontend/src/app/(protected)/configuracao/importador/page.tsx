"use client";

import { AlertTriangle, CheckCircle2, Play, Plus, Upload } from "lucide-react";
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
import { Textarea } from "@/components/ui/Textarea";
import { apiClient } from "@/lib/api/client";
import { useApiQuery } from "@/lib/api/swr";

interface Lote {
  id: string;
  origem: string;
  entidade_destino: string;
  status: string;
  total_linhas: number;
  total_validas: number;
  total_quarentena: number;
  total_efetivadas: number;
  created_at: string;
}

interface ItemLote {
  id: string;
  linha: number;
  chave_origem: string;
  status: string;
  motivo_quarentena: string;
  destino_id: string;
}

const ENTIDADES_DESTINO = [
  { value: "pessoas", label: "Pessoas (PF/PJ — CPF/CNPJ)" },
  { value: "rh_cargos", label: "RH — Cargos e CBO" },
  { value: "rh_vinculos", label: "RH — Vínculos Funcionais" },
  { value: "almox_itens", label: "Almoxarifado — Itens e EPIs" },
  { value: "patrimonio_bens", label: "Patrimônio — Bens Tombados" },
  { value: "frota_veiculos", label: "Frota — Veículos e Máquinas" },
];

function parsePayload(raw: string): Array<{ chave_origem: string; dados: Record<string, unknown> }> {
  const trimmed = raw.trim();
  if (!trimmed) return [];
  if (trimmed.startsWith("[")) {
    const arr = JSON.parse(trimmed) as Array<Record<string, unknown>>;
    return arr.map((row, idx) => ({
      chave_origem: String(row.chave_origem ?? row.codigo ?? row.documento ?? idx + 1),
      dados: row,
    }));
  }
  const lines = trimmed
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean);
  if (lines.length < 2) return [];
  const headerLine = lines[0] ?? "";
  const sep = headerLine.includes(";") ? ";" : ",";
  const headers = headerLine.split(sep).map((h) => h.trim());
  return lines.slice(1).map((line, idx) => {
    const cols = line.split(sep).map((c) => c.trim());
    const dados: Record<string, unknown> = {};
    headers.forEach((h, i) => {
      dados[h] = cols[i] ?? "";
    });
    return {
      chave_origem: String(dados.chave_origem ?? dados.codigo ?? dados.documento ?? idx + 1),
      dados,
    };
  });
}

export default function ImportadorPage() {
  const { run, pending } = useAction();
  const [dialogOpen, setDialogOpen] = useState(false);
  const [loteQuarentenaId, setLoteQuarentenaId] = useState<string | null>(null);
  const [erroParse, setErroParse] = useState<string | null>(null);

  const lotesQ = useApiQuery<Lote[]>("v1/importador/lotes");
  const quarQ = useApiQuery<ItemLote[]>(
    loteQuarentenaId ? `v1/importador/lotes/${loteQuarentenaId}/itens?status=quarentena` : null,
  );

  const lotes = lotesQ.data ?? [];
  const quarentena = quarQ.data ?? [];

  async function submitLote(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setErroParse(null);
    const fd = new FormData(e.currentTarget);
    const origem = String(fd.get("origem") ?? "").trim();
    const entidadeDestino = String(fd.get("entidade_destino") ?? "").trim();
    const conteudo = String(fd.get("conteudo") ?? "");

    let itens: Array<{ chave_origem: string; dados: Record<string, unknown> }>;
    try {
      itens = parsePayload(conteudo);
    } catch {
      setErroParse("Não foi possível ler o JSON/CSV informado. Verifique a sintaxe.");
      return;
    }
    if (itens.length === 0) {
      setErroParse("Informe ao menos um registro válido em CSV (com cabeçalho) ou JSON.");
      return;
    }

    const ok = await run(
      () =>
        apiClient.post("v1/importador/lotes", {
          origem,
          entidade_destino: entidadeDestino,
          itens,
        }),
      "Lote preparado em staging. Revise a quarentena antes de efetivar.",
    );
    if (ok) {
      setDialogOpen(false);
      await lotesQ.mutate();
    }
  }

  async function efetivar(id: string) {
    const ok = await run(
      () => apiClient.post(`v1/importador/lotes/${id}/efetivar`, {}),
      "Lote efetivado com sucesso (itens em quarentena preservados).",
    );
    if (ok) {
      await lotesQ.mutate();
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Importador de Migração"
        description="Área de preparação (staging) com validação de CPF/CNPJ, quarentena auditável de datas fora de faixa e efetivação idempotente."
        actions={
          <Button size="sm" onClick={() => setDialogOpen(true)}>
            <Plus className="mr-1 h-4 w-4" /> Novo lote
          </Button>
        }
      />

      <DataState
        loading={lotesQ.isLoading}
        error={lotesQ.error}
        empty={lotes.length === 0}
        emptyTitle="Nenhum lote importado"
        emptyDescription="Envie um lote CSV ou JSON para validar documentos, separar inconsistências em quarentena e efetivar no módulo de destino."
      >
        <div className="grid gap-3">
          {lotes.map((l) => (
            <Card key={l.id} className="flex flex-wrap items-center justify-between gap-4 p-4">
              <div className="space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <Upload className="h-4 w-4 text-[var(--fg-muted)]" />
                  <span className="font-semibold">
                    {l.entidade_destino} ← {l.origem}
                  </span>
                  <Badge tone={l.status === "efetivado" ? "success" : "neutral"}>{l.status}</Badge>
                </div>
                <p className="text-sm text-[var(--fg-muted)]">
                  Linhas: {l.total_linhas} · Válidas: {l.total_validas} · Quarentena:{" "}
                  {l.total_quarentena} · Efetivadas: {l.total_efetivadas}
                </p>
              </div>
              <div className="flex flex-wrap gap-2">
                {l.total_quarentena > 0 ? (
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => setLoteQuarentenaId(l.id)}
                  >
                    <AlertTriangle className="mr-1 h-4 w-4" /> Ver quarentena ({l.total_quarentena})
                  </Button>
                ) : null}
                {l.total_validas > 0 ? (
                  <Button size="sm" disabled={pending} onClick={() => efetivar(l.id)}>
                    {l.status === "efetivado" ? (
                      <>
                        <CheckCircle2 className="mr-1 h-4 w-4" /> Re-efetivar (idempotente)
                      </>
                    ) : (
                      <>
                        <Play className="mr-1 h-4 w-4" /> Efetivar lote
                      </>
                    )}
                  </Button>
                ) : null}
              </div>
            </Card>
          ))}
        </div>
      </DataState>

      <Dialog
        open={dialogOpen}
        onClose={() => {
          setDialogOpen(false);
          setErroParse(null);
        }}
        title="Preparar novo lote de migração"
      >
        <form onSubmit={submitLote} className="space-y-4">
          <Input
            label="Origem"
            name="origem"
            required
            placeholder="Ex.: planilha_migracao"
            defaultValue="planilha_migracao"
          />
          <Select
            label="Entidade de destino"
            name="entidade_destino"
            required
            defaultValue="pessoas"
            options={ENTIDADES_DESTINO}
          />
          <Textarea
            label="Dados em CSV (com cabeçalho) ou array JSON"
            name="conteudo"
            rows={8}
            required
            placeholder={'nome;documento;nascimento\nAna Silva;529.982.247-25;1990-05-01'}
          />
          {erroParse ? <p className="text-sm text-red-600">{erroParse}</p> : null}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={() => setDialogOpen(false)}>
              Cancelar
            </Button>
            <Button type="submit" disabled={pending}>
              Validar e preparar lote
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={loteQuarentenaId !== null}
        onClose={() => setLoteQuarentenaId(null)}
        title="Itens em quarentena"
      >
        <DataState
          loading={quarQ.isLoading}
          error={quarQ.error}
          empty={quarentena.length === 0}
          emptyTitle="Sem itens em quarentena"
          emptyDescription="Todos os itens deste lote foram validados sem inconsistências."
        >
          <div className="max-h-96 space-y-2 overflow-y-auto">
            {quarentena.map((it) => (
              <Card key={it.id} className="p-3">
                <div className="flex items-center justify-between text-sm font-medium">
                  <span>
                    Linha {it.linha} · Chave: {it.chave_origem || "—"}
                  </span>
                  <Badge tone="neutral">{it.status}</Badge>
                </div>
                <p className="mt-1 text-xs text-[var(--fg-muted)]">{it.motivo_quarentena}</p>
              </Card>
            ))}
          </div>
        </DataState>
      </Dialog>
    </div>
  );
}
