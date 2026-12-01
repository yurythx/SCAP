import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { fail, identityRoutes, mockBackend, renderApp } from "@/test/backend";

import { ChefiasPanel, diaBR, hojeISO, situacao } from "./ChefiasPanel";

const PESSOA = "11111111-2222-3333-4444-555555555555";
const base = { user_id: PESSOA, ato: "", created_by: "admin", ordem: 1 };
const LISTA = [
  { ...base, id: "c3", nome: "Carla", papel: "substituto", ordem: 2, inicio: "2999-01-01" },
  { ...base, id: "c2", nome: "Bruno", papel: "titular", inicio: "2021-01-01", ato: "Portaria 7" },
  { ...base, id: "c1", nome: "Ana", papel: "titular", inicio: "2020-01-01", fim: "2020-12-31" },
];

describe("ChefiasPanel (ADR 090)", () => {
  it("datas e situação sem passar por fuso", () => {
    expect(hojeISO(new Date(2026, 0, 5))).toBe("2026-01-05");
    expect(diaBR("2026-01-05")).toBe("05/01/2026");
    expect(diaBR(undefined)).toBe("");
    expect(situacao({ inicio: "2026-02-01" }, "2026-01-05")).toBe("agendada");
    expect(situacao({ inicio: "2025-01-01", fim: "2025-12-31" }, "2026-01-05")).toBe("encerrada");
    expect(situacao({ inicio: "2025-01-01", fim: "2026-01-05" }, "2026-01-05")).toBe("vigente");
  });

  it("lista o histórico, encerra, exclui a agendada e designa", async () => {
    const api = mockBackend({
      ...identityRoutes(),
      "GET v1/iam/chefias": { data: LISTA },
      "POST v1/iam/chefias/c2/encerrar": { data: {} },
      "DELETE v1/iam/chefias/c3": { data: null },
      "POST v1/iam/chefias": { data: {} },
    });
    renderApp(<ChefiasPanel posicao={{ unidade_id: "u1" }} />);

    expect(await screen.findByText(/Bruno/)).toBeInTheDocument();
    expect(screen.getByText("Desde 01/01/2021 · Portaria 7")).toBeInTheDocument();
    expect(screen.getByText("01/01/2020 a 31/12/2020")).toBeInTheDocument();
    expect(screen.getByText("Vigente")).toBeInTheDocument();
    expect(screen.getByText("Agendada")).toBeInTheDocument();
    expect(screen.getByText("Encerrada")).toBeInTheDocument();
    expect(screen.getByText(/Substituto 2/)).toBeInTheDocument();
    expect(api.to("GET v1/iam/chefias")[0]?.query.get("unidade_id")).toBe("u1");
    // A encerrada não se encerra de novo; só a agendada se exclui.
    expect(screen.getAllByRole("button", { name: "Encerrar" })).toHaveLength(2);
    expect(screen.queryByRole("button", { name: "Excluir designação de Bruno" })).toBeNull();

    // Encerrar a vigente.
    await userEvent.click(screen.getAllByRole("button", { name: "Encerrar" })[1]!);
    const fim = screen.getByLabelText("Último dia de Bruno");
    await userEvent.clear(fim);
    await userEvent.type(fim, "2026-06-30");
    await userEvent.click(screen.getByRole("button", { name: "Confirmar" }));
    await waitFor(() =>
      expect(api.to("POST v1/iam/chefias/c2/encerrar")[0]?.body).toEqual({ fim: "2026-06-30" }),
    );

    // A agendada começa no futuro: o fim proposto é o início dela.
    await userEvent.click(screen.getAllByRole("button", { name: "Encerrar" })[0]!);
    expect(screen.getByLabelText("Último dia de Carla")).toHaveValue("2999-01-01");

    // Excluir a agendada.
    await userEvent.click(screen.getByRole("button", { name: "Excluir designação de Carla" }));
    const confirmar = await screen.findByRole("dialog", {
      name: "Excluir a designação de Carla?",
    });
    await userEvent.click(within(confirmar).getByRole("button", { name: "Excluir" }));
    await waitFor(() => expect(api.to("DELETE v1/iam/chefias/c3")).toHaveLength(1));

    // Designar um substituto (sem o Diretório: pelo id da conta).
    const designar = screen.getByRole("button", { name: "Designar" });
    expect(designar).toBeDisabled();
    await userEvent.type(screen.getByLabelText("Pessoa *"), PESSOA);
    await userEvent.click(screen.getByRole("button", { name: "Adicionar" }));
    await userEvent.selectOptions(screen.getByLabelText("Papel"), "substituto");
    const ordem = screen.getByLabelText("Ordem na substituição");
    await userEvent.clear(ordem);
    await userEvent.type(ordem, "3");
    const inicio = screen.getByLabelText("Início *");
    await userEvent.clear(inicio);
    await userEvent.type(inicio, "2026-02-01");
    await userEvent.type(screen.getByLabelText("Ato de designação"), " Portaria 9 ");
    await userEvent.click(designar);
    await waitFor(() =>
      expect(api.to("POST v1/iam/chefias")[0]?.body).toEqual({
        unidade_id: "u1",
        user_id: PESSOA,
        papel: "substituto",
        ordem: 3,
        inicio: "2026-02-01",
        ato: "Portaria 9",
      }),
    );
    await waitFor(() => expect(screen.getByRole("button", { name: "Designar" })).toBeDisabled());
  });

  it("titular com fim; recusa da API vira aviso; vazio", async () => {
    const api = mockBackend({
      ...identityRoutes(),
      "GET v1/iam/chefias": { data: [] },
      "POST v1/iam/chefias": fail(409, "a vigência cruza a de outra designação"),
    });
    renderApp(<ChefiasPanel posicao={{ departamento_id: "d1" }} />);
    expect(await screen.findByText("Nenhuma chefia designada")).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Pessoa *"), PESSOA);
    await userEvent.click(screen.getByRole("button", { name: "Adicionar" }));
    expect(screen.queryByLabelText("Ordem na substituição")).toBeNull();
    await userEvent.type(screen.getByLabelText("Fim (opcional)"), "2026-12-31");
    await userEvent.click(screen.getByRole("button", { name: "Designar" }));
    expect(await screen.findByText("a vigência cruza a de outra designação")).toBeInTheDocument();
    expect(api.to("POST v1/iam/chefias")[0]?.body).toMatchObject({
      departamento_id: "d1",
      papel: "titular",
      ordem: 1,
      fim: "2026-12-31",
      ato: "",
    });
  });
});
