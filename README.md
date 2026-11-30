# SCAP — Sistema Central de Administração Pública

O **SCAP** é o sistema institucional de um órgão público: da prefeitura com as entidades ligadas a ela (câmara, fundos, autarquias e regime próprio de previdência) ou de um órgão único. Um login, um cadastro de pessoas, um fluxo de aprovação e uma trilha de auditoria servem a todos os módulos, e cada módulo pode ser contratado e usado sozinho.

> **Em construção.** O SCAP nasce do [ponto de virada](docs/PONTO_DE_VIRADA.md) do Projeto Nova v2 ([ADR 086](docs/adr/086-ponto-de-virada-produto-de-gestao-publica.md)): de sistema interno de uma prefeitura a produto de gestão pública, para vários municípios e entidades na mesma instalação. O plano está em [docs/ROADMAP_SCAP.md](docs/ROADMAP_SCAP.md). As seções técnicas abaixo descrevem a base herdada e serão revistas ao longo da Fase 0.

## Módulos

| Área | Módulos | Fase | Estágio |
|---|---|---|---|
| **Núcleo da plataforma** | Identidade e acesso (SSO/AD, perfis por grupo, permissão por unidade); auditoria e LGPD; avisos (tempo real, e-mail, WhatsApp); arquivos e verificação de autenticidade; marca e acessibilidade (e-MAG, VLibras) | Base | Disponível |
| **Fundação de gestão pública** | Clientes e entidades (prefeitura com câmara e fundos, ou órgão único) com isolamento no banco; chefia na estrutura organizacional; motor de fluxo e aprovação; configuração por órgão (fuso, feriados, numeração, modelos); cadastro único de pessoas; tabelas nacionais (IBGE, CBO, CNAE, PCASP); fluxos de aprovação; documentos PDF/A com ICP-Brasil; relatórios; importador de dados; login gov.br | 0 | Em construção |
| **Pessoas** | Cadastro e vida funcional (vínculos, cargos, RPPS e RGPS, férias, licenças); frequência; requerimentos; portal do servidor | 1 | Planejado |
| **Processo eletrônico, ouvidoria e transparência** | Protocolo e processo eletrônico (NUP, tramitação, e-ARQ Brasil); Ouvidoria e e-SIC (Lei 13.460 e LAI); Portal da Transparência (LC 131, PNTP, dados abertos) | 2 | Em construção |
| **Folha de pagamento** | Folha com rubricas configuráveis, RPPS e RGPS, consignados, eSocial, EFD-Reinf e DCTFWeb, contracheque | 3 | Planejado |
| **Gestão de bens** | Patrimônio (MCASP); almoxarifado; frota; reservas e portaria | 4 | Planejado |
| **Compras, licitações e contratos** | Planejamento (PCA, DFD, ETP, TR, pesquisa de preços); registro de preços e dispensa eletrônica; contratos; envio ao PNCP (Lei 14.133) | 5 | Planejado |
| **Finanças** | PPA, LDO e LOA; contabilidade no PCASP; empenho, liquidação e pagamento; tesouraria; SICONFI, SIOPE, SIOPS e Tribunal de Contas | 6 | Planejado |
| **Tributação** (prefeituras) | IPTU, ISS, ITBI e taxas; dívida ativa; NFS-e no padrão nacional; transição para IBS e CBS | 7 | Planejado |
| **Gestão de serviços de TI** (complementar) | Central de atendimento (chamados, SLA, catálogo de ofertas, WhatsApp, GLPI); problemas, mudanças, riscos e ocorrências; ativos e contratos; projetos e quadros; cofre de senhas | — | Disponível, ativável |
| **Colaboração e comunicação** (complementar) | Notícias e comunicados; wiki; Mercúrio (chat interno); agenda, diretório e arquivos | — | Disponível, ativável |

Todo módulo fora do núcleo nasce desligado e é ligado por instalação em Configurações › Módulos ([ADR 088](docs/adr/088-modulos-ativaveis-por-instalacao.md)). A mesma lista, com as funcionalidades de cada módulo, aparece na página **Sobre** da aplicação (`frontend/src/lib/plataforma/conteudo.ts`) e muda junto com o roadmap.

## Arquitetura

O SCAP é um **microkernel**. O núcleo entrega identidade (IAM), auditoria, mensageria e o ciclo de vida dos plug-ins. Os módulos de negócio **nascem desligados**, exceto o essencial: IAM e Auditoria, que não se desativam.

