import type { MetadataRoute } from "next";

import { APP_URL } from "@/lib/env";

// Gerado na requisição, e não no build: o endereço é o da instalação
// (FRONTEND_URL / NEXTAUTH_URL na execução, ADR 094).
export const dynamic = "force-dynamic";

// Só o site institucional é público; a área autenticada (app/(protected))
// fica fora do rastreio. A verificação de assinatura tem noindex na página.
export default function robots(): MetadataRoute.Robots {
  return {
    rules: {
      userAgent: "*",
      allow: [
        "/",
        "/sobre",
        "/servicos",
        "/blog",
        "/faq",
        "/contato",
        "/transparencia",
        "/acessibilidade",
        "/privacidade",
      ],
      disallow: [
        "/login",
        "/dashboard",
        "/configuracao",
        "/monitoramento",
        "/auditoria",
        "/perfil",
        "/busca",
        "/mercurio",
        "/wiki",
        "/agenda",
        "/diretorio",
        "/arquivos",
        "/signum",
        "/tramite",
        "/gestao",
        "/exemplos",
        "/produtos",
        "/atendimento",
        "/verificar/",
      ],
    },
    sitemap: `${APP_URL}/sitemap.xml`,
  };
}
