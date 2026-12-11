"use client";

import { useId, useState } from "react";

import { useDebounced } from "@/components/plataforma/useBuscaPaginada";
import { Select } from "@/components/ui/Select";
import { useApiQuery, withQuery } from "@/lib/api/swr";

export interface BuscaSelectProps<T extends { id: string }> {
  /** Nome do campo no formulário (lido com FormData). */
  name: string;
  label: string;
  /** Listagem paginada que aceita `q` (ex.: "v1/frota/veiculos"). */
  path: string;
  rotulo: (item: T) => string;
  /** Filtros fixos enviados junto com a busca (ex.: { situacao: "ativo" }). */
  params?: Record<string, string | number | boolean | undefined | null>;
  id?: string;
  required?: boolean;
  placeholder?: string;
  onChange?: (id: string, item?: T) => void;
}

/**
 * Seleção com busca no servidor, para cadastros grandes (pessoas, vínculos,
 * veículos, itens): digita-se parte do nome, documento, placa ou código e o
 * select mostra até 20 resultados. O valor selecionado continua no
 * formulário mesmo que a busca mude depois.
 */
export function BuscaSelect<T extends { id: string }>({
  name,
  label,
  path,
  rotulo,
  params,
  id,
  required,
  placeholder = "Selecione...",
  onChange,
}: BuscaSelectProps<T>) {
  const autoId = useId();
  const selectId = id ?? autoId;
  const [texto, setTexto] = useState("");
  const q = useDebounced(texto.trim());
  const [escolhido, setEscolhido] = useState<T | undefined>();
  const busca = useApiQuery<T[]>(withQuery(path, { ...params, q, page_size: 20 }));
  const itens = busca.data ?? [];
  const opcoes =
    escolhido && !itens.some((i) => i.id === escolhido.id) ? [escolhido, ...itens] : itens;
  const vazio = busca.isLoading
    ? "Buscando..."
    : opcoes.length
      ? placeholder
      : q
        ? "Nada encontrado"
        : "Digite para buscar";
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={selectId} className="text-sm font-medium text-foreground">
        {label}
      </label>
      <input
        id={`${selectId}-busca`}
        type="search"
        aria-label={`Buscar ${label.replace(/\s*\*$/, "")}`}
        value={texto}
        onChange={(e) => setTexto(e.target.value)}
        placeholder="Buscar por nome, documento ou código..."
        className="h-9 rounded-lg border border-surface-border bg-surface px-3 text-sm text-foreground placeholder:text-muted focus:outline-none focus-visible:ring-2 focus-visible:ring-primary"
      />
      <Select
        id={selectId}
        name={name}
        required={required}
        value={escolhido?.id ?? ""}
        onChange={(e) => {
          const item = opcoes.find((i) => i.id === e.target.value);
          setEscolhido(item);
          onChange?.(e.target.value, item);
        }}
        placeholder={vazio}
        options={opcoes.map((i) => ({ value: i.id, label: rotulo(i) }))}
      />
    </div>
  );
}
