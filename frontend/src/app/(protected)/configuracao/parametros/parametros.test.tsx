import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { fail, identityRoutes, mockBackend, renderApp } from "@/test/backend";
import { resetNavigation } from "@/test/navigation";

vi.mock("next/navigation", async () => (await import("@/test/navigation")).navigationModule);

import type { Parametro } from "@/lib/plataforma/types";

import ParametrosPage, { agrupar } from "./page";

const faltas: Parametro = {
  chave: "protocolos.faltas_para_bloquear",
  modulo: "protocolos",
  nome: "Faltas que bloqueiam o agendamento",
  descricao: "Quantas faltas travam novos agendamentos.",
  unidade: "faltas",
  padrao: 2,
  minimo: 1,
  maximo: 10,
  valor: 2,
  alterado: false,
};
const dias: Parametro = {
  ...faltas,
  chave: "protocolos.dias_de_bloqueio",
  nome: "Dias de bloqueio do agendamento",
  unidade: "dias",
  padrao: 30,
  maximo: 365,
  valor: 15,
  alterado: true,
};

const rotas = (extra: Record<string, unknown> = {}) => ({
  ...identityRoutes({ permissions: ["parametros:manage"] }),
  "GET v1/parametros": { data: [faltas, dias] },
  ...extra,
});

beforeEach(() => resetNavigation({}, "/configuracao/parametros"));

describe("agrupar", () => {
  it("um grupo por módulo, em ordem", () => {
    const outro = { ...faltas, chave: "atendimento.x", modulo: "atendimento" };
    expect(agrupar([faltas, outro, dias]).map(([m, l]) => [m, l.length])).toEqual([
      ["atendimento", 1],
      ["protocolos", 2],
    ]);
  });
});

describe("Configurações — parâmetros", () => {
  it("salva um valor e restaura o padrão de outro", async () => {
    const user = userEvent.setup();
    const api = mockBackend(
      rotas({
        "PUT v1/parametros/protocolos.faltas_para_bloquear": { data: { ...faltas, valor: 3 } },
        "PUT v1/parametros/protocolos.dias_de_bloqueio": { data: { ...dias, valor: 30 } },
      }),
    );
    renderApp(<ParametrosPage />);

    expect(await screen.findByText("Protocolo e agendamento")).toBeInTheDocument();
    const formFaltas = screen.getByRole("form", { name: faltas.nome });
    expect(within(formFaltas).getByText("Padrão")).toBeInTheDocument();
    expect(
      within(formFaltas).queryByRole("button", { name: "Restaurar padrão" }),
    ).not.toBeInTheDocument();
    const campo = within(formFaltas).getByLabelText("Valor (faltas)");
    await user.clear(campo);
    await user.type(campo, "3");
    await user.click(within(formFaltas).getByRole("button", { name: "Salvar" }));
    await waitFor(() =>
      expect(api.to("PUT v1/parametros/protocolos.faltas_para_bloquear")).toHaveLength(1),
    );
    expect(api.to("PUT v1/parametros/protocolos.faltas_para_bloquear")[0]!.body).toEqual({
      valor: 3,
    });

    const formDias = screen.getByRole("form", { name: dias.nome });
    expect(within(formDias).getByText("Definido pelo órgão")).toBeInTheDocument();
    await user.click(within(formDias).getByRole("button", { name: "Restaurar padrão" }));
    await waitFor(() =>
      expect(api.to("PUT v1/parametros/protocolos.dias_de_bloqueio")[0]!.body).toEqual({
        valor: null,
      }),
    );
  });

  it("mostra a recusa e a lista vazia", async () => {
    const user = userEvent.setup();
    mockBackend(
      rotas({
        "PUT v1/parametros/protocolos.faltas_para_bloquear": fail(422, "vai de 1 a 10"),
      }),
    );
    renderApp(<ParametrosPage />);
    const form = await screen.findByRole("form", { name: faltas.nome });
    await user.click(within(form).getByRole("button", { name: "Salvar" }));
    expect(await screen.findByText(/vai de 1 a 10/)).toBeInTheDocument();
  });

  it("sem parâmetros, avisa", async () => {
    mockBackend(rotas({ "GET v1/parametros": { data: [] } }));
    renderApp(<ParametrosPage />);
    expect(await screen.findByText("Nenhum parâmetro")).toBeInTheDocument();
  });
});
