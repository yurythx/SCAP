import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { identityRoutes, mockBackend, renderApp } from "@/test/backend";
import { resetNavigation } from "@/test/navigation";

vi.mock("next/navigation", async () => (await import("@/test/navigation")).navigationModule);

import AlmoxarifadoPage from "./almoxarifado/page";
import ComprasPage from "./compras/page";
import FinanceiroPage from "./financeiro/page";
import FolhaPage from "./folha/page";
import FrequenciaPage from "./frequencia/page";
import FrotaPage from "./frota/page";
import OficinaPage from "./oficina/page";
import PatrimonioPage from "./patrimonio/page";
import SESMTPage from "./sesmt/page";

describe("Telas operacionais (Fases 1 e 4)", () => {
  beforeEach(() => resetNavigation());

  it("renderiza Frequência com permissões de leitura/gestão", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["frequencia:read", "frequencia:manage"] }),
      "GET v1/frequencia/marcacoes": { data: [] },
      "GET v1/frequencia/abonos": { data: [] },
      "GET v1/frequencia/espelhos": { data: [] },
      "GET v1/rh/vinculos": { data: [] },
    });
    renderApp(<FrequenciaPage />);
    expect(await screen.findByText("Frequência e Ponto")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Nova marcação/ })).toBeInTheDocument();
  });

  it("renderiza SESMT e oculta ações de escrita sem sesmt:manage", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["sesmt:read"] }),
      "GET v1/sesmt/asos": { data: [] },
      "GET v1/sesmt/cats": { data: [] },
      "GET v1/sesmt/riscos": { data: [] },
      "GET v1/sesmt/epis-entregas": { data: [] },
      "GET v1/rh/vinculos": { data: [] },
    });
    renderApp(<SESMTPage />);
    expect(await screen.findByText("SESMT")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Novo ASO/ })).not.toBeInTheDocument();
  });

  it("renderiza Almoxarifado com botão de entregar EPI quando tem almoxarifado:manage", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["almoxarifado:read", "almoxarifado:manage"] }),
      "GET v1/almoxarifado/itens": { data: [] },
      "GET v1/almoxarifado/movimentacoes": { data: [] },
      "GET v1/almoxarifado/epis-entregas": { data: [] },
      "GET v1/pessoas": { data: [] },
    });
    renderApp(<AlmoxarifadoPage />);
    expect(await screen.findByText("Almoxarifado e EPIs")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Entregar EPI/ })).toBeInTheDocument();
  });

  it("edita item do almoxarifado com código de barras, NCM e grupo", async () => {
    const api = mockBackend({
      ...identityRoutes({ permissions: ["almoxarifado:read", "almoxarifado:manage"] }),
      "GET v1/almoxarifado/itens": {
        data: [
          {
            id: "i1",
            codigo: "101",
            descricao: "Filtro",
            unidade_medida: "UN",
            categoria: "peca_oficina",
            estoque_minimo: 2,
            saldo_atual: 5,
            custo_medio: 10,
            eh_epi: false,
            ncm: "84212300",
            grupo: "Peças",
            ativo: true,
          },
        ],
      },
      "GET v1/almoxarifado/movimentacoes": { data: [] },
      "GET v1/almoxarifado/epis-entregas": { data: [] },
      "GET v1/pessoas": { data: [] },
      "PUT v1/almoxarifado/itens/i1": { data: {} },
    });
    renderApp(<AlmoxarifadoPage />);
    expect(await screen.findByText(/NCM 84212300/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Editar 101" }));
    const dialog = await screen.findByRole("dialog", { name: "Editar item" });
    expect(within(dialog).getByLabelText("Descrição *")).toHaveValue("Filtro");
    await userEvent.type(within(dialog).getByLabelText("Código de barras (GTIN)"), "7891234567895");
    await userEvent.click(within(dialog).getByRole("button", { name: "Salvar" }));
    await waitFor(() => expect(api.to("PUT v1/almoxarifado/itens/i1")).toHaveLength(1));
    expect(api.to("PUT v1/almoxarifado/itens/i1")[0]!.body).toMatchObject({
      codigo: "101",
      categoria: "peca_oficina",
      codigo_barras: "7891234567895",
      ncm: "84212300",
      grupo: "Peças",
      ativo: true,
    });
  });

  it("renderiza Patrimônio com ação Tombar bem", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["patrimonio:read", "patrimonio:manage"] }),
      "GET v1/patrimonio/bens": { data: [] },
      "GET v1/patrimonio/movimentacoes": { data: [] },
      "GET v1/iam/org-tree": { data: [] },
    });
    renderApp(<PatrimonioPage />);
    expect(await screen.findByText("Patrimônio")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Tombar bem/ })).toBeInTheDocument();
  });

  it("renderiza Frota com ação Novo veículo", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["frota:read", "frota:manage"] }),
      "GET v1/frota/veiculos": { data: [] },
      "GET v1/frota/motoristas": { data: [] },
      "GET v1/frota/abastecimentos": { data: [] },
      "GET v1/iam/org-tree": { data: [] },
      "GET v1/pessoas": { data: [] },
    });
    renderApp(<FrotaPage />);
    expect(await screen.findByText("Frota e Maquinário")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Novo veículo/ })).toBeInTheDocument();
  });

  it("renderiza Oficina com ação Abrir OS", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["oficina:read", "oficina:manage"] }),
      "GET v1/oficina/os": { data: [] },
      "GET v1/oficina/pneus": { data: [] },
      "GET v1/frota/veiculos": { data: [] },
      "GET v1/almoxarifado/itens": { data: [] },
    });
    renderApp(<OficinaPage />);
    expect(await screen.findByText("Oficina Mecânica")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Abrir OS/ })).toBeInTheDocument();
  });

  it("renderiza Compras com ação Nova requisição", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["compras:read", "compras:manage", "compras:aprovar"] }),
      "GET v1/compras/requisicoes": { data: [] },
      "GET v1/compras/cotacoes": { data: [] },
      "GET v1/compras/ordens": { data: [] },
      "GET v1/compras/medicoes": { data: [] },
      "GET v1/iam/org-tree": { data: [] },
      "GET v1/pessoas": { data: [] },
    });
    renderApp(<ComprasPage />);
    expect(await screen.findByText("Compras e Licitações")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Nova requisição/ })).toBeInTheDocument();
  });

  it("renderiza Financeiro com ação Novo título", async () => {
    mockBackend({
      ...identityRoutes({
        permissions: ["financeiro:read", "financeiro:manage", "financeiro:pagar"],
      }),
      "GET v1/financeiro/titulos": { data: [] },
      "GET v1/financeiro/contas": { data: [] },
      "GET v1/financeiro/plano-contas": { data: [] },
      "GET v1/financeiro/lancamentos": { data: [] },
      "GET v1/iam/org-tree": { data: [] },
      "GET v1/pessoas": { data: [] },
    });
    renderApp(<FinanceiroPage />);
    expect(await screen.findByText("Financeiro e Contabilidade")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Novo título/ })).toBeInTheDocument();
  });

  it("renderiza Folha de Pagamento com ação Nova competência", async () => {
    mockBackend({
      ...identityRoutes({ permissions: ["folha:read", "folha:manage", "folha:fechar"] }),
      "GET v1/folha/competencias": { data: [] },
      "GET v1/folha/rubricas": { data: [] },
      "GET v1/iam/org-tree": { data: [] },
      "GET v1/rh/vinculos": { data: [] },
    });
    renderApp(<FolhaPage />);
    expect(await screen.findByText("Folha de Pagamento e eSocial")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Nova competência/ })).toBeInTheDocument();
  });

  it("identifica a 1ª parcela e a parcela final do 13º na lista de competências", async () => {
    const comp = (id: string, mes: number) => ({
      id,
      entidade_id: "e1",
      ano: 2026,
      mes,
      tipo: "decimo_terceiro",
      status: "aberta",
      total_bruto: 0,
      total_descontos: 0,
      total_liquido: 0,
      total_fgts: 0,
    });
    mockBackend({
      ...identityRoutes({ permissions: ["folha:read"] }),
      "GET v1/folha/competencias": { data: [comp("c1", 11), comp("c2", 13)] },
      "GET v1/folha/rubricas": { data: [] },
      "GET v1/iam/org-tree": { data: [] },
      "GET v1/rh/vinculos": { data: [] },
    });
    renderApp(<FolhaPage />);
    expect(await screen.findByText(/11\/2026 — 13º — 1ª parcela/)).toBeInTheDocument();
    expect(screen.getByText(/13\/2026 — 13º — parcela final/)).toBeInTheDocument();
  });
});
