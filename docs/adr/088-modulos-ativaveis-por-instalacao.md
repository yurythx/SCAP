# 088 — Os módulos herdados ficam no produto, ativáveis por instalação

- **Status:** Aceito
- **Data:** 2026-11-30
- **Relacionado:** [ADR 086](086-ponto-de-virada-produto-de-gestao-publica.md), [ADR 087](087-fundacao-do-scap.md), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entrega M4)

## Contexto

A primeira versão do roadmap mandava tirar do SCAP os módulos herdados do Nova v2 que não são de gestão pública. Eram atendimento (com GLPI), problemas, mudanças, projetos, produtos, ocorrências, riscos, Mercúrio, blog, wiki, cofre e integrações.

Essa poda chegou a ser feita no commit ee8e25e. O responsável pelo produto não a aprovou: esses módulos servem a uma prefeitura ou a um órgão na implantação. Eles podem ser ligados e desligados conforme o contrato. A poda foi desfeita.

## Decisão

1. **Nenhum módulo sai.** Todos ficam no código, no frontend e no OpenAPI.
2. **Cada instalação escolhe o que usa.** Os módulos fora do núcleo nascem desligados e se ligam em Configurações › Módulos, como já fazia o kernel (microkernel, ADR 004). IAM e Auditoria continuam sempre ligados.
3. **A apresentação mostra o catálogo inteiro.** A página inicial e a página Sobre listam os módulos de gestão pública e os complementares (serviços de TI, colaboração e comunicação), com o estágio de cada um.
4. **A Fase 0 cobre todos os módulos.** O isolamento por município e entidade (entrega 0.1) e a base de migração nova (M6) valem também para os módulos complementares.

## Consequências

- O SCAP mantém o tamanho herdado. As catracas de cobertura dos módulos complementares continuam valendo.
- A proposta comercial pode oferecer os módulos complementares junto com os de gestão pública, ou à parte.
- A virada para vários clientes (Fase 0) fica maior, porque cada módulo complementar também ganha município e entidade.
