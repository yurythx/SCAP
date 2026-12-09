# 091 — Motor de fluxo e aprovação

- **Status:** Aceito e implementado (migração `000094`, `internal/platform/fluxo`, rotas `/api/v1/fluxos/*` e testes de alçada/delegação/chefia verificados em 2026-12-09)
- **Data:** 2026-11-30
- **Relacionado:** [ADR 090](090-chefia-na-estrutura-organizacional.md), [ADR 016](016-camada-de-aplicacao-e-transacoes.md), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entrega 0.5)

## Contexto

Os módulos herdados têm cada um o seu fluxo: aprovação no atendimento, estados da mudança, tramitação no trâmite. Os módulos das Fases 1 a 6 precisam todos da mesma coisa: etapas, quem aprova, prazo, delegação e registro. Se cada um repetir isso, o produto fica com uma dezena de fluxos diferentes para configurar e manter.

## Decisão

1. **Um motor de fluxo na plataforma**, usado por qualquer módulo por uma porta, sem que o módulo conheça o motor por dentro.
   - O módulo declara os tipos de fluxo que oferece, por exemplo "férias" ou "requisição de material".
   - O cliente configura as etapas de cada tipo.
2. **Cada etapa define:**
   - quem decide: um papel resolvido na hora, como a chefia imediata (ADR 090), um perfil numa unidade ou uma pessoa;
   - o prazo em dias úteis, contado com os feriados do cliente (entrega 0.2);
   - a alçada, ou seja, a condição para a etapa existir (por exemplo, "acima de R$ X");
   - o que acontece quando o prazo vence: avisar, escalar ou seguir.
3. **Delegação com vigência:** quem decide pode delegar a outra pessoa por um período, e a decisão registra os dois nomes.
4. **Decisão na mesma transação do fato.** Aprovar ou recusar muda o estado no módulo, grava a auditoria e publica o evento numa transação só (outbox e ADR 016). O aviso sai pela plataforma de notificações.
5. **Os fluxos herdados migram aos poucos.** Férias e licenças (Fase 1) nascem no motor. O protocolo usa o motor na Fase 2. Atendimento e mudanças migram quando forem tocados.

## Consequências

- O cliente configura os fluxos numa tela só, e não em uma por módulo.
- Relatório de prazos e gargalos sai igual para todos os módulos.
- O motor é crítico: ele exige cobertura de 100% e um teste de cada resolução de papel.
