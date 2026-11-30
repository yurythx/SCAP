# 092 — Folha de pagamento no produto

- **Status:** Aceito
- **Data:** 2026-11-30
- **Relacionado:** [ADR 089](089-publico-e-modelo-de-cliente.md), [Roadmap do SCAP](../ROADMAP_SCAP.md) (Fases 1 e 3)

## Contexto

Um sistema institucional completo precisa da folha: é o que todo órgão paga todo mês, e é o dado que mais pesa na prestação de contas. A alternativa seria integrar com a folha que o cliente já tem. O responsável pelo produto decidiu que a folha entra no SCAP.

## Decisão

1. **A folha é um módulo do SCAP (Fase 3)**, com cálculo, previdência (RPPS e RGPS), consignados, eSocial, EFD-Reinf, DCTFWeb, arquivos bancários e contracheque.
2. **O cadastro funcional da Fase 1 nasce pronto para a folha.**
   - Ele já tem vínculo, cargo, carreira, regime previdenciário, jornada e lotação, com vigência.
   - Ele já tem o histórico necessário ao eSocial (admissão, alterações e desligamento).
   - A Fase 3 acrescenta o cálculo, sem refazer o cadastro.
3. **Regra de cálculo é configuração, e não código.**
   - Rubricas, incidências e fórmulas são dados do cliente, versionados por competência.
   - O código traz o motor de cálculo e um conjunto de rubricas-padrão que o cliente adapta.
4. **Leiautes são dados versionados.** eSocial, EFD-Reinf e arquivos bancários entram como tabelas por versão (entrega 0.4), testados com os arquivos oficiais de exemplo, porque mudam todo ano.
5. **Virada com folha em paralelo.** Antes de valer num cliente, a folha do SCAP roda junto com a do sistema anterior e é conferida rubrica por rubrica, pelo importador (entrega 0.8), até bater.

## Consequências

- O SCAP passa a disputar o lote integrado sem depender de terceiros.
- Este é o maior risco técnico do roadmap: a legislação muda e o erro custa caro, tanto para o servidor quanto em multa.
- O motor de cálculo e as obrigações pedem cobertura de 100% e testes com casos reais anonimizados.
