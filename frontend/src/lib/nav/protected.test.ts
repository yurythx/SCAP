import { describe, expect, it } from "vitest";

import { isProtectedPath, PROTECTED_PREFIXES } from "./protected";

describe("rotas protegidas", () => {
  it("a caixa de notificações exige sessão", () => {
    expect(PROTECTED_PREFIXES).toContain("/notificacoes");
    expect(PROTECTED_PREFIXES).toContain("/fazenda");
    expect(PROTECTED_PREFIXES).toContain("/contratos");
    expect(PROTECTED_PREFIXES).toContain("/ativos");
    // Módulos que saíram do produto (M4) não ficam na lista.
    expect(PROTECTED_PREFIXES).not.toContain("/atendimento");
    expect(PROTECTED_PREFIXES).not.toContain("/cofre");
    expect(isProtectedPath("/ativos/a1")).toBe(true);
    expect(isProtectedPath("/notificacoes")).toBe(true);
    expect(isProtectedPath("/tramite/p1")).toBe(true);
    expect(isProtectedPath("/protocolos")).toBe(true);
    expect(isProtectedPath("/protocolos/servicos")).toBe(true);
  });

  it("o site público não pede login", () => {
    expect(isProtectedPath("/")).toBe(false);
    expect(isProtectedPath("/sobre")).toBe(false);
    expect(isProtectedPath("/faq")).toBe(false);
    expect(isProtectedPath("/login")).toBe(false);
    expect(isProtectedPath("/carta")).toBe(false);
    expect(isProtectedPath("/carta/servico")).toBe(false);
  });
});
