# Roadmap do SCAP — Sistema Central de Administração Pública

- **Início:** 2026-11-30
- **Origem:** [Ponto de virada](PONTO_DE_VIRADA.md) e [ADR 086](adr/086-ponto-de-virada-produto-de-gestao-publica.md)
- **Repositório:** `github.com/yurythx/scap` (público)
- **Revisão:** este documento muda a cada fase concluída. Cada decisão que ele pede vira um ADR.
- **Editais:** a [matriz de editais](MATRIZ_EDITAIS.md) mostra o que as prefeituras cobram de fato e orienta as prioridades daqui.
- **Escopo revisto em 2026-12-01** ([ADR 097](adr/097-escopo-do-produto-e-siafic-unico.md)): saúde, educação, assistência social e o processo legislativo da câmara são sistemas independentes, fora deste roadmap. O orçamento e a contabilidade de todo o ente ficam no SIAFIC único, que é o SCAP da prefeitura.
- **Revisto em 2026-12-01** para a instalação dedicada por contratante ([ADR 094](adr/094-instalacao-dedicada-por-contratante.md)), com o fuso e o calendário da instalação ([ADR 095](adr/095-fuso-e-calendario-da-instalacao.md)) e um SSO por instalação ([ADR 096](adr/096-um-sso-por-instalacao.md)). O modelo de SaaS, com vários órgãos numa instalação, virou um modo opcional, sem trabalho novo.
- **Revisto em 2026-12-09** ([ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)) para parametrizar o **regime jurídico da entidade** (`administracao_direta`, `autarquia_fundacao`, `empresa_estatal` e `organizacao_privada`) e incorporar extensões operacionais no padrão microkernel (plug-in opcional `oficina`, EPIs entre `almoxarifado` e `sesmt`, perfis de contratação configuráveis, núcleo financeiro/contábil desacoplado e quarentena no importador).

## Situação geral (2026-12-01)

| Bloco | Situação | Em produção |
|---|---|---|
| Fase M — migração do repositório | ✅ Concluída (M3b fica nos nomes internos, de propósito) | Sim |
| 0.1 Clientes, entidades e isolamento | ✅ Concluída | Sim |
| 0.12 Chefia na estrutura | ✅ Concluída (o ato vira documento com a 0.6) | Sim |
| 0.2 Configuração da instalação e do órgão | ✅ Concluída (fuso, feriados, numeração e parâmetros); os modelos de documento vêm com a 0.6 | Fuso e numeração sim; feriados e parâmetros no próximo deploy |
| 0.10 Instalações dedicadas e operação | 🟡 Quase: só falta ligar o backup externo da referência e o cron do alerta (dependem do responsável) | Ferramentas prontas |
| 0.3 Cadastro único de pessoas | ✅ Concluída (migração `000091`, API, OpenAPI e tela `/pessoas` testados) | Próximo deploy |
| 0.4 Tabelas nacionais | ✅ Concluída (migração `000093`, `platform/tabelas`, carga versionada por exercício e OpenAPI testados) | Próximo deploy |
| 0.5 Motor de fluxo e aprovação | ✅ Concluída (migração `000094`, `platform/fluxo`, alçada, delegação, chefia e OpenAPI testados) | Próximo deploy |
| 0.6 Documento eletrônico | ✅ Concluída (migração `000097`, `platform/documentos`, modelos, SHA-256, assinatura ICP-Brasil e verificação pública testados) | Próximo deploy |
| 0.7 Gerador de relatórios | ✅ Concluída (migração `000096`, `platform/relatorios`, CSV/JSON, histórico auditado e OpenAPI testados) | Próximo deploy |
| 0.8 Importador de migração | ✅ Concluída (migração `000095`, `platform/importador`, staging, quarentena de datas/CPF/CNPJ e efetivação idempotente testados) | Próximo deploy |
| 0.9 e 0.11 | ⬜ A fazer | — |
| **Fase 3 — Folha de Pagamento e eSocial (`folha`)** | ✅ Concluída (migração `000108`, rubricas, cálculo progressivo INSS/RPPS/IRRF/FGTS, fechamento com `S-1200`/`S-1202`/`S-1210`/`S-1299`, Outbox `folha.competencia.fechada` e tela `/folha`) | Próximo deploy |
| Fases 1, 4, 5 e 6 | ✅ Concluídas e em produção (`rh`, `frequencia`, `sesmt`, `almoxarifado`, `patrimonio`, `frota`, `oficina`, `compras`, `financeiro`) | Sim |
| Trilhas B a E | ⬜ A fazer; o portão P0 (parecer jurídico) é o primeiro | — |

## 1. O que é o SCAP

**SCAP** significa **Sistema Central de Administração Pública**: o sistema institucional de um órgão público, no nível de um SUAP. Pessoas, documentos, processos, bens, compras, folha e finanças ficam numa plataforma só, com um cadastro de pessoas, uma estrutura organizacional e uma trilha de auditoria.

**Público** ([ADR 089](adr/089-publico-e-modelo-de-cliente.md) e [ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)):
- a **prefeitura** com as entidades ligadas a ela (fundos, autarquias e regime próprio de previdência);
- a **câmara**, com o sistema legislativo dela à parte (ADR 097). O orçamento e a contabilidade dela entram no SIAFIC do município, como uma entidade da instalação da prefeitura;
- o **órgão único**, municipal ou não (uma autarquia, um consórcio, um órgão estadual);
- **empresas estatais e organizações privadas** (empresas públicas, sociedades de economia mista, fundações e OSC), usando o atributo `entidades.regime` para ativar regras CLT/RGPS, Lei 13.303 ou compras privadas e contabilidade societária/fiscal sem bifurcar o código.

Todos usam o mesmo modelo: um contratante (o cliente) com uma ou mais entidades, numa **instalação dedicada a ele** ([ADR 094](adr/094-instalacao-dedicada-por-contratante.md)), com VM, banco, arquivos, domínio, SSO e backup próprios. No município, o contratante do SCAP é a prefeitura. A câmara, as autarquias, os fundos e o RPPS entram na instalação dela como entidades, porque o SIAFIC é um só por ente ([ADR 097](adr/097-escopo-do-produto-e-siafic-unico.md)). Cada entidade tem perfis que só alcançam o que é dela.

O produto é vendido por licitação. A instalação fica no datacenter do órgão, na nuvem que ele escolher ou hospedada por nós.

**Fora do SCAP** ([ADR 097](adr/097-escopo-do-produto-e-siafic-unico.md)): saúde, educação, assistência social e o processo legislativo da câmara são **sistemas independentes**. Têm licitação própria e sistemas federais obrigatórios (e-SUS, Educacenso, CadÚnico, SUAS). Do que é delas, fica no SCAP:

- os servidores, com cadastro, frequência e folha;
- a execução orçamentária dos fundos (saúde, FUNDEB, assistência);
- compras, patrimônio, almoxarifado e frota das secretarias.

