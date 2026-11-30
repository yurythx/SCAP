import { describe, expect, it } from "vitest";

import { buildNav } from "./Sidebar";
import { isNavHrefActive } from "@/lib/nav/sectionTabs";
import type { ModuleStatus } from "@/lib/plataforma/types";
import { hasPermission } from "@/lib/plataforma/permissions";

function mod(key: string, extra: Partial<ModuleStatus> = {}): ModuleStatus {
  return {
    key,
    name: key,
    description: "",
    core: false,
    default_enabled: true,
    depends_on: [],
    permissions: [],
    public: false,
    icon: "box",
    route: `/${key}`,
    enabled: true,
    configured: true,
    dependents: [],
    blocked_by: [],
    ...extra,
  };
}

describe("buildNav — Ativos, Módulos, Administração e Configuração", () => {
  const baseModules = [
    mod("iam", { core: true }),
    mod("audit", { core: true }),
    mod("ativos", { name: "Ativos", route: "/ativos" }),
    mod("tramite", { name: "Trâmite", route: "/tramite" }),
    mod("protocolos", { name: "Protocolo", route: "/protocolos" }),
    mod("signum", { name: "Assinaturas", route: "/signum" }),
    mod("egress", { route: "/configuracao/egress" }),
    mod("canais", { route: "/configuracao/canais" }),
    mod("search"),
  ];

  it("servidor sem permissão de gestão vê só os módulos gerais", () => {
    const nav = buildNav(baseModules, () => false);
    expect(nav.modules.map((m) => m.href)).toEqual(["/tramite", "/protocolos", "/signum"]);
    expect(nav.ativos).toEqual([]);
    expect(nav.admin).toEqual([]);
    expect(nav.configuracao).toEqual([]);
  });

  it("quem gere ativos vê a seção Ativos", () => {
    const nav = buildNav(baseModules, (p) => hasPermission(["ativos:manage"], p));
    expect(nav.ativos.map((a) => a.href)).toEqual(["/ativos"]);
  });

  it("Auditor vê Auditoria e Consulta de Usuários em Administração e Monitoramento em Configuração", () => {
    const permissoesAuditor = ["audit:read", "users:read", "monitoring:read"];
    const nav = buildNav(baseModules, (p) => hasPermission(permissoesAuditor, p));

    expect(nav.ativos).toEqual([]);
    expect(nav.admin.map((a) => a.href)).toEqual(["/configuracao/usuarios", "/auditoria"]);
    expect(nav.configuracao.map((c) => c.href)).toEqual(["/monitoramento"]);
  });

  it("Gestor de Identidade vê Usuários, Estrutura, Perfis e Mapeamento AD em Administração", () => {
    const permissoesIAM = ["users:read", "users:manage", "iam:manage"];
    const nav = buildNav(baseModules, (p) => hasPermission(permissoesIAM, p));

    expect(nav.admin.map((a) => a.href)).toEqual([
      "/configuracao/usuarios",
      "/configuracao/organizacao",
      "/configuracao/perfis",
      "/configuracao/mapeamento-ad",
    ]);
    expect(nav.configuracao).toEqual([]);
  });

  it("Administrador Geral (curinga *) vê as quatro seções completas", () => {
    const nav = buildNav(baseModules, (p) => hasPermission(["*"], p));

    expect(nav.ativos.map((a) => a.href)).toEqual(["/ativos"]);
    expect(nav.modules.map((m) => m.href)).toEqual(["/tramite", "/protocolos", "/signum"]);
    expect(nav.admin.map((a) => a.href)).toEqual([
      "/configuracao/usuarios",
      "/configuracao/organizacao",
      "/configuracao/perfis",
      "/configuracao/mapeamento-ad",
      "/auditoria",
    ]);
    expect(nav.configuracao.map((c) => c.href)).toEqual([
      "/configuracao",
      "/configuracao/modulos",
      "/configuracao/canais",
      "/configuracao/keycloak",
      "/configuracao/ia",
      "/configuracao/egress",
      "/monitoramento",
    ]);
  });

  it("módulo desativado no Kernel some do menu", () => {
    const semAtivos = baseModules.map((m) =>
      m.key === "ativos" || m.key === "tramite" ? { ...m, enabled: false } : m,
    );
    const nav = buildNav(semAtivos, (p) => hasPermission(["*"], p));
    expect(nav.ativos).toEqual([]);
    expect(nav.modules.map((m) => m.href)).not.toContain("/tramite");
  });

  it("Módulos com tela de gestão (catálogo, contato) exigem permissão para entrar no menu", () => {
    const mods = [
      mod("catalog", { route: "/gestao/servicos" }),
      mod("contact", { route: "/gestao/contato" }),
    ];
    expect(buildNav(mods, () => false).modules).toEqual([]);
    const nav = buildNav(mods, (p) => hasPermission(["contact:read"], p));
    expect(nav.modules.map((m) => m.href)).toEqual(["/gestao/contato"]);
  });
});

describe("isNavHrefActive", () => {
  const config = [{ href: "/configuracao" }, { href: "/configuracao/modulos" }];
  it("a subpágina mais específica ganha do índice", () => {
    expect(isNavHrefActive("/configuracao/modulos", "/configuracao", config)).toBe(false);
    expect(isNavHrefActive("/configuracao/modulos", "/configuracao/modulos", config)).toBe(true);
    expect(isNavHrefActive("/configuracao/ia", "/configuracao", config)).toBe(true);
  });
});
