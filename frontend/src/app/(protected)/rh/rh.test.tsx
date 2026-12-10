import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { identityRoutes, mockBackend, renderApp } from "@/test/backend";
import { resetNavigation } from "@/test/navigation";

vi.mock("next/navigation", async () => (await import("@/test/navigation")).navigationModule);

import RHPage from "./page";

const CARGOS = [
  {
    id: "c1",
    codigo: "AUX-01",
    nome: "Auxiliar Operacional",
    cbo: "992225",
    salario_base: 2100.5,
    ativo: true,
  },
];

const VINCULOS = [
  {
    id: "v1",
    pessoa_id: "p1",
    entidade_id: "e1",
    cargo_id: "c1",
    matricula: "M001",
    regime_trabalho: "clt",
    regime_previdencia: "rgps",
    carga_horaria_semanal: 44,
    salario_mensal: 2100.5,
    data_admissao: "2026-01-10",
    situacao: "ativo",
  },
];

const AFASTAMENTOS = [
  {
    id: "a1",
    vinculo_id: "v1",
    tipo: "ferias",
    inicio: "2026-07-01",
    fim: "2026-07-30",
    status: "solicitado",
    observacao: "Férias regulares",
  },
];

describe("Gestão de Pessoas — RH (Fase 1)", () => {
  beforeEach(() => resetNavigation());

  it("lista cargos, cadastra novo cargo e aprova afastamento quando tem rh:manage", async () => {
    const api = mockBackend({
      ...identityRoutes({ permissions: ["rh:read", "rh:manage"] }),
      "GET v1/rh/cargos": { data: CARGOS },
      "GET v1/rh/vinculos": { data: VINCULOS },
      "GET v1/rh/afastamentos": { data: AFASTAMENTOS },
      "GET v1/pessoas": { data: [] },
      "GET v1/iam/org-tree": { data: [] },
      "POST v1/rh/cargos": { data: { id: "c2" } },
      "POST v1/rh/afastamentos/a1/decidir": { data: { ...AFASTAMENTOS[0], status: "aprovado" } },
    });

    renderApp(<RHPage />);
    const list = await screen.findByRole("list");
    expect(within(list).getByText(/AUX-01 — Auxiliar Operacional/)).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: /Novo cargo/ }));
    const dialog = await screen.findByRole("dialog", { name: "Novo cargo" });
    await userEvent.type(within(dialog).getByLabelText("Código *"), "MOT-01");
    await userEvent.type(within(dialog).getByLabelText("CBO"), "782510");
    await userEvent.type(within(dialog).getByLabelText("Nome do cargo *"), "Motorista");
    await userEvent.click(within(dialog).getByRole("button", { name: "Salvar" }));

    await waitFor(() => expect(api.to("POST v1/rh/cargos")).toHaveLength(1));
    expect(api.to("POST v1/rh/cargos")[0]!.body).toMatchObject({
      codigo: "MOT-01",
      cbo: "782510",
      nome: "Motorista",
    });

    await userEvent.click(screen.getByRole("tab", { name: /Afastamentos/ }));
    expect(await screen.findByText(/Férias · 2026-07-01 a 2026-07-30/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Aprovar afastamento a1" }));
    await waitFor(() => expect(api.to("POST v1/rh/afastamentos/a1/decidir")).toHaveLength(1));
  });

  it("oculta ações de escrita quando tem apenas rh:read", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["rh:read"] }),
      "GET v1/rh/cargos": { data: CARGOS },
      "GET v1/rh/vinculos": { data: VINCULOS },
      "GET v1/rh/afastamentos": { data: AFASTAMENTOS },
      "GET v1/pessoas": { data: [] },
      "GET v1/iam/org-tree": { data: [] },
    });

    renderApp(<RHPage />);
    const list = await screen.findByRole("list");
    expect(within(list).getByText(/AUX-01 — Auxiliar Operacional/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Novo cargo/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Novo vínculo/ })).not.toBeInTheDocument();
  });
});
