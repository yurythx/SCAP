# 097 — Escopo do produto e SIAFIC único do ente

- **Status:** Aceito (o enquadramento da câmara no SIAFIC precisa ser confirmado no parecer jurídico e com um contador público)
- **Data:** 2026-12-01
- **Revisa:** o item 2 do [ADR 094](094-instalacao-dedicada-por-contratante.md) (câmara em instalação separada), apenas para orçamento, contabilidade e tesouraria
- **Relacionado:** [ADR 089](089-publico-e-modelo-de-cliente.md) (cliente e entidade), [ADR 092](092-folha-de-pagamento-no-produto.md) (folha), [Roadmap do SCAP](../ROADMAP_SCAP.md)

## Contexto

Duas questões ficaram abertas quando se comparou o roadmap com o que uma prefeitura usa e com o que os editais pedem.

**1. Áreas finalísticas.** Saúde, educação e assistência social:

- costumam ser licitadas à parte;
- dependem de sistemas federais obrigatórios: e-SUS, Educacenso, CadÚnico e prontuário SUAS;
- têm fornecedores especializados.

A câmara de vereadores tem rotina própria, o processo legislativo.

**2. O SIAFIC.** O Decreto nº 10.540/2020 regulamenta o § 6º do art. 48 da LRF e exige que o Sistema Único e Integrado de Execução Orçamentária, Administração Financeira e Controle (SIAFIC) seja:

- **único por ente federativo:** é vedado haver mais de um SIAFIC no mesmo ente, mesmo que troquem dados entre si;
- **para todos os Poderes e órgãos do art. 20 da LRF**, com perfis de acesso para que cada unidade gestora altere só o que é dela.

A Previdência aplica a mesma regra aos regimes próprios (RPPS). O prazo de adoção foi 1º/1/2023.

## Decisão

1. **Saúde, educação, assistência social e o processo legislativo da câmara são sistemas independentes.** Ficam fora do roadmap do SCAP, como produtos à parte. Se forem construídos, podem reaproveitar a plataforma (instalação dedicada, SSO, auditoria e documento eletrônico), mas não entram nas fases do SCAP.
2. **O que delas continua no SCAP:**
   - **Pessoas:** os servidores da saúde, da educação e da assistência são servidores do município, com cadastro, vida funcional, frequência e folha no SCAP (Fases 1 e 3).
   - **Execução orçamentária e financeira:** os fundos (saúde, FUNDEB, assistência) são entidades da prefeitura, e o empenho, a liquidação e o pagamento deles estão no SIAFIC (Fase 6).
   - **Compras, patrimônio, almoxarifado e frota** das secretarias dessas áreas: são do SCAP (Fases 4 e 5).
   - **Integração:** os sistemas independentes conversam com o SCAP por API (pessoas, lotação, empenho e estoque), nunca gravando no banco dele.
3. **A câmara:** o sistema dela pode ser independente (processo legislativo, protocolo e RH da câmara). O orçamento, a contabilidade e a tesouraria da câmara entram no SIAFIC do município, que é o SCAP da prefeitura. Ali a câmara é uma entidade, com perfis que só alcançam a parte dela. O mesmo vale para as autarquias, os fundos e o RPPS do município.
4. **O SIAFIC orienta a Fase 6 desde agora:**
   - um banco por ente;
   - registro em tempo real;
   - trilha de auditoria;
   - perfis por unidade gestora;
   - publicação imediata na transparência;
   - os demais requisitos mínimos do decreto como critério de pronto.

   A instalação dedicada por contratante (ADR 094) continua: o contratante do SIAFIC é a prefeitura, e as demais entidades do ente entram nela.

## Consequências

- **Escopo menor e mais claro.** O SCAP é o sistema administrativo e financeiro do ente, e não tenta cobrir prontuário, sala de aula ou benefício social.
- **A câmara pode ter duas instalações:** a do sistema legislativo dela e a da prefeitura, onde entra como entidade para o SIAFIC. O contrato e o edital precisam deixar isso claro.
- **O ADR 094 fica restrito.** "Câmara em instalação separada" vale para o sistema da câmara, não para orçamento e contabilidade.
- **Os módulos administrativos que faltavam no roadmap entram nas fases**:
  - portal do contribuinte;
  - fiscalização e licenciamento;
  - obras;
  - procuradoria;
  - controle interno;
  - convênios;
  - SESMT;
  - prestação de contas ao Tribunal de Contas;
  - gestão do RPPS.
- **Validação:** a leitura do decreto sobre a câmara é a regra geral de unicidade por ente. Antes de vender, ela precisa ser confirmada no parecer (portão P0) e com um contador público.
