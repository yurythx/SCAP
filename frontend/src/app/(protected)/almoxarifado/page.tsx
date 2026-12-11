"use client";

import { ArrowDownUp, HardHat, Package, Plus } from "lucide-react";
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
import { usePlataforma } from "@/lib/plataforma/PlataformaProvider";
import type { Pessoa } from "@/lib/plataforma/types";

interface Item {
  id: string;
  codigo: string;
  descricao: string;
  unidade_medida: string;
  categoria: string;
  estoque_minimo: number;
  saldo_atual: number;
  custo_medio: number;
  eh_epi: boolean;
  ca_numero?: string;
  ca_validade?: string;
  vida_util_dias?: number;
  codigo_barras?: string;
  ncm?: string;
  grupo?: string;
  ativo?: boolean;
}

interface Movimentacao {
  item_codigo?: string;
  item_descricao?: string;
  id: string;
  item_id: string;
  tipo: string;
  quantidade: number;
  valor_unitario: number;
  documento_ref?: string;
  created_at: string;
}

interface EPIEntrega {
  item_descricao?: string;
  pessoa_nome?: string;
  id: string;
  item_id: string;
  pessoa_id: string;
  quantidade: number;
  data_entrega: string;
  ca_numero: string;
  tamanho?: string;
}

const BRL = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });

