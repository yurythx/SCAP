import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { identityRoutes, mockBackend, renderApp } from "@/test/backend";

import ImportadorPage from "./page";

describe("ImportadorPage", () => {
  it("renderiza lotes, quarentena e ação Novo lote", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["parametros:manage"] }),
      "GET v1/importador/lotes": {
        data: [
          {
            id: "11111111-1111-1111-1111-111111111111",
            origem: "planilha",
            entidade_destino: "pessoas",
            status: "validado",
            total_linhas: 2,
            total_validas: 1,
            total_quarentena: 1,
            total_efetivadas: 0,
            created_at: "2026-12-10T00:00:00Z",
          },
        ],
      },
    });
    renderApp(<ImportadorPage />);
    expect(await screen.findByText("Importador de Migração")).toBeInTheDocument();
    expect(await screen.findByText(/pessoas ← planilha/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Ver quarentena \(1\)/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Efetivar lote/ })).toBeInTheDocument();
  });
});
