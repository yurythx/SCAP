# Ponto de virada: de sistema da prefeitura a produto de gestão pública

- **Data:** 2026-11-30
- **Marco no Git:** tag `ponto-de-virada`, que aponta para o commit deste documento
- **Decisão registrada em:** [ADR 086](adr/086-ponto-de-virada-produto-de-gestao-publica.md)

## 1. A decisão

Até esta data, o Projeto Nova v2 era o sistema interno de uma prefeitura: gestão de serviços de TI, protocolo, trâmite e módulos de apoio, em produção numa VM da própria prefeitura.

A partir desta data, a premissa é outra:

> **A aplicação faz tudo do zero. Cada módulo é completo. Quando o produto estiver consolidado, o objetivo é participar de licitações e oferecê-lo à gestão pública.**

O trabalho continua **num novo repositório e num novo projeto**. Este repositório fica como está: a versão em produção na prefeitura e a fonte de onde o novo projeto aproveita o que já existe.

## 2. Onde o sistema estava na virada

### Engenharia (o que já está no nível de produto)

- **Backend:** Go 1.26 (chi, pgx, goose), com núcleo de módulos ligáveis (kernel/modkit), outbox de eventos, auditoria à prova de alteração, permissão com escopo e herança por unidade, erros RFC 7807, limite de requisições e idempotência.
- **Frontend:** Next.js com Tailwind 4, SWR e vitest. Acessibilidade e-MAG e WCAG documentada (VPAT).
- **Qualidade:**
  - catraca de cobertura de 100% nos módulos críticos;
  - staticcheck e gosec no CI;
  - migrações testadas na ida e na volta (76 no total);
  - 85 ADRs;
  - regras de negócio em `docs/REGRAS_DE_NEGOCIO.md`.
- **Conformidade:**
  - LGPD: pedidos dos titulares, anonimização e modelo de RIPD;
  - LAI e LC 131: pacote `transparency`, com dados abertos em JSON, CSV e XML;
  - porta do login gov.br para o cidadão (pacote `govbr`, ainda sem credencial configurada);
  - roadmap de conformidade e dossiê.

### Módulos existentes

| Grupo | Módulos |
|---|---|
| Serviços de TI | atendimento, problemas, mudanças, ocorrências, ativos (com inventário), riscos, contratos |
| Processo e cidadão | protocolos (carta de serviços, formulários, mesa, prazos com feriados, conversa com o cidadão, relatórios), trâmite (processo numerado, sigilo em três níveis, tramitação), signum (assinatura com nova autenticação e hash), fazenda |
| Colaboração | mercurio (chat), quadros, projetos, wiki, blog, calendar, directory, busca, files, cofre |
| Plataforma | iam, auditoria, integracoes, egress, canais (e-mail e WhatsApp), notificações |

### Limites que a nova premissa expõe

- **Uma única organização:** o esquema do banco é de uma prefeitura só. Não há entidade, município nem isolamento de dados por cliente.
- **Integração fora do escopo:** decisão anterior, incompatível com a venda (ver seção 4).
- **Infraestrutura de uma VM só:** o backup fica no mesmo disco, não há homologação separada e não há réplica.
- **Assinatura sem ICP-Brasil, numeração sem NUP e sem gestão arquivística (e-ARQ).**

## 3. O que um produto de gestão pública precisa ter

Editais de "sistema integrado de gestão pública" normalmente agrupam estes módulos num lote. A coluna "Na virada" diz o que o sistema já tinha nesta data.