export default function AlmoxarifadoPage() {
  const { can } = usePlataforma();
  const canManage = can("almoxarifado:manage");
  const { run, pending } = useAction();

  const [categoriaItem, setCategoriaItem] = useState("");
  const [tipoMov, setTipoMov] = useState("");
  const [aba, setAba] = useState<"itens" | "movimentacoes" | "epis">("itens");
  const [dialog, setDialog] = useState<"item" | "mov" | "epi" | null>(null);
  // Item em edição no diálogo de item (null = cadastro novo).
  const [editando, setEditando] = useState<Item | null>(null);

  const itensQ = useBuscaPaginada<Item>("v1/almoxarifado/itens", { categoria: categoriaItem });
  const movsQ = useBuscaPaginada<Movimentacao>("v1/almoxarifado/movimentacoes", { tipo: tipoMov });
  const episQ = useBuscaPaginada<EPIEntrega>("v1/almoxarifado/epis-entregas");

  const itens = itensQ.itens;
  const movs = movsQ.itens;
  const epis = episQ.itens;

  async function submitItem(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const cat = s("categoria") || "consumo";
    const corpo = {
      codigo: s("codigo"),
      descricao: s("descricao"),
      unidade_medida: s("unidade_medida") || "UN",
      categoria: cat,
      estoque_minimo: Number(s("estoque_minimo") || "0"),
      eh_epi: cat === "epi",
      ca_numero: s("ca_numero"),
      ca_validade: s("ca_validade") || null,
      vida_util_dias: Number(s("vida_util_dias") || "0"),
      codigo_barras: s("codigo_barras"),
      ncm: s("ncm"),
      grupo: s("grupo"),
      ativo: editando ? editando.ativo !== false : true,
    };
    const ok = await run(
      () =>
        editando
          ? apiClient.put(`v1/almoxarifado/itens/${editando.id}`, corpo)
          : apiClient.post("v1/almoxarifado/itens", corpo),
      editando ? "Item atualizado" : "Item cadastrado",
    );
    if (ok) {
      setDialog(null);
      setEditando(null);
      void itensQ.lista.mutate();
    }
  }

  async function submitMov(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/almoxarifado/movimentacoes", {
          item_id: s("item_id"),
          tipo: s("tipo"),
          quantidade: Number(s("quantidade") || "0"),
          valor_unitario: Number(s("valor_unitario") || "0"),
          documento_ref: s("documento_ref"),
          chave_nfe: s("chave_nfe"),
        }),
      "Movimentação registrada",
    );
    if (ok) {
      setDialog(null);
      void itensQ.lista.mutate();
      void movsQ.lista.mutate();
    }
  }

  async function submitEPI(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    const s = (k: string) => String(fd.get(k) ?? "").trim();
    const ok = await run(
      () =>
        apiClient.post("v1/almoxarifado/epis-entregas", {
          item_id: s("item_id"),
          pessoa_id: s("pessoa_id"),
          quantidade: Number(s("quantidade") || "1"),
          data_entrega: s("data_entrega"),
          tamanho: s("tamanho"),
          termo_assinado: true,
        }),
      "Entrega de EPI registrada",
    );
    if (ok) {
      setDialog(null);
      void itensQ.lista.mutate();
      void episQ.lista.mutate();
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Almoxarifado e EPIs"
        description="Catálogo de materiais, custo médio ponderado, movimentações (NF-e) e ficha de entrega de EPIs."
        actions={
          canManage ? (
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  setEditando(null);
                  setDialog("item");
                }}
              >
                <Plus className="h-4 w-4" />
                Novo item
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog("mov")}>
                <Plus className="h-4 w-4" />
                Movimentar
              </Button>
              <Button size="sm" onClick={() => setDialog("epi")}>
                <Plus className="h-4 w-4" />
                Entregar EPI
              </Button>
            </div>
          ) : null
        }
      />

      <div className="flex flex-wrap gap-2" role="tablist">
        <Button
          size="sm"
          variant={aba === "itens" ? "primary" : "secondary"}
          onClick={() => setAba("itens")}
        >
          <Package className="h-4 w-4" />
          Itens ({itensQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "movimentacoes" ? "primary" : "secondary"}
          onClick={() => setAba("movimentacoes")}
        >
          <ArrowDownUp className="h-4 w-4" />
          Movimentações ({movsQ.total})
        </Button>
        <Button
          size="sm"
          variant={aba === "epis" ? "primary" : "secondary"}
          onClick={() => setAba("epis")}
        >
          <HardHat className="h-4 w-4" />
          Entregas de EPI ({episQ.total})
        </Button>
      </div>

      {aba === "itens" && (
        <>
          <BarraBusca
            valor={itensQ.texto}
            onChange={itensQ.setTexto}
            placeholder="Buscar por código, descrição, código de barras ou grupo..."
          >
            <Select
              aria-label="Categoria"
              value={categoriaItem}
              onChange={(e) => setCategoriaItem(e.target.value)}
              options={[
                { value: "", label: "Categoria: todas" },
                { value: "consumo", label: "Consumo" },
                { value: "peca_oficina", label: "Peça de oficina" },
                { value: "epi", label: "EPI" },
                { value: "combustivel", label: "Combustível" },
                { value: "outro", label: "Outro" },
              ]}
            />
          </BarraBusca>
          <DataState
            loading={itensQ.lista.isLoading}
            error={itensQ.lista.error}
            empty={itens.length === 0}
            emptyTitle="Nenhum item no almoxarifado"
          >
            <ul className="grid gap-3">
              {itens.map((it) => (
                <li key={it.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      <div className="font-medium">
                        {it.codigo} — {it.descricao}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        Saldo: {it.saldo_atual} {it.unidade_medida} · Custo médio:{" "}
                        {BRL.format(it.custo_medio)} · Mín.: {it.estoque_minimo}
                        {it.ca_numero ? ` · CA ${it.ca_numero}` : ""}
                        {it.grupo ? ` · ${it.grupo}` : ""}
                        {it.ncm ? ` · NCM ${it.ncm}` : ""}
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge tone={it.saldo_atual < it.estoque_minimo ? "danger" : "success"}>
                        {it.categoria}
                      </Badge>
                      {canManage && (
                        <Button
                          size="sm"
                          variant="secondary"
                          aria-label={`Editar ${it.codigo}`}
                          onClick={() => {
                            setEditando(it);
                            setDialog("item");
                          }}
                        >
                          Editar
                        </Button>
                      )}
                    </div>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={itensQ.meta} onPage={itensQ.setPage} />
        </>
      )}

      {aba === "movimentacoes" && (
        <>
          <div className="flex gap-3">
            <Select
              aria-label="Tipo"
              value={tipoMov}
              onChange={(e) => setTipoMov(e.target.value)}
              options={[
                { value: "", label: "Tipo: todos" },
                { value: "entrada", label: "Entrada" },
                { value: "saida", label: "Saída" },
                { value: "ajuste_entrada", label: "Ajuste de entrada" },
                { value: "ajuste_saida", label: "Ajuste de saída" },
                { value: "baixa_oficina", label: "Baixa oficina" },
              ]}
            />
          </div>

          <DataState
            loading={movsQ.lista.isLoading}
            error={movsQ.lista.error}
            empty={movs.length === 0}
            emptyTitle="Nenhuma movimentação registrada"
          >
            <ul className="grid gap-3">
              {movs.map((m) => (
                <li key={m.id}>
                  <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                    <div>
                      {m.item_descricao && (
                        <div className="text-xs font-medium text-primary">
                          {m.item_codigo} — {m.item_descricao}
                        </div>
                      )}
                      <div className="font-medium">
                        {m.tipo} · Qtd {m.quantidade} · Unit. {BRL.format(m.valor_unitario)}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {m.documento_ref || "Sem documento"} ·{" "}
                        {new Date(m.created_at).toLocaleString("pt-BR")}
                      </div>
                    </div>
                    <Badge tone={m.tipo.includes("entrada") ? "success" : "warning"}>
                      {m.tipo}
                    </Badge>
                  </Card>
                </li>
              ))}
            </ul>
          </DataState>
          <Pagination meta={movsQ.meta} onPage={movsQ.setPage} />
        </>
      )}

      {aba === "epis" && (
        <DataState
          loading={episQ.lista.isLoading}
          error={episQ.lista.error}
          empty={epis.length === 0}
          emptyTitle="Nenhuma entrega de EPI registrada"
        >
          <ul className="grid gap-3">
            {epis.map((e) => (
              <li key={e.id}>
                <Card className="flex flex-wrap items-center justify-between gap-2 p-4">
                  <div>
                    {e.pessoa_nome && (
                      <div className="text-xs font-medium text-primary">
                        {e.pessoa_nome} — {e.item_descricao}
                      </div>
                    )}
                    <div className="font-medium">
                      CA {e.ca_numero} · Qtd {e.quantidade}
                      {e.tamanho ? ` · Tam. ${e.tamanho}` : ""}
                    </div>
                    <div className="text-xs text-muted-foreground">Data: {e.data_entrega}</div>
                  </div>
                  <Badge tone="success">Entregue</Badge>
                </Card>
              </li>
            ))}
          </ul>
        </DataState>
      )}

      <Dialog
        open={dialog === "item"}
        onClose={() => {
          setDialog(null);
          setEditando(null);
        }}
        title={editando ? "Editar item" : "Novo item"}
      >
        <form key={editando?.id ?? "novo"} onSubmit={submitItem} className="flex flex-col gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Input
              id="it-cod"
              name="codigo"
              label="Código *"
              required
              defaultValue={editando?.codigo}
            />
            <Input
              id="it-un"
              name="unidade_medida"
              label="Unidade"
              defaultValue={editando?.unidade_medida ?? "UN"}
            />
          </div>
          <Input
            id="it-desc"
            name="descricao"
            label="Descrição *"
            required
            defaultValue={editando?.descricao}
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Select
              id="it-cat"
              name="categoria"
              label="Categoria"
              defaultValue={editando?.categoria}
              options={[
                { value: "consumo", label: "Consumo" },
                { value: "peca_oficina", label: "Peça de oficina" },
                { value: "epi", label: "EPI" },
                { value: "combustivel", label: "Combustível" },
                { value: "outro", label: "Outro" },
              ]}
            />
            <Input
              id="it-min"
              name="estoque_minimo"
              label="Estoque mínimo"
              type="number"
              step="0.01"
              defaultValue={String(editando?.estoque_minimo ?? 0)}
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <Input
              id="it-ca"
              name="ca_numero"
              label="CA (se EPI)"
              defaultValue={editando?.ca_numero}
            />
            <Input
              id="it-caval"
              name="ca_validade"
              label="Validade CA"
              type="date"
              defaultValue={editando?.ca_validade}
            />
            <Input
              id="it-vida"
              name="vida_util_dias"
              label="Vida útil (dias)"
              type="number"
              defaultValue={String(editando?.vida_util_dias ?? 0)}
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <Input
              id="it-barras"
              name="codigo_barras"
              label="Código de barras (GTIN)"
              inputMode="numeric"
              defaultValue={editando?.codigo_barras}
            />
            <Input
              id="it-ncm"
              name="ncm"
              label="NCM"
              placeholder="0000.00.00"
              defaultValue={editando?.ncm}
            />
            <Input id="it-grupo" name="grupo" label="Grupo" defaultValue={editando?.grupo} />
          </div>
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog
        open={dialog === "mov"}
        onClose={() => setDialog(null)}
        title="Registrar movimentação"
      >
        <form onSubmit={submitMov} className="flex flex-col gap-3">
          <BuscaSelect<Item>
            id="mv-item"
            name="item_id"
            label="Item *"
            path="v1/almoxarifado/itens"
            params={{ ativo: true }}
            rotulo={(i) => `${i.codigo} — ${i.descricao} (saldo ${i.saldo_atual})`}
            required
          />
          <div className="grid gap-3 sm:grid-cols-3">
            <Select
              id="mv-tipo"
              name="tipo"
              label="Tipo *"
              options={[
                { value: "entrada", label: "Entrada" },
                { value: "saida", label: "Saída" },
                { value: "baixa_oficina", label: "Baixa oficina" },
                { value: "ajuste_entrada", label: "Ajuste (+)" },
                { value: "ajuste_saida", label: "Ajuste (-)" },
              ]}
            />
            <Input
              id="mv-qtd"
              name="quantidade"
              label="Quantidade *"
              type="number"
              step="0.001"
              required
            />
            <Input
              id="mv-val"
              name="valor_unitario"
              label="Valor unit."
              type="number"
              step="0.01"
              defaultValue="0"
            />
          </div>
          <Input id="mv-doc" name="documento_ref" label="Documento / NF" />
          <Input id="mv-nfe" name="chave_nfe" label="Chave NF-e (44 dígitos)" />
          <div className="flex justify-end">
            <Button type="submit" disabled={pending}>
              Salvar
            </Button>
          </div>
        </form>
      </Dialog>

      <Dialog open={dialog === "epi"} onClose={() => setDialog(null)} title="Entregar EPI">
        <form onSubmit={submitEPI} className="flex flex-col gap-3">
          <BuscaSelect<Item>
            id="ep-item"
            name="item_id"
            label="EPI *"
            path="v1/almoxarifado/itens"
            params={{ ativo: true }}
            rotulo={(i) => `${i.codigo} — ${i.descricao} (saldo ${i.saldo_atual})`}
            required
          />
          <BuscaSelect<Pessoa>
            id="ep-pes"
            name="pessoa_id"
            label="Pessoa *"
            path="v1/pessoas"
            rotulo={(p) => `${p.nome} (${p.documento})`}
            required
          />
          <div className="grid gap-3 sm:grid-cols-3">
            <Input
              id="ep-qtd"
              name="quantidade"
              label="Quantidade"
              type="number"
              defaultValue="1"
            />
            <Input id="ep-data" name="data_entrega" label="Data *" type="date" required />
            <Input id="ep-tam" name="tamanho" label="Tamanho" />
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