Backend em Go e frontend em Next.js.

---

## 🏛️ Conformidade Governamental (SGD/MGI) & Recursos Globais

A base técnica segue os eixos de segurança, privacidade, identidade, acessibilidade e identidade visual já presentes no núcleo. O estado de cada requisito está no [Dossiê de Conformidade](docs/DOSSIE_CONFORMIDADE.md) e no [Roadmap](docs/ROADMAP_CONFORMIDADE.md); a declaração de acessibilidade, no [VPAT](docs/VPAT.md).

1. **Módulo 1: Segurança HTTP & Headers Defensivos (Go):** Headers OWASP (`HSTS`, `CSP com Nonce`, `X-Frame DENY`, `X-Content-Type nosniff`), rate-limiting e timeouts de servidor anti-DoS.
2. **Módulo 2: Privacidade & LGPD (Go):** Mascaramento nativo de PII (`slog.LogValuer` em CPF, e-mail, telefone) e rastreabilidade correlacionada (`X-Request-ID`).
3. **Módulo 3: IAM Keycloak + RS256 (Go + Next.js):** OIDC com Keycloak apartado (JWKS com cache e rotação), federação LDAP/LDAPS com o Active Directory, mapeamento de grupos do AD para Perfis e escopos (Entidade, Unidade, Departamento) e fallback local RS256.
4. **Módulo 4: Acessibilidade Digital e-MAG (Next.js):** Recursos voltados ao e-MAG 2.0 / WCAG 2.1 AA com barra de atalhos por teclado (Alt+1..4), VLibras nativo, alto contraste e-MAG e redimensionamento de fonte (A+/A-/A).
5. **Módulo 5: Identidade Visual Governamental DSGov (Next.js):** Design System oficial GovBR-DS, rodapé unificado com canais de atendimento, LGPD/LAI e suporte White-Label dinâmico.

---

## 🏗️ Arquitetura Microkernel e Recursos Prontos

- **Arquitetura Microkernel (Core System + Plug-ins):** O Kernel central (`internal/platform`) gerencia a infraestrutura, resiliência e segurança, enquanto novos módulos de negócio (`internal/modules/`) funcionam como plug-ins isolados e desacoplados.
- **Clean Architecture nos Módulos:** Módulos de negócio em camadas (`domain`, `application`, `infrastructure`, `transport`); o domínio não conhece o banco e a aplicação só delimita a transação (escrita + outbox + auditoria) — [ADR 016](docs/adr/016-camada-de-aplicacao-e-transacoes.md).
- **Módulo Modelo Template (`example`):** Blueprint prático e de referência para novos plug-ins.
- **Autenticação Dupla:** Keycloak SSO (OIDC + AD) e autenticação local com chaves RSA, Argon2id, rate limiting e lockout progressivo.
- **Estrutura organizacional multi-entidade:** Entidade > Unidade (com subunidades) > Departamento, perfis e lotações (manuais ou por grupo do AD).
- **Permissão com escopo e herança (ADR 013):** as permissões de gestão valem onde foram concedidas e nas unidades abaixo — o gestor de uma secretaria gerencia só o conteúdo dela; administração delegada do IAM por entidade/unidade.
- **Público-alvo (ADR 014):** Blog, Wiki e Agenda podem ser publicados só para secretarias e/ou unidades.
- **Outbox Transacional & RabbitMQ:** Escrita atômica no PostgreSQL e publicação assíncrona no RabbitMQ com filas Dead-Letter Queue (DLQ).
- **Auditoria Imutável:** Registros de auditoria append-only protegidos no nível do PostgreSQL.
- **WebSocket Server:** Broker WebSocket para retransmissão de notificações em tempo real aos plug-ins.
- **Object Storage (MinIO S3):** Armazenamento de arquivos via URLs pré-assinadas.
- **Busca:** índice da Busca Global no **Typesense** para conteúdo público, com carga pelo worker e volta automática ao PostgreSQL (`tsvector` e `pg_trgm`) se ele falhar. Hoje nenhum plug-in público alimenta o índice. Os módulos com permissão por usuário buscam no PostgreSQL.

---

## 📂 Estrutura do Repositório