| Área | Módulo | Exigências centrais | Na virada |
|---|---|---|---|
| Administração | Protocolo e processo eletrônico | NUP, assinatura ICP-Brasil, e-ARQ Brasil, temporalidade, PDF/A | Parcial |
| | Patrimônio | MCASP: tombamento, depreciação, reavaliação, termo de responsabilidade, inventário, baixa, lançamento contábil automático | Parcial (ativos de TI) |
| | Almoxarifado | Requisição com aprovação, custo médio ponderado, importação do XML da NF-e, estoque mínimo, fechamento mensal | Não existe |
| | Frota | Veículos, motoristas (CNH), viagens com aprovação, diário de bordo, abastecimento, manutenção, multas | Não existe |
| | Compras, licitações e contratos | Lei 14.133 (PCA, DFD, ETP, TR, pesquisa de preços, registro de preços, dispensa eletrônica), fiscalização e aditivos, **envio ao PNCP** | Contratos parcial |
| | Reservas e portaria | Salas, equipamentos, visitantes | Não existe (a agenda ajuda) |
| Pessoas | RH e folha de pagamento | Cadastro funcional, **eSocial**, EFD-Reinf, DCTFWeb, cálculo de folha, férias, 13º, rescisão, consignados, previdência própria e geral, contracheque, ponto (Portaria 671 para celetistas), estágio probatório, capacitação | Não existe |
| Finanças | Orçamento | PPA, LDO e LOA; PCASP; naturezas de receita e despesa | Não existe |
| | Contabilidade e tesouraria | MSC, RREO e RGF (LRF) para o **SICONFI**, SIOPE e SIOPS, **layouts do Tribunal de Contas** (MT: APLIC) | Não existe |
| | Tributação | IPTU, ISS, ITBI, taxas, dívida ativa, **NFS-e no padrão nacional**, transição da reforma tributária (IBS e CBS) | Não existe |
| Cidadão | Portal da Transparência | LC 131, LAI, critérios do PNTP (Atricon) | Base de dados abertos |
| | Ouvidoria e e-SIC | Lei 13.460 e LAI (20 dias mais 10 de prorrogação) | Não existe |

O SUAP serve de referência para a parte administrativa. O lote integrado de uma prefeitura pede mais: contabilidade, folha e tributação.

### Exigências do produto (comuns a todos os módulos)

1. **Várias entidades e vários municípios** (prefeitura, câmara, fundos, autarquias, regime próprio de previdência), com isolamento de dados.
2. **Cadastro único de pessoas** físicas e jurídicas: o mesmo registro serve ao servidor, ao fornecedor e ao contribuinte.
3. **Tabelas nacionais** já carregadas: PCASP, naturezas de receita e despesa, CBO, CNAE, municípios do IBGE.
4. **Regras configuráveis** por cliente, sem código: fluxos, modelos de documento, numeração, tabelas.
5. **Migração de dados** do sistema anterior, com importadores e conferência. Todo edital exige.
6. **Prova de conceito:** ambiente de demonstração e roteiro, porque os editais pedem de 90% a 100% dos requisitos funcionando ao vivo.
7. **Assinatura ICP-Brasil e login gov.br**, também para o servidor.
8. **Gerador de relatórios** e exportação em PDF, CSV e XLSX.
9. **Hospedagem profissional:**
   - data center no Brasil;
   - backup externo com restauração testada;
   - disponibilidade em contrato;
   - homologação separada;
   - teste de invasão;
   - LGPD com encarregado de dados.
10. **Operação:**
    - central de suporte com prazo de atendimento;
    - manuais;
    - treinamento;
    - plano de implantação.

### Exigências da empresa

- CNPJ com CNAE de software, certidões negativas e qualificação econômico-financeira (patrimônio líquido ou capital mínimo, conforme o edital).
- **Atestados de capacidade técnica**, emitidos por clientes. O primeiro cliente é o passo mais difícil.
- ⚠️ **Questão jurídica antes de tudo.** Se o autor é servidor do órgão onde o sistema foi desenvolvido, um advogado precisa avaliar dois pontos antes de qualquer venda. A resposta define de quem é o produto.
  - **Propriedade do software:** a Lei 9.609/98, art. 4º, diz que o software feito no exercício da função pertence ao empregador.
  - **Impedimento:** a Lei 14.133/21, art. 9º, impede servidor de participar de licitação do órgão a que está vinculado.

## 4. Decisões que mudam com a virada

| Antes | Depois |
|---|---|
| Uma prefeitura | Várias entidades e municípios desde a fundação |
| "Cidadão e integração ficam de fora"; SEI usado em paralelo | **Integração obrigatória:** eSocial, PNCP, SICONFI, Tribunal de Contas, NFS-e, gov.br e ICP-Brasil *(pendente de confirmação)* |
| Regras escritas no código para a prefeitura | Regras e cadastros configuráveis por cliente |
| Você opera | Uma empresa implanta, migra, treina e dá suporte |
| Backup no disco da VM | Backup externo testado, homologação e disponibilidade em contrato |

