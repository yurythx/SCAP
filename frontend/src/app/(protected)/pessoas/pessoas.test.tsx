import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { identityRoutes, mockBackend, renderApp } from "@/test/backend";
import { resetNavigation } from "@/test/navigation";

vi.mock("next/navigation", async () => (await import("@/test/navigation")).navigationModule);

import PessoasPage from "./page";

const PESSOAS = [
  {
    id: "p1",
    tipo: "fisica",
    documento_tipo: "cpf",
    documento: "***.456.789-**",
    nome: "Maria Silva",
    nome_social: "",
    nome_fantasia: "",
    email: "maria@org.gov.br",
    telefone: "66999990000",
    enderecos: [],
    papeis: [
      {
        papel: "servidor",
        origem: "rh",
        base_legal: "obrigação legal (art. 7º, II)",
        desde: "2026-12-01T00:00:00Z",
      },
    ],
    created_at: "2026-12-01T00:00:00Z",
    updated_at: "2026-12-01T00:00:00Z",
  },
];

describe("Cadastro único de pessoas (ADR 098)", () => {
  beforeEach(() => resetNavigation());

  it("lista pessoas com papéis e cadastra nova pessoa quando tem pessoas:manage", async () => {
    const api = mockBackend({
      ...identityRoutes({ permissions: ["pessoas:read", "pessoas:manage"] }),
      "GET v1/pessoas": { data: PESSOAS },
      "POST v1/pessoas": { data: { id: "p2" } },
    });

    renderApp(<PessoasPage />);
    expect(await screen.findByText("Maria Silva")).toBeInTheDocument();
    expect(screen.getByText(/CPF: \*\*\*\.456\.789-\*\*/)).toBeInTheDocument();
    expect(within(screen.getByRole("list")).getByText("Servidor")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: /Nova pessoa/ }));
    const dialog = await screen.findByRole("dialog", { name: "Nova pessoa" });
    await userEvent.type(within(dialog).getByLabelText("Número *"), "52998224725");
    await userEvent.type(within(dialog).getByLabelText("Nome completo *"), "João Souza");
    await userEvent.type(within(dialog).getByLabelText("E-mail"), "joao@org.gov.br");
    await userEvent.click(within(dialog).getByRole("button", { name: "Salvar" }));

    await waitFor(() => expect(api.to("POST v1/pessoas")).toHaveLength(1));
    expect(api.to("POST v1/pessoas")[0]!.body).toMatchObject({
      tipo: "fisica",
      documento_tipo: "cpf",
      documento: "52998224725",
      nome: "João Souza",
      email: "joao@org.gov.br",
    });
  });

  it("oculta botões de escrita quando tem apenas pessoas:read", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["pessoas:read"] }),
      "GET v1/pessoas": { data: PESSOAS },
    });

    renderApp(<PessoasPage />);
    expect(await screen.findByText("Maria Silva")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Nova pessoa/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Editar Maria Silva" })).not.toBeInTheDocument();
  });
});