A integração é por API.

**Princípios:**

1. **Uma instalação por contratante.** Nada é compartilhado entre contratantes: nem banco, nem arquivos, nem SSO. Dentro da instalação, as entidades do ente (prefeitura, câmara, autarquias, fundos e RPPS) se separam pelos perfis e pela unidade de cada registro. O RLS por cliente fica no banco como segunda barreira.
2. **Nada fixo de um órgão.** Tudo é configuração, de dois tipos:
   - **Da instalação**, decidida na implantação: fuso, domínio e SSO.
   - **Do banco**, que o órgão muda pela tela: marca, feriados, numeração, fluxos, modelos de documento e tabelas.

   Todas as instalações rodam a mesma imagem.
3. **Operação por comando.** Com uma instalação por órgão, cada operação (criar, atualizar, fazer backup, ensaiar a restauração e conferir a saúde) é um comando para todas (0.10). Nada é feito à mão em cada órgão.
4. **Cada módulo é completo.** Ele não depende de outro sistema que o cliente já tenha, e cada fase entrega algo que se pode vender e atestar.
5. **A integração com os órgãos de controle faz parte do produto:** eSocial, PNCP, SICONFI, Tribunal de Contas, NFS-e, gov.br e ICP-Brasil. *(Pendente de confirmação, conforme o ADR 086.)*
6. **Um padrão só de construção**, que vale para toda entrega deste roadmap:
   - **Módulo novo** nasce do gerador (`make new-module NAME=<m>`, a partir do módulo `example`) e segue o [guia de módulos](GUIDE_MODULOS.md): domain, application, infrastructure e transport; Manifest com permissões e rota; outbox e auditoria na mesma transação; matriz de falhas; teste de sistema em `internal/app`; escopo por unidade dona (ADR 013).
   - **Serviço da plataforma** (fuso, feriados, numeração, parâmetros) fica em `internal/platform/<nome>`, como o `branding`: store com auditoria, handlers com a permissão e tela em Configuração.
   - **Frontend:** as telas usam o kit (`PageHeader`, `DataState`, `useAction`, `apiClient`/`useApiQuery`, componentes de `ui/`), os tipos ficam em `lib/plataforma/types.ts` e são conferidos contra o OpenAPI em `contract.types.ts`, acessibilidade e-MAG e nenhum estilo inline (CSP).
   - **Regras de negócio** novas ou alteradas vão para o [REGRAS_DE_NEGOCIO.md](REGRAS_DE_NEGOCIO.md) no mesmo commit.
   - **Referências:** [guia do desenvolvedor](GUIDE_DESENVOLVEDOR.md), [guia de módulos](GUIDE_MODULOS.md) e a skill `.claude/skills/enterprise-microkernel.md`.
7. **As convenções do Nova v2 continuam:**
   - um ADR para cada decisão;
   - regras de negócio documentadas na mesma mudança;
   - catraca de cobertura de 100% nos módulos críticos;
   - erros RFC 7807;
   - OpenAPI gerado e cliente do frontend gerado;
   - migração testada na ida e na volta;
   - staticcheck e gosec no CI.

## 2. Ponto de partida

O repositório começa como cópia do Projeto Nova v2, com o módulo Go já renomeado para `github.com/yurythx/scap`. Os dados da prefeitura de origem ficam fora do git (ver `.gitignore`):
- seeds;
- estrutura do AD;
- mapeamentos de grupos;
- material da Fazenda.

### Triagem da herança

| Destino | Itens | Observação |
|---|---|---|
| **Fica no núcleo** | Plataforma: kernel e modkit, outbox, audit, iam, localauth, auth, lgpd, transparency, govbr, ratelimit, idempotency, storage, notificacoes, canais, mail, search e typesense, secretcrypto, telemetry e metrics, branding; módulos `iam` e `auditoria` | Ganha cliente e RLS na 0.1 (segunda barreira); a operação por instalação vem na 0.10 |
| **Base de módulo do produto** | `protocolos` (5,1 mil linhas), `tramite`, `signum`, `ativos`, `contratos`, `calendar` (base de reservas), `files`, `busca`, `directory`, `catalog` (carta de serviços), `contact` | Reescritos sobre a fundação nas fases que os usam: `protocolos`, `tramite`, `catalog` e `contact` na Fase 2; `signum` na 0.6; `ativos` e `calendar` na Fase 4; `contratos` na Fase 5. `files`, `busca` e `directory` ficam como serviços da plataforma |
| **Módulos complementares** (ativáveis por instalação, [ADR 088](adr/088-modulos-ativaveis-por-instalacao.md)) | `atendimento` (com GLPI), `problemas`, `mudancas`, `ocorrencias`, `riscos`, `produtos`, `projetos`, `quadros`, `mercurio`, `blog`, `wiki`, `cofre`, `integracoes` | Ficam no produto, desligados por padrão; cada órgão liga o que contratar |
| **Decidir** | `fazenda` (regras de um decreto municipal), `egress`, `example` | `example` fica como modelo; `fazenda` vira regra configurável dentro da Fase 7 (decisão pendente, seção 9) |

## 3. Trilhas paralelas

O produto não sai só do código. Cinco trilhas andam juntas, e cada fase de engenharia tem um pré-requisito nas outras.

| Trilha | Conteúdo |
|---|---|
| **A. Engenharia** | Fase M, Fase 0 e Fases 1 a 8 (seções 4 a 6) |
| **B. Jurídico e empresa** | Parecer sobre a propriedade do software (Lei 9.609/98, art. 4º) e o impedimento (Lei 14.133/21, art. 9º); CNPJ com CNAE de software; certidões; capital mínimo; contrato-modelo; política de privacidade e encarregado de dados |
| **C. Infra e operação** | Uma instalação por órgão, criada e atualizada por comando, com uma instalação de teste que recebe cada versão primeiro; SSO da instalação; data center no Brasil para as hospedadas por nós; backup externo cifrado com restauração cronometrada; painel e alerta da frota; SLA; teste de invasão; plano de continuidade; devolução dos dados no fim do contrato |
| **D. Comercial e implantação** | Ambiente de demonstração com município fictício; roteiro de prova de conceito; manuais; treinamento; plano de implantação; atestados de capacidade técnica |
| **E. Serviços do contrato** | O que o edital cobra além dos módulos: migração dos dados do sistema anterior (com a 0.8), implantação, treinamento por perfil, suporte técnico com prazos de atendimento, manutenção legal (atualizar quando a lei, o leiaute do eSocial ou o do Tribunal de Contas mudam), hospedagem com SLA e disponibilidade mínima, e matriz de requisitos de cada edital para a prova de conceito |

## 4. Fase M — Migração do repositório (de Nova v2 a SCAP)

