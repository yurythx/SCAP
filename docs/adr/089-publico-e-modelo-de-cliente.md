# 089 — Público do SCAP e modelo de cliente: prefeitura e órgão único

- **Status:** Aceito; o isolamento está no [ADR 093](093-pool-e-silo-com-roteamento-por-cliente.md)
- **Data:** 2026-11-30
- **Relacionado:** [ADR 087](087-fundacao-do-scap.md) (item 5, isolamento), [ADR 013](013-permissao-com-escopo-e-heranca.md), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entrega 0.1)

## Contexto

O ADR 087 propôs o isolamento com município e entidade em toda tabela. O responsável pelo produto definiu que o SCAP atende dois públicos com o mesmo peso:
- a prefeitura com as entidades ligadas a ela (câmara, fundos, autarquias, RPPS);
- o órgão único, que pode nem ser municipal (autarquia, consórcio, órgão estadual).

Com o município na raiz, o órgão único não cabe no modelo, e um consórcio de vários municípios também não.

## Decisão

1. **A raiz é o cliente, e não o município.** A hierarquia passa a ser Cliente > Entidade > Unidade > Departamento.
   - O cliente é quem contrata: a prefeitura, que traz as suas entidades, ou o órgão único.
   - A entidade é a pessoa jurídica de direito público: tem CNPJ e presta as próprias contas.
2. **O município é atributo.** Cliente e entidade guardam o código IBGE, a UF e a esfera (municipal, estadual ou federal), usados por feriados, tabelas e prestação de contas. Nada depende de existir um município.
3. **A prefeitura é um cliente com várias entidades. O órgão único é um cliente com uma.** Para o órgão único, a tela não mostra a escolha de entidade.
4. **As colunas de isolamento são `cliente_id` e `entidade_id`**, e não mais `municipio_id`.
   - Elas vão em toda tabela de negócio, inclusive nos módulos complementares (ADR 088).
   - Dado que é do cliente inteiro, como o cadastro de pessoas, tem `entidade_id` nulo e pode ser compartilhado entre as entidades do mesmo cliente, conforme configuração.
5. **O isolamento segue o [ADR 093](093-pool-e-silo-com-roteamento-por-cliente.md):** RLS pela variável de sessão do cliente, com pool e silo e roteamento por cliente; dentro do cliente, vale o escopo de entidade e unidade do ADR 013.

## Consequências

- A entrega 0.1 do roadmap passa a se chamar "Clientes e entidades".
- A demonstração (0.11) monta dois clientes na mesma instalação: uma prefeitura com câmara e fundo, e um órgão único.
- A prestação de contas (SICONFI e Tribunal de Contas) é por entidade. O cliente só agrupa.
- A tributação (Fase 7) só aparece para cliente de esfera municipal.
