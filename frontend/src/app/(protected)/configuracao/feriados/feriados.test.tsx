import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { fail, identityRoutes, mockBackend, renderApp } from "@/test/backend";
import { resetNavigation } from "@/test/navigation";

vi.mock("next/navigation", async () => (await import("@/test/navigation")).navigationModule);

import type { FeriadoDoAno } from "@/lib/plataforma/types";

import FeriadosPage, { diaDaSemana } from "./page";

const ano = new Date().getFullYear();

const lista: FeriadoDoAno[] = [
  { data: `${ano}-04-21`, nome: "Tiradentes", tipo: "nacional", origem: "nacional" },
  {
    id: "f1",
    data: `${ano}-04-08`,
    nome: "Aniversário da cidade",
    tipo: "municipal",
    origem: "orgao",
  },
  {
    id: "f2",
    data: `${ano}-06-10`,
    nome: "Padroeiro da secretaria",
    tipo: "ponto_facultativo",
    origem: "unidade",
    unidade_id: "u1",
    unidade_nome: "Secretaria de Saúde",
  },
];

const arvore = [
  {
    id: "e1",
    nome: "Prefeitura",
    sigla: "PM",
    unidades: [{ id: "u1", nome: "Secretaria de Saúde", sigla: "SMS", departamentos: [] }],
  },
];

const rotas = (permissions: string[], extra: Record<string, unknown> = {}) => ({
  ...identityRoutes({ permissions }),
  "GET v1/feriados": { data: lista },
  "GET v1/iam/org-tree": { data: arvore },
  ...extra,
});

beforeEach(() => resetNavigation({}, "/configuracao/feriados"));

describe("diaDaSemana", () => {
  it("dia da semana e data curta", () => {
    expect(diaDaSemana("2026-04-21")).toBe("ter, 21/04");
  });
});

describe("Configurações — feriados", () => {
  it("lista o ano, cadastra para uma unidade e exclui um cadastrado", async () => {
    const user = userEvent.setup();
    const api = mockBackend(
      rotas(["*"], {
        "POST v1/feriados": { data: { ...lista[1], id: "f3" } },
        "DELETE v1/feriados/f1": { data: null },
      }),
    );
    renderApp(<FeriadosPage />);

    expect(await screen.findByText(/Tiradentes/)).toBeInTheDocument();
    const doAno = within(screen.getByRole("list"));
    expect(doAno.getByText("Calculado")).toBeInTheDocument();
    expect(doAno.getByText("Todo o órgão")).toBeInTheDocument();
    expect(doAno.getByText("Secretaria de Saúde")).toBeInTheDocument();
    // O nacional não se exclui; os cadastrados sim.
    expect(screen.queryByRole("button", { name: "Excluir Tiradentes" })).not.toBeInTheDocument();

    const form = screen.getByRole("form", { name: "Cadastrar feriado" });
    await user.type(within(form).getByLabelText("Data *"), `${ano}-03-19`);
    await user.type(within(form).getByLabelText("Nome *"), "São José");
    await user.selectOptions(within(form).getByLabelText("Tipo"), "estadual");
    await waitFor(() => expect(within(form).getByLabelText("Vale para")).toHaveTextContent("SMS"));
    await user.selectOptions(within(form).getByLabelText("Vale para"), "u1");
    await user.click(within(form).getByRole("button", { name: "Cadastrar" }));
    await waitFor(() => expect(api.to("POST v1/feriados")).toHaveLength(1));
    expect(api.to("POST v1/feriados")[0]!.body).toEqual({
      data: `${ano}-03-19`,
      nome: "São José",
      tipo: "estadual",
      unidade_id: "u1",
    });

    await user.click(screen.getByRole("button", { name: "Excluir Aniversário da cidade" }));
    await waitFor(() => expect(api.to("DELETE v1/feriados/f1")).toHaveLength(1));

    await user.selectOptions(screen.getByLabelText("Ano"), String(ano + 1));
    await waitFor(() =>
      expect(api.to("GET v1/feriados").some((r) => r.query.get("ano") === String(ano + 1))).toBe(
        true,
      ),
    );
  });

  it("sem feriados:manage só consulta; a recusa aparece", async () => {
    mockBackend(rotas([]));
    renderApp(<FeriadosPage />);
    expect(await screen.findByText(/Tiradentes/)).toBeInTheDocument();
    expect(screen.queryByRole("form", { name: "Cadastrar feriado" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Excluir/ })).not.toBeInTheDocument();
  });

  it("cadastro recusado e ano vazio", async () => {
    const user = userEvent.setup();
    mockBackend(
      rotas(["*"], {
        "GET v1/feriados": { data: [] },
        "POST v1/feriados": fail(409, "já há feriado nesta data para o mesmo alcance"),
      }),
    );
    renderApp(<FeriadosPage />);
    expect(await screen.findByText("Nenhum feriado neste ano")).toBeInTheDocument();
    const form = screen.getByRole("form", { name: "Cadastrar feriado" });
    await user.type(within(form).getByLabelText("Data *"), `${ano}-03-19`);
    await user.type(within(form).getByLabelText("Nome *"), "São José");
    await user.click(within(form).getByRole("button", { name: "Cadastrar" }));
    expect(await screen.findByText(/já há feriado nesta data/)).toBeInTheDocument();
  });
});
