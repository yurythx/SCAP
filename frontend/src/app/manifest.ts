import type { MetadataRoute } from "next";
import { PRODUTO } from "@/lib/plataforma/conteudo";

import { getServerBranding } from "@/lib/branding/server";

export default async function manifest(): Promise<MetadataRoute.Manifest> {
  const brand = await getServerBranding().catch(() => null);
  const name = brand?.appName || PRODUTO.nome;
  const shortName = PRODUTO.nome;
  const description = brand?.appDescription || PRODUTO.descricaoCurta;

  return {
    name,
    short_name: shortName,
    description,
    start_url: "/",
    display: "standalone",
    background_color: "#0f172a",
    theme_color: "#1b365d",
    orientation: "portrait-primary",
    icons: [
      {
        src: "/icon.svg",
        sizes: "any",
        type: "image/svg+xml",
        purpose: "any",
      },
      {
        src: "/apple-icon.png",
        sizes: "180x180",
        type: "image/png",
        purpose: "maskable",
      },
    ],
  };
}
