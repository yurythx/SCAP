# 099 — Regime jurídico da entidade e extensões operacionais no microkernel

- **Status:** Aceito (item 1 — `entidades.regime`, migração `000092` — implementado e testado em 2026-12-09)
- **Data:** 2026-12-09
- **Relacionado:** [ADR 008](008-kernel-grafo-de-modulos-e-estrategia-de-testes.md) (grafo de módulos), [ADR 016](016-camada-de-aplicacao-e-transacoes.md) (camada de aplicação e outbox), [ADR 088](088-modulos-ativaveis-por-instalacao.md) (módulos ativáveis), [ADR 089](089-publico-e-modelo-de-cliente.md) (cliente e entidade), [ADR 091](091-motor-de-fluxo-e-aprovacao.md) (motor de fluxo), [ADR 092](092-folha-de-pagamento-no-produto.md) (folha), [ADR 097](097-escopo-do-produto-e-siafic-unico.md) (SIAFIC único), [ADR 098](098-cadastro-unico-de-pessoas.md) (cadastro único de pessoas), [Roadmap do SCAP](../ROADMAP_SCAP.md)

## Contexto

O [ADR 089](089-publico-e-modelo-de-cliente.md) estruturou o SCAP em `Cliente > Entidade > Unidade > Departamento`, mas assumiu que toda entidade é pessoa jurídica de direito público (prefeitura, câmara, autarquia, fundo ou RPPS), sujeita ao PCASP/SIAFIC e à Lei 14.133/2021.

Na prática, o mesmo ecossistema institucional — e a proposta de um produto genérico aplicável a qualquer organização — também precisa atender **empresas públicas, sociedades de economia mista e entidades de direito privado**, que operam sob regras distintas:

- vínculo trabalhista majoritariamente **CLT/RGPS** (com controle rigoroso de SESMT e entrega de **EPIs** com CA, validade e grade de tamanhos);
- contratações sob a **Lei 13.303/2016** (estatuto das estatais) ou compras privadas por cotação e alçada, além da Lei 14.133/2021;
- **contabilidade societária** (CPC/IFRS), contas a pagar e a receber e escrituração fiscal, sem depender de execução orçamentária por LOA/empenho;
- operação pesada de **frota, maquinário e oficina mecânica** (ordens de serviço de manutenção, controle de pneus, lubrificação, horímetro/hodômetro e baixa de peças do almoxarifado), também recorrente em secretarias de obras e autarquias.

Sem parametrizar o regime da entidade na fundação (Fase 0) e sem respeitar o isolamento de plug-ins do microkernel, esses requisitos acabariam virando exceções espalhadas no código ou bifurcações incompatíveis entre instalações.

## Decisão

### 1. Regime jurídico como atributo de `public.entidades` (Fase 0, evolução da 0.1)

A tabela `public.entidades` ganha a coluna `regime` (com valor padrão `administracao_direta` para compatibilidade com bancos existentes):

| Valor | Aplicação | Regras ativadas por padrão |
|---|---|---|
| `administracao_direta` | Prefeitura, câmara, fundos | SIAFIC/PCASP, Lei 14.133, PNCP, RPPS/RGPS, tributação (se esfera municipal) |
| `autarquia_fundacao` | Autarquia, fundação pública, consórcio, RPPS | SIAFIC/PCASP, Lei 14.133, PNCP, RPPS/RGPS |
| `empresa_estatal` | Empresa pública e sociedade de economia mista | CLT/RGPS, Lei 13.303 (com opção de Lei 14.133), contabilidade societária, contas a pagar/receber, fiscal |
| `organizacao_privada` | Entidades privadas, fundações privadas e OSC | CLT/RGPS, compras privadas por alçada, contabilidade societária, contas a pagar/receber, fiscal |

- O regime é lido pelos plug-ins por meio de **porta de plataforma** (sem importar o pacote do IAM) e combinado com **parâmetros por módulo** (`internal/platform/parametros`, entrega `0.2`). Nenhuma regra de negócio verifica nome ou sigla de organização.
- O [ADR 097](097-escopo-do-produto-e-siafic-unico.md) (SIAFIC único por ente) continua integralmente válido para `administracao_direta` e `autarquia_fundacao`, e é opcional para `empresa_estatal` dependente/não dependente conforme enquadramento contábil.

### 2. Extensões operacionais no padrão Microkernel (`kernel.Plugin`)

Toda nova capacidade operacional segue estritamente o [Guia de Módulos](../GUIDE_MODULOS.md): plug-in em `internal/modules/<nome>` com camadas `domain`, `application`, `infrastructure` e `transport`, `DefaultEnabled: false` no `Manifest`, RLS por `cliente_id`, transação atômica (`database.WithTx` + outbox + auditoria) e comunicação entre módulos **apenas por portas no domínio ou eventos via Transactional Outbox** (nunca importando outro plug-in).

