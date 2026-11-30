# Roadmap do SCAP — Sistema Central de Administração Pública

- **Início:** 2026-11-30
- **Origem:** [Ponto de virada](PONTO_DE_VIRADA.md) e [ADR 086](adr/086-ponto-de-virada-produto-de-gestao-publica.md)
- **Repositório:** `github.com/yurythx/scap` (público)
- **Revisão:** este documento muda a cada fase concluída. Cada decisão que ele pede vira um ADR.

## 1. O que é o SCAP

**SCAP** significa **Sistema Central de Administração Pública**: um sistema de gestão pública para prefeituras e para as entidades ligadas a elas: câmara, fundos, autarquias e regime próprio de previdência. Ele atende vários municípios na mesma instalação e é vendido por licitação.

**Princípios:**

1. **Vários clientes desde a primeira migração.** Município e entidade estão em todas as tabelas de negócio, e o isolamento é garantido pelo banco, não só pelo código.
2. **Nada fixo de um cliente.** Marca, fuso, feriados, numeração, fluxos, modelos de documento e tabelas são configuração.
3. **Cada módulo é completo.** Ele não depende de outro sistema que o cliente já tenha, e cada fase entrega algo que se pode vender e atestar.
4. **A integração com os órgãos de controle faz parte do produto:** eSocial, PNCP, SICONFI, Tribunal de Contas, NFS-e, gov.br e ICP-Brasil. *(Pendente de confirmação, conforme o ADR 086.)*
5. **As convenções do Nova v2 continuam:**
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
| **Fica no núcleo** | Plataforma: kernel e modkit, outbox, audit, iam, localauth, auth, lgpd, transparency, govbr, ratelimit, idempotency, storage, notificacoes, canais, mail, search e typesense, secretcrypto, telemetry e metrics, branding; módulos `iam`, `auditoria` e `quadros` (colunas personalizadas, [ADR 088](adr/088-poda-dos-modulos-de-ti.md)) | Vira multi-cliente na Fase 0 |
| **Base de módulo do produto** | `protocolos` (5,1 mil linhas), `tramite`, `signum`, `ativos`, `contratos`, `calendar` (base de reservas), `files`, `busca`, `directory`, `catalog` (carta de serviços), `contact` | Reescritos sobre a fundação nas Fases 1 a 3 |
| **Saiu do produto principal** (M4, [ADR 088](adr/088-poda-dos-modulos-de-ti.md)) | `atendimento` (com GLPI), `problemas`, `mudancas`, `ocorrencias`, `riscos`, `produtos`, `projetos`, `mercurio`, `blog`, `wiki`, `cofre`, `integracoes` | Ficam no Nova v2; podem voltar como "SCAP Serviços de TI" |
| **Decidir** | `fazenda` (regras de um decreto municipal), `egress`, `example` | `example` fica como modelo; `fazenda` vira regra configurável ou sai |

## 3. Trilhas paralelas

O produto não sai só do código. Quatro trilhas andam juntas, e cada fase de engenharia tem um pré-requisito nas outras.

| Trilha | Conteúdo |
|---|---|
| **A. Engenharia** | Fases M e 0 a 7 (seções 4 e 5) |
| **B. Jurídico e empresa** | Parecer sobre a propriedade do software (Lei 9.609/98, art. 4º) e o impedimento (Lei 14.133/21, art. 9º); CNPJ com CNAE de software; certidões; capital mínimo; contrato-modelo; política de privacidade e encarregado de dados |
| **C. Infra e operação** | Ambientes de desenvolvimento, homologação e produção; data center no Brasil; backup externo com restauração testada; monitoramento; SLA; teste de invasão; plano de continuidade |
| **D. Comercial e implantação** | Ambiente de demonstração com município fictício; roteiro de prova de conceito; manuais; treinamento; plano de implantação; atestados de capacidade técnica |

## 4. Fase M — Migração do repositório (de Nova v2 a SCAP)

**Objetivo:** um repositório limpo com o nome do produto, CI verde e sem nada fixo da prefeitura de origem, pronto para receber a fundação.

