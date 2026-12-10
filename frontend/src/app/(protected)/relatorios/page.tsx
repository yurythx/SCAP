"use client";

import { Download, FileJson, FileSpreadsheet, History } from "lucide-react";
import { useState } from "react";

import { DataState } from "@/components/plataforma/DataState";
import { PageHeader } from "@/components/plataforma/PageHeader";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import { useApiQuery } from "@/lib/api/swr";

interface Coluna {
  chave: string;
  rotulo: string;
}

interface DefinicaoRelatorio {
  chave: string;
  modulo: string;
  titulo: string;
  descricao: string;
  colunas: Coluna[];
  formatos: string[];
}

interface ExecucaoRelatorio {
  id: string;
  chave: string;
  formato: string;
  total_linhas: number;
  created_at: string;
}

export default function RelatoriosPage() {
  const [aba, setAba] = useState<"catalogo" | "historico">("catalogo");
  const [baixando, setBaixando] = useState<string | null>(null);
  const [erroDownload, setErroDownload] = useState<string | null>(null);

  const catQ = useApiQuery<DefinicaoRelatorio[]>("v1/relatorios");
  const histQ = useApiQuery<ExecucaoRelatorio[]>("v1/relatorios/historico");

  const catalogo = catQ.data ?? [];
  const historico = histQ.data ?? [];

  async function exportar(chave: string, formato: "csv" | "json") {
    setErroDownload(null);
    setBaixando(`${chave}:${formato}`);
    try {
      const resp = await fetch(`/api/backend/v1/relatorios/${encodeURIComponent(chave)}/gerar`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ formato }),
      });
      if (!resp.ok) {
        throw new Error(`Falha ao gerar relatório (${resp.status})`);
      }
      const blob = await resp.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `${chave}.${formato}`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      await histQ.mutate();
    } catch (err) {
      setErroDownload(err instanceof Error ? err.message : "Erro ao exportar relatório.");
    } finally {
      setBaixando(null);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Relatórios Gerenciais"
        description="Exportação auditada em CSV (Excel UTF-8) e JSON sobre os módulos operacionais sob isolamento por cliente."
      />

      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant={aba === "catalogo" ? "primary" : "secondary"}
          onClick={() => setAba("catalogo")}
        >
          <Download className="mr-1 h-4 w-4" /> Catálogo ({catalogo.length})
        </Button>
        <Button
          size="sm"
          variant={aba === "historico" ? "primary" : "secondary"}
          onClick={() => setAba("historico")}
        >
          <History className="mr-1 h-4 w-4" /> Histórico ({historico.length})
        </Button>
      </div>

      {erroDownload ? (
        <Card className="border-red-300 p-3 text-sm text-red-700">{erroDownload}</Card>
      ) : null}

      {aba === "catalogo" ? (
        <DataState
          loading={catQ.isLoading}
          error={catQ.error}
          empty={catalogo.length === 0}
          emptyTitle="Nenhum relatório registrado"
          emptyDescription="Os relatórios registrados pela plataforma e pelos módulos operacionais aparecem aqui."
        >
          <div className="grid gap-3">
            {catalogo.map((rel) => (
              <Card
                key={rel.chave}
                className="flex flex-wrap items-center justify-between gap-4 p-4"
              >
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold">{rel.titulo}</span>
                    <Badge tone="neutral">{rel.modulo}</Badge>
                  </div>
                  <p className="text-sm text-[var(--fg-muted)]">{rel.descricao}</p>
                  <p className="text-xs text-[var(--fg-muted)]">
                    Colunas: {rel.colunas.map((c) => c.rotulo).join(", ")}
                  </p>
                </div>
                <div className="flex flex-wrap gap-2">
                  <Button
                    size="sm"
                    disabled={baixando !== null}
                    onClick={() => exportar(rel.chave, "csv")}
                  >
                    <FileSpreadsheet className="mr-1 h-4 w-4" />
                    {baixando === `${rel.chave}:csv` ? "Gerando..." : "Exportar CSV"}
                  </Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={baixando !== null}
                    onClick={() => exportar(rel.chave, "json")}
                  >
                    <FileJson className="mr-1 h-4 w-4" />
                    {baixando === `${rel.chave}:json` ? "Gerando..." : "Exportar JSON"}
                  </Button>
                </div>
              </Card>
            ))}
          </div>
        </DataState>
      ) : null}

      {aba === "historico" ? (
        <DataState
          loading={histQ.isLoading}
          error={histQ.error}
          empty={historico.length === 0}
          emptyTitle="Nenhuma geração registrada"
          emptyDescription="Cada exportação em CSV ou JSON fica registrada nesta trilha auditável."
        >
          <div className="grid gap-2">
            {historico.map((h) => (
              <Card key={h.id} className="flex flex-wrap items-center justify-between gap-3 p-3">
                <div className="flex items-center gap-2">
                  <span className="font-medium">{h.chave}</span>
                  <Badge tone="neutral">{h.formato.toUpperCase()}</Badge>
                </div>
                <span className="text-sm text-[var(--fg-muted)]">
                  {h.total_linhas} linha(s) · {new Date(h.created_at).toLocaleString("pt-BR")}
                </span>
              </Card>
            ))}
          </div>
        </DataState>
      ) : null}
    </div>
  );
}