```text
.
├── backend/                   # ⚙️ Backend em Go (1.26+) — Arquitetura Microkernel
│   ├── cmd/
│   │   ├── api/               # API REST e Servidor WebSocket
│   │   ├── worker/            # Processador background RabbitMQ / Outbox
│   │   └── seedadmin/         # CLI para semente de usuário administrador local
│   ├── internal/
│   │   ├── app/               # Wiring central, injeção de dependências e roteamento
│   │   ├── domain/            # Tipos e erros primitivos de domínio
   │   ├── platform/          # 🛡️ Core System / Kernel (Auth, DB, Messaging, Outbox, Audit, WS)
│   │   └── modules/           # 🔌 Plug-ins (IAM, Auditoria, Mercúrio, Egress, Blog, Catálogo, Contato,
│   │                          #    Diretório, Agenda, Arquivos, Wiki, Busca, Signum, Trâmite, Example)
│   ├── migrations/            # Scripts de schema PostgreSQL (Goose)
│   └── pkg/                   # Utilitários genéricos (httputil)
├── frontend/                  # 🎨 Frontend (Next.js / TypeScript / React)
│   ├── src/
│   │   ├── app/               # Routes App Router Next.js
│   │   │   ├── (protected)/   # Área autenticada: dashboard, telas dos plug-ins, auditoria e configurações
│   │   │   ├── login/         # Login
│   │   │   ├── servicos/ setores/ eventos/ contato/ verificar/  # Site público dos plug-ins
│   │   │   └── sobre/         # Documentação da Plataforma
│   │   ├── components/        # Design System (ui, layout, branding, notifications)
│   │   ├── hooks/             # Custom React Hooks
│   │   ├── lib/               # Clientes API / WS / Auth
│   │   └── types/             # TypeScript DTOs
├── docker-compose.yml         # Serviços Docker (PostgreSQL, RabbitMQ, Redis, MinIO, API, Worker, Frontend)
├── docker-compose.dev.yml     # Exposição de portas em desenvolvimento
└── Makefile                   # Atalhos de build, testes, lint e migrations
```

---

## 🧩 Catálogo de Módulos e Telas

| Módulo | Tipo | Telas autenticadas | Superfície pública |
|---|---|---|---|
| IAM & Usuários | Núcleo | Configurações → Estrutura organizacional, Perfis, Mapeamento AD, Usuários; `/perfil` | — |
| Auditoria | Núcleo | `/auditoria` (trilha, verificação da cadeia SHA-256, exportação LAI) | — |
| Mercúrio | Plug-in | `/mercurio` (chat em tempo real) | — |
| Egress | Plug-in | Configurações → Egress & Webhooks | — |
| Blog | Plug-in | `/blog` | — |
| Catálogo | Plug-in | `/gestao/servicos` | `/servicos` |
| Contato | Plug-in | `/gestao/contato` | `/contato` |
| Diretório | Plug-in | `/diretorio` | `/setores` |
| Agenda | Plug-in | `/agenda` | `/eventos` |
| Arquivos | Plug-in | `/arquivos` | — |
| Wiki | Plug-in | `/wiki` | — |
| Busca Global | Plug-in | `/busca` (campo `#global-search`, Alt+3) | — |
| Signum | Plug-in (desligado) | `/signum` | `/verificar/{id}` |
| Trâmite | Plug-in (desligado) | `/tramite` | — |

IAM e Auditoria nascem ligados. Os demais plug-ins nascem desligados (`DefaultEnabled: false`) e só aparecem depois de ativados em **Configurações → Módulos**. O menu, as páginas públicas e o sitemap acompanham o estado do Kernel. A tela mostra o grafo de dependências (hoje, **Trâmite depende de Signum**): desligar um módulo pede para desligar antes quem depende dele, e ligar pede para ligar antes as dependências.

---

## 🚀 Como Iniciar

### Pré-requisitos
- Docker & Docker Compose
- Go 1.26+ (opcional para rodar local fora do container)
- Node.js 20+ (opcional para rodar frontend fora do container)

### 1. Configurar Variáveis de Ambiente
```bash
cp .env.example .env
```

### 2. Gerar Chave RSA para Autenticação Local
```bash
mkdir -p secrets
openssl genrsa -out secrets/local_auth_private_key.pem 2048
chmod 644 secrets/local_auth_private_key.pem
```

### 3. Subir o Ambiente Docker
```bash
make dev
# Ou via docker compose:
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
```