| # | Entrega | Critério de pronto |
|---|---|---|
| M1 | Repositório publicado no GitHub, módulo Go renomeado, dados da prefeitura fora do git | Commit inicial no `main` ✅ |
| M2 | CI verde no GitHub Actions (backend, frontend, infra) | Feito em 2026-11-30 ✅ (commit 9fc49d1; a Release publicou as imagens e a primeira instalação subiu com elas em https://scap.projetonova.cloud) |
| M3a | Identidade gravada em produção, antes do primeiro deploy: projeto e rede do compose (`scap`, `scap_internal`), banco, usuário, vhost e buckets padrão (`scap`, `scap-audit-worm`), coleção do Typesense, marca na interface e migração 000076 do branding | Feito em 2026-11-30 ✅ |
| M3b | Restante da identidade: variáveis `NOVA_*`, roles `nova_*` do Ansible, métricas `nova_*`, realm e grupos do Keycloak de teste, domínios de teste (`nova.test`), textos institucionais do ITIL em `conteudo.ts` (junto com a M4) | `grep -ri "projeto.nova\|rondon"` sem resultado fora dos ADRs históricos |
| M4 | Poda: os módulos que saem do produto (seção 2) são removidos do código, do frontend e do OpenAPI | Feito em 2026-11-30 ✅ ([ADR 088](adr/088-poda-dos-modulos-de-ti.md)). As tabelas, as permissões órfãs (`rbac.go`, `scope.go`, `iam-scope-report.sql`), a função de IA do atendimento e a `COFRE_MASTER_KEY` saem com a M6 |
| M5 | ADR 087 — Fundação do SCAP: repositório, identidade, primeira instalação, SSO do cliente e isolamento | Escrito em 2026-11-30; item 5 (isolamento) aguarda aceite ✅ |
| M6 | Migrações consolidadas numa base nova, como no [ADR 046](adr/046-produto-novo.md), já com município e entidade (feito junto com 0.1), sem as tabelas e as permissões dos módulos podados na M4 | `000001_base.sql` com teste de ida e volta |

**Saída da fase:** `make test` verde, CI verde, nenhuma referência à prefeitura de origem, base de migração nova.

## 5. Fase 0 — Fundação de produto

**Objetivo:** tudo o que os módulos precisam e que sai caro corrigir depois. Nenhum módulo de negócio novo entra antes desta fase terminar.

| # | Entrega | Detalhe | Critério de pronto |
|---|---|---|---|
| 0.1 | **Vários municípios e entidades** | Hierarquia Município > Entidade (prefeitura, câmara, fundo, autarquia, RPPS) > Unidade > Departamento. `municipio_id` e `entidade_id` em toda tabela de negócio. Row-level security no PostgreSQL com a variável de sessão definida por transação no pool do pgx. Escopo e herança do ADR 013 por cima | Teste automático de vazamento entre clientes em todo repositório; papel do banco da aplicação sem `BYPASSRLS` |
| 0.2 | **Configuração por cliente** | Marca e white-label (já existe o `branding`), fuso, calendário de feriados (nacionais, estaduais e municipais), numeração por série e exercício, modelos de documento, parâmetros por módulo | Nenhum `America/Cuiaba` nem nome de cliente no código |
| 0.3 | **Cadastro único de pessoas** | Pessoa física e jurídica com validação de CPF e CNPJ, endereço com CEP e município do IBGE, contatos e papéis (servidor, fornecedor, contribuinte, cidadão). LGPD: base legal, máscara e anonimização reaproveitando o `lgpd` | Um registro serve a protocolo, compras e RH |
| 0.4 | **Tabelas nacionais** | Municípios e UFs do IBGE, CBO, CNAE, PCASP e naturezas de receita e despesa (por exercício), feriados nacionais, bancos (Febraban) | Carga versionada por exercício, com atualização sem migração de código |
| 0.5 | **Motor de fluxo e aprovação** | Etapas, alçadas, prazos (com os feriados da 0.2), delegação e trilha na auditoria | Usado pelo protocolo e por um segundo módulo |
| 0.6 | **Documentos oficiais** | PDF/A, assinatura ICP-Brasil (PAdES, com certificado A1 e A3), carimbo do tempo, verificação pública (evolução do `signum` e de `/verificar`) | Documento assinado validado no validador do ITI |
| 0.7 | **Gerador de relatórios** | Relatórios parametrizados por módulo, exportação em PDF, CSV e XLSX, agendamento | Os relatórios exigidos na Fase 1 saem por ele |
| 0.8 | **Importador de migração** | Área de preparação, mapeamento de colunas, validação, conferência com totais e relatório de divergências, reexecução idempotente | Importação de exemplo de pessoas e processos de um sistema fictício |
| 0.9 | **Login gov.br** para o cidadão e para o servidor | Credencial de homologação do gov.br; níveis bronze, prata e ouro | Login gov.br em homologação |
| 0.10 | **Ambientes e operação** (trilha C) | Desenvolvimento, homologação e produção separados; backup externo com restauração testada mensalmente; observabilidade (já existe a `observability`) | Restauração cronometrada e documentada |
| 0.11 | **Demonstração** (trilha D) | Município fictício com dados gerados (reaproveita `scripts/demo-data`), reconstruído com um comando | `make demo` sobe tudo do zero |

**Saída da fase:** dois municípios fictícios na mesma instalação sem vazamento, com marca, feriados e numeração diferentes; um documento assinado em ICP-Brasil e verificado; backup externo restaurado.

**Ordem dentro da fase:** 0.1 → 0.2 → 0.3 e 0.4 → 0.5 → 0.6, 0.7 e 0.8. A 0.9 e a 0.10 correm em paralelo, e a 0.11 vem no fim.

## 6. Fases de produto

Cada fase termina com o módulo **completo, demonstrável e com roteiro de prova de conceito**. Assim ele pode ser licitado sozinho.

### Fase 1 — Processo eletrônico, Ouvidoria e Transparência (primeiro nicho)

| Módulo | Escopo mínimo para edital | Base herdada |
|---|---|---|
| Protocolo e processo eletrônico | NUP, autuação, juntada, tramitação, sigilo, despachos, assinatura ICP-Brasil, e-ARQ Brasil (classificação, temporalidade, eliminação), PDF/A, prazos e carta de serviços | `protocolos`, `tramite`, `signum`, `catalog` |
| Ouvidoria e e-SIC | Lei 13.460 (manifestações, prazos, carta de serviços) e LAI (20 dias mais 10 de prorrogação, recursos em instâncias, relatório estatístico anual) | `contact`, `protocolos` |
| Portal da Transparência | LC 131, LAI e critérios do PNTP (Atricon), dados abertos em JSON, CSV e XML, acessibilidade e-MAG | `transparency` |

**Por que primeiro:** metade já existe, são licitados separadamente, têm pouca exigência contábil e o PNTP pressiona as prefeituras.
**Saída:** primeiro piloto (trilha D) e primeiro atestado.

### Fase 2 — Gestão de bens

| Módulo | Escopo mínimo |
|---|---|
| Patrimônio | MCASP: tombamento, depreciação, reavaliação, termo de responsabilidade, transferência, inventário com coletor ou app, baixa, lançamento contábil (exportado até a Fase 5) |
| Almoxarifado | Requisição com aprovação (0.5), custo médio ponderado, entrada pelo XML da NF-e, estoque mínimo, fechamento mensal |
| Frota | Veículos, motoristas com CNH, viagens com aprovação, diário de bordo, abastecimento, manutenção, multas |
| Reservas e portaria | Salas, equipamentos, visitantes |

**Base herdada:** `ativos` (inventário) e `calendar`.

### Fase 3 — Compras, licitações e contratos

Escopo da Lei 14.133:
- planejamento: PCA, DFD, ETP, TR e pesquisa de preços;
- contratações: registro de preços e dispensa eletrônica;
- contratos: gestão, fiscalização, aditivos e apostilamentos;
- **envio ao PNCP** pela API oficial.

**Base herdada:** `contratos`.

### Fase 4 — Pessoas: RH, folha e eSocial

- **Cadastro funcional** e vida funcional.
- **Folha:** cálculo, férias, 13º, rescisão e consignados.
- **Previdência:** própria (RPPS) e geral (RGPS).
- **Obrigações:** eSocial, EFD-Reinf e DCTFWeb.
- **Ponto:** Portaria 671 para celetistas.
- **Desenvolvimento:** estágio probatório e capacitação.
- **Portal do servidor:** contracheque e informe de rendimentos.

**Risco:** é o módulo mais difícil e o que mais muda, porque o leiaute do eSocial é revisto todo ano.

### Fase 5 — Finanças

- **Planejamento:** PPA, LDO e LOA.
- **Contabilidade:** PCASP.
- **Execução:** empenho, liquidação e pagamento.
- **Tesouraria:** conciliação bancária.
- **Relatórios fiscais:** MSC, RREO e RGF (LRF) para o **SICONFI**, SIOPE e SIOPS.
- **Tribunal de Contas:** **layout do TCE-MT (APLIC)**.
- **Integração:** recebe os lançamentos das Fases 2 a 4.

**Saída:** fecha o lote integrado.

### Fase 6 — Tributação

- **Impostos e taxas:** IPTU, ISS, ITBI e taxas.
- **Cobrança:** dívida ativa.
- **Nota fiscal:** **NFS-e no padrão nacional**.
- **Reforma tributária:** transição para IBS e CBS.

### Fase 7 — Outros estados

Layouts dos outros Tribunais de Contas, um estado por vez, a partir da demanda comercial.

## 7. Marcos e portões

| Portão | Condição | Libera |
|---|---|---|
| **P0 — Jurídico** | Parecer escrito sobre propriedade e impedimento | Qualquer contato comercial ou proposta |
| **P1 — Fundação** | Saída da Fase 0 | Início da Fase 1 |
| **P2 — Empresa** | CNPJ, certidões e contrato-modelo (trilha B) | Participar de licitação |
| **P3 — Piloto** | Fase 1 em produção num cliente, com SLA | Atestado de capacidade técnica |
| **P4 — Lote parcial** | Fases 1 a 3 com atestados | Disputar lotes de gestão administrativa |
| **P5 — Lote integrado** | Fases 4 e 5 | Disputar o "sistema integrado de gestão pública" |

## 8. Riscos

| Risco | Efeito | Resposta |
|---|---|---|
| Parecer jurídico desfavorável | O produto pode não ser do autor, ou não pode ser vendido ao órgão de origem | P0 antes de qualquer venda; o repositório é público, então avaliar torná-lo privado até o parecer |
| Tamanho (uma pessoa com IA contra fornecedores com centenas de desenvolvedores) | Folha e contabilidade levam anos cada uma | Entrar pelos nichos (Fases 1 a 3); não prometer o lote integrado antes de P5 |
| A legislação muda todo ano (eSocial, TCE, reforma tributária) | Manutenção contínua | Tabelas e leiautes como dados versionados (0.4); testes com arquivos oficiais de exemplo |
| Vazamento de dados entre clientes | Incidente LGPD e perda de contrato | RLS no banco mais teste de vazamento no CI (0.1) |
| Prova de conceito pede de 90% a 100% dos requisitos ao vivo | Desclassificação | Ambiente de demonstração (0.11) e roteiro por edital |
| Operação de uma pessoa só | SLA que não se cumpre | Hospedagem gerenciada, monitoramento com alerta e, no médio prazo, parceiro de suporte |

## 9. Decisões pendentes

1. Confirmar que a integração com os órgãos de controle volta ao escopo (ADR 086, item 5).
2. Repositório público ou privado até o parecer jurídico.
3. Isolamento: RLS num banco compartilhado (proposta) ou um banco por cliente. Registrar no ADR 087.
4. Destino do módulo `fazenda` e dos módulos de serviços de TI.
5. Hospedagem: provedor no Brasil e modelo (nuvem do fornecedor ou instalação no cliente).

## 10. Próximos passos

1. Fase M: restante da identidade (M3b): variáveis `NOVA_*`, roles e métricas `nova_*`, Keycloak de teste e documentação.
2. Fase M: aceitar o item 5 do ADR 087 (isolamento por RLS).
3. Fase 0: modelo de Município e Entidade com RLS e o teste de vazamento, junto com a base de migração nova (0.1 e M6).
4. Trilha B: marcar a consulta com o advogado (P0).
