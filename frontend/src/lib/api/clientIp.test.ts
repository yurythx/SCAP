import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));

import { forwardedFor, forwardedHost } from "./clientIp";

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("forwardedHost", () => {
  it("sem proxy confiável, repassa o Host da requisição", () => {
    const h = new Headers({ host: "orgao-a.scap.gov.br", "x-forwarded-host": "forjado.test" });
    expect(forwardedHost(h)).toEqual({ "X-Forwarded-Host": "orgao-a.scap.gov.br" });
  });

  it("atrás do proxy confiável, usa o primeiro X-Forwarded-Host", () => {
    vi.stubEnv("TRUST_PROXY_HEADERS", "true");
    expect(
      forwardedHost({ host: "app:3000", "x-forwarded-host": "orgao-b.scap.gov.br, borda.interna" }),
    ).toEqual({ "X-Forwarded-Host": "orgao-b.scap.gov.br" });
    expect(forwardedHost({ host: "app:3000" })).toEqual({ "X-Forwarded-Host": "app:3000" });
  });

  it("sem cabeçalhos, nada", () => {
    expect(forwardedHost(undefined)).toEqual({});
    expect(forwardedHost({})).toEqual({});
  });
});

describe("forwardedFor", () => {
  it("só atrás do proxy confiável", () => {
    expect(forwardedFor({ "x-forwarded-for": "1.2.3.4" })).toEqual({});
    vi.stubEnv("TRUST_PROXY_HEADERS", "true");
    expect(forwardedFor({ "x-forwarded-for": ["1.2.3.4", "5.6.7.8"] })).toEqual({
      "X-Forwarded-For": "1.2.3.4, 5.6.7.8",
    });
  });
});
