import { afterEach, describe, expect, it, vi } from "vitest";

// As constantes são lidas na carga do módulo: cada caso recarrega.
async function carregar() {
  vi.resetModules();
  return import("./env");
}

describe("URLs públicas na execução (ADR 094)", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("as variáveis da instalação vencem as do build", async () => {
    vi.stubEnv("API_PUBLIC_URL", "https://api.orgao.gov.br/");
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.build/");
    vi.stubEnv("WEBSOCKET_PUBLIC_URL", "wss://orgao.gov.br/ws");
    vi.stubEnv("NEXT_PUBLIC_WS_URL", "wss://build/ws");
    vi.stubEnv("MINIO_PUBLIC_URL", "https://arquivos.orgao.gov.br/");
    vi.stubEnv("NEXT_PUBLIC_MINIO_URL", "https://arquivos.build");
    const env = await carregar();
    expect(env.API_PUBLIC_URL).toBe("https://api.orgao.gov.br");
    expect(env.WS_PUBLIC_URL).toBe("wss://orgao.gov.br/ws");
    expect(env.MINIO_PUBLIC_URL).toBe("https://arquivos.orgao.gov.br");
  });

  it("sem elas, as NEXT_PUBLIC_* do desenvolvimento; sem nada, a stack local", async () => {
    vi.stubEnv("API_PUBLIC_URL", "");
    vi.stubEnv("WEBSOCKET_PUBLIC_URL", "");
    vi.stubEnv("MINIO_PUBLIC_URL", "");
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.dev/");
    vi.stubEnv("NEXT_PUBLIC_WS_URL", "");
    vi.stubEnv("NEXT_PUBLIC_MINIO_URL", "");
    let env = await carregar();
    expect(env.API_PUBLIC_URL).toBe("https://api.dev");
    expect(env.WS_PUBLIC_URL).toBe("wss://api.dev/ws");
    expect(env.MINIO_PUBLIC_URL).toBe("http://localhost:9004");

    vi.stubEnv("NEXT_PUBLIC_API_URL", "");
    env = await carregar();
    expect(env.API_PUBLIC_URL).toBe("http://localhost:8003");
  });
});
