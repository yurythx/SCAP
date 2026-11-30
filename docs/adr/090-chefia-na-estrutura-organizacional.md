# 090 — Chefia na estrutura organizacional

- **Status:** Proposto
- **Data:** 2026-11-30
- **Relacionado:** [ADR 089](089-publico-e-modelo-de-cliente.md), [ADR 091](091-motor-de-fluxo-e-aprovacao.md), [ADR 013](013-permissao-com-escopo-e-heranca.md), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entrega 0.12)

## Contexto

Num sistema institucional, quase toda aprovação vai à chefia de quem pede: férias, licença, frequência, requisição de almoxarifado, viagem de frota. Hoje a estrutura tem unidade, departamento e lotação, mas não sabe quem chefia o quê. Sem isso, cada fluxo precisaria apontar uma pessoa à mão.

## Decisão

1. **Toda unidade e todo departamento têm chefia**, com titular e um ou mais substitutos. Cada designação guarda o início e o fim da vigência e o ato que a criou (portaria, emitida pelo documento eletrônico da entrega 0.6).
2. **A chefia imediata de uma pessoa** é a chefia do departamento da lotação principal dela. Sem departamento, vale a chefia da unidade. Quando a própria pessoa é a chefe, sobe para a unidade de cima.
3. **A substituição é automática.** Enquanto o titular está de férias ou afastado (dado da Fase 1), a chefia passa ao substituto em exercício, sem configuração por fluxo.
4. **O histórico fica guardado.** "Quem chefiava em tal data" responde pela vigência, e a auditoria registra quem designou.
5. **O motor de fluxo pede papéis, e não pessoas.** O aprovador de uma etapa pode ser "a chefia imediata", "a chefia da unidade X" ou "o titular da entidade". A resolução acontece na hora da etapa (ADR 091).

## Consequências

- Uma aprovação nunca fica parada porque a chefe saiu de férias: ela vai ao substituto.
- A Fase 1 (Pessoas) passa a ser dona do dado de afastamento que a chefia consulta.
- A tela de estrutura organizacional ganha a designação de chefias, com permissão própria.