1. **Oficina mecânica e manutenção de frota pesada (plug-in `oficina`, Fase 4):**
   - Plug-in opcional (`DefaultEnabled: false`) com `DependsOn: ["frota", "almoxarifado"]` no `Manifest` do Kernel ([ADR 008](008-kernel-grafo-de-modulos-e-estrategia-de-testes.md)).
   - Órgãos sem oficina própria mantêm o plug-in desligado (rotas respondem `404 MODULE_DISABLED`).
   - Quando ligado, entrega: ordens de serviço (OS) preventivas e corretivas para veículos e maquinário (hodômetro e horímetro), apontamento de mão de obra interna/terceiros, controle de pneus (marcação, vida útil, movimentação e recapagem), lubrificação, baterias, extintores, tacógrafos, checklists e requisição/baixa de peças no `almoxarifado` via porta/outbox.
2. **Gestão de EPIs na fronteira `almoxarifado` ↔ `sesmt` (Fases 1 e 4):**
   - No plug-in `almoxarifado` (Fase 4): extensão de item de estoque para EPI (Certificado de Aprovação — CA, validade do CA, vida útil, grade de tamanhos e controle de devolução), com ficha de entrega assinada pelo serviço de documento eletrônico (`0.6`).
   - No plug-in `sesmt` (Fase 1): consome eventos de entrega/substituição/devolução publicados no outbox pelo `almoxarifado` para compor o prontuário ocupacional e os eventos SST do eSocial (`S-2240`), sem acoplamento direto entre os pacotes.
3. **Perfis de contratação configuráveis no plug-in `compras` (Fase 5):**
   - O rito de contratação (etapas, documentos obrigatórios e alçadas) é configurado pelo motor de fluxo (`0.5`, [ADR 091](091-motor-de-fluxo-e-aprovacao.md)) e por `platform/parametros`, suportando três perfis na mesma base: **Lei 14.133/2021** (com envio ao PNCP), **Lei 13.303/2016** (estatais, com termos de referência, ordens de fornecimento e medições de itens) e **compras privadas** (requisição, cotação e aprovação por alçada).
4. **Núcleo financeiro/contábil desacoplado do pacote regulatório (Fase 6):**
   - O núcleo financeiro/contábil modela **plano de contas configurável, lançamentos por partidas dobradas, contas a pagar/receber, tesouraria e conciliação bancária** de forma agnóstica ao regime.
   - Sobre esse núcleo, dois pacotes ativáveis conforme `entidades.regime`:
     - **Público (`siafic_pcasp`):** PPA/LDO/LOA, PCASP, empenho/liquidação/pagamento, SICONFI, SIOPE, SIOPS e layouts de Tribunal de Contas (ex.: TCE-MT APLIC).
     - **Societário/Fiscal (`societario_fiscal`):** plano de contas societário (CPC/IFRS), DRE, balancete, títulos a pagar/receber independentes de dotação orçamentária e integração fiscal (NF-e/NFS-e/SPED) via módulo `integracoes` / `egress` ou provedor fiscal externo por API.
5. **Regras de saneamento e quarentena no Importador de Migração (entrega `0.8`):**
   - Todo conector de migração de sistemas legados grava primeiro em área de preparação (`staging`), aplica normalização de documentos (CPF/CNPJ apenas dígitos para `public.pessoas`, [ADR 098](098-cadastro-unico-de-pessoas.md)), desduplicação de contas de acesso, validação de faixas plausíveis de datas (enviando registros com datas corrompidas ou fora de faixa para **quarentena auditável** em vez de abortar ou contaminar o banco) e conferência de totais/saldos antes da efetivação idempotente.

## Consequências

- **Produto genuinamente multi-instituição:** o SCAP passa a atender prefeituras, câmaras, autarquias, consórcios, empresas estatais e organizações privadas a partir da **mesma imagem**, sem forks por cliente.
- **Preservação do microkernel:** recursos pesados de nicho (como `oficina` ou pacotes contábeis societários/públicos) ficam isolados em plug-ins desligados por padrão (`DefaultEnabled: false`), controlados pelo grafo de dependências do Kernel.
- **Menor risco em migrações legadas:** a quarentena e a conferência de saldos na entrega `0.8` protegem o banco do SCAP contra inconsistências históricas típicas de ERPs legados (datas inválidas, logins duplicados, fechamentos mensais pendentes).
- **Custo controlado na Fase 0:** adicionar `entidades.regime` agora é uma migração pequena com default seguro; deixar para depois exigiria revisar cada módulo das Fases 1 a 6.
