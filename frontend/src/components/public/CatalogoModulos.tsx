import { Check } from "lucide-react";

import { Badge } from "@/components/ui/Badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { AREAS, ESTAGIOS, type Area, type Estagio } from "@/lib/plataforma/conteudo";

const TOM: Record<Estagio, "success" | "info" | "neutral"> = {
  disponivel: "success",
  "em-construcao": "info",
  planejado: "neutral",
};

export function EstagioBadge({ estagio }: { estagio: Estagio }) {
  return (
    <Badge tone={TOM[estagio]} title={ESTAGIOS[estagio].descricao}>
      {ESTAGIOS[estagio].rotulo}
    </Badge>
  );
}

/** Legenda dos estágios, para quem lê o catálogo pela primeira vez. */
export function LegendaEstagios() {
  return (
    <dl className="flex flex-wrap gap-x-6 gap-y-2 text-xs text-muted">
      {(Object.keys(ESTAGIOS) as Estagio[]).map((e) => (
        <div key={e} className="flex items-center gap-2">
          <dt>
            <EstagioBadge estagio={e} />
          </dt>
          <dd>{ESTAGIOS[e].descricao}</dd>
        </div>
      ))}
    </dl>
  );
}

function CabecalhoArea({ area, nivel }: { area: Area; nivel: "h3" | "h2" }) {
  const Titulo = nivel;
  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs font-semibold uppercase tracking-wider text-muted">
          {area.fase}
        </span>
        <EstagioBadge estagio={area.estagio} />
      </div>
      <Titulo id={`area-${area.id}`} className="text-lg font-bold text-foreground">
        {area.nome}
      </Titulo>
      <p className="text-sm leading-relaxed text-muted">{area.descricao}</p>
    </div>
  );
}

/** Visão resumida: uma carta por área, com o nome dos módulos. */
export function CatalogoResumido({ areas = AREAS }: { areas?: Area[] }) {
  return (
    <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
      {areas.map((area) => (
        <Card key={area.id} aria-labelledby={`area-${area.id}`}>
          <CardContent className="flex flex-col gap-4 pt-6">
            <CabecalhoArea area={area} nivel="h3" />
            <ul className="flex flex-col gap-1.5 text-sm text-foreground">
              {area.modulos.map((m) => (
                <li key={m.nome} className="flex items-start gap-2">
                  <Check size={14} aria-hidden="true" className="mt-1 shrink-0 text-primary" />
                  <span>{m.nome}</span>
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      ))}
    </div>
  );
}

/** Visão completa: cada módulo com o resumo e as funcionalidades. */
export function CatalogoCompleto({ areas = AREAS }: { areas?: Area[] }) {
  return (
    <div className="flex flex-col gap-10">
      {areas.map((area) => (
        <section key={area.id} className="flex flex-col gap-4" aria-labelledby={`area-${area.id}`}>
          <CabecalhoArea area={area} nivel="h2" />
          <div className="grid gap-4 md:grid-cols-2">
            {area.modulos.map((m) => (
              <Card key={m.nome}>
                <CardHeader>
                  <CardTitle>{m.nome}</CardTitle>
                </CardHeader>
                <CardContent className="flex flex-col gap-3 text-sm leading-relaxed">
                  <p className="text-muted">{m.resumo}</p>
                  <ul className="flex flex-col gap-1.5 text-foreground">
                    {m.funcionalidades.map((f) => (
                      <li key={f} className="flex items-start gap-2">
                        <Check
                          size={14}
                          aria-hidden="true"
                          className="mt-1 shrink-0 text-primary"
                        />
                        <span>{f}</span>
                      </li>
                    ))}
                  </ul>
                </CardContent>
              </Card>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}