**Objetivo:** um repositório limpo com o nome do produto, CI verde e sem nada fixo da prefeitura de origem, pronto para receber a fundação.

| # | Entrega | Critério de pronto |
|---|---|---|
| M1 | Repositório publicado no GitHub, módulo Go renomeado, dados da prefeitura fora do git | Commit inicial no `main` ✅ |
| M2 | CI verde no GitHub Actions (backend, frontend, infra) | Feito em 2026-11-30 ✅ (commit 9fc49d1; a Release publicou as imagens e a primeira instalação subiu com elas em https://scap.projetonova.cloud) |
| M3a | Identidade gravada em produção, antes do primeiro deploy: projeto e rede do compose (`scap`, `scap_internal`), banco, usuário, vhost e buckets padrão (`scap`, `scap-audit-worm`), coleção do Typesense, marca na interface e migração 000076 do branding | Feito em 2026-11-30 ✅ |
| M3b ✅ | Restante da identidade: variáveis `NOVA_*`, roles `nova_*` do Ansible, métricas `nova_*`, realm e grupos do Keycloak de teste, domínios de teste (`nova.test`), textos institucionais do ITIL em `conteudo.ts` (junto com a M4) | Concluída em 2026-12-01, sempre com compatibilidade. Feito: papéis `scap-admin` e `scap-user`, com `nova-admin` e `nova-user` aceitos como sinônimos, e `SCAP_API`/`SCAP_TOKEN` no agente e no conector, com `NOVA_*` de reserva. Ficam de propósito: filas `nova.*`, métricas `nova_*`, prefixo de token `nova_con_` e as variáveis internas da implantação, porque renomear identificador persistente deixaria mensagens, alertas ou tokens órfãos sem ganho para o usuário |
| M4 | Módulos herdados ficam no produto, ativáveis por instalação ([ADR 088](adr/088-modulos-ativaveis-por-instalacao.md)); a apresentação lista todos com o estágio | Feito em 2026-11-30 ✅ (a poda feita antes foi desfeita) |
| M5 | ADR 087 — Fundação do SCAP: repositório, identidade, primeira instalação, SSO do cliente e isolamento | Aceito em 2026-11-30 (itens 1 a 4); o item 5 (isolamento) foi substituído pelo ADR 093, e o SSO do órgão sem SSO foi resolvido pelo ADR 096 ✅ |
| M6 | Migrações consolidadas numa base nova, como no [ADR 046](adr/046-produto-novo.md), já com município e entidade (feito junto com 0.1) | Feito em 2026-12-01: `000085_base.sql`, com o schema idêntico ao da cadeia antiga e teste de ida e volta; a entidade de cada registro vem da unidade dele (andamento da 0.1) ✅ |

**Saída da fase:** `make test` verde, CI verde, nenhuma referência à prefeitura de origem, base de migração nova.

## 5. Fase 0 — Fundação de produto

**Objetivo:** tudo o que os módulos precisam e que sai caro corrigir depois. Nenhum módulo de negócio novo entra antes desta fase terminar.

| # | Entrega | Detalhe | Critério de pronto |
|---|---|---|---|
| 0.1 | **Clientes, entidades e isolamento** ([ADR 089](adr/089-publico-e-modelo-de-cliente.md) e [ADR 093](adr/093-pool-e-silo-com-roteamento-por-cliente.md), revistos pelos ADRs 094 e 096) | **Hierarquia:** Cliente > Entidade (prefeitura, fundo, autarquia, RPPS ou o órgão único) > Unidade > Departamento. Numa instalação há um cliente, o contratante, com as suas entidades. O município do IBGE é atributo do cliente e da entidade. **Isolamento:** `cliente_id` com RLS estrito em toda tabela de negócio, como segunda barreira, e `entidade_id` onde a entidade separa os dados (numeração, folha, orçamento). Escopo e herança do ADR 013 por cima. **Removidos (ADR 096, migração 000088):** o realm do Keycloak por cliente e o roteamento do cliente entre bancos. A resolução do cliente pelo domínio continua e ainda permite o modo compartilhado, com o SSO da instalação | Teste automático de vazamento em todo repositório; papel do banco da aplicação sem `BYPASSRLS`; exportar e reimportar um cliente confere os totais (é também a devolução dos dados no fim do contrato) |
| 0.2 | **Configuração da instalação e do órgão** ([ADR 095](adr/095-fuso-e-calendario-da-instalacao.md)) | **Da instalação** (Ansible): fuso, domínio e SSO. **Do órgão** (no banco, pela tela): marca e white-label (já existe o `branding`), calendário de feriados (os nacionais calculados; os estaduais e municipais cadastrados, com abrangência por unidade), numeração por série, exercício e entidade, modelos de documento e parâmetros por módulo | Nenhum fuso, feriado ou nome de órgão no código; duas instalações com marca, feriados e numeração diferentes, saídas da mesma imagem |
| 0.3 | **Cadastro único de pessoas** | Pessoa física e jurídica com validação de CPF e CNPJ, endereço com CEP e município do IBGE, contatos e papéis (servidor, fornecedor, contribuinte, cidadão). LGPD: base legal, máscara e anonimização reaproveitando o `lgpd` | Um registro serve a protocolo, compras e RH |
| 0.4 | **Tabelas nacionais** | Municípios e UFs do IBGE, CBO, CNAE, PCASP e naturezas de receita e despesa (por exercício), bancos (Febraban). Os feriados nacionais já são calculados ([ADR 095](adr/095-fuso-e-calendario-da-instalacao.md)) | Carga versionada por exercício, que chega a cada instalação com a versão e sem migração de código |
| 0.5 | **Motor de fluxo e aprovação** ([ADR 091](adr/091-motor-de-fluxo-e-aprovacao.md)) | Etapas, alçadas, prazos em dias úteis (com os feriados da 0.2), delegação e trilha na auditoria. O aprovador pode ser "a chefia imediata", resolvida pela 0.12 | Usado por férias e licenças (Fase 1) e pelo protocolo |
| 0.6 | **Documento eletrônico como serviço** | Tipos de documento (ofício, memorando, portaria, despacho) com numeração por setor e exercício, modelos, PDF/A, assinatura ICP-Brasil (PAdES, com certificado A1 e A3), carimbo do tempo e verificação pública (evolução do `signum` e de `/verificar`). Qualquer módulo emite documentos por ele | Documento assinado validado no validador do ITI |
| 0.7 | **Gerador de relatórios** | Relatórios parametrizados por módulo, exportação em PDF, CSV e XLSX, agendamento | Os relatórios exigidos na Fase 1 saem por ele |
| 0.8 | **Importador de migração** ([ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)) | Área de preparação (`staging`), mapeamento de colunas (`integracoes_depara`), normalização de documentos (CPF/CNPJ para `pessoas`), desduplicação de usuários, validação com **quarentena auditável** de datas corrompidas ou fora de faixa, conferência de totais/saldos e reexecução idempotente | Importação de exemplo de pessoas e processos de um sistema fictício, com relatório de quarentena e conferência |
| 0.9 | **Login gov.br** para o cidadão e para o servidor | O gov.br entra como provedor de identidade federado no SSO da instalação ([ADR 096](adr/096-um-sso-por-instalacao.md)): no Keycloak da instalação, ou no SSO do órgão quando é ele que autentica. A porta direta atual (`platform/govbr`) migra para esse caminho. Credencial de homologação; níveis bronze, prata e ouro | Login gov.br em homologação |
| 0.10 | **Instalações dedicadas e operação** ([ADR 094](adr/094-instalacao-dedicada-por-contratante.md), trilha C) | Uma imagem para todas as instalações (o frontend lê as URLs na execução); inventário das instalações fora do repositório público; criar uma instalação com um comando, com segredos gerados; atualizar todas para uma versão (primeiro a de teste, backup antes, parada na primeira falha); backup externo cifrado por instalação com restauração testada mensalmente; monitoramento que avise de cada instalação; SSO da instalação ([ADR 096](adr/096-um-sso-por-instalacao.md)), com um Keycloak de produção dentro dela para o órgão sem SSO, copiado e atualizado pelo mesmo comando; devolução dos dados no fim do contrato (banco, arquivos e realm) | Uma instalação nova sobe do zero com um comando, com o login funcionando; a restauração é cronometrada e documentada |
| 0.12 | **Chefia na estrutura** ([ADR 090](adr/090-chefia-na-estrutura-organizacional.md)) | Cada unidade tem titular e substituto com vigência; a chefia imediata de uma pessoa sai da lotação dela; substituição nas férias e afastamentos | "Enviar para a chefia imediata" funciona sem configurar cada fluxo |
| 0.11 | **Demonstração** (trilha D) | Município fictício com dados gerados (reaproveita `scripts/demo-data`), reconstruído com um comando | `make demo` sobe tudo do zero |

**Saída da fase:**

- **Duas instalações fictícias,** criadas por comando a partir da mesma imagem:
  - uma prefeitura com a câmara, um fundo e o RPPS como entidades, cada uma com o seu perfil e a sua numeração;
  - um órgão único (uma autarquia estadual ou um consórcio), com o SSO dentro da instalação.
- **Em cada uma:** o seu SSO, a sua marca, os seus feriados e a sua numeração.
- **Documento:** um documento assinado em ICP-Brasil e verificado.
- **Backup:** a cópia externa de cada uma restaurada, com o tempo medido.

**Ordem dentro da fase:** 0.1 → 0.10, 0.2 e 0.12 → 0.3 e 0.4 → 0.5 → 0.6, 0.7 e 0.8. A 0.9 corre em paralelo, e a 0.11 vem no fim.

- **Feitas:** a 0.1 (com `entidades.regime` da 000092), a 0.2, a 0.3 (`pessoas`), a 0.4 (`tabelas`), a 0.5 (`fluxo`), a 0.6 (`documentos`), a 0.7 (`relatorios`), a 0.8 (`importador`) e a 0.12.
- **Em andamento:** a 0.10, com as ferramentas prontas; falta ligar o backup externo e o cron do alerta.
- **Por que a 0.10 subiu:** com o ADR 094, sem ela cada instalação dedicada seria operação manual.

**Andamento da 0.1 (2026-12-01).** Detalhes nas notas de implementação do [ADR 093](adr/093-pool-e-silo-com-roteamento-por-cliente.md).

- **Feito e em produção:**
  - o schema `controle` e a resolução do cliente pelo host;
  - a trilha e a numeração por cliente;
  - a sessão amarrada ao cliente;
  - eventos, WebSocket, arquivos e busca por cliente;
  - o papel da aplicação sem `BYPASSRLS`;
  - `cliente_id` e RLS **em modo estrito** em todas as tabelas de negócio, com o teste de vazamento no CI;
  - as rotinas de segundo plano por cliente;
  - a medição de conexões sem cliente;
  - a ferramenta de clientes (provisionar, domínio, exportar, importar com conferência dos totais, apagar);
  - o operador da plataforma (papel `scap-plataforma`) para SSO, SIEM e módulos;
  - o CI rodando a suíte também com o papel da aplicação;
  - **`entidades.regime` (ADR 099, migração `000092`, concluído em 2026-12-09):** coluna com `CHECK` reversível (`up → down → up`), domínio/repositório/serviço/HTTP do IAM, OpenAPI regenerado (`504` rotas) e tela **Configuração › Organização** com seletor e exibição de regime jurídico testados.
- **Falta:**
  - **`entidade_id` próprio:** a entidade de um registro sai da unidade dele (`unidades.entidade_id` é obrigatório), e é assim que a numeração conta por entidade. Uma coluna própria só entra onde o dado não tem unidade, como a folha (Fase 3) e o orçamento (Fase 6), com essas fases.
- **Removido em 2026-12-01 (ADR 096, migração 000088):**
  - o realm por cliente (`controle.clientes.emissor_sso` e os verificadores de vários realms na API);
  - o roteamento entre bancos (`controle.roteamento`, o `Provider` e a janela só leitura);
  - o login com vários realms no frontend, que já tinha saído do roadmap.

  Cada instalação tem um emissor (`KEYCLOAK_ISSUER_URL`).

**Andamento da 0.10 (2026-12-01).** Veja a seção "Instalações dedicadas" do [DEPLOY.md](DEPLOY.md).

- **Feito:**
  - **Imagem única do frontend** (`frontend:sha-<commit>`): as URLs públicas, a CSP, o robots e o sitemap saem do `.env` da instalação na execução.
  - **Inventário fora do repositório público** (`$SCAP_INSTALACOES`), juntado ao do repositório pelo Ansible.
  - **`scripts/instalacao.sh`:** `nova`, `listar`, `implantar` e `atualizar`. `atualizar` faz backup, grava a versão, implanta e confere uma instalação por vez, a de teste primeiro, e para na primeira falha. Os segredos da instalação de referência ficam fora das dedicadas.
  - **Backup externo obrigatório:** instalação de órgão não sobe sem a cópia de fora cifrada (age), e cada uma tem a sua pasta.
  - **`ensaiar`:** restaura a cópia de fora mais recente num banco temporário e cronometra. A chave privada fica com quem opera, e o conteúdo aberto só passa por canos.
  - **`situacao`:** painel da frota com versão, serviços, idade do backup, da verificação e do ensaio, e disco; sai com 1 quando algo pede atenção. Com `--avisar <url>`, manda a tabela para um webhook (ntfy e afins); num cron, é o alerta da frota.
  - **SSO da instalação** ([ADR 096](adr/096-um-sso-por-instalacao.md)): `sso_na_instalacao: true` sobe um Keycloak de produção na VM (`docker-compose.sso.yml`). Ele usa o banco no Postgres da instalação, importa o realm `scap` sem usuários, entra no backup e na verificação semanal, e o console de administração só abre por túnel SSH.
  - **Devolução dos dados** (`instalacao.sh devolver`): pacote com o banco, o SSO, os dados abertos em CSV, os arquivos, o LEIA-ME e os hashes, cifrado para o órgão quando ele der a chave. Sem os segredos da instalação. Testado na instalação de referência (4,4 MB, 23 tabelas).
  - **Tamanho da VM:** mínimo 2 vCPU, 4 GB e 60 GB; recomendado 4 vCPU, 8 GB e 100 GB. Medido na instalação de referência.
- **Falta:**
  - a primeira instalação real com `sso_na_instalacao` (o Keycloak já sobe, importa o realm e entra no backup; falta usá-lo com um órgão);
  - o destino externo da instalação de referência (`backup_remote`, hoje vazio) e o primeiro ensaio cronometrado de verdade;
  - rever o tamanho da VM com a carga do primeiro órgão;

**Andamento da 0.2 (2026-12-01).** Veja o [ADR 095](adr/095-fuso-e-calendario-da-instalacao.md).

- **Feito:**
  - **Fuso da instalação** (`SCAP_FUSO`, `app_fuso` no Ansible) num pacote só (`internal/platform/fuso`). Saíram do código o Cuiabá fixo do protocolo e da fazenda, o Brasília do atendimento e do SQL de projetos e o UTC−3 da chefia. Um fuso inválido impede a subida.
  - **Feriados nacionais calculados** (fixos e móveis pela Páscoa, com a Consciência Negra desde 2024), somados aos cadastrados no protocolo e no atendimento.
  - **Tabela única de feriados** (`public.feriados`, migração 000087): os estaduais e municipais de todo o órgão ou de uma unidade. O protocolo e o atendimento leem e gravam nela.
  - **Tela única de feriados** (Configuração > Feriados, `feriados:manage`): o ano inteiro, com os nacionais calculados e os cadastrados, e o cadastro para todo o órgão ou para uma unidade.
  - **Parâmetros por módulo** (`internal/platform/parametros`, migração 000090, Configuração > Parâmetros): cada módulo registra os seus valores de negócio (prazos, limites, contagens), com o padrão e a faixa, e o órgão muda pela tela. O primeiro uso é o bloqueio do agendamento do protocolo (faltas e dias). Os módulos novos das Fases 1 a 7 declaram os seus do mesmo jeito.
  - **Numeração por série, exercício e escopo** (`internal/platform/numeracao`, migração 000089, tela Configuração > Numeração): o órgão escolhe se a série conta para todo o órgão, por entidade ou por unidade, e o formato. O Trâmite numera por ela, com o mesmo padrão de antes.
- **Falta:**
  - **modelos de documento:** chegam com a 0.6, que também numera por esta série.

**Andamento da 0.12 (2026-12-01).** Feito no backend e na tela de Organização (migração 000086):

- **Designação:** titular e substitutos (com ordem) por unidade e por departamento, com início, fim e ato. O banco recusa dois titulares ao mesmo tempo e a mesma pessoa duas vezes na mesma posição.
- **Histórico:** a designação que já valeu não se apaga, só se encerra; só a agendada se exclui. A auditoria guarda quem designou e quem encerrou.
- **Chefia imediata:** `GET /me/chefia` e `GET /users/{id}/chefia?data=` resolvem pela lotação principal: departamento, unidade e unidades acima. A própria pessoa nunca é chefe de si mesma, e conta desativada não chefia.
- **Substituição automática:** com o titular ausente, responde o primeiro substituto presente. A consulta de ausência é uma porta que a Fase 1 (férias e afastamentos) preenche; até lá, ninguém está ausente.
- **Permissão própria:** `chefias:manage`, que vale na área em que foi concedida.
- **Falta:** o ato emitido pelo documento eletrônico (0.6), por ora um texto. O "hoje" já segue o fuso da instalação ([ADR 095](adr/095-fuso-e-calendario-da-instalacao.md)).

## 6. Fases de produto

Cada fase termina com o módulo **completo, demonstrável e com roteiro de prova de conceito**. Os editais cobram de 85% a 100% de cada módulo ao vivo, e obrigação legal nunca pode ficar de fora ([matriz de editais](MATRIZ_EDITAIS.md)).

**Lote único:** as prefeituras licitam o conjunto administrativo e financeiro inteiro, pelo menor preço global, com a câmara e o RPPS no mesmo contrato. As fases são a ordem de construção. A venda numa prefeitura começa quando o conjunto estiver pronto (portão P5). Antes disso, os alvos são órgãos menores e editais fatiados por módulo (portão P4).

### Fase 1 — Pessoas, sem a folha

O módulo que faz todo servidor entrar no sistema todo dia. O cadastro já nasce desenhado para a folha da Fase 3 ([ADR 092](adr/092-folha-de-pagamento-no-produto.md)).

| Módulo | Escopo mínimo |
|---|---|
| Cadastro funcional | Pessoa (0.3), vínculos, cargos e funções, carreiras, regime (estatutário com RPPS; celetista e comissionado com RGPS), lotação e histórico |
| Vida funcional | Férias, licenças e afastamentos com aprovação pela chefia (0.5 e 0.12), portarias emitidas pelo documento eletrônico (0.6) |
| Frequência | Registro de ponto, espelho, abonos e homologação pela chefia; Portaria 671 para celetistas |
| Saúde e segurança do trabalho (SESMT) | ASO e exames ocupacionais, CAT, ambientes e agentes nocivos (eventos S-2210, S-2220 e S-2240 do eSocial), PCMSO e PGR, readaptação; consome entregas de EPI publicadas via outbox pelo `almoxarifado` ([ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)) |
| Requerimentos | Pedidos ao RH com formulário, fluxo e resposta |
| Desenvolvimento | Estágio probatório, avaliação e capacitação |
| Portal do servidor | Dados funcionais, férias, frequência, requerimentos e documentos; contracheque e informe de rendimentos chegam com a Fase 3 |
| Diário oficial eletrônico | Edição, assinatura ICP-Brasil (0.6), publicação e busca dos atos do município; as portarias de pessoal saem por ele |

**Por que primeiro:** é o que o servidor usa todo dia, exercita de uma vez a chefia, o fluxo, o documento e o aviso, e é a base obrigatória da folha.
**Saída:** primeiro piloto (trilha D).

**Andamento da Fase 1 (2026-12-09) — plug-ins `rh`, `frequencia` e `sesmt` + tela `/rh`:**

- **Feito:**
  - `rh` (`000098_rh.sql`, `internal/modules/rh`, `DefaultEnabled: false`): cargos com CBO, vínculos funcionais preparados para a folha da Fase 3 (RPPS/Estatutário e RGPS/CLT) e afastamentos com decisão transacional; interface web `/rh` (`frontend/src/app/(protected)/rh/page.tsx` + `rh.test.tsx`).
  - `frequencia` (`000099_frequencia.sql`, `internal/modules/frequencia`, `DependsOn: ["rh"]`): marcações de ponto (Portaria 671, NSR/REP), abonos com decisão e homologação mensal de espelhos.
  - `sesmt` (`000100_sesmt.sql`, `internal/modules/sesmt`, `DependsOn: ["rh"]`): ASO (S-2220), CAT (S-2210), ambientes/agentes nocivos (S-2240) e prontuário de entregas de EPI desacoplado do `almoxarifado`.
- **Falta na Fase 1:** demais módulos (requerimentos, desenvolvimento, portal do servidor e diário oficial). *(Interfaces web de `rh`, `frequencia` e `sesmt`, consumidor Outbox `almoxarifado → sesmt` para EPIs e emissão automática de portaria eletrônica `0.6` na aprovação de afastamentos concluídos em 2026-12-09.)*

### Fase 2 — Documentos, processo eletrônico, ouvidoria e transparência

| Módulo | Escopo mínimo para edital | Base herdada |
|---|---|---|
| Protocolo e processo eletrônico | NUP, autuação, juntada, tramitação, sigilo, despachos, documentos numerados (0.6), e-ARQ Brasil (classificação, temporalidade, eliminação), prazos e carta de serviços | `protocolos`, `tramite`, `signum`, `catalog` |
| Central de serviços institucional | O catálogo do atendimento aberto a todos os setores (RH, almoxarifado, frota, TI), com prazo e aprovação | `atendimento` |
| Ouvidoria e e-SIC | Lei 13.460 (manifestações, prazos, carta de serviços) e LAI (20 dias mais 10 de prorrogação, recursos em instâncias, relatório estatístico anual) | `contact`, `protocolos` |
| Portal da Transparência | LC 131, LAI e critérios do PNTP (Atricon), dados abertos em JSON, CSV e XML, acessibilidade e-MAG; no SIAFIC, a publicação em tempo real da execução | `transparency` |
| Controle interno | Plano anual, checklists e auditorias por processo, recomendações com prazo, parecer sobre as contas e relatório ao Tribunal de Contas | `riscos`, `auditoria` |

**Saída:** primeiro atestado de capacidade técnica.

### Fase 3 — Folha de pagamento e eSocial

A folha entra no produto ([ADR 092](adr/092-folha-de-pagamento-no-produto.md)).

- **Cálculo:** rubricas e fórmulas configuráveis pelo órgão (por entidade, quando o fundo ou a autarquia tem folha própria), folha mensal, férias, 13º, rescisão, adiantamentos e folhas complementares.
- **Previdência:** RPPS (o fundo de previdência como entidade) e RGPS.
- **Consignados:** margem consignável e arquivos das consignatárias.
- **Obrigações:** eSocial, EFD-Reinf e DCTFWeb, com os leiautes como dados versionados (0.4).
- **Pagamento:** arquivos bancários (CNAB) e o contracheque no portal do servidor.
- **Virada:** folha em paralelo com o sistema anterior, conferida rubrica por rubrica, antes de valer.

**Risco:** é o módulo mais difícil e o que mais muda, porque o leiaute do eSocial é revisto todo ano.

### Fase 4 — Gestão de bens

| Módulo | Escopo mínimo |
|---|---|
| Patrimônio | MCASP ou societário/CPC conforme `entidades.regime`: tombamento, depreciação, reavaliação, termo de responsabilidade, transferência, inventário com coletor ou app, baixa, lançamento contábil (exportado até a Fase 6) |
| Almoxarifado | Requisição com aprovação (0.5), custo médio ponderado, entrada pelo XML da NF-e, estoque mínimo, fechamento mensal; **extensão de EPI** (CA, validade, vida útil, grade de tamanhos e ficha de entrega assinada, publicando eventos para o SESMT via outbox — [ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)) |
| Frota | Veículos e maquinário pesado (hodômetro e horímetro), motoristas com CNH e exames, viagens com aprovação, diário de bordo, abastecimento, manutenção básica, multas e termos de responsabilidade |
| Oficina mecânica *(plug-in opcional `oficina`, `DependsOn: ["frota", "almoxarifado"]`)* | Ordens de serviço (OS) preventivas e corretivas, apontamento de mão de obra interna/terceiros, controle de pneus (marcação, vida útil, movimentação e recapagem), lubrificação, baterias, extintores, tacógrafos, checklists e baixa de peças do almoxarifado via porta/outbox ([ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)) |
| Reservas e portaria | Salas, equipamentos, visitantes |

**Cemitério:** jazigos, sepultamentos, exumações, concessões e taxas (cobradas pela Fase 7).

**Base herdada:** `ativos` (inventário) e `calendar`.

**Andamento da Fase 4 (2026-12-09) — plug-ins `almoxarifado`, `patrimonio`, `frota` e `oficina`:**

- **Feito (backend Microkernel, todos `DefaultEnabled: false` e com RLS estrito por `cliente_id`):**
  - `almoxarifado` (`000101_almoxarifado.sql`, `internal/modules/almoxarifado`): catálogo de itens com custo médio ponderado, movimentações (entrada com chave NF-e, saída, baixa oficina, ajuste) e extensão de EPIs (CA, validade, vida útil, entrega com baixa atômica e publicação `almoxarifado.epi.entregue` no outbox para o SESMT — ADR 099).
  - `patrimonio` (`000102_patrimonio.sql`, `internal/modules/patrimonio`): tombamento por entidade em padrão `mcasp` ou `cpc`, transferências, depreciação, reavaliação, inventário e baixa.
  - `frota` (`000103_frota.sql`, `internal/modules/frota`): veículos e maquinário pesado com hodômetro/horímetro, motoristas (CNH) e abastecimentos atualizando automaticamente o medidor.
  - `oficina` (`000104_oficina.sql`, `internal/modules/oficina`, `DependsOn: ["frota", "almoxarifado"]`): ordens de serviço preventivas/corretivas/lubrificação, apontamento de peças (publicando `oficina.os.peca_aplicada` no outbox) e mão de obra, conclusão de OS e controle de pneus (número de fogo, sulco e recapagens).
  - Migrações `000099` a `000104` testadas na ida e na volta (`up → down → up`), contrato OpenAPI sincronizado (**574 rotas**), tipos do frontend regenerados e testes de integração HTTP/Kernel verdes.
- **Falta na Fase 4:** reservas/portaria e cemitério. *(Interfaces web de `almoxarifado`, `patrimonio`, `frota` e `oficina` com selects relacionais e pré-preenchimento por `entidades.regime`, além dos consumidores Outbox `almoxarifado → sesmt` e `oficina → almoxarifado`, concluídos em 2026-12-09.)*

### Fase 5 — Compras, licitações e contratos

Perfis de contratação configuráveis via motor de fluxo (0.5) e parâmetros (0.2), conforme `entidades.regime` ([ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)):
- **Lei 14.133/2021** (administração direta/autarquias): PCA, DFD, ETP, TR, pesquisa de preços, registro de preços, dispensa eletrônica e **envio ao PNCP** pela API oficial;
- **Lei 13.303/2016** (empresas estatais): regulamento próprio, termos de referência, lotes, ordens de fornecimento e medições de itens/contratos;
- **Compras privadas**: requisição, cotação de preços, aprovação por alçada e ordem de fornecimento;
- **Contratos** (comum aos perfis): gestão, fiscalização, medições, aditivos e apostilamentos.

**Banco de preços:** pesquisa de preços com o histórico do próprio órgão, do PNCP e de outras fontes públicas, para o ETP e o TR.

**Convênios e transferências:** recebidas (Transferegov, estaduais) e concedidas (subvenções e termos com OSC da Lei 13.019), com plano de trabalho, contrapartida, execução e prestação de contas, e o controle das emendas parlamentares.

**Base herdada:** `contratos`.

**Andamento da Fase 5 (2026-12-09) — plug-in `compras`:**

- **Feito:** migração `000106_compras.sql` (`compras_requisicoes`, `compras_cotacoes`, `compras_ordens`, `compras_medicoes` com RLS estrito por `cliente_id`, testada `0 → 106 → 0 → 106`); plug-in Microkernel `internal/modules/compras` (`DefaultEnabled: false`, permissões `compras:read`, `compras:manage`, `compras:aprovar`) com perfis `lei_14133`, `lei_13303` e `privado`, segregação de aprovação (solicitante não aprova a própria requisição), ordens numeradas pela série `compras.ordem` (`platform/numeracao`), medições com trava de saldo e publicação `compras.medicao.aprovada` no outbox; interface web `/compras` + testes Go (`module_compras_http_test.go`, dono e `scap_app`) e Vitest verdes.
- **Falta na Fase 5:** integração direta com a API oficial do PNCP, banco de preços histórico, pregão/dispensa eletrônica completa e convênios/Transferegov.

### Fase 6 — Finanças (núcleo contábil/financeiro + SIAFIC ou societário)

Núcleo agnóstico de partidas dobradas, plano de contas configurável, contas a pagar e a receber, tesouraria e conciliação bancária, acoplado a dois pacotes regulatórios conforme `entidades.regime` ([ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)):

- **Pacote Público (`siafic_pcasp` — Decreto nº 10.540/2020, [ADR 097](adr/097-escopo-do-produto-e-siafic-unico.md)):** SIAFIC único por ente (prefeitura, câmara, autarquias, fundos e RPPS com perfis por unidade gestora), PPA/LDO/LOA, PCASP, empenho/liquidação/pagamento (inclusive empenho da folha), MSC/RREO/RGF para SICONFI, SIOPE, SIOPS, **layout do TCE-MT (APLIC)**, gestão do RPPS (DIPR, DAIR, CADPREV) e gestão de custos (NBC TSP 34).
- **Pacote Societário/Fiscal (`societario_fiscal` — empresas estatais e organizações privadas):** plano de contas societário (CPC/IFRS), DRE, balancete, contas a pagar/receber e fluxo de caixa independentes de LOA, e integração fiscal (NF-e/NFS-e/SPED) por API via módulo `integracoes`/`egress`.
- **Integração:** recebe os lançamentos das Fases 3 a 5 pelo outbox transacional.

**Saída:** fecha o lote integrado.

**Andamento da Fase 6 (2026-12-09) — plug-in `financeiro`:**

- **Feito:** migração `000107_financeiro.sql` (`fin_contas_bancarias`, `fin_plano_contas`, `fin_titulos`, `fin_baixas`, `fin_lancamentos`, `fin_lancamento_itens` com RLS estrito por `cliente_id`, testada `0 → 107 → 0 → 107`); plug-in Microkernel `internal/modules/financeiro` (`DefaultEnabled: false`, permissões `financeiro:read`, `financeiro:manage`, `financeiro:pagar`) com tesouraria/baixas atômicas (trava de saldo bancário e saldo do título), plano de contas PCASP/CPC, partidas dobradas estritas (`SUM(debito) == SUM(credito)`, apenas contas analíticas) e consumidor Outbox `nova.financeiro.compras` gerando título a pagar a partir de `compras.medicao.aprovada`; interface web `/financeiro` + testes Go (`module_financeiro_http_test.go`, dono e `scap_app`) e Vitest verdes.
- **Falta na Fase 6:** pacotes regulatórios completos (`siafic_pcasp` — LOA/empenho/SICONFI/TCE-MT APLIC; `societario_fiscal` — DRE/balancete/SPED/NF-e).

### Fase 7 — Tributação (só prefeituras)

- **Impostos e taxas:** IPTU, ISS, ITBI e taxas.
- **Cadastros:** imobiliário (com o geoprocessamento) e econômico.
- **Cobrança:** dívida ativa, protesto e execução fiscal, com a procuradoria (processos judiciais, prazos e cálculo de honorários).
- **Portal do contribuinte:** segunda via de guias, certidão negativa, consulta de débitos, ITBI e parcelamento online.
- **Fiscalização e licenciamento:** alvará de funcionamento, vigilância sanitária, posturas, autos de infração e notificações.
- **Obras e urbanismo:** aprovação de projetos, alvará de construção, habite-se e uso do solo.
- **Nota fiscal:** **NFS-e no padrão nacional**.
- **Reforma tributária:** transição para IBS e CBS.

### Fase 8 — Outros estados

Layouts dos outros Tribunais de Contas, um estado por vez, a partir da demanda comercial.

### Fora do SCAP — sistemas independentes

Não entram nas fases acima ([ADR 097](adr/097-escopo-do-produto-e-siafic-unico.md)). São produtos à parte, que podem reaproveitar a plataforma (instalação dedicada, SSO, auditoria, documento eletrônico) e se integram ao SCAP por API:

| Sistema | Fica nele | Fica no SCAP |
|---|---|---|
| Saúde | Prontuário, regulação, farmácia e integração com o e-SUS | Servidores e folha, execução do fundo de saúde, compras, almoxarifado e frota |
| Educação | Gestão escolar, matrícula, merenda, transporte escolar e Educacenso | Servidores e folha, execução do FUNDEB, compras, almoxarifado e frota |
| Assistência social | Prontuário SUAS, benefícios e CadÚnico | Servidores e folha, execução do fundo de assistência, compras |
| Câmara de vereadores | Processo legislativo (proposições, tramitação, votação e sessões) e, se quiser, protocolo e RH próprios | Orçamento, contabilidade e tesouraria da câmara, no SIAFIC do município |

### Transversal — em todas as fases

Aplicativo de celular (o PWA já existe), relatórios pelo gerador da 0.7, importação do sistema anterior pelo importador da 0.8 e **painéis gerenciais** (o "portal do gestor" dos editais): indicadores de cada fase num painel para o prefeito e os secretários. Os módulos complementares (serviços de TI, colaboração e comunicação) seguem ativáveis por instalação ([ADR 088](adr/088-modulos-ativaveis-por-instalacao.md)).

## 7. Marcos e portões

| Portão | Condição | Libera |
|---|---|---|
| **P0 — Jurídico** | Parecer escrito sobre propriedade e impedimento | Qualquer contato comercial ou proposta |
| **P1 — Fundação** | Saída da Fase 0 | Início da Fase 1 |
| **P2 — Empresa** | CNPJ, certidões e contrato-modelo (trilha B) | Participar de licitação |
| **P3 — Piloto** | Fases 1 e 2 em produção num cliente, com SLA | Atestado de capacidade técnica |
| **P4 — Lote parcial** | Fases 1, 2, 4 e 5 com atestados | Disputar órgãos menores (consórcio, autarquia) e editais fatiados por módulo |
| **P5 — Lote integrado** | Fases 3 e 6 | Disputar o "sistema integrado de gestão pública" |

## 8. Riscos

| Risco | Efeito | Resposta |
|---|---|---|
| Parecer jurídico desfavorável | O produto pode não ser do autor, ou não pode ser vendido ao órgão de origem | P0 antes de qualquer venda; o repositório é público, então avaliar torná-lo privado até o parecer |
| Tamanho (uma pessoa com IA contra fornecedores com centenas de desenvolvedores) | Folha e contabilidade levam anos cada uma | Entrar pelos nichos (Fases 1 a 3); não prometer o lote integrado antes de P5 |
| A legislação muda todo ano (eSocial, TCE, reforma tributária) | Manutenção contínua | Tabelas e leiautes como dados versionados (0.4); testes com arquivos oficiais de exemplo |
| Vazamento de dados entre clientes | Incidente LGPD e perda de contrato | Instalação dedicada por contratante (ADR 094); RLS no banco mais teste de vazamento no CI (0.1) como segunda barreira |
| Prova de conceito pede de 90% a 100% dos requisitos ao vivo | Desclassificação | Ambiente de demonstração (0.11) e roteiro por edital |
| Operação de uma pessoa só, multiplicada pelo número de instalações | SLA que não se cumpre; instalações esquecidas numa versão antiga | Cada operação é um comando para todas (0.10); painel `situacao` com alerta; a instalação de teste recebe cada versão primeiro; no médio prazo, parceiro de suporte |
| SSO da instalação fora do ar | Ninguém daquele órgão entra | Falha isolada num órgão só (ADR 096); login local de contingência; o Keycloak da instalação no painel e no backup |
| Lote único pelo menor preço global, com prova de conceito de 85% a 100% | Não se vende uma prefeitura com parte dos módulos | Construir o conjunto inteiro antes de disputar prefeituras (P5); entrar por consórcios, autarquias e editais fatiados (P4); [matriz de editais](MATRIZ_EDITAIS.md) a cada novo edital |
| Edital que junta, num lote só, a gestão administrativa e saúde ou educação (visto em Campo Bom e Ouro Fino) | O SCAP sozinho não atende o lote (ADR 097) | Matriz de editais antes de priorizar; consórcio ou parceria com o fornecedor do sistema independente, quando o edital permitir |
| Leitura do SIAFIC sobre a câmara diferente da nossa | A câmara exige o próprio sistema contábil, ou o Tribunal de Contas recusa | Confirmar no parecer (P0) e com um contador público antes de vender; o modelo de entidades atende os dois caminhos |
| Custo de uma VM por município pequeno | Proposta cara para quem tem poucos servidores | Tamanho mínimo medido (0.10); o modo compartilhado como saída para quem não paga a VM |

## 9. Decisões pendentes

1. Confirmar que a integração com os órgãos de controle volta ao escopo (ADR 086, item 5).
2. Repositório público ou privado até o parecer jurídico.
3. Destino do módulo `fazenda`.
4. Hospedagem: provedor no Brasil para as instalações hospedadas por nós (o modelo, instalação dedicada, foi decidido no ADR 094).
5. Confirmar no parecer e com um contador público o enquadramento da câmara e das autarquias no SIAFIC único (ADR 097).
6. Órgão pequeno sem SSO: sempre o Keycloak da instalação, ou o login local até ele pedir SSO (o ADR 096 permite os dois).

**Decididas em 2026-11-30:** chefia na estrutura e motor de fluxo (ADRs 090 e 091); banco em pool e silo com RLS e roteamento por cliente (ADR 093, com o modelo padrão revisto pelo 094); público com prefeitura e órgão único (ADR 089); folha no produto (ADR 092); Pessoas antes de compras e finanças (seção 6); módulos herdados ativáveis por instalação (ADR 088).

**Decididas em 2026-12-01:**

- instalação dedicada por contratante como padrão (ADR 094);
- fuso e calendário da instalação (ADR 095);
- um SSO por instalação (ADR 096);
- saúde, educação, assistência social e câmara como sistemas independentes, e SIAFIC único do ente no SCAP (ADR 097).

**Decididas em 2026-12-09:**

- regime jurídico da entidade (`entidades.regime`), plug-in opcional `oficina` (`DependsOn: ["frota", "almoxarifado"]`), gestão de EPIs integrada via outbox entre `almoxarifado` e `sesmt`, perfis de contratação (Lei 14.133, Lei 13.303 e compras privadas), núcleo financeiro/contábil desacoplado (`siafic_pcasp` / `societario_fiscal`) e quarentena no importador 0.8 ([ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md)).

## 10. Próximos passos

1. **Produção:** implantar a tela de feriados, a devolução dos dados e os parâmetros (migração 90).
2. **Editais:** a [primeira matriz](MATRIZ_EDITAIS.md) tem três editais (SP, RS e MG). Falta ler de três a cinco de Mato Grosso (leiaute APLIC) e um de consórcio ou autarquia, o caminho de entrada.
3. **0.10:** fechar a operação das instalações:
   - o destino externo do backup da referência e o primeiro ensaio (depende do destino que o responsável escolher);
   - o cron do alerta da frota na máquina de quem opera, com o tópico escolhido.
4. **0.3 e 0.4:** o cadastro único de pessoas e as tabelas nacionais, que a Fase 1 e a folha usam.
5. **0.5:** o motor de fluxo, sobre o calendário da 0.2 e a chefia da 0.12. Depois vem a Fase 1, com férias e licenças como primeiro módulo novo.
6. **Trilha B:** marcar a consulta com o advogado (P0), já com a questão do SIAFIC da câmara (ADR 097).
