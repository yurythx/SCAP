import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { identityRoutes, mockBackend, renderApp } from "@/test/backend";

import RelatoriosPage from "./page";

describe("RelatoriosPage", () => {
  it("renderiza catálogo de relatórios com botões de exportação CSV e JSON", async () => {
    mockBackend({
      ...identityRoutes({ permissions: [] }),
      "GET v1/relatorios": {
        data: [
          {
            chave: "almox.posicao_estoque",
            modulo: "almoxarifado",
            titulo: "Posição de Estoque e Custo Médio",
            descricao: "Itens de almoxarifado e EPIs.",
            colunas: [{ chave: "codigo", rotulo: "Código" }],
            formatos: ["csv", "json"],
          },
        ],
      },
      "GET v1/relatorios/historico": { data: [] },
    });
    renderApp(<RelatoriosPage />);
    expect(await screen.findByText("Relatórios Gerenciais")).toBeInTheDocument();
    expect(await screen.findByText("Posição de Estoque e Custo Médio")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Exportar CSV/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Exportar JSON/ })).toBeInTheDocument();
  });
});