### 4. Semear o Usuário Administrador Inicial
```bash
make seed-admin
```

### 5. Acessar a Aplicação
- **Frontend (Painel):** [http://localhost:3002](http://localhost:3002)
- **API Healthcheck:** [http://localhost:8002/health](http://localhost:8002/health)

### Regras de negócio
Estrutura organizacional (entidades, unidades, departamentos), perfis, lotações, onde o escopo vale, o público-alvo e as regras de cada módulo: [`docs/REGRAS_DE_NEGOCIO.md`](docs/REGRAS_DE_NEGOCIO.md). As decisões estão nos ADRs ([`docs/adr/`](docs/adr/README.md)) — em especial o [013](docs/adr/013-permissao-com-escopo-e-heranca.md) (escopo) e o [014](docs/adr/014-publico-alvo.md) (público-alvo).

### Serviços obrigatórios e opcionais
A stack mínima (`docker-compose.yml`) é PostgreSQL, RabbitMQ, Redis, MinIO, Typesense, API, worker e frontend. O Typesense é o índice da Busca Global para os módulos que publicam documentos nele; hoje nenhum publica, e todos buscam na full-text do PostgreSQL (o índice fica pronto para quando um módulo passar a indexar). O `.env` precisa de `TYPESENSE_API_KEY` (o `scripts/deploy.sh` gera). São **opcionais**, por overlay no `COMPOSE_FILE`: Keycloak de teste (`docker-compose.keycloak.yml`), HTTPS com Caddy (`docker-compose.https.yml`, recomendado em qualquer rede) e IA local (`docker-compose.ia.yml`, Ollama, serviço `ia-local`). Sem Keycloak vale o login local. A IA é configurada na tela **Configurações → Inteligência artificial** (IA local ou fornecedores como OpenAI, Azure, Gemini, Claude, com a chave cifrada). Nenhum módulo atual a consulta; ela fica pronta para o primeiro que precisar.

### Deploy em servidor
`./scripts/deploy.sh <ip-ou-dns>` gera `.env` com segredos fortes, a chave RSA e sobe a stack em produção; depois `make prod-seed-admin`. HTTPS com o Caddy como única entrada (`scripts/enable-https.sh`), Keycloak de teste com uma prefeitura fictícia (`make demo-keycloak`, `make demo-popular`), cenários ponta a ponta (`make demo-test`) e backup diário (`scripts/backup.sh`): ordem completa em [`docs/DEPLOY.md`](docs/DEPLOY.md). O servidor de teste (limites, verificação e incidentes) está em [`docs/SERVIDOR_TESTE.md`](docs/SERVIDOR_TESTE.md).

---

## 🧪 Testes e Qualidade de Código

```bash
make test                 # backend + frontend

# Backend com os testes de integração (Postgres real, como no CI)
cd backend
TEST_DATABASE_URL="postgres://nova:SENHA@localhost:5432/nova_test?sslmode=disable" \
  go test -race -p 1 -coverpkg=./internal/... ./...

cd frontend && npm test   # Vitest + Testing Library
```

- **Todos os módulos** são exercitados pela API real (`backend/internal/app/*_http_test.go`): permissões, validação, fluxos e auditoria.
- **Ativar/desativar**: um teste descobre todas as rotas de cada plug-in e exige `404 MODULE_DISABLED` com o módulo desligado; o grafo de dependências é aplicado e exibido.
- **Contrato**: `docs/openapi.yaml` é verificado contra as rotas montadas.
- Detalhes em [`docs/GUIDE_DESENVOLVEDOR.md`](docs/GUIDE_DESENVOLVEDOR.md#-6-testes) e no [ADR 008](docs/adr/008-kernel-grafo-de-modulos-e-estrategia-de-testes.md).

---

## 🛠️ Como Criar um Novo Módulo de Negócio

Para adicionar um novo módulo à aplicação (ex.: `patrimonio`):

1. **Scaffolding Automático:** Execute o script de geração de módulo:
   ```bash
   ./scripts/create-module.sh patrimonio
   ```
2. **Guia Completo:** Consulte a documentação detalhada da arquitetura em [`docs/GUIDE_MODULOS.md`](docs/GUIDE_MODULOS.md).
3. **Módulo Blueprint:** Utilize a implementação de referência em `backend/internal/modules/example/` e no menu **"Módulo Modelo"** (`/exemplos` no frontend).
