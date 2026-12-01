import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { fail, identityRoutes, mockBackend, renderApp } from "@/test/backend";
import { resetNavigation } from "@/test/navigation";

vi.mock("next/navigation", async () => (await import("@/test/navigation")).navigationModule);

import type { SerieNumeracao } from "@/lib/plataforma/types";

import NumeracaoPage, { previa } from "./page";

const processos: SerieNumeracao = {
  serie: "tramite.processo",
  nome: "Processos (Trâmite)",
  escopo: "orgao",
  formato: "{seq:6}/{ano}",
  anual: true,
  sem_unidade: false,
  configurada: false,
};

const rotas = (extra: Record<string, unknown> = {}) => ({
  ...identityRoutes({ permissions: ["numeracao:manage"] }),
  "GET v1/numeracao/series": { data: [processos] },
  ...extra,
});

beforeEach(() => resetNavigation({}, "/configuracao/numeracao"));

describe("previa", () => {
  it("monta o número com siglas de exemplo", () => {
    expect(previa("{seq:6}/{ano}", 2026)).toBe("000042/2026");
    expect(previa("{entidade}-{unidade}-{seq}/{x}", 2026)).toBe("FMS-SEC-42/{x}");
  });
});

describe("Configurações — numeração", () => {
  it("passa a contar por entidade, com a sigla no formato", async () => {
    const user = userEvent.setup();
    const api = mockBackend(
      rotas({
        "PUT v1/numeracao/series/tramite.processo": {
          data: {
            ...processos,
            escopo: "entidade",
            formato: "{entidade}-{seq:6}/{ano}",
            configurada: true,
          },
        },
      }),
    );
    renderApp(<NumeracaoPage />);

    const form = await screen.findByRole("form", { name: "Processos (Trâmite)" });
    expect(screen.getByText("Padrão do módulo")).toBeInTheDocument();
    await user.selectOptions(within(form).getByLabelText("Conta para"), "entidade");
    const formato = within(form).getByLabelText("Formato");
    await user.clear(formato);
    await user.type(formato, "{{entidade}-{{seq:6}/{{ano}");
    expect(within(form).getByText(/^FMS-000042\/\d{4}$/)).toBeInTheDocument();
    await user.click(within(form).getByRole("switch", { name: "Recomeçar a contagem a cada ano" }));
    await user.click(within(form).getByRole("button", { name: "Salvar" }));
    await waitFor(() => expect(api.to("PUT v1/numeracao/series/tramite.processo")).toHaveLength(1));
    expect(api.to("PUT v1/numeracao/series/tramite.processo")[0]!.body).toEqual({
      escopo: "entidade",
      formato: "{entidade}-{seq:6}/{ano}",
      anual: false,
    });
  });

  it("mostra a recusa do formato e a série sem unidade presa ao órgão", async () => {
    const user = userEvent.setup();
    mockBackend(
      rotas({
        "GET v1/numeracao/series": {
          data: [
            { ...processos, configurada: true },
            { ...processos, serie: "contato.mensagem", nome: "Contato", sem_unidade: true },
          ],
        },
        "PUT v1/numeracao/series/tramite.processo": fail(422, "o formato precisa do {seq}"),
      }),
    );
    renderApp(<NumeracaoPage />);

    const form = await screen.findByRole("form", { name: "Processos (Trâmite)" });
    expect(screen.getByText("Configurada")).toBeInTheDocument();
    expect(
      within(screen.getByRole("form", { name: "Contato" })).getByLabelText("Conta para"),
    ).toBeDisabled();
    await user.click(within(form).getByRole("button", { name: "Salvar" }));
    expect(await screen.findByText(/o formato precisa do \{seq\}/)).toBeInTheDocument();
  });

  it("sem séries, avisa", async () => {
    mockBackend(rotas({ "GET v1/numeracao/series": { data: [] } }));
    renderApp(<NumeracaoPage />);
    expect(await screen.findByText("Nenhuma série de numeração")).toBeInTheDocument();
  });
});
