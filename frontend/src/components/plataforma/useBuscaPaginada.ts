"use client";

import { useEffect, useState } from "react";

import { useApiPage, withQuery } from "@/lib/api/swr";

type Filtros = Record<string, string | number | boolean | undefined | null>;

/** Valor que só muda depois de `ms` sem alterações (digitação na busca). */
export function useDebounced<T>(valor: T, ms = 300): T {
  const [atual, setAtual] = useState(valor);
  useEffect(() => {
    const t = setTimeout(() => setAtual(valor), ms);
    return () => clearTimeout(t);
  }, [valor, ms]);
  return atual;
}

/**
 * Lista paginada no servidor com busca livre (`q`) e filtros: a busca e os
 * filtros vão na query, e mudar qualquer um deles volta para a página 1.
 * `path` nulo não busca (ex.: sem permissão).
 */
export function useBuscaPaginada<T>(path: string | null, filtros: Filtros = {}, pageSize = 20) {
  const [texto, setTexto] = useState("");
  const q = useDebounced(texto.trim());
  const chave = JSON.stringify([q, filtros]);
  const [pagina, setPagina] = useState({ chave, page: 1 });
  const page = pagina.chave === chave ? pagina.page : 1;
  const lista = useApiPage<T>(
    path ? withQuery(path, { ...filtros, q, page, page_size: pageSize }) : null,
  );
  return {
    lista,
    itens: lista.data?.items ?? [],
    meta: lista.data?.meta,
    total: lista.data?.meta?.total_items ?? lista.data?.items.length ?? 0,
    texto,
    setTexto,
    page,
    setPage: (p: number) => setPagina({ chave, page: p }),
  };
}
