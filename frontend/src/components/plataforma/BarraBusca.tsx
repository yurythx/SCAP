"use client";

import { Search } from "lucide-react";
import { useId, type ReactNode } from "react";

/**
 * Campo de busca de uma listagem paginada, com espaço para filtros ao lado
 * (selects de situação, período...).
 */
export function BarraBusca({
  valor,
  onChange,
  placeholder = "Buscar...",
  rotulo = "Buscar",
  children,
}: {
  valor: string;
  onChange: (v: string) => void;
  placeholder?: string;
  rotulo?: string;
  children?: ReactNode;
}) {
  const id = useId();
  return (
    <div className="flex flex-wrap items-end gap-3">
      <div className="relative min-w-56 flex-1">
        <label htmlFor={id} className="sr-only">
          {rotulo}
        </label>
        <Search
          aria-hidden
          className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted"
        />
        <input
          id={id}
          type="search"
          value={valor}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className="h-10 w-full rounded-lg border border-surface-border bg-surface pr-3 pl-9 text-sm text-foreground placeholder:text-muted focus:outline-none focus-visible:ring-2 focus-visible:ring-primary"
        />
      </div>
      {children}
    </div>
  );
}