## 5. Tamanho e estratégia

Os fornecedores tradicionais do setor têm centenas de desenvolvedores e décadas de manutenção, porque a legislação muda todo ano: leiaute do eSocial, layouts do Tribunal de Contas, reforma tributária. No ritmo de uma pessoa com IA, contabilidade e folha levam **anos cada uma**.

**Estratégia:** entrar no mercado pelos **nichos que as prefeituras licitam separadamente** e crescer até o lote integrado. Cada fase precisa resultar em algo que se possa vender e atestar.

## 6. Roadmap do novo projeto

| Fase | Conteúdo | Por quê |
|---|---|---|
| **0. Fundação de produto** | Várias entidades e municípios; cadastro único de pessoas; tabelas nacionais; aprovação reutilizável; PDF com assinatura ICP-Brasil; importador de migração; gerador de relatórios; backup externo e homologação | Tudo depende dela, e corrigir depois sai caro |
| **1. Primeiro nicho** | Processo eletrônico completo (NUP, e-ARQ), Ouvidoria e e-SIC, Portal da Transparência | Metade já existe, são licitados separadamente, têm pouca exigência contábil e o PNTP pressiona as prefeituras |
| **2. Gestão de bens** | Patrimônio, Almoxarifado, Frota, Reservas e portaria, exportando os lançamentos para a contabilidade até a Fase 5 | Licitados separadamente e reaproveitam o módulo de ativos |
| **3. Compras** | Lei 14.133 completa, contratos e PNCP | Obrigatório e com muita demanda |
| **4. Pessoas** | RH, folha e eSocial | O mais difícil e o que mais muda |
| **5. Finanças** | Orçamento, contabilidade, tesouraria, LRF, SICONFI, TCE-MT | Fecha o lote integrado |
| **6. Tributação** | IPTU, ISS, ITBI, NFS-e nacional, dívida ativa | |
| **7. Outros estados** | Layouts de outros Tribunais de Contas | Cada estado tem o seu |

## 7. O que levar para o novo repositório

**Levar (já está no nível de produto):**

- **Núcleo de módulos:**
  - kernel e modkit com o grafo de módulos;
  - outbox, auditoria, IAM com escopo e herança;
  - LGPD, `transparency`, `govbr`;
  - limite de requisições, idempotência, canais, notificações, armazenamento.
- **Convenções:**
  - catraca de cobertura de 100%;
  - ADR para cada decisão e regras de negócio documentadas na mesma mudança;
  - RFC 7807, OpenAPI gerado e cliente do frontend gerado;
  - staticcheck e gosec;
  - migração testada na ida e na volta.
- **Módulos como ponto de partida:** protocolos, trâmite, signum, ativos (base do patrimônio) e contratos (base de compras).

**Refazer na fundação:**

- **Entidade e município no esquema desde a primeira migração**, com isolamento garantido no banco (por exemplo, row-level security) e não só no código.
- Nada com nome, sigla ou fuso fixo de uma prefeitura: marca, fuso, feriados e numeração passam a ser configuração do cliente.
- Ambientes de desenvolvimento, homologação e produção, mais backup externo, desde o início.

**Deixar de fora do produto principal (ou como opcional):**

- Os módulos de serviços de TI (atendimento, problemas, mudanças) e a colaboração (blog, quadros, mercurio) não estão nos editais de gestão pública. Podem virar um produto à parte.

## 8. Pendências abertas na virada

1. Confirmar que a integração (eSocial, PNCP, SICONFI, Tribunal de Contas, NFS-e) volta ao escopo.
2. Consultar um advogado sobre a propriedade do software e o impedimento de licitar (seção 3).
3. Começar a Fase 0 pelo suporte a várias entidades e municípios.
4. Neste repositório: cadastrar os feriados de 2026 e 2027, decidir o agendamento do protocolo e configurar o backup externo da produção.
5. Segurança: apagar da Área de Trabalho o arquivo `senhas .env.txt`, que tem senhas em texto puro.
