# 094 — Instalação dedicada por contratante

- **Status:** Aceito; o item 2 (câmara à parte) vale para o sistema legislativo dela, não para orçamento e contabilidade, que ficam no SIAFIC único do ente ([ADR 097](097-escopo-do-produto-e-siafic-unico.md))
- **Data:** 2026-12-01
- **Revisa:** o modelo padrão do [ADR 093](093-pool-e-silo-com-roteamento-por-cliente.md) (pool como padrão, silo como exceção)
- **Relacionado:** [ADR 089](089-publico-e-modelo-de-cliente.md) (cliente e entidade), [ADR 088](088-modulos-ativaveis-por-instalacao.md), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entregas 0.1 e 0.10)

## Contexto

O ADR 093 escolheu pool e silo: clientes pequenos e médios juntos num banco, isolados por RLS, e banco dedicado como nível de contrato. O modelo é o de um SaaS.

O público do SCAP pesa contra ele:

- **Contratação:** cada prefeitura, câmara ou autarquia contrata sozinha, por licitação. O edital costuma pedir os dados no datacenter do órgão ou num provedor que ele escolhe, e a devolução integral no fim do contrato.
- **Separação de poderes:** a câmara (Legislativo) e a prefeitura (Executivo) no mesmo banco é difícil de defender, mesmo isoladas por RLS.
- **Controle externo:** o Tribunal de Contas e o controle interno entendem e auditam melhor um ambiente que é só do órgão.
- **Incidente:** num banco compartilhado, o isolamento depende de toda consulta e toda política estarem certas. Um erro ali vira vazamento entre órgãos e incidente LGPD.
- **Carga:** a folha de um município grande não pode deixar lento o sistema de outro.

## Decisão

1. **O padrão é uma instalação dedicada por contratante.** Cada uma tem a sua VM ou o seu servidor, o seu banco, os seus arquivos, busca, filas e cache, o seu domínio, o seu realm de SSO (ou o SSO do próprio órgão), os seus segredos e o seu backup. Nada é compartilhado entre contratantes.
2. **Dentro da instalação, a prefeitura e as suas entidades** (autarquias, fundos, RPPS) seguem juntas, como entidades de um mesmo cliente (ADR 089). A câmara é outra instalação, salvo pedido expresso.
3. **Onde fica:** no datacenter do órgão, numa nuvem contratada por ele, ou hospedada por nós numa VM dedicada. O produto é o mesmo nos três casos.
4. **O isolamento por cliente do ADR 093 fica,** mas como segunda barreira e não como o mecanismo principal:
   - `cliente_id` e RLS estrito continuam em todas as tabelas e no CI;
   - a instalação dedicada tem um cliente só, o caso que o código já trata como normal;
   - o modo compartilhado continua possível para órgãos pequenos que não pagariam uma VM (um consórcio, uma câmara pequena), por escolha e contrato;
   - exportar e importar um cliente servem para devolver os dados no fim do contrato e para tirar um órgão do modo compartilhado.
5. **Uma versão para todas.** Todas as instalações rodam as mesmas imagens assinadas, da mesma linha de versões. Nada é compilado por cliente: o que muda de uma para outra (domínios, SSO, marca, módulos ligados) é configuração lida na execução.
6. **O que identifica um cliente fica fora do repositório público.** O inventário das instalações (domínios, IPs, SSO, segredos) mora num repositório privado ou numa pasta fora do Git, e não em `group_vars` versionado.

## O que muda no que já foi feito

| Item | Antes (ADR 093) | Agora |
|---|---|---|
| Modelo padrão | Pool, silo por contrato | Instalação dedicada; pool por escolha |
| Login com vários realms no frontend | Pendente, antes do 2º cliente | Só se o modo compartilhado for usado com SSO próprio por órgão |
| Operador da plataforma (`scap-plataforma`) | Necessário com vários clientes | Na instalação dedicada, o administrador do órgão é o operador (já é o comportamento com um cliente só) |
| Imagem do frontend | Uma por ambiente, com as URLs no build | Uma só, com as URLs lidas na execução |
| Automação de instalações (0.10) | Em paralelo | Prioridade: vem antes de qualquer novo trabalho multicliente |

## Consequências

- **Isolamento físico.** Um incidente, um erro de consulta ou um pico de carga fica no órgão em que aconteceu.
- **Venda e contrato mais simples.** O edital que pede dados no órgão é atendido sem exceção, e a devolução é entregar o banco e os arquivos.
- **A operação se multiplica.** Com N instalações, são N bancos para atualizar, fazer backup e monitorar, e no roadmap a operação por uma pessoa só já é o maior risco. Isso só se sustenta com automação, que passa a ser obrigatória:
  - um inventário das instalações, fora do repositório público;
  - criar uma instalação nova com um comando, com segredos gerados para ela;
  - atualizar todas para uma versão, primeiro numa de teste, depois nas demais, com backup antes e parada na primeira falha;
  - backup externo cifrado por instalação, com restauração testada;
  - monitoramento que avise de cada instalação.
- **Custo por instalação.** Um município pequeno numa VM dedicada fica ocioso a maior parte do tempo. O dimensionamento mínimo precisa caber em pouca memória, e o modo compartilhado fica como saída para quem não paga a VM.
- **Disponibilidade não vem de graça.** Desempenho previsível sim, mas uma instalação numa VM só cai junto com ela. Redundância é item de contrato, não padrão.
