# Estrutura, funcionamento e regras de negócio

O nome público do produto é **Projeto Nova**. A operação de serviços segue o
ITIL (Version 5) nas práticas que o código implementa: incidente e requisição,
problema, mudança e projeto. O repositório e os pacotes técnicos conservam o
identificador histórico.

Referência funcional da plataforma. Serve para quem **implanta e administra**
(como modelar a organização, quem pode o quê) e para quem **desenvolve**
(quais regras cada módulo garante). Tudo aqui reflete o código em
`backend/internal`. Como programar um módulo está em
[GUIDE_DESENVOLVEDOR.md](GUIDE_DESENVOLVEDOR.md) e
[GUIDE_MODULOS.md](GUIDE_MODULOS.md). Como implantar está em
[DEPLOY.md](DEPLOY.md).

---

## 1. Como a plataforma funciona

### 1.1. O caminho de uma requisição

1. **Login.** O login principal é pelo Keycloak (OIDC), que pode federar o
   Active Directory. Se o Keycloak ficar indisponível, há o login local de
   contingência. O token traz quem é a pessoa e os **grupos** dela.
2. **Identidade efetiva.** A cada requisição, o IAM da API:
   - cria ou atualiza o usuário na primeira vez que ele entra
     (provisionamento automático, com nome, e-mail e grupos);
   - soma as **permissões** de todos os perfis que a pessoa recebeu, seja
     por **lotação manual** ou por **mapeamento de grupo**;
   - monta a lista de **escopos** (onde a pessoa está lotada).

   O resultado fica em cache por poucos segundos. Quando um administrador
   muda perfis, lotações ou mapeamentos, o cache é invalidado em todas as
   instâncias e a mudança vale **na hora**.
3. **Módulo.** A rota exige a permissão necessária. Depois, o próprio
   módulo aplica as regras dele: unidade, sigilo, dono, ACL.
4. **Efeitos.** Toda alteração grava, na mesma transação:
   - o **registro de auditoria**, imutável e encadeado por hash;
   - o **evento de domínio** no outbox.

   O worker publica esse evento no RabbitMQ, e daí ele segue para o tempo
   real (WebSocket), para os webhooks (Egress) e para a busca.

### 1.2. Módulos (Kernel)

| Tipo | Módulos | Pode desligar? |
|---|---|---|
| Núcleo | IAM & Usuários, Auditoria, Pessoas (`pessoas`, ADR 098) | Não |
| Plug-ins | Mercúrio, Egress, Blog, Catálogo, Contato, Diretório, Agenda, Arquivos, Wiki, Busca, Signum, Trâmite, Produtos digitais, Atendimento, Ativos, Problemas, Mudanças, Projetos, Módulo Modelo | Sim, em Configurações → Módulos (`modules:manage`) |

- Desligar um módulo tem efeito imediato, sem reiniciar:
  - as rotas dele respondem `404 MODULE_DISABLED`;
  - ele some do menu, do site público, do sitemap e da busca;
  - as assinaturas de tempo real dele caem;
  - os workers e consumidores de fila dele param.
- **Dependências:** o Trâmite depende do Signum. Não é possível desligar o
  Signum com o Trâmite ligado, nem ligar o Trâmite com o Signum desligado.
  A tela mostra esse grafo.
- **Módulos públicos** (Catálogo, Contato, Diretório, Agenda e Signum) têm
  páginas no site institucional, que funcionam sem login.

### 1.3. Garantias transversais

| Garantia | Como |
|---|---|
| Auditoria de toda alteração | Tabela só de inclusão (o banco impede alterar ou apagar), cadeia SHA-256 verificável, exportação LAI (CSV/JSON/XML) e cópia diária imutável (WORM) |
| Consentimento LGPD | Aceite registrado com versão do termo e IP (anônimo ou da conta); direitos do titular: acesso, portabilidade e pedido de exclusão |
| Limites de abuso | Por identidade na API (600/min), por IP nas rotas públicas e no login, e bloqueio progressivo de login local (ver [DEPLOY.md](DEPLOY.md#segurança-do-login-local)) |
| Idempotência | Repetir uma alteração com a mesma chave devolve a resposta original, sem duplicar |
| Dados pessoais nos logs | Mascarados (CPF, e-mail, telefone) |

---

## 2. Estrutura organizacional

```
Entidade (ex.: Prefeitura, Secretaria de Saúde, Empresa A)
└── Unidade (ex.: UPA 24h, Escola, Filial) — pode ter unidade-mãe
    └── Departamento (ex.: Administração, RH, TI)
```

### 2.1. Entidade

É o órgão ou a organização de nível mais alto: prefeitura, secretaria,
autarquia, empresa estatal ou organização privada.

- Campos: nome, sigla, slug (endereço), documento (CNPJ ou outro), **regime
  jurídico** ([ADR 099](adr/099-regime-juridico-da-entidade-e-modulos-operacionais.md):
  `administracao_direta`, `autarquia_fundacao`, `empresa_estatal` ou
  `organizacao_privada`, padrão `administracao_direta`) e ativo.
- O slug é gerado a partir do nome quando não é informado, e é único.
- O regime jurídico orienta os parâmetros e pacotes regulatórios dos módulos
  de negócio (contratações, patrimônio, finanças e contabilidade) sem criar
  regras fixas por nome de cliente no código.

### 2.2. Unidade

É o local ou a subdivisão onde as pessoas trabalham: escola, posto de
saúde, filial, sede.

- Pertence a **uma** entidade e **não pode mudar de entidade** depois de
  criada, porque as lotações gravam a entidade da unidade.
- Pode ter uma **unidade-mãe**, o que forma uma hierarquia. A mãe precisa
  ser da **mesma entidade**, e ciclos são recusados.
- Campos: nome, sigla, slug (único dentro da entidade), grupo do AD de
  referência, e-mail, telefone, endereço e ativo.
- **É o nível que o Trâmite usa.** Processos são abertos, ficam e são
  tramitados entre **unidades**.

### 2.3. Departamento

É o setor dentro de uma unidade: Administração, Atendimento, RH.

- Pertence a **uma** unidade e **não pode mudar de unidade**.
- Campos: nome, sigla, slug (único dentro da unidade), grupo do AD de
  referência, e-mail, telefone e ativo.
- **Todo departamento pertence a uma unidade.** Uma organização que só tem
  departamentos (como a Prefeitura no ambiente de teste) usa uma unidade
  "Sede" para agrupá-los.

### 2.4. Regras comuns

- **Exclusão protegida:** excluir entidade, unidade ou departamento **em
  uso** responde `409`. Nada é apagado em cascata; primeiro se remove o que
  depende, depois o item.

  **Bloqueiam a exclusão:**
  - unidades de uma entidade, departamentos de uma unidade e subunidades
    de uma unidade-mãe;
  - lotações e mapeamentos de grupo que apontam para o item;
  - processos do Trâmite (origem, unidade atual e histórico).

  **Não bloqueiam; a referência é apenas limpa:**
  - unidade responsável de um serviço do Catálogo;
  - lotação exibida no Diretório;
  - departamento de uma sala do Mercúrio.
- **"Ativo" — desativar é tirar de operação sem apagar:**
  - lotações e mapeamentos de grupo cujo escopo tenha entidade, unidade ou
    departamento desativado **deixam de conceder** o perfil, na hora
    (salvar a estrutura invalida o cache do IAM); reativar devolve;
  - desativar a entidade vale para tudo que está abaixo dela;
  - o Trâmite recusa (`422`) abrir processo em unidade desativada, ou de
    entidade desativada, e tramitar para ela — inclusive para quem tem
    `tramite:manage`. Processos que já estão lá continuam consultáveis;
  - o Diretório e as telas do Trâmite deixam de oferecer o que está
    desativado.

  A regra do escopo ativo é única, `nova_scope_active` (função do banco),
  usada tanto pelo cálculo de permissões por requisição quanto pela tela de
  usuários.
- Toda alteração é auditada com o antes e o depois.
- Quem administra: permissão `iam:manage`.

---

## 3. Perfis e permissões

### 3.1. Permissões

- Formato `recurso:ação` (ex.: `tramite:create`). Há dois curingas:
  `recurso:*` (todas as ações do recurso) e `*` (tudo).
- Cada módulo declara as próprias permissões. A lista completa, com
  descrições, sai em `GET /api/v1/iam/permissions` e aparece na tela de
  perfis.

| Módulo | Permissões |
|---|---|
| IAM | `users:read`, `users:manage`, `iam:manage`, `modules:manage`, `keycloak:manage`, `ia:manage`, `branding:manage`, `monitoring:read`, `monitoring:manage` |
| Auditoria | `audit:read`, `audit:verify` |
| Trâmite | `tramite:create`, `tramite:route`, `tramite:manage` |
| Blog / Catálogo / Wiki | `blog:manage`, `catalog:manage`, `wiki:manage` |
| Contato | `contact:read`, `contact:manage` |
| Agenda / Arquivos / Diretório | `calendar:manage`, `files:manage`, `directory:manage` |
| Mercúrio / Signum / Egress | `mercurio:manage`, `signum:manage`, `egress:manage` |
| Produtos digitais | `produtos:manage` |
| Atendimento | `atendimento:abrir`, `atendimento:atender`, `atendimento:manage` |
| Ativos / Problemas | `ativos:manage`, `problemas:read`, `problemas:manage` |
| Mudanças | `mudancas:manage`, `mudancas:aprovar` |
| Módulo Modelo | `example:manage` |
| Protocolos | `protocolos:gerir`, `protocolos:tratar`, `protocolos:abrir` |

O que **não** exige permissão, só estar autenticado:
- ler Blog e Wiki, criar e editar páginas da Wiki;
- usar o Mercúrio, a Agenda (eventos próprios), os Arquivos (pastas
  próprias e compartilhadas) e o Diretório;
- criar envelopes no Signum e usar a Busca.

### 3.2. Perfis

Um perfil é um **conjunto nomeado de permissões**. Perfis de sistema (vêm
com a plataforma):

| Perfil | Permissões | Para quem |
|---|---|---|
| `administrador` | `*` | Administração da plataforma |
| `auditor` | `audit:read`, `audit:verify`, `users:read`, `monitoring:read` | Controle interno |
| `gestor-iam` | `users:read`, `users:manage`, `iam:manage` | Quem cadastra estrutura, usuários e lotações |
| `gestor-conteudo` | `blog:manage`, `catalog:manage`, `wiki:manage`, `contact:read`, `contact:manage` | Comunicação e ouvidoria |
| `protocolo` | `tramite:create`, `tramite:route` | Quem abre e tramita processos |
| `servidor` | *(nenhuma)* | Colaborador comum, só o que não exige permissão |

Regras:
- É possível criar **perfis customizados** com qualquer combinação de
  permissões válidas. Permissão malformada é recusada.
- Perfis de sistema não são excluídos e mantêm o slug. O `administrador`
  **sempre** mantém `*` e fica ativo, para que um erro de edição não tranque
  a plataforma.
- **Desativar um perfil** retira na hora as permissões dele de todos que o
  têm. Reativar devolve.
- A role de realm `nova-admin` no Keycloak equivale a `*`.

### 3.3. Ninguém concede o que não tem (anti-escalada)

Criar ou editar um perfil, lotar alguém ou mapear um grupo exige que
**quem concede** tenha todas as permissões envolvidas. Retirar também exige.
Na administração delegada (seção 5), vale **no escopo da lotação**: o
delegado só concede uma permissão que ele próprio tem ali.
Exemplo: o `gestor-iam` (que não tem `audit:read`) não cria um perfil com
`audit:read` nem lota alguém num perfil com essa permissão; recebe `403`.
Só quem tem acesso total concede ou retira `nova-admin`.

---

## 4. Lotações e mapeamentos de grupo

Há dois jeitos de alguém receber um perfil. Os dois resultam na mesma coisa:
**perfil + escopo**.

| | Lotação manual | Mapeamento de grupo |
|---|---|---|
| O que é | "Usuário X tem o perfil P no escopo E" | "Quem está no grupo G do Keycloak/AD tem o perfil P no escopo E" |
| Onde se cadastra | Configurações → Usuários → Lotações | Configurações → Mapeamento AD |
| Quando vale | Enquanto existir | Enquanto a pessoa estiver no grupo (lido do token a cada login ou renovação) |
| Uso típico | Exceções e acúmulos | Regra geral: departamento do AD → perfil + departamento |

- **Escopo:** entidade, unidade e/ou departamento. Tudo vazio significa a
  plataforma inteira. O escopo é **completado e validado**:
  - informar só o departamento preenche a unidade e a entidade;
  - informar unidade e departamento de unidades diferentes é recusado.
- Uma pessoa pode ter **várias** lotações, por exemplo trabalhar em duas
  unidades.
- O grupo é comparado sem diferenciar maiúsculas e aceita o caminho do
  Keycloak (`/SEMSA/SEMSA-UPA/SEMSA-UPA-ADM` ou `SEMSA-UPA-ADM`).
- Cada lotação é uma **concessão** separada: as permissões do perfil
  valem no escopo daquela lotação, não somadas para a plataforma toda
  (seção 5). O menu mostra o que a pessoa pode fazer em **algum** lugar.
- Mudanças valem na próxima requisição da pessoa, sem novo login.

---

## 5. Onde o escopo vale (e onde não vale)

> **Regra central (ADR 013):** cada lotação é uma **concessão**: um perfil
> num lugar. As permissões do perfil valem **só onde a concessão foi dada**
> e **para baixo** — a unidade cobre as subunidades e os departamentos
> dela; a entidade cobre todas as unidades. Concessão sem escopo é
> **global**.

**Permissões com escopo** (valem onde foram concedidas):

| Permissão | Onde o recurso "está" |
|---|---|
| `tramite:create`, `tramite:route`, `tramite:manage` | unidade de origem ou atual do processo |
| `catalog:manage` | unidade responsável do serviço |
| `blog:manage` | unidade dona do post |
| `wiki:manage` | unidade dona da página (herdada da página-mãe) |
| `calendar:manage` | unidade dona da sala (e dos eventos reservados nela) |
| `mercurio:manage` | departamento da sala |
| `directory:manage` | lotação exibida da pessoa |
| `contact:read`, `contact:manage` | setor para onde a triagem encaminhou a mensagem |
| `audit:read` | lotação do autor da ação, gravada no registro |
| `files:manage` | unidade dona da pasta (ou de uma pasta acima) |
| `iam:manage`, `users:read`, `users:manage` | estrutura, lotações e contas da área (ver IAM, seção 7) |
| `produtos:manage` | unidade provedora do produto digital |
| `atendimento:manage`, `atendimento:atender` | unidade da oferta, da equipe e da solicitação |
| `atendimento:abrir` | vale em qualquer concessão: abre pelo catálogo inteiro |
| `cofre:read`, `cofre:reveal`, `cofre:manage`, `cofre:grant` | unidade dona do segredo |

**Permissões de plataforma** (`modules:manage`, `keycloak:manage`, `ia:manage`,
`branding:manage`, `monitoring:*`, `egress:manage`, `audit:verify`,
`signum:manage`): **só valem com concessão global**. Dadas com escopo, não
valem em lugar nenhum.

**Institucional:** recurso sem unidade dona (tudo o que existia antes do
ADR 013, e o que a gestão global criar sem dona). Só a gestão global o
gerencia.

**A leitura:** o escopo restringe a **gestão**. Para restringir a
**leitura**, Blog, Wiki e Agenda têm o **público-alvo** (ADR 014): o
conteúdo pode ser só para uma ou mais secretarias e/ou unidades. Sem
público-alvo, tudo é visível a todos como antes; o Catálogo publicado
segue sempre aberto (é do cidadão).

**Público-alvo (ADR 014):**
- **Quem pertence:** quem tem lotação (manual ou por grupo do AD, de
  qualquer perfil) numa secretaria do público, ou numa unidade dele **ou
  abaixo dela** (a lotação num departamento conta na unidade dele).
  Concessão só global não é pertencimento.
- **Quem mais vê:** o autor (organizador, no evento) e a gestão que cobre
  o conteúdo — a do módulo na unidade dona — e a gestão global.
- Conteúdo com público-alvo **nunca** vai ao site público; não é
  difundido a todos em tempo real; a Busca Global respeita.
- Excluir uma secretaria ou unidade que é público de algum conteúdo é
  recusado (senão o conteúdo ficaria aberto a todos em silêncio).
- Público-alvo direciona a leitura; **não é sigilo** (o sigilo de
  processos é regra do Trâmite).

Além disso, **Arquivos** usa as lotações nas ACLs das pastas (`unidade`,
`departamento`, `perfil`) e o **Trâmite** usa a lotação para abrir e
tramitar.

Consequência prática: lotar alguém como `gestor-conteudo` **na UPA** dá
`blog:manage` e `catalog:manage` **só na UPA** (e nas subunidades dela).
Para gerir a plataforma inteira, a concessão precisa ser global. O
relatório `make iam-scope-report` mostra, por lotação, o que vale e o que
não vale.

---

## 6. Como modelar uma implantação

1. **Entidades:** uma por órgão (ou empresa).
2. **Unidades:** os locais de trabalho, que no Trâmite são quem "recebe"
   processos. Use unidade-mãe se houver hierarquia.
3. **Departamentos:** os setores de cada unidade.
4. **Grupos no Keycloak/AD:** idealmente um por departamento, com nome
   único (ex.: `SEMSA-UPA-ADM`), e grupos de papel (`NOVA-ADMINS`,
   `NOVA-AUDITORES`…).
5. **Mapeamentos:**
   - cada grupo de departamento → `servidor` no departamento;
   - quem protocola (ex.: a Administração da unidade) → `protocolo` na
     unidade;
   - grupos de papel → perfis de gestão, sem escopo.
6. **Exceções:** lotações manuais.

O ambiente de teste segue exatamente essa receita
(`scripts/demo-data/generate.mjs`), com 4 entidades, 15 unidades e 76
departamentos.

**Várias organizações independentes** (ex.: duas empresas): a estrutura se
modela sem código, com uma entidade por empresa. Mas a plataforma **não
isola** as empresas entre si. Blog, Wiki, Catálogo, Agenda pública, a sala
"Geral" do Mercúrio, o Diretório, a identidade visual e o site são
compartilhados, e o administrador vê tudo. Para empresas independentes, use
**uma implantação por empresa**.

---

## 7. Regras por módulo

### Configuração do órgão (ADR 095)
- **Fuso.** "Hoje", prazos, datas legais e o exercício da numeração contam
  no fuso da instalação (`SCAP_FUSO`; sem ele, Brasília). A instalação não
  sobe com um fuso desconhecido ou fora do Brasil. A política de prazo de
  uma unidade do atendimento pode ter fuso próprio.
- **Feriados.** Os nacionais vêm calculados: os fixos, a Sexta-feira Santa,
  o Carnaval e o Corpus Christi (estes dois como ponto facultativo) e o 20
  de novembro desde 2024. O órgão cadastra os estaduais, os municipais e
  os pontos facultativos, para todo o órgão ou para uma unidade (vale para
  as de baixo). Uma data por alcance. Feriado e ponto facultativo ficam
  fora dos dias úteis dos prazos e da agenda. O calendário é um só: o
  protocolo, o atendimento e a Configuração > Feriados gravam no mesmo
  lugar. Cadastrar e excluir: `feriados:manage`, com auditoria; ler:
  qualquer sessão.
- **Numeração.** Cada módulo declara as suas séries com um padrão. O órgão
  escolhe, por série, se ela conta para todo o órgão, por entidade ou por
  unidade, o formato (`{seq}`, `{seq:N}`, `{ano}`, `{entidade}`,
  `{unidade}`) e se recomeça a cada ano. Contando por entidade ou unidade,
  a sigla dela está no formato; recomeçando a cada ano, o `{ano}` está.
  O número é reservado na transação do documento, sem lacunas. Configurar:
  `numeracao:manage`, com auditoria.
- **Parâmetros.** Prazos, limites e contagens que variam por órgão têm um
  padrão e uma faixa. O órgão muda o valor ou restaura o padrão em
  Configuração > Parâmetros (`parametros:manage`, com auditoria do valor
  de antes e de depois).

### Trâmite (processos administrativos)
- **Tipos:** Contratação, Memorando, Ofício, Requerimento, Outros. Tipo
  desativado não abre processo novo.
- **Numeração:** série `tramite.processo`. Padrão: `NNNNNN/AAAA`,
  sequencial por ano para todo o órgão; o ano é o do fuso da instalação.
  O órgão pode contar por entidade ou por unidade (Configuração do órgão).
- **Estados:** `aberto` → `em_tramitacao` → `concluido` → `arquivado`.
  Reabrir (`tramite:route` ou `tramite:manage` na unidade atual) volta para `em_tramitacao`. O perfil Protocolo reabre. Quem só está lotado, sem uma dessas permissões na unidade, não reabre. Só se arquiva o
  que está **concluído**.
- **Abrir:** exige `tramite:create` e lotação na unidade de origem, que
  precisa estar ativa (e a entidade dela também).
- **Tramitar:** exige `tramite:route`, o processo na sua unidade e um
  destino ativo, diferente da unidade atual.
- **Sigilo:**

  | Sigilo | Quem vê |
  |---|---|
  | público | qualquer autenticado |
  | restrito | autor, credenciados, lotados na unidade de origem ou na atual, e `tramite:manage` que cubra uma delas |
  | sigiloso | **somente** o autor e os credenciados nominalmente (nem a unidade nem o gestor) |

  Credenciar ou revogar acesso nominal só existe para processo não público
  e dá **leitura**.
- **Documentos:**
  - nascem em rascunho;
  - são editáveis só pela unidade que está com o processo;
  - anexos vão para o MinIO por URL pré-assinada;
  - **pedido de assinatura** abre um envelope no Signum, e o documento
    assinado não pode mais ser editado;
  - não se conclui processo com assinatura pendente.
- Processo concluído ou arquivado não recebe alterações. Cada movimento
  (abertura, tramitação, conclusão, arquivamento, reabertura) fica no
  histórico.

### Signum (assinatura eletrônica)
- Qualquer autenticado abre um envelope com o **hash SHA-256** do
  documento e de 1 a 50 signatários ativos, em ordem sequencial ou livre.
- **Cerimônia:**
  1. o signatário pede um **desafio** (uso único, expira em
     `SIGNUM_CHALLENGE_TTL`, padrão 5 min);
  2. confirma o hash do documento;
  3. **reautentica com a senha**: conta local contra o banco, conta do
     Keycloak via Keycloak/AD, pelo client `nova-backend`.
- **Sequencial:** ninguém assina antes dos anteriores.
- **Estados:** `pending` → `completed` (todos assinaram) | `refused`
  (alguém recusou com motivo) | `cancelled` (dono ou `signum:manage`
  cancelou). Envelope não pendente não aceita ação.
- Tentativas de senha erradas são limitadas por usuário.
- **Verificação pública** pelo id do envelope, sem login.
- Veem o envelope: o dono, os signatários e `signum:manage`.

### Arquivos
- Pastas em árvore e arquivos no MinIO. Upload e download são feitos
  **direto** pelo navegador, por URL pré-assinada (15 min); o limite é
  `UPLOAD_MAX_FILE_MB` (100 MB).
- **Acesso a uma pasta:**
  - `files:manage` global tem acesso total;
  - `files:manage` com escopo tem acesso total às pastas cuja **unidade
    dona** (da própria pasta ou de uma acima) ele cobre;
  - o **dono** da pasta, ou de qualquer pasta acima dela, tem acesso total;
  - a **ACL** de qualquer nível acima (herança) dá leitura, e escrita se
    `can_write`.
- Sujeitos da ACL: `everyone`, `user`, `perfil`, `ad_group`, `unidade`,
  `departamento`.
- Alterar a ACL, renomear ou excluir a pasta exige acesso total.
- **Unidade dona** (opcional): marca quem está lotado na unidade ou tem
  `files:manage` cobrindo-a; trocar exige poder marcar a antiga e a nova.
  Levar para a raiz uma pasta cuja dona era herdada exige ser o dono dela
  ou marcá-la antes.
- Nomes são únicos dentro da pasta. Pasta com conteúdo só é excluída com
  confirmação recursiva. Não se move uma pasta para dentro de si mesma.

### Mercúrio (chat)
- **Salas:**
  - **global** (todos);
  - **de departamento**: acesso por grupo do AD ou lotação no
    departamento, e `mercurio:manage`;
  - **direta** (duas pessoas; não se abre conversa consigo mesmo).
- Criar ou arquivar sala e moderar mensagens: `mercurio:manage` cobrindo
  o departamento da sala (sala global e direta: só a gestão global). Sala
  arquivada é só leitura.
- Mensagens de 1 a 4.000 caracteres. O autor **edita nos primeiros 15
  minutos** e pode excluir. Tudo chega em **tempo real**.
- Não lidas por sala; "marcar como lida" zera o contador.

### Agenda
- Eventos com visibilidade:
  - **público:** aparece no site;
  - **interno:** todos os autenticados;
  - **privado:** só o organizador.
- Duração de até 31 dias.
- Salas com capacidade, recursos e **unidade dona**: criar, editar e
  excluir exigem `calendar:manage` cobrindo a dona (sala sem dona é
  institucional). Salas inativas aparecem só para a gestão que as cobre. **Sem conflito:**
  uma sala não aceita duas reservas no mesmo horário. Sala inativa não
  aceita reservas, e sala com reservas futuras não é excluída (desative).
- Só o organizador ou `calendar:manage` na unidade dona da **sala
  reservada** altera, cancela ou vê um evento privado de terceiros. Evento
  sem sala é institucional. Evento cancelado não se
  altera, cria-se outro. Cancelar libera a sala.
- **Público-alvo** (seção 5): o evento interno só aparece para o público
  escolhido; com público, o evento não pode ser "público" (site), e na
  ocupação da sala aparece como "Reservado".

### Blog
- `blog:manage` cria, edita, publica, arquiva e exclui os posts da
  unidade dona que ele cobre. Quem tem só escopo escolhe a dona entre as
  suas unidades; post institucional (sem dona) é da gestão global.
- **Estados:** `draft` → `published` → `archived`, com volta a rascunho.
  Não se publica sem texto.
- Leitores veem só o publicado. Rascunho e arquivado ficam só para
  a gestão que cobre a dona. Slug único. Tipos: notícia ou comunicado.
- **Público-alvo** (seção 5): o post pode ser só para secretarias e/ou
  unidades; fora do público some da lista, do detalhe e da busca.

### Wiki
- Qualquer autenticado cria e edita. Excluir exige `wiki:manage` cobrindo a
  **unidade dona** da página (sem dona: só a gestão global).
- **Unidade dona:** vazia na criação, herda a da página-mãe. Marca uma
  unidade como dona quem está lotado nela ou tem `wiki:manage` cobrindo-a;
  trocar a dona exige poder marcar a antiga e a nova.
- **Público-alvo** (seção 5), com herança: a página é lida por quem
  satisfaz o público de **cada** página da cadeia até a raiz que tem um —
  a subpágina restringe mais, nunca abre o que a mãe fechou. Trocar o
  público de uma página: quem a criou ou a gestão da dona (qualquer um
  edita, mas não esconde dos colegas o que é de todos).
- **Controle de concorrência:** a edição informa a versão aberta. Se outra
  pessoa salvou antes, a edição é recusada (`409`) em vez de sobrescrever.
- Histórico de revisões com restauração. Árvore de páginas: não se exclui
  página com subpáginas, e uma página não fica dentro de si mesma.

### Catálogo de Serviços (Carta de Serviços)
- `catalog:manage` cria, publica e arquiva os serviços da unidade
  responsável que ele cobre (sem unidade: gestão global).
- **Publicar exige** resumo e ao menos um **canal de atendimento** (Lei
  13.460/2017).
- Publicado aparece no site sem login. Publicado **não é excluído**
  (arquive antes). A unidade responsável precisa existir.

### Produtos digitais
- `produtos:manage` cadastra o produto da unidade provedora que cobre
  (sem unidade: gestão global): nome, utilidade, garantia e o estágio do
  ciclo de vida — descoberta, desenho, aquisição, construção, transição,
  operação, entrega e suporte.
- Mudar o estágio é uma ação à parte da edição; repetir o mesmo estágio
  não gera evento nem auditoria.

### Atendimento (central de serviços)
- **Oferta** é o que o servidor pode pedir, em linguagem simples ("não
  consigo acessar o e-mail"). Não é a Carta de Serviços do site. O
  **tipo** da oferta decide o fluxo: **incidente** (algo parou) ou
  **requisição** (um pedido). Pode apontar para um produto da mesma
  unidade. **Equipe** reúne servidores ativos lotados na unidade.
  Cadastrar os dois: `atendimento:manage`.
- **Abrir** (`atendimento:abrir`): o servidor escolhe uma oferta ativa e
  descreve o pedido. A solicitação herda da oferta o tipo, a unidade que
  atende e o produto, e ganha um número sequencial.
- **Duas portas para o mesmo chamado.** Na Central, a pessoa entra com
  login. No WhatsApp, quem já deixou o número: sem chamado em andamento,
  ou respondendo `novo`, escolhe o serviço, o título, a descrição e os
  campos obrigatórios da oferta. Os opcionais ficam para a Central. A
  resposta num chamado que já existe continua virando comentário; com
  mais de um, a mensagem cita o `#N`. Quem atende responde pela Central.
  A lista sai como mensagem da API oficial; na Evolution, os mesmos itens
  vão numerados. A Evolution segue fora dos termos da Meta.
- **Triagem:** até 30 regras por unidade, em ordem. A primeira que casa
  (oferta, palavra no título, unidade de quem pede — o que estiver
  preenchido) define a prioridade pela matriz já gravada e avisa só a
  equipe escolhida. Não marca responsável. Sem regra, o chamado segue
  com impacto e urgência médios.
- **Resposta pronta:** uma resposta pública e uma nota interna por
  oferta. Quem cadastra vê o texto já gravado da oferta. A equipe cola
  o texto na caixa. O envio não é automático.
- **Chamado mensal:** no dia 1 a 28, no fuso da política (ou no da instalação),
  uma vez naquele mês. Quem criou a marca é o solicitante. O prazo
  começa na abertura, como em qualquer chamado.
- **Quem vê:** quem abriu e quem tem `atendimento:atender` na unidade da
  solicitação. Para os demais, ela não existe (404).
- **Responsável:** só um membro ativo de uma equipe da unidade.
  Assumir uma solicitação aberta já a põe em atendimento; não se atende
  sem responsável.
- **Estados:** `aberto`, `em_atendimento`, `aguardando_servidor`,
  `aguardando_terceiro`, a conclusão (`resolvido` no incidente,
  `atendido` na requisição), `encerrado` e `cancelado`. A equipe move
  entre eles; quem abriu cancela enquanto ninguém começou e, depois da
  conclusão, confirma (encerra) ou reabre. Quando a equipe aguarda o
  servidor, a resposta dele devolve a solicitação ao atendimento.
  Encerrada ou cancelada não muda mais nem recebe comentário.
- **Contrato de apoio:** o chamado aponta um contrato vigente e guarda a cópia do prazo. O tempo em `aguardando_terceiro` conta em horas úteis do expediente da unidade (a política de prazo, com feriados). Sem política, a conta é corrida. O número de horas não muda se o contrato for editado depois.
- **Conversa:** a resposta é vista pelas duas pontas; a **nota interna**
  é só da equipe e não chega a quem abriu, nem no aviso.
- Cada passagem de estado fica registrada com horário e autor (base do
  prazo, na fase seguinte); toda mudança gera evento e auditoria. Os
  avisos vão para o sino de quem abriu, do responsável e, na abertura, da
  equipe da unidade — nunca para quem fez a ação.
- **Fila em lista ou quadro:** as duas vistas leem a mesma consulta e
  mudam o estado pela mesma passagem. No quadro, o cartão só vai para uma
  coluna que a regra permite; se a API recusar (ex.: atender sem
  responsável), ele fica onde estava. Arrastar é atalho: todo cartão tem
  o seletor "Mover para…" (teclado, toque e leitor de tela). Cancelar,
  só pela tela da solicitação, com confirmação.
- **Tempo real:** quem está com a fila, o quadro ou a solicitação aberta
  vê a mudança de um colega sem recarregar. O aviso não leva conteúdo —
  só diz o que mudou, e a tela busca de novo pela API. A fila de uma
  unidade só é assinada por quem atende ali; a nota interna só chega à
  equipe.
- **Prazo (tempo útil):** cada unidade tem uma **política** —
  fuso, turnos de expediente (até 4 por dia), a matriz **impacto x
  urgência → prioridade** (as 9 combinações) e as **metas** de resposta
  e de solução de cada prioridade usada (resposta nunca maior que a
  solução). Unidade sem política própria usa a da unidade acima e, no
  topo, a institucional; sem nenhuma, a solicitação fica **sem prazo**.
  Cadastrar: `atendimento:manage`.
- **Feriados e pontos facultativos** não contam como tempo útil; o da
  unidade vale para as subunidades, o institucional para todas. Uma data
  por unidade. Os nacionais vêm calculados, e o calendário é o mesmo do
  protocolo (Configuração do órgão).
- A solicitação **nasce classificada** com impacto e urgência médios; a
  equipe **reclassifica** na triagem. A prioridade e as metas ficam
  gravadas na solicitação: mudar a política depois **não altera** o
  compromisso já assumido.
- **Relógios:** a **resposta** corre enquanto a solicitação está aberta e
  ninguém começou; a **solução** corre aberta ou em atendimento. As duas
  esperas (`aguardando_servidor`, `aguardando_terceiro`) **pausam** a
  solução; a conclusão a para, e a reabertura volta a contar.
- **Semáforo:** no prazo, atenção (75%), crítico (90%), vencido (100%);
  com o relógio parado, cumprido ou descumprido. Só a equipe vê o prazo.
- **Alertas** aos 75%, 90% e no vencimento. Aos 75%, o sino é do
  responsável ou, sem ele, da equipe da unidade. Aos 90%, nas duas horas
  finais e no vencimento, a equipe da unidade recebe o mesmo aviso junto
  com o responsável. O responsável não é trocado. Cada limiar avisa uma
  vez por pessoa, solicitação e relógio, mesmo com várias réplicas do
  worker.
- **Busca:** número, título e descrição entram na Busca Global para quem
  abriu a solicitação e para quem atende a unidade. O resultado mostra
  número, título, oferta e estado. A descrição não aparece no trecho, e
  a solicitação não vai para o índice público.
- **Aviso de 2 horas:** com o relógio correndo, o vencimento marcado e a
  meta maior que 2 horas, o sino avisa de novo o responsável e a equipe
  da unidade quando falta no máximo 2 horas. A chave é outra (`…:2h`),
  então o aviso de percentual continua valendo. Relógio parado, já
  vencido ou com meta de até 2 horas não dispara esse aviso. O chamado
  que nasce dentro da janela não alerta na abertura.
- **Avaliação (CSAT):** só quem abriu, e só com a solicitação
  `resolvido`, `atendido` ou `encerrado`. Uma nota de 1 a 5, comentário
  opcional de até 4.000 caracteres, uma vez: a nota não se altera. A
  avaliação não vira comentário. O responsável recebe o aviso. Entra no
  "meus dados"; na eliminação fica como registro do serviço, ligada à
  conta anonimizada, no mesmo critério dos comentários.
- **Indicadores da central** (`GET /api/v1/atendimento/governanca`,
  `atendimento:atender`, no escopo de quem atende): MTTR é a média do
  tempo útil do relógio de solução dos incidentes concluídos com o
  relógio parado; MTBF é o intervalo médio entre as aberturas de
  incidentes não cancelados (precisa de pelo menos dois); SLA é a
  parcela cumprida entre as soluções concluídas com prazo; FCR conta a
  concluída que nunca esperou e entrou em atendimento no máximo uma vez.
  Sem amostra o número vem nulo. A amostra para em 5.000 e a resposta
  marca o truncamento. A média de satisfação usa todas as notas do
  escopo e devolve as cinco mais recentes.
- **Visita (atendimento externo):** quem atende a unidade registra a
  **chegada** (check-in) a partir da solicitação; junta **fotos** e a
  **assinatura** de quem recebeu; registra a **saída** (check-out) com o
  nome de quem recebeu. Uma visita aberta por técnico e solicitação; só o
  técnico da visita a altera. Visita aberta por engano é **cancelada**.
- **Localização (LGPD):** lida **só** na chegada e na saída, nunca em
  segundo plano. Base legal: execução de política pública (art. 7º, III,
  e art. 23), gravada em cada visita e mostrada ao técnico antes da
  leitura. Sem permissão de localização, a visita não é registrada.
  Com destino informado, a chegada mede a distância e marca **fora da
  área** — sem recusar, porque o GPS erra.
- **Retenção:** as coordenadas são apagadas **um ano** depois da última
  leitura (worker de hora em hora; a auditoria registra quantas visitas
  foram tocadas). Horário, distância, "fora da área", fotos e assinatura
  ficam. A **auditoria e os eventos nunca levam coordenadas** (a trilha é
  imutável e não poderia ser apagada).
- **Quem vê a posição:** só a **supervisão** (`atendimento:atender` na
  unidade) e só das visitas **em andamento**; o mapa abre no
  OpenStreetMap, fora do sistema. O detalhe da solicitação mostra a
  visita sem coordenadas, para a equipe e para quem abriu. Fotos e
  assinatura abrem por URL temporária, para quem vê a solicitação.
- **Sem rede:** chegada, fotos, assinatura, saída e cancelamento ficam
  guardados no aparelho e sobem, em ordem, quando a conexão volta. O
  horário vale o do aparelho (até 7 dias de atraso; não antes da
  abertura da solicitação). Reenviar não duplica.
- **Direitos do titular:** "meus dados" inclui as solicitações abertas,
  os comentários escritos e as visitas feitas (com as coordenadas ainda
  guardadas). A eliminação apaga as coordenadas das visitas da pessoa;
  solicitações, comentários e visitas ficam como registro da prestação do
  serviço, ligados à conta anonimizada.
- **Perguntas da oferta:** até 20, cada uma com rótulo e tipo texto, número
  ou lista. A lista exige opções. A chave sai do rótulo quando fica em
  branco. A resposta entra na abertura e não muda depois. Chave
  desconhecida, obrigatório vazio, número com letra ou opção fora da
  lista recusam a abertura.
- **Acompanhamento de quem pediu:** a lista diz o próximo passo em
  português comum. A equipe está cuidando, pediu uma resposta, cabe
  avaliar, o pedido encerrou ou foi cancelado. Não há outra tela para
  a mesma pessoa.
- **Série diária:** de hora em hora o worker grava o retrato do dia
  civil de cada unidade que já teve chamado e uma linha de todo o
  escopo. O dia segue o fuso da política da unidade; sem política, vale
  o da instalação. Quem cobre várias unidades lê a janela no fuso
  institucional. O dia corrente é atualizado. Os dias anteriores ficam,
  inclusive os que já foram gravados em UTC.
  `atendimento:atender` lê até 366 dias. Sem amostra, o indicador fica
  vazio. Quem cobre mais de uma unidade não recebe um intervalo entre
  falhas misturado.
- **Correio:** o aviso do atendimento (passagem e pedido de avaliação)
  sai por e-mail depois do sino, se o SMTP estiver configurado. Falha
  de envio não desfaz a solicitação. Os outros módulos continuam só no
  sino. A resposta recebida vira comentário quando o assunto traz o
  número do chamado e o remetente é o e-mail de quem abriu ou de quem
  atende. A mesma mensagem não entra duas vezes. Remetente estranho,
  chamado encerrado ou número ausente não geram comentário.
- **Separação das 3 entidades provedoras (ADR 075 / ADR 078):** o catálogo de
  ofertas enriquecido (`GET /api/v1/atendimento/catalogo`) identifica a
  secretaria/entidade provedora de cada oferta (no cenário importado do GLPI:
  **Prefeitura/SECITI**, **Saúde/SMS** e **Educação/SEMED**). Na central do
  solicitante (`/atendimento`), quando há mais de uma entidade provedora, o
  catálogo pré-seleciona automaticamente a central correspondente à lotação
  do servidor e exibe abas para alternar entre as centrais ou consultar todas,
  evitando colisão de ofertas homônimas entre secretarias.
- **Integrações e carga do GLPI (ADR 072, 075, 076, 078, 079, 080, 081):**
  `integracoes:manage` gerencia conexões, área de preparo, inventário e a
  tabela De-Para; `integracoes:conector` autentica o conector de máquina
  (`nova_con_`). A sugestão da tabela De-Para vincula automaticamente as 3
  entidades do GLPI (`PREFEITURA` → `SECITI`, `SMS` → `SMS`, `SEMECEL` →
  `SEMED`), importa acompanhamentos e soluções técnicas (`ITILSolution`),
  expediente, feriados, grupos técnicos por entidade e regras de triagem, e
  preserva `takeintoaccountdate` e `waiting_duration` nas passagens de estado
  para não distorcer TTO, pausa de SLA, FCR e experiência (XLA).
  Com a sincronização ligada até a virada (ADR 081), chamados espelhados do
  GLPI ficam somente leitura no atendimento local (`ErrEspelho`) e recebem as
  atualizações incrementais da origem.
- **Vínculo persistente Solicitação ↔ Ativo (CMDB) e Rastreabilidade Reversa:**
  quem atende a unidade pode vincular ou desvincular um **Item de Configuração**
  (`PUT /api/v1/atendimento/solicitacoes/{id}/ativo`, gravando `ativo_id` e
  `ativo_nome` na solicitação e auditando a ação). O ativo precisa pertencer à
  mesma unidade da solicitação e o módulo de ativos precisa estar ligado;
  chamados encerrados, cancelados ou espelhados do GLPI recusam a alteração.
  A fila (`GET /api/v1/atendimento/fila`) aceita `?ativo_id=` e a ficha da
  solicitação exibe os **Problemas**, **Mudanças** e **Projetos** vinculados.
  No relatório por secretaria (`GET /api/v1/atendimento/relatorio/secretarias`),
  cada linha de `Equipes (OLA)` inclui o `unidade_id` da secretaria de topo para
  acompanhar o filtro por entidade (`SECITI`, `SMS`, `SEMED`).
- **Gestão de SLAs Independentes e Amarrações por Categoria (ADR 082):**
  `atendimento:manage` gerencia Acordos de Nível de Serviço independentes (`atendimento_slas`),
  definindo tempos de Primeira Resposta (TTO) e Solução (TTR) em minutos/horas, calendário
  operacional (`expediente` vs. `corrido_24x7`) e pausa automática em estados de espera.
  Cada categoria do catálogo (`atendimento_categorias`) pode ser amarrada diretamente a uma SLA
  específica (`PUT /api/v1/atendimento/categorias/{id}/sla`), determinando automaticamente os
  prazos de atendimento na abertura e reclassificação de chamados, em paridade com o modelo do GLPI.
  Caso a categoria não possua SLA vinculada, o chamado herda os prazos calculados pela matriz de
  Urgência × Impacto da política da unidade.

### Ativos
- `ativos:read` consulta os itens e relações no escopo da unidade (concedido
  também aos perfis operacionais da cadeia ITIL v5 para vínculo cruzado);
  `ativos:manage` cadastra, edita e relaciona os itens da unidade que cobre: equipamento,
  sistema ou licença, serviço contratado, rede ou outro. Estados:
  planejado, em uso, em manutenção, desativado. Não há exclusão: o ativo
  que sai de uso fica **desativado**, para que o histórico de chamados, problemas,
  mudanças e projetos siga apontando para ele.
- **Ficha do Item de Configuração (`/ativos/[id]`):** reúne dados patrimoniais,
  inventário coletado pelo agente, relações na CMDB (`depende`, `composto`,
  `conectado`) e rastreabilidade reversa nas 4 práticas ITIL v5 (**Chamados**,
  **Problemas**, **Mudanças** e **Projetos** vinculados ao ativo).
- O **identificador** (patrimônio, número de série) é opcional, mas,
  quando informado, não se repete.
- Pode apontar para o **produto digital** que sustenta, desde que o
  produto seja da mesma unidade (produto institucional, só com ativo
  institucional). A tela de produtos leva
  aos ativos de cada produto.
- **Relações:** um ativo aponta para outro como dependência, composição
  ou conexão. Os dois precisam estar no escopo de quem cadastra. A
  dependência não pode fechar ciclo. Não há varredura de rede.
- **Agente:** `ativos:reportar` deixa a própria máquina informar
  identificador, nome, sistema, processadores, memória, discos locais e
  até 100 programas (nome e versão, sem caminho). Acima disso a lista é
  parcial. A unidade é a do escopo quando há uma só; com várias, o
  relato traz a unidade. Patrimônio cadastrado à mão não muda, e a
  edição manual não apaga a medida já gravada. Desativado e em
  manutenção conservam o estado. O mesmo relato não gera nova
  auditoria. O programa não lista a rede nem compartilhamento.
- **Credencial da máquina:** quem gerencia ativos emite um segredo para
  a unidade. Ele aparece uma vez. O bearer `nova_agt_` só tem
  `ativos:reportar` nessa unidade e não é uma conta de pessoa. Revogar
  invalida o segredo e conserva o registro.

### Problemas e erros conhecidos
- **Problema** é a causa por trás de um ou mais incidentes. `problemas:read`
  consulta, `problemas:manage` registra, investiga e liga. A unidade dona
  é a do escopo de quem registra.
- **Estados:** `registrado` → `em_analise` → `erro_conhecido` (opcional)
  → `resolvido` → `encerrado`. Erro conhecido e resolvido podem voltar à
  análise; encerrado não sai. **Erro conhecido exige solução de contorno**; **resolver e encerrar
  exigem causa raiz**. O banco também recusa essas combinações. Editar não
  apaga o que o estado atual exige.
- **Vínculos:** incidentes (só solicitações do tipo incidente) e ativos,
  da mesma unidade do problema.
  O vínculo guarda número e título do incidente no momento da ligação.
  Ligar de novo o que já está ligado não duplica. Problema encerrado não
  aceita nem desfaz vínculos. A listagem (`GET /api/v1/problemas`) aceita
  `?solicitacao_id=` e `?ativo_id=` para consulta reversa a partir do chamado
  ou do item de configuração.
- **No incidente:** o técnico vê o problema relacionado e, se já for erro
  conhecido, o contorno a aplicar.
- **Sugestões de recorrência:** uma oferta com **3 ou mais incidentes em
  30 dias** na mesma unidade aparece como sugestão, sem contar os
  incidentes já ligados a algum problema. "Abrir problema" cria o problema
  e liga todos esses incidentes. Sem o módulo de atendimento ligado, não
  há sugestões.

### Mudanças
- **Tipos:** **padrão** (rotineira, pré-aprovada), **normal** e
  **emergencial**. Risco baixo, médio ou alto. `mudancas:manage` registra
  e conduz; `mudancas:aprovar` decide.
- **Estados:** `rascunho` → `em_avaliacao` → `aprovada` | `rejeitada`;
  `aprovada` → `em_execucao` → `concluida` | `falhou`. Rascunho,
  rejeitada, em avaliação e aprovada podem ser **canceladas**. A rejeitada
  é corrigida e reenviada; só rascunho e rejeitada são editáveis.
  Concluída, falhou e cancelada não mudam mais de estado.
- **Enviar para aprovação exige** a janela planejada (início antes do
  fim) e, fora da padrão, o **plano de reversão**. A padrão é aprovada no
  envio, com a decisão registrada como automática.
- **Segregação:** quem pediu a mudança **não a aprova nem a rejeita**,
  mesmo tendo `mudancas:aprovar`. Rejeitar exige **parecer**; aprovar o
  aceita. Toda decisão fica registrada com autor, data e parecer.
- **Execução:** iniciar grava o horário real de início; concluir e
  falhar gravam o fim. **Falhar exige o resultado** (o que foi revertido).
- **Vínculos:** problemas, incidentes e ativos da mesma unidade da
  mudança (institucional com institucional). O rótulo é guardado no momento da ligação. Mudança
  cancelada não aceita nem desfaz vínculos; a concluída e a que falhou
  aceitam (para ligar a mudança ao problema que ela resolveu).
- **Concluir vínculos junto** (`resolver_vinculos` na passagem para
  `concluida`): na mesma transação, cada incidente vinculado vai para a
  conclusão do tipo dele e cada problema vinculado vai para `resolvido`,
  se a máquina de estados já permitir. Vínculo já concluído é ignorado.
  Ativo não é resolvido. Se algum vínculo não puder ser concluído
  (sem responsável, cancelado, fora do estado, problema sem causa raiz,
  ou o módulo desligado), a mudança inteira permanece como estava. Os
  avisos do sino saem só depois do commit. A folha da RFC imprime o que
  está gravado (risco, justificativa, plano de reversão, decisões e
  vínculos); o navegador gera o PDF.
- **Nota de risco:** opcional, de 5 a 15. Até 7 é baixo, até 11 é médio,
  acima é alto. Nota fora da faixa do risco escolhido é recusada. A
  folha da RFC mostra a nota quando ela está gravada.
- **Congelamento:** um período, da unidade ou de toda a instituição, em
  que mudança nova não é criada com janela sobreposta nem enviada para
  avaliação. A mudança já agendada não é cancelada.

### Contratos e licenças
- `contratos:manage` cadastra fornecedor, contrato e licença no escopo
  da unidade. A licença guarda nome, fornecedor, quantidade de assentos,
  vencimento e, se informado, o nome do programa. A chave secreta não é
  gravada. A conta de instalações lê ativos em uso ou manutenção. Sem
  inventário, a tela diz que nenhum ativo informou programas. Se o
  agente cortou a lista em 100, a conta fica marcada como parcial.
- O prazo de atendimento do fornecedor, quando informado, vai de 1 a 8760 horas. No chamado, essas horas são úteis: seguem o expediente da unidade que atende.
- O sino avisa uma vez em cada marco: 30 dias, 7 dias, no dia e depois
  do vencimento. O aviso vai para quem administra ou tem
  `contratos:manage` no alcance da unidade.

### Cofre de senhas
- O Keycloak autentica a pessoa. O grupo do AD vira um perfil com escopo,
  como nas outras concessões. A senha do cofre não fica em atributo do
  Keycloak nem numa role por segredo.
- `cofre:read` vê nome, usuário, tipo e endereço. `cofre:reveal` revela a senha.
  `cofre:manage` guarda, troca e exclui. `cofre:grant` move o segredo
  para outra unidade que também alcança. Quem administra revela, e essa
  revelação também fica na auditoria.
- A lista e a busca não devolvem a senha nem o texto cifrado. Revelar é
  um POST. A auditoria grava quem revelou, o segredo e a unidade — nunca
  o valor.
- Cada segredo tem a própria chave, embrulhada por `COFRE_MASTER_KEY`.
  Essa chave não é a `CONFIG_ENCRYPTION_KEY`. O texto cifrado está
  amarrado ao segredo, à versão e à unidade.
- Revelar usa a sessão de quem já entrou e tem `cofre:reveal`. Não pede
  a senha de acesso de novo. A auditoria grava quem revelou, nunca a
  senha. Credencial de máquina não revela. Retirar o segredo, que
  reserva o item, continua pedindo a senha de acesso.
- O item é da organização: máquina, aplicação, painel ou outro. Máquina
  é VM ou container: o endereço é o IP e o acesso mostrado é SSH
  (IP, usuário e senha). Aplicação mostra o usuário e a senha de
  administrador. A senha não aparece na lista. Um painel aponta as
  máquinas que administra, pelo identificador, sem copiar a senha delas.
- Quem revela pode retirar o segredo por um prazo, de 15 minutos a 8
  horas. Enquanto a retirada vale, outra pessoa não revela nem retira.
  Quem retirou, ou quem administra, devolve antes do prazo. A lista
  mostra quem retirou e até quando, sem a senha.
- Um segredo marcado rotaciona ao devolver, ao vencer a retirada e a
  cada 30 dias. A senha nova fica só no cofre. O endereço não muda
  sozinho: a lista avisa até alguém com `cofre:manage` registrar que
  aplicou. Segredo sem a marca, e senha trocada à mão, não rotacionam.
- A pasta é da unidade e tem a própria lista de pessoas. Quem não está
  nela não vê o segredo, mesmo com `cofre:read` na unidade. Revelar
  continua pedindo `cofre:reveal` na unidade e a marca de revelar na
  pasta. Quem tem `cofre:manage` na unidade vê a
  pasta, troca a lista de pessoas e coloca o segredo nela na criação
  ou depois, sem mudar a senha. Apagar a pasta só vale quando ela está
  vazia: senha dentro dela impede a exclusão, e a senha não sai junto.
  Mover de unidade tira o segredo da pasta. Não é role do
  Keycloak.
- O chamado pode guardar o id do segredo. A senha não é copiada. Quem
  abriu o pedido não vê o id. O cofre desligado e a solicitação
  encerrada recusam o vínculo.

### Projetos
- **Finalidade:** Gestão e acompanhamento de iniciativas, planos de ação, cronogramas e entregas estratégicas ou operacionais.
- **Permissões e escopo:** `projetos:read` para consulta e `projetos:manage` para criação, edição, transição de estado, tarefas, vínculos e apontamentos no escopo da unidade dona do projeto (sem unidade: gestão institucional). Projeto `cancelado` não aceita edições nem novos vínculos.
- **Ciclo de vida do projeto:**
  - `planejado` → `em_andamento` | `cancelado`
  - `em_andamento` → `suspenso` | `concluido` | `cancelado`
  - `suspenso` → `em_andamento` | `cancelado`
  - `concluido` e `cancelado` encerram o ciclo de vida. Ao concluir, o sistema avisa quem pode reabrir (superior ou administrador) e o gerente, com o link da ficha; quem concluiu não recebe o próprio aviso. Reabrir um concluído não é passagem de estado: um superior (gestão na entidade ou numa unidade acima, não na própria) ou um administrador registra o motivo, de até 2000 caracteres, e o projeto volta a `em_andamento`. O gerente recebe esse aviso, com o motivo, salvo quando é ele mesmo quem reabre. O gestor da própria unidade não reabre. Projeto sem unidade só o administrador reabre.
- **Tarefas e marcos:** cada projeto possui tarefas ordenadas com estados `a_fazer`, `em_andamento`, `concluida` e `bloqueada`. O responsável é uma pessoa ativa lotada na unidade do projeto (`responsavel_id`); sem unidade, qualquer pessoa ativa. Nome digitado à mão não grava. Um nome antigo, sem id, permanece até alguém escolher uma pessoa ou limpar o campo. Na abertura guiada, cada etapa do Como nasce com o líder do projeto como responsável. Sem líder, a etapa nasce sem pessoa.
- **Vínculos da Cadeia de Valor (ITIL v5):** cada projeto pode apontar para um **produto digital** (`produto_id`) e vincular itens de **mudanças**, **problemas**, **ativos** e **solicitações**, validados quanto à existência no módulo de origem, módulo ligado no Kernel e compatibilidade de unidade. Quando o rótulo é omitido, o sistema preenche o rótulo oficial do item vinculado. A listagem aceita `?produto_id=` e `?alvo_tipo=&alvo_id=` para rastreabilidade reversa nas fichas de problemas, mudanças e produtos.
- **Visões integradas:** interface em lista, quadro Kanban e Cronograma / Linha do Tempo (Gantt). A carteira e o Gantt da ficha abrem em 90 dias e podem mostrar 30, 180 ou 365.
- **Apontamento de Horas & Timesheet:** registro de esforço técnico por tarefa ou projeto (data, horas entre 0 e 24h, custo/hora e descrição das atividades). Data inexistente (ex.: 30/02) é recusada com `422`. Cálculo automático do total de horas realizadas, custo acumulado e acompanhamento visual da taxa de queima do orçamento previsto. As horas de solicitação, problema e mudança ficam no livro desses módulos e não entram nesta conta.
- **Carta 5W2H:** na abertura, quem gere escolhe projeto em branco ou o wizard de 7 passos. Só o título é obrigatório. What, why, when, o líder e o orçamento gravam nas colunas que o projeto já tem. O líder é uma pessoa ativa da unidade, pelo mesmo critério da tarefa. Onde (texto), patrocinador, metodologia e centro de custo ficam em `projetos_carta`, 1:1. Cada etapa do Como vira tarefa em `a_fazer` com origem `how` e o líder como responsável, na mesma transação. A ficha (`/projetos/[id]`, aba 5W2H) mostra os sete blocos, o percentual de etapas `how` concluídas e o custo do timesheet contra o orçamento. Salvar a carta atualiza esses campos e não cria tarefa de novo. Projeto cancelado não aceita o salvamento. Falha ao gravar o evento do projeto desfaz a transação.

### Quadros (kanban e lista)
- **O mesmo catálogo:** problemas, mudanças, projetos, tarefas, ativos e a fila leem nome, cor e ordem em `GET /api/v1/quadros/{quadro}`. O quadro e a lista usam essa ordem, a partir de zero. O nome é rótulo. A chave da coluna é o estado do registro e não muda quando o nome muda.
- **Quem altera:** a permissão de gestão que o módulo já tem (`problemas:manage`, `mudancas:manage`, `projetos:manage`, `ativos:manage`, `atendimento:manage`). Quem só consulta lê o catálogo e não grava. Não há permissão nova.
- **Onde se configura:** cada quadro tem a página Colunas (`/problemas/colunas`, `/mudancas/colunas`, `/projetos/colunas`, `/projetos/tarefas/colunas`, `/ativos/colunas`, `/atendimento/fila/colunas`). Lá ficam o nome (até 80), a cor (`#rrggbb`) e a posição a partir de zero. A posição define o lugar da coluna no quadro e na lista. A barra da coluna não sobe, não desce e não retira. Recolher a coluna continua neste navegador.
- **Retirar:** só nessa página, e só quando a coluna está vazia. A coluna inicial do fluxo (por onde o registro nasce: registrado, rascunho, planejado, a fazer, planejado do ativo, aberto) não sai. Coluna com registro não sai — a mensagem pede para esvaziar. Retirar não apaga a chave: o estado antigo continua legível e devolver coloca a coluna no fim da ordem.
- **Coluna nova:** nasce só no quadro em que foi pedida, em `POST /api/v1/quadros/{quadro}`. A chave é gerada e não muda com o nome. É preciso dizer de quais colunas daquele quadro o card entra e para quais pode sair. Sem entrada, a coluna não nasce. O fluxo de fábrica continua e soma com essas passagens. Em mudanças, quem gere conduz a coluna nova; aprovar e rejeitar continuam com quem aprova. Na fila, quem atende conduz; quem abriu o pedido não ganha caminho novo. Entrar num estado que já exige causa, contorno, janela ou parecer continua exigindo. A coluna nova não pede campo próprio.
- **O que não muda na tela:** mover o card continua na API de estado do módulo. Na mudança, a coluna fechada conta rejeitada, falhou e cancelada. Na fila, concluídas conta resolvido e atendido; encerrada e cancelada ficam na lista, fora do quadro.
- **Auditoria:** cada alteração grava, na mesma transação, quem mudou, a chave e a ordem anterior e a nova. O nome novo não é escrito no lugar do estado.

### Seção Assistência (Central de Serviços estilo ITIL/GLPI)
- **Agrupamento unificado:** no menu lateral, a seção **Assistência** consolida:
  - **Dashboard:** fila, problemas, mudanças e projetos do escopo, mais a satisfação e os indicadores de `GET /api/v1/atendimento/governanca`. Sem amostra, o relatório escreve "sem amostra" — não preenche MTTR, MTBF, SLA nem FCR com constante. A deflexão, no mesmo retorno, conta pessoas que viram artigo e não abriram pedido em 30 dias; sem vista, o campo não vem. O sucesso das mudanças é concluídas sobre concluídas e falhas da lista carregada.
  - **Calendário Operacional:** visão cronológica integrada de janelas planejadas de mudanças (CAB), marcos de projetos e vencimentos de SLA de chamados em grade mensal e lista de prazos.
  - **Detecção de Sobreposições e Conflitos:** alerta proativo visual quando janelas de Mudanças de risco médio ou alto coincidem com outros eventos ou marcos na mesma data, prevenindo colisões operacionais em infraestrutura.
  - **Atendimento:** filas, chamados e quadro kanban de solicitações e incidentes.
  - **Problemas:** catálogo de erros conhecidos, causas-raiz e contornos.
  - **Mudanças:** planejamento de janelas, avaliação do CAB e reversões.
  - **Projetos:** planos de ação, cronogramas, marcos e entregas.
  - **Riscos:** matriz e tratamento dos riscos de TI. Aparece para quem tem `riscos:read` ou `riscos:manage`.

### Contato (ouvidoria)
- Formulário público sem login.
- Exige **consentimento LGPD**. Há um campo-armadilha contra robôs e um
  limite de **5 mensagens por hora por IP**.
- Ler: `contact:read` (contém dados pessoais). Triar: `contact:manage`.
- **Setor:** toda mensagem chega na **caixa geral** (só a gestão global).
  A triagem encaminha a um setor (unidade ativa); `contact:*` com escopo
  vê e trata só o que chegou à área dele e pode devolver à caixa geral,
  mas não encaminhar para fora da área.
- Estados: `new`, `in_progress`, `answered`, `archived`. Pode haver um
  responsável, que precisa ser um usuário ativo.

### Diretório
- Pessoas e setores. Os dados de identidade (nome, e-mail, grupos) vêm do
  Keycloak/AD.
- Cada pessoa edita o próprio cargo, telefone, ramal e bio. A **lotação
  exibida** e o perfil de terceiros exigem `directory:manage` cobrindo a
  lotação exibida atual e a nova. Perfis ocultos aparecem só para essa
  gestão.
- **Setores públicos** no site listam só entidades, unidades e
  departamentos **ativos**.

### Busca Global
- Busca em Blog, Wiki, Arquivos, Catálogo, Diretório e Trâmite, nos
  módulos ativos, **respeitando as regras de cada um**: rascunho não
  aparece, a ACL das pastas vale, o sigilo do processo vale.
- Mínimo de 2 caracteres. Acha por **prefixo** ("vacina" acha
  "vacinação") e aceita aspas, `-termo` e `or`.

### Egress (webhooks de saída)
- `egress:manage` cadastra destinos:
  - tipos webhook, n8n, Zabbix, Grafana;
  - padrões de evento (ex.: `tramite.*`);
  - segredo HMAC opcional, guardado cifrado e nunca devolvido.
- **Anti-SSRF:** destinos em rede interna, loopback, endereço de metadados
  de nuvem ou nome de container são recusados. Em produção não dá para
  desligar a proteção.
- Entregas assíncronas, com **retentativa e espera crescente** até
  `EGRESS_MAX_ATTEMPTS` (8). Há reenvio manual e teste de conexão.

### Auditoria
- `audit:read` consulta (com filtros) e exporta (LAI: CSV, JSON, XML).
  `audit:verify` confere a cadeia de hash (só global). A própria
  exportação é auditada.
- **Com escopo**, `audit:read` vê as ações de quem estava **lotado na
  área quando agiu** (a lotação gravada no registro, protegida pelo hash).
  Ações sem lotação registrada (sistema, contas só globais) ficam com a
  gestão global.

### IAM (administração delegada)
- **Só a administração global:** entidades, perfis e mapeamentos do AD.
- **Dados institucionais da entidade:**
  - **Campos:** razão social, nome fantasia, natureza jurídica, inscrições estadual e municipal, CNAE principal, regime tributário (CRT), início da atividade e registro na Junta.
  - **Sede:** CEP, logradouro, número, complemento, bairro, município (nome e código IBGE) e UF.
  - **Contato:** telefone, e-mail e site.
  - **Responsáveis:** responsável legal e cargo; contador e CRC.
  - **Formatos:** o `documento` só aceita **CNPJ válido**, gravado com os 14 dígitos. Natureza jurídica (4), CNAE (7), CEP (8) e IBGE (7) são gravados só com os dígitos. A UF fica em maiúsculas. O CRT é 1, 2, 3 ou 4, ou vazio quando não se aplica. O e-mail é um endereço simples e a data segue `AAAA-MM-DD`. Cada texto tem no máximo 300 caracteres. Fora disso a resposta é `422`, com o nome do campo.
  - **Responsável e contador:** são **pessoas do cadastro de pessoas**, e não CPFs gravados na entidade. A lista de entidades é lida por qualquer usuário logado e por isso só mostra o id; o CPF fica sob o controle de acesso de `pessoas`. Uma pessoa que não existe, ou que quem grava não enxerga, dá `422`. Uma pessoa em uso como responsável não pode ser apagada (FK `RESTRICT`).
  - **PUT substitui o cadastro inteiro:** a tela sempre envia todos os campos. Na edição, a pessoa já vinculada continua entre as opções mesmo se a lista de pessoas não carregar (por exemplo, sem permissão), e salvar não a apaga.
- **Estrutura:** com `iam:manage` numa unidade, cria e exclui as
  subunidades dela, edita a própria unidade e as de baixo (mudar de mãe
  exige cobrir o destino) e cuida dos departamentos. Numa entidade, também
  cria e exclui as unidades de 1º nível.
- **Lotações:** só com escopo dentro da área e com perfil cujas permissões
  o delegado tem naquele escopo. Ele vê só as lotações que cobre.
- **Contas:** `users:read` com escopo vê as contas com alguma lotação na
  área (manual ou por grupo do AD) e as sem lotação, para lotá-las.
  `users:manage` com escopo edita, redefine a senha e desbloqueia só
  conta **inteiramente** na área (todas as lotações cobertas) e sem o papel
  de administrador.

- **Chefias (ADR 090):** com `chefias:manage` na área, designa titular e
  substitutos (com ordem) de unidade e de departamento, com início, fim e
  ato. Um titular por vez, e a mesma pessoa uma vez por posição. A
  designação que já valeu só se encerra (nunca volta para trás); só a
  agendada se exclui. A chefia imediata de alguém sai da lotação principal:
  departamento, unidade e unidades acima. Ninguém chefia a si mesmo, conta
  desativada não chefia, e com o titular ausente responde o primeiro
  substituto presente.

### LGPD
- **Aceite do termo:** anônimo (identificador do navegador) ou da conta,
  com versão e IP.
- **Direitos do titular:** "meus dados" (acesso e portabilidade, incluindo
  os dados pessoais dos módulos) e pedido de exclusão, processado com
  retentativas.

### Transparência
- Endpoints públicos, sem login: dados da plataforma, módulos ativos,
  conjuntos de dados e estatística de ações da auditoria.

---

## 8. Pontos de atenção (comportamento atual)

Comportamentos do código hoje que merecem decisão de quem administra:

1. **Permissões de plataforma exigem concessão global** (seção 5): um
   `monitoring:read` ou `modules:manage` dado numa unidade não vale.
2. **Processo sigiloso não é visto nem por `tramite:manage`.** É
   intencional (só autor e credenciados), mas quem administra precisa
   saber.
3. **Sem isolamento entre entidades** (seção 6): uma implantação serve a
   uma organização (que pode ter várias entidades), não a várias
   organizações independentes.

Corrigidos (antes eram pontos de atenção): perfis de gestão com escopo
valiam para a plataforma toda (ADR 013); estrutura desativada seguia
dando acesso e recebendo processos, e excluir uma unidade-mãe deixava as
subunidades sem mãe em silêncio — ver a seção 2.4. Reabrir processo
passou a valer para `tramite:route` na unidade atual, que é o que o
perfil Protocolo já tem; `tramite:manage` continua reabrindo e segue
necessário para processo restrito fora da lotação.

### 9. Catálogo de Atendimento e Alinhamento Kanban vs. Lista (Pós-Migração GLPI)

1. **Central de Atendimento ("Abrir um chamado"):**
   - O portal principal adota a nomenclatura oficial "Abrir um chamado" (em vez de "Fazer um pedido") para requisições e "Relatar um problema" para incidentes.
   - **Resolução de Entidade Provedora:** Usuários com lotação (seja em nível de departamento, unidade ou entidade) têm sua secretaria raiz detectada automaticamente através da árvore hierárquica (`v1/iam/org-tree`). O catálogo inicializa filtrado para a central da secretaria correspondente do usuário.
   - **Deduplicação de Serviços:** Ofertas com nomes idênticos importadas de múltiplas entidades (ex.: SECITI, SMS, SEMED) ou recargas de GLPI são deduplicadas por entidade/chave. Ao alternar para "Todas as centrais", as ofertas exibem distintivo explícito da secretaria provedora (`Badge`), evitando confusão ao solicitante.

2. **Paridade Rigorosa entre Kanban e Listas Operacionais:**
   - **Fila de Atendimento (`/atendimento/fila`):** Os parâmetros de busca (`q`), recorte de unidade (`unidade`), categoria, prioridade, período e situação (`situacao`) são compartilhados integralmente entre o modo Lista e o modo Quadro (Kanban).
   - **Chamados Concluídos e Migrados:** Por padrão operacional, o quadro foca no fluxo em andamento (`abertas`). Quando a situação selecionada for `"todas"`, o quadro incorpora as colunas de "Encerradas" e "Canceladas", exibindo os chamados importados do GLPI e concluídos.
   - **Problemas e Projetos (`/problemas`, `/projetos`):** A busca textual rápida (`busca`) e o filtro por unidade (`unidadeFiltro`) operam de forma bidirecional e simétrica tanto na visualização em lista quanto no quadro Kanban.


---

### 10. Arquitetura de Navegação Estilo GLPI, Perfis SSO/AD e Ciclo de Vida Modular

1. **Estrutura de Menus em 5 Seções Especializadas:**
   - Inspirada no GLPI e nas práticas ITIL v5, a barra lateral é particionada em grupos funcionais de alto nível:
     - **Assistência (ITSM / ITIL v5):** Dashboard de Governança, Calendário Operacional, Atendimento (Chamados/Requisições), Problemas, Mudanças (RFC), Projetos e Riscos.
     - **Ativos (CMDB / Gerenciamento de Configuração):** Ativos de TI (Hardware, Software, Redes) e Catálogo de Produtos Digitais.
     - **Módulos (Ferramentas de Apoio & Trâmites):** Processos Administrativos (Trâmite/Protocolo), Ocorrências Graves de TI, Wiki (Base de Conhecimento), Mercúrio (Chat) e Cofre de Senhas.
     - **Administração (Pessoas, Estrutura & Governança - Core Imutável):** Gestão de Usuários, Estrutura Organizacional, Perfis de Acesso, Mapeamento AD e Trilha de Auditoria (WORM).
     - **Configuração (Infraestrutura, Conectores Técnicos & Plugins):** Identidade Visual, Módulos do Kernel, Canais de Aviso (WhatsApp/E-mail), Integrações (GLPI Conector), Keycloak SSO, Inteligência Artificial, Egress & Webhooks e Monitoramento.

2. **Experiência do Usuário Normal (Servidor Solicitante):**
   - Usuários com o perfil básico `Servidor` (possuidores apenas de `atendimento:abrir`, representando a maioria do funcionalismo público) recebem uma interface estritamente enxuta:
     - Na **Assistência**, visualizam exclusivamente o item **Atendimento** para submeter chamados ("Abrir um chamado" / "Relatar um problema") e acompanhar o andamento em linguagem acessível ("Minhas solicitações"). O Dashboard de governança e o Calendário de TI são **ocultados** para este perfil.
     - As seções **Ativos**, **Administração** e **Configuração** permanecem 100% invisíveis e inacessíveis.
   - **Concessão Granular ao Cofre:** Caso um servidor comum necessite de credenciais funcionais (ex.: sistemas tributários ou bancários), a permissão `cofre:read` e `cofre:reveal` pode ser atribuída à sua lotação ou grupo do AD; o item `/cofre` passa a figurar dinamicamente no menu de Módulos, restrito às pastas autorizadas.

3. **Federação SSO & Mapeamento de Grupos do Active Directory (ADR 074 / ADR 077):**
   - O provisionamento de papéis é automático via tokens OIDC emitidos pelo Keycloak federado ao AD.
   - A tabela `ad_group_mappings` traduz os grupos do AD (`GG_TI_*`, `GG_AUDITORIA_*`, `GG_TODOS_SERVIDORES`) diretamente para perfis RBAC com escopo institucional ou por secretaria (`SECITI`, `SMS`, `SEMED`), dispensando intervenção manual no cadastro de acessos.

4. **Ciclo de Vida Modular e Colapso Dinâmico de Seções (Kernel):**
   - Cada plugin técnico é passível de ativação ou desativação em tempo real por administradores em `/configuracao/modulos`.
   - Se um módulo for desativado (ex.: `mudancas`), ele é removido instantaneamente da barra lateral e das fichas de detalhes de outros módulos sem necessidade de recarregar a aplicação.
   - Caso todos os módulos de uma seção estejam desativados ou fora do alcance do perfil do usuário, **o cabeçalho da seção inteira colapsa**, mantendo a interface sempre organizada e contextualizada.

---

### 11. Governança de Perfis Técnicos, Atribuição de Chamados e Catálogo de Serviços (Alinhamento GLPI)

1. **Segregação de Papéis: Perfil Técnico vs. Usuário Solicitante (Self-Service):**
   - **Solicitante / Servidor Comum (`atendimento:abrir`):** Opera na interface de autosserviço (central do solicitante). Pode apenas submeter pedidos (requisições) ou falhas (incidentes), responder a questionamentos da equipe e avaliar o serviço concluído. **Nunca** pode ser atribuído a chamados, não aparece na listagem de responsáveis e não visualiza opções de transição interna de estados ou notas internas.
   - **Técnico de Atendimento (`atendimento:atender`):** Possui acesso à fila de atendimento da unidade e ferramentas de resolução. Para ser elegível como responsável por um chamado ou para poder assumir um chamado, o usuário **deve** possuir o papel técnico ativo e estar vinculado como membro ativo a uma equipe de atendimento (`atendimento_equipes` e `atendimento_equipe_membros`) no escopo daquela unidade.
   - **Assunção de Chamado (*Take Ownership*):** O técnico clica em "Assumir" para vincular o chamado a si mesmo, transicionando o chamado da fila geral para sua carga individual.
   - **Reatribuição (*Reassign / Escalar*):** A reatribuição de chamados para outro técnico ou equipe é restrita a usuários com perfil de liderança técnica ou supervisão dentro do escopo da secretaria ou unidade provedora.

2. **Entidade Ativa e Multi-tenancy (Gestão de Múltiplas Secretarias):**
   - No modelo do GLPI e da plataforma, a comutação de secretarias ocorre via **Seletor de Entidade Ativa** no cabeçalho para gestores e administradores multi-lotação (`activeEntityStore`).
   - O rol de entidades raiz é estritamente limitado às **3 instituições oficiais**:
     - **Prefeitura** (`d5759648-d424-4d4e-8970-c9f4e4a50194` - Prefeitura Municipal)
     - **SMS** (`7222ff86-640d-45f3-a004-055cf2c32142` - Secretaria Municipal de Saúde)
     - **SEMECEL** (`f304df6f-3e1a-4833-87d5-88d608bfede5` - Secretaria Municipal de Educação, Cultura, Esporte e Lazer)
   - Unidades operacionais e de apoio subordinadas (ex.: SINFRA, TI, Arquivo, Fazenda) são organizadas como filhas dentro de suas respectivas entidades mãe e não poluem o seletor institucional superior.
   - **Isolamento de Dados em Cascata:**
     - Ao selecionar uma entidade específica (ex.: SMS), a interface aplica isolamento estrito no **Catálogo de Atendimento** (`/atendimento`), na **Fila da Equipe** (`/atendimento/fila`), no **Inventário de Ativos** (`/ativos`) e no painel de **Projetos** (`/projetos`), ocultando registros das demais entidades.
     - A opção **"Todas as instituições (visão global)"** consolida dados intersecretariais exclusivamente para perfis autorizados de governança e auditoria.

3. **Padronização e Semântica Visual dos Ícones do Catálogo de Atendimento:**
   - As ofertas e categorias de serviços municipais utilizam semântica visual estritamente associada a serviços e tecnologia da informação (ITSM), repudiando o uso de ícones comerciais de e-commerce (como carrinhos de compras `shopping-cart`).
   - Categorias e ofertas contam com mecanismo de **resolução heurística inteligente**: caso o ícone não seja expressamente selecionado no cadastro, o sistema deduz automaticamente o ícone mais representativo a partir do nome/área de atendimento:
     - Hardware e Estações $\rightarrow$ `monitor` ou `laptop`.
     - Impressão e Imagens $\rightarrow$ `printer` ou `camera`.
     - Redes e Conectividade $\rightarrow$ `network` ou `wifi`.
     - Sistemas, Softwares e Portais $\rightarrow$ `app-window`.
     - Acessos, Senhas e Perfis $\rightarrow$ `key-round` ou `lock`.
     - E-mail e Comunicações $\rightarrow$ `mail` ou `phone`.
     - Manutenção e Serviços Gerais $\rightarrow$ `wrench` ou `building-2`.
     - Dúvidas e Conhecimento $\rightarrow$ `circle-help` ou `headset`.
   - O ícone padrão para pedidos gerais de atendimento é `headset` (Suporte ITSM).

## Protocolo de serviços

Plug-in `protocolos`, desligado até a ativação em Configurações → Módulos. É a carta de serviços e o pedido do cidadão. O Trâmite segue como processo interno. O Atendimento segue como chamado. A Fazenda segue como rito dos decretos.

- **Unidade dona.** Serviço, formulário e pedido pertencem a uma unidade ativa. `protocolos:gerir` desenha formulário e serviço nessa unidade. `protocolos:tratar` aceita complemento, avanço, conclusão, cancelamento e falta na unidade atual do pedido. `protocolos:abrir` abre no balcão. Fora da unidade, agir devolve 403 e ler devolve 404. O perfil Protocolo traz `protocolos:tratar` e `protocolos:abrir`; `protocolos:gerir` só vem no Administrador e se concede à parte a quem administra a secretaria.
- **Formulário.** Campos: texto, número, e-mail, telefone, data, hora, senha, URL, CPF, CNPJ, CEP, texto longo, seleção, caixa, grupo de caixas, opção, sim/não, arquivo, ponto, área, ambulante e divisor de página. O sim/não revela os campos listados só quando a resposta é sim. Ponto, área e ambulante guardam coordenadas (`latitude,longitude`; a área, dois pontos separados por `;`). Identificadores não se repetem. O pedido guarda as respostas e a cópia dos campos daquele momento. O arquivo sobe direto ao MinIO por URL pré-assinada, no prefixo do serviço, e o pedido guarda a chave. Sem armazenamento, a resposta do arquivo continua o nome informado.
- **Serviço.** Nome, categoria, prazo em dias úteis, taxa em centavos, destaque, formulário, requisitos, documentos esperados e workflow. Sábado, domingo e os feriados (os nacionais calculados e os cadastrados) não contam. Requisitos e documentos são orientação. O workflow só anda com a marca de ligado. Cada etapa tem identificador, ordem, status, prazo em dias úteis e responsável (unidade, departamento ou usuário). Sem etapa com prazo, o prazo do serviço vale na abertura. Aprovar sozinho grava `aprovado` quando não há etapa inicial. Serviço de unidade inativa some da carta e recusa pedido.
- **Pedido.** Número: sigla da unidade, ou as iniciais do nome (até quatro letras), mais o ano e cinco dígitos. Status: `novo`, `em_andamento`, `pendente`, `em_analise`, `em_complementacao`, `pending_approval`, `aprovado`, `rejeitado`, `concluido`, `cancelado`. `concluido`, `aprovado`, `rejeitado` e `cancelado` recusam mudança. Complemento exige texto, põe `em_complementacao` e trava o avanço até a resposta, que volta a `em_andamento`. A resposta do cidadão exige o CPF do pedido e um texto. A resposta registrada na mesa também exige texto, e esse texto fica no histórico. O arquivo da resposta do cidadão sobe no prefixo do pedido e fica no histórico da mesa. A nota interna fica no histórico da mesa e não sai na consulta. A edição troca as respostas, exige justificativa e a consulta mostra só que o pedido foi atualizado; o arquivo já enviado permanece. A lista da mesa não leva respostas nem chaves de arquivo. Conclusão exige decisão `favoravel` ou `desfavoravel` e justificativa. Prioridade: `baixa`, `normal`, `alta`, `urgente`. A mesa classifica o prazo: estado final fica finalizado; sem data, no prazo; depois do dia do prazo, atrasado; a partir de três quartos dos dias úteis entre a abertura e o prazo, em atenção.
- **CPF, anonimato e responsável técnico.** Serviço com a marca de CPF aberto recusa outro pedido do mesmo CPF naquele serviço enquanto o anterior não está num estado final. O campo de anonimato, quando a resposta é sim, troca o nome na consulta pública por denúncia anônima. Serviço só de responsável técnico exige cadastro ativo com o mesmo CPF. O CPF do responsável não se repete: o segundo cadastro é recusado. A lista é municipal e só sai para quem tem `protocolos:gerir`; o CPF nela aparece mascarado. A abertura no balcão usa a sessão de quem tem `protocolos:abrir` na unidade do serviço e grava esse usuário no pedido.
- **Responsável e aceite.** O pedido nasce sem responsável. Aceitar dá dono ao pedido e põe o `novo` em `em_andamento`; o cidadão vê que o pedido está em análise. Quem tem `protocolos:tratar` aceita para si; indicar outra pessoa pede `protocolos:gerir` na unidade, e a pessoa indicada recebe o sino. A lista de quem pode assumir são os usuários ativos com escopo na unidade do pedido. Pedido em complementação não é aceito. Transferir troca o responsável na hora; pode o próprio responsável ou quem tem `protocolos:gerir`. Serviço com a marca de aceite recusa complementação, nota, avanço e conclusão enquanto o pedido não tem responsável; editar, encaminhar e cancelar seguem livres. A etapa do workflow com responsável de unidade ou departamento tira o responsável do pedido.
- **Encaminhamento.** Quem trata a unidade atual encaminha o pedido a outra unidade, com justificativa e prazo opcional em dias úteis (até 365). Pedido em complementação não é encaminhado. Enquanto o encaminhamento espera, o pedido não muda e a unidade de destino também o vê. Quem trata o destino aceita ou recusa; a recusa exige motivo. Aceito, o pedido passa para a unidade de destino sem departamento e sem responsável, e o prazo dado vira o novo prazo. Recusado, o pedido fica como estava. A consulta pública mostra só que o pedido foi encaminhado e recebido ou não aceito; a justificativa e o motivo ficam na mesa.
- **Edição.** Além das respostas, a edição troca a prioridade e o prazo (o dia, até 23h59 no fuso da instalação, nunca antes da abertura). Prioridade e prazo vazios mantêm o valor atual; sem respostas, as respostas não mudam.
- **Aprovação.** Serviço com a marca de aprovação não conclui direto: a conclusão grava a decisão e a justificativa e põe o pedido em `pending_approval`. Quem tem `protocolos:gerir` na unidade aprova, e o pedido fica `concluido` com a decisão gravada, ou devolve com motivo, e o pedido volta a `em_andamento` sem decisão. A conclusão que aguarda não aceita outra conclusão. Na consulta, o motivo da devolução não aparece.
- **Processo SEI.** O pedido guarda o número do processo que corre em paralelo no SEI (dígitos, ponto, barra e hífen, até 40 caracteres, começando e terminando em dígito). A edição e a conclusão gravam ou desfazem o vínculo; o pedido encerrado não muda. A consulta pública mostra o número. Não há integração com o SEI: o servidor digita.
- **Prazo da complementação.** O pedido de complementação pode dar ao cidadão de 1 a 90 dias úteis para responder, até 23h59 do último dia; zero deixa sem prazo. A consulta mostra o prazo. Na véspera, o cidadão recebe um lembrete pelos canais, uma vez só. Vencido sem resposta, a rotina do worker (a cada 15 minutos) cancela o pedido, a trilha registra o cancelamento sem usuário e o responsável é avisado. A resposta, da mesa ou do cidadão, tira o prazo.
- **Alerta de prazo.** O responsável recebe aviso do protocolo cujo prazo vence nas próximas 24 horas, uma vez por data de prazo. Pedido sem responsável não gera aviso.
- **Anexos da mesa.** Quem trata o pedido aberto anexa até cinco arquivos à nota, à complementação, ao avanço de etapa e à conclusão. O arquivo sobe ao prefixo do pedido e fica no histórico da mesa; a consulta pública não mostra anexos.
- **Aprovador.** O serviço com aprovação pode indicar a pessoa que aprova e devolve; só ela decide. Sem indicação, decide quem tem `protocolos:gerir` na unidade. A carta pública não mostra o aprovador.
- **Carta ao cidadão.** O serviço guarda quem pode solicitar, passo a passo (até 4000 caracteres cada), contato e descrição da taxa (até 500) e tempo estimado (até 120). A página do serviço na carta mostra esses textos.
- **Feriados.** Quem tem `protocolos:gerir` em alguma unidade cadastra e remove os feriados de todo o órgão (data e nome); a mesma data só tem um nome. Quem tem sessão lê o calendário. Os nacionais vêm calculados. O feriado fica fora dos dias úteis dos prazos e da agenda. O calendário é o único do órgão (Configuração do órgão).
- **Conversa com o cidadão.** Pela consulta, com o número e o CPF do pedido, o cidadão manda mensagem (até 1000 caracteres) ao pedido aberto que não está em complementação: a complementação tem a sua resposta. São no máximo três mensagens seguidas antes de a mesa responder. A mensagem acende a novidade na mesa e avisa o responsável no sino; sem responsável, a novidade fica só na lista. Quem trata responde (até 2000 caracteres; com aceite exigido, só com dono), e a resposta apaga a novidade e avisa o cidadão no contato do pedido. Também dá para marcar como lida sem responder, o que não entra na trilha. As duas mensagens aparecem na consulta pública com o texto.
- **Relatórios.** Sobre os pedidos da visão da pessoa abertos no período: total, em aberto, atendidos, cancelados e atrasados, por serviço e por unidade, mais a lista dos atrasados. O tempo médio vai da abertura ao encerramento em dias corridos e só conta concluídos, aprovados e rejeitados. Cada tabela baixa em CSV (ponto e vírgula, com proteção contra fórmula).
- **Agendamento.** Serviço com hora exige dias, início, fim, duração e vagas. A hora escolhida tem de cair num intervalo dessa grade. O mesmo horário não é marcado duas vezes. Sem data escolhida, a busca começa no dia seguinte, no fuso da instalação, e anda até 30 dias, pulando horário já tomado. No dia, o horário nasce confirmado; nos demais, agendado. A carta e o balcão mostram só os horários livres da data escolhida: dia passado, fora da grade ou feriado não tem horário, e hoje só aparecem os que ainda vêm. O feriado não é marcado nem escolhido pela busca automática. A falta marca aquele horário e soma uma vez no CPF. A segunda falta do mesmo horário não soma. Duas faltas bloqueiam novo horário por 30 dias a partir da última. As duas contagens são parâmetros do órgão (`protocolos.faltas_para_bloquear`, de 1 a 10, e `protocolos.dias_de_bloqueio`, de 1 a 365).
- **Consulta pública.** Pelo número, sem sessão. Devolve o status em português, prioridade, datas, nome, serviço, unidade, histórico e agendamento. CPF, telefone, respostas e a chave do arquivo ficam de fora. Em complementação, o cidadão responde por essa mesma consulta.
- **Aviso.** O evento `protocolos.pedido.aberto` (e os de complemento, resposta, avanço, conclusão, cancelamento, falta, aceite, transferência, encaminhamento, aprovação e devolução) sai na mesma transação do pedido, com número, fato e orientação. Quem tem usuário na plataforma recebe o sino. E-mail e WhatsApp saem pelos Canais para o e-mail e o celular informados no pedido, se o canal estiver ligado. Falha de canal não desfaz o pedido.


### Gestão de Riscos de TI conforme a ISO/IEC 27001 (GRC) e Agrupamento de Incidentes (AIOps)

1. **Matriz de Riscos e Heatmap 5x5 (ISO/IEC 27005):**
   - **Cálculo de Severidade:** A severidade é o produto estrito da Probabilidade ($1$ a $5$) pelo Impacto ($1$ a $5$), resultando em um score de $1$ a $25$.
     - **Baixo ($1$ a $6$):** Riscos rotineiros com tolerância operacional.
     - **Médio ($7$ a $12$):** Requer plano de mitigação monitorado.
     - **Alto ($13$ a $19$):** Requer intervenção prioritária e plano preventivo ativo.
     - **Crítico ($20$ a $25$):** Risco de parada de serviços essenciais, violação de dados (LGPD) ou perda de integridade; ação corretiva imediata exigida.
   - **Categorias Formais de Risco:**
     - `seguranca_informacao`: Incidentes cibernéticos, vazamento de credenciais, controle de acessos.
     - `infraestrutura`: Links de telecom, fornecimento elétrico, falha de hardware em Data Centers.
     - `continuidade`: DRP, indisponibilidade prolongada de sistemas municipais, planos de contingência.
     - `operacional`: Erros de procedimentos, suporte e capacitação.
     - `conformidade_lgpd`: Tratamento indevido de dados pessoais e requisitos regulatórios.
   - **Vínculo com Controles do Anexo A da ISO/IEC 27001:** Todo risco deve preferencialmente ser associado a um controle normativo formal (ex.: `A.12.3` - Backup e Retenção, `A.9.2` - Gestão de Acessos).
   - **Estratégias de Tratamento:** `mitigar` (reduzir), `aceitar` (risco residual acordado), `transferir` (terceirizar/seguro), `evitar` (eliminar o processo gerador do risco).

2. **Agrupamento de Incidentes Correlatos (AIOps):**
   - Em cenários de crise ou falha sistêmica, chamados gerados pela mesma causa raiz podem ser vinculados a um **Incidente Pai** (`incidente_pai_id`).
   - O encerramento ou solução técnica do Incidente Pai propaga notificações e atualizações de status sincronizadas para a esteira de chamados correlatos dependentes.

---

## Módulos de Pessoas, Gestão de Bens e Fundação Operacional (Fases 0, 1 e 4 — ADR 098 e ADR 099)

Todos os módulos abaixo nascem desligados por padrão (`DefaultEnabled: false`), isolados por `cliente_id` com RLS estrito, e seguem o padrão Microkernel (comunicação entre plug-ins exclusivamente por portas no domínio ou eventos via Transactional Outbox).

### Pessoas (`pessoas`, ADR 098)
- Validação matemática de CPF/CNPJ, endereço com CEP e município IBGE, e papéis com base legal LGPD (`servidor`, `fornecedor`, `contribuinte`, `cidadao`, `dependente`, `representante`).
- Documentos são exibidos mascarados conforme permissão; cadastro único compartilhado por RH, frota, patrimônio e almoxarifado.

### Gestão de Pessoas — RH (`rh`)
- **Regime previdenciário:** `rpps` é exclusivo para vínculos `estatutario`; vínculos `clt`, `comissionado`, `temporario` e `estagiario` utilizam obrigatoriamente `rgps`.
- **Dependentes para o IRRF (Lei 9.250/1995, art. 35):** ficam ligados à **pessoa** do servidor (não ao vínculo), com o dependente no cadastro único de pessoas, parentesco (`conjuge`, `companheiro`, `filho`, `enteado`, `pais`, `avos`, `menor_guarda`, `irmao_neto`, `incapaz_tutela`), `deduz_irrf`, `universitario`, `incapaz` e vigência (`inicio`/`fim`). Parentesco com limite de idade (filho, enteado, menor sob guarda, irmão/neto/bisneto) exige a data de nascimento do dependente, salvo incapaz (`422`); "universitário" só vale para filho, enteado e irmão/neto/bisneto. O mesmo dependente não se repete para o mesmo servidor (`409`). Encerrar grava o fim e mantém o histórico (`POST /rh/dependentes/{id}/encerrar`). Rotas: `GET /rh/pessoas/{id}/dependentes`, `POST /rh/dependentes`.
- **Afastamentos e férias:** vínculo `desligado` não pode solicitar afastamento; períodos sobrepostos no mesmo vínculo (com status `solicitado` ou `aprovado`) são recusados (`409`).
- **Máquina de estados, rotina periódica e portaria eletrônica:** somente afastamentos `solicitado` podem ser decididos (`aprovado`, `recusado` ou `cancelado`). A aprovação atualiza `rh_vinculos.situacao` (`ferias` ou `afastado`) **somente se o período já estiver em curso** na data da aprovação (fuso da instalação); afastamento futuro aprovado mantém o vínculo `ativo` até o início. O worker `rh_afastamentos_sync` (supervisionado pelo Kernel por cliente, executado na partida e a cada hora) aplica automaticamente `ferias`/`afastado` na data de início e devolve para `ativo` ao término do período, sem alterar vínculos `desligado`, com trilha de auditoria (`rh.afastamentos.sincronizados`). A aprovação emite, **na mesma transação**, uma portaria eletrônica (`0.6`) numerada pela série `rh.portaria` (`platform/numeracao`), identificando servidor e matrícula.

### Frequência e Ponto (`frequencia`, `DependsOn: ["rh"]`)
- **Portaria 671:** marcações com `origem = web` utilizam obrigatoriamente o relógio do servidor. Origens externas (`rep_p`, `rep_c`, `manual`, `ajuste`) recusam datas fora da janela plausível (`[hoje - 1 ano, hoje + 1 dia]`).
- **Competência no fuso da instalação (`SCAP_FUSO`):** a marcação pertence ao mês civil local (ex.: 30/11 às 22h em Cuiabá é competência de novembro, embora seja 01/12 em UTC). Vale para a listagem do espelho e para o bloqueio de competência homologada.
- **Cálculo do espelho (apuração diária e integração com a Folha):** `horas_trabalhadas`, `horas_extras` e `horas_falta` são calculados no servidor **dia a dia** (no fuso local) a partir dos pares de marcações somados aos abonos aprovados — na abertura **e de novo na homologação**. O limite normal diário é `min(carga_horaria_semanal / 5, horas_previstas)`: horas trabalhadas além da jornada do dia viram extra e **não compensam automaticamente** faltas de outros dias na ausência de banco de horas formal. Na folha mensal, `horas_falta` de espelhos `homologado` são descontadas automaticamente (rubrica `0904`, divisor `carga_horaria_semanal × 5`, CLT art. 64), abatendo as bases de INSS/RPPS, IRRF e FGTS.
- **Competência homologada:** após a homologação do espelho, novas marcações, abonos ou re-homologações naquela competência são recusados (`409`). Abonos já decididos não podem ser redecididos.

### Saúde e Segurança do Trabalho — SESMT (`sesmt`, `DependsOn: ["rh"]`)
- Registra ASO (S-2220), CAT (S-2210), ambientes/agentes nocivos (S-2240), prontuário de entregas de EPIs e **treinamentos/capacitações NR** (`sesmt_treinamentos`: código NR, título, carga horária > 0, data de realização, validade opcional >= data de realização, ministrante e certificado).
- Consome de forma assíncrona e idempotente o evento `almoxarifado.epi.entregue` (`nova.sesmt.almoxarifado`), espelhando entregas do almoxarifado por `referencia_almoxarifado_id` sem acoplamento direto entre pacotes.

### Almoxarifado e EPIs (`almoxarifado`)
- **Custo médio ponderado:** recalculado atomicamente a cada entrada; toda saída (`saida`, `ajuste_saida`, `baixa_oficina`) é valorada obrigatoriamente pelo custo médio vigente e bloqueia saldo negativo.
- **Regras de EPI (NR-6):** item de categoria `epi` exige número de CA; entrega de EPI só é permitida para itens marcados como EPI. **CA e validade vêm sempre do cadastro do item**: CA ou validade informados na entrega que divirjam do cadastro são recusados (`422`), item sem validade de CA cadastrada não pode ser entregue, e o CA precisa estar válido na data da entrega. Publica `almoxarifado.epi.entregue` no outbox.
- **Integração com oficina:** consome `oficina.os.peca_aplicada` (`nova.almoxarifado.oficina`) aplicando `baixa_oficina`; divergências (item inexistente ou saldo insuficiente) são registradas na trilha de auditoria (`almoxarifado.oficina.baixa_divergente`).

### Patrimônio (`patrimonio`)
- Tombamento único por entidade com padrão contábil `mcasp` ou `cpc` (sugerido automaticamente pelo `entidades.regime`). Exige `valor_aquisicao > 0` e aceita `valor_atual` explícito (inclusive `0` para bens totalmente depreciados).
- Bem `baixado` não aceita novas movimentações (`409`). A depreciação pode usar a quota mensal automática da `taxa_depreciacao_anual` e é limitada a **uma quota por bem por mês** (`409` para a segunda); a baixa registra o valor contábil baixado na movimentação antes de zerar o valor atual.

### Frota e Maquinário (`frota`)
- Veículos e máquinas pesadas (`hodometro` ou `horimetro`), exigindo `ano_fabricacao` válido (`1950..ano+1`).
- Motoristas exigem CNH dentro da validade; abastecimentos recusam leitura regressiva de hodômetro/horímetro (`medidor_leitura < medidor_atual`), CNH vencida ou categoria incompatível com o tipo de veículo. Categorias interpretadas pelo CTB art. 143: `A` habilita moto; `B < C < D < E` é cumulativo (leve exige B+, caminhão/máquina C+, ônibus D+); `ACC` (ciclomotor) não habilita nenhum desses tipos; letras desconhecidas tornam a categoria inválida.
- Controla **multas de trânsito** (`frota_multas`: auto de infração, data, vencimento, descrição, local, pontos ≥ 0, valor > 0, status `aberta`/`paga`/`recorrida`/`cancelada`, motorista opcional), **taxas/licenciamento** (`frota_taxas`: `ipva`/`licenciamento`/`dpvat`/`seguro`/`tacografo`/`outro`, exercício `1990..2100`, vencimento, valor ≥ 0 e status `aberta`/`paga`/`isenta`) e **diário de bordo** (`frota_diarios`: saída/chegada, medidor inicial/final com atualização de `medidor_atual = GREATEST(...)`, motorista, origem/destino e ocorrências).

### Oficina Mecânica (`oficina`, `DependsOn: ["frota", "almoxarifado"]`)
- Ordens de serviço preventivas, corretivas, revisão e lubrificação com máquina de estados estrita: OS `concluida` ou `cancelada` não aceita novos itens nem nova conclusão (`409`).
- Peças vinculadas a `almox_item_id` validam existência do item e adotam o custo médio vigente do almoxarifado, publicando `oficina.os.peca_aplicada` no outbox. Controle de pneus por número de fogo, sulco e recapagens.

### Compras, Licitações e Contratos (`compras` — Fase 5, ADR 099)
- **Perfis configuráveis com efeito de negócio (B5):** `lei_14133` (administração direta/autarquia), `lei_13303` (empresas estatais) e `privado` (organizações privadas), pré-selecionados automaticamente na tela a partir de `entidades.regime`. Nos perfis públicos (`lei_14133` e `lei_13303`), requisições com `valor_estimado > R$ 59.906,02` (limite de dispensa do art. 75, II da Lei 14.133/2021) exigem pesquisa de preços com no mínimo **3 cotações registradas** antes da emissão da ordem (`422` se insuficiente); no perfil `privado` ou até o limite de dispensa, basta 1 cotação vencedora.
- **Segregação de funções, alçadas via `platform/fluxo` e máquina de estados:** o solicitante não pode aprovar a própria requisição (`403`); aprovação exige permissão dedicada `compras:aprovar` e só ocorre em requisições `rascunho` ou `em_aprovacao` (`409` para redecisões). Quando há uma definição ativa de fluxo do tipo `compras.requisicao` em `platform/fluxo`, `CriarRequisicao` abre automaticamente uma instância vinculada a `fluxo_instancia_id` na mesma transação e `DecidirRequisicao` avança as etapas aplicáveis ao `valor_estimado` (alçadas por valor, delegações e aprovador esperado): enquanto houver etapas pendentes, a requisição permanece em `em_aprovacao` (com auditoria `compras.requisicao.etapa_aprovada`) e só muda para `aprovada` ao concluir a última etapa.
- **Segregação falha fechada:** sem ator identificado na requisição ou na medição, a operação é recusada (`403`).
- **Ordem amarrada à cotação:** a ordem exige cotação registrada do mesmo fornecedor na requisição; o valor da ordem não pode exceder essa cotação (`422`); se outra cotação já é a vencedora, a ordem para outro fornecedor é recusada (`409`); a soma das ordens ativas não pode ultrapassar o `valor_estimado` aprovado (`422`). A emissão marca a cotação como vencedora.
- **Ordens de fornecimento, medições e atesto do fiscal (art. 117, Lei 14.133):** ordens só podem ser emitidas para requisições `aprovada` e recebem numeração sequencial atômica pela série `compras.ordem` (`OF-{seq:5}/{ano}`). Ao registrar uma medição (`POST /api/v1/compras/medicoes`), ela nasce em `status = 'aguardando_atesto'` gravando o `registrador_id`, sem consumir o saldo da ordem nem acionar o Financeiro. O atesto do fiscal (`POST /api/v1/compras/medicoes/{id}/atestar`, permissão `compras:aprovar`) impõe **segregação de funções** (`registrador_id != atestador_id`, `403`), valida o saldo restante (`422`) e ordem não encerrada (`409`); somente ao aprovar o atesto (`status = 'aprovada'`) atualiza `compras_ordens.valor_medido`, conclui automaticamente a ordem ao atingir 100% e publica `compras.medicao.aprovada` no Outbox para o Financeiro gerar o título.

### Financeiro, Tesouraria e Contabilidade (`financeiro` — Fase 6, ADR 099)
- **Tesouraria, baixas e efeito de `entidades.regime` (B5, Lei 4.320/64 arts. 60–64):** contas bancárias por entidade com atualização atômica de saldo em cada baixa; pagamentos (`tipo='pagar'`) recusam saldo bancário insuficiente (`422`), baixas recusam excesso sobre o saldo em aberto do título (`422`) e bloqueiam títulos já `liquidado` ou `cancelado` (`409`). Baixas exigem permissão dedicada `financeiro:pagar`. Para entidades sob regime `administracao_direta` ou `autarquia_fundacao`, o pagamento (`tipo='pagar'`) exige `numero_empenho` previamente preenchido no título (`422` se vazio); para `empresa_estatal` e `organizacao_privada`, o regime societário dispensa empenho prévio.
- **Contabilidade por partidas dobradas:** plano de contas configurável em `pcasp` ou `cpc`; lançamentos exigem mínimo de 2 itens, apenas contas analíticas (`aceita_lancamento = true`) e equilíbrio exato `SUM(debito) == SUM(credito) > 0` (`422` se desbalanceado).
- **Integração com Compras e Folha:** consumidores Outbox `nova.financeiro.compras` (`compras.medicao.aprovada`) e `nova.financeiro.folha` (`folha.competencia.fechada`) geram automaticamente os títulos a pagar, com idempotência por (`referencia_externa_id`, `origem`).
- **Origem e credor do título:** todo título tem `origem` (`manual`, `compras`, `folha_liquido`, `folha_prev_rgps`, `folha_prev_rpps`, `folha_irrf`, `folha_fgts`, `folha_inss_patronal`, `folha_rpps_patronal`, `importacao`). Títulos manuais e de compras exigem `pessoa_id` (credor); títulos da folha têm `pessoa_id` nulo (sem "pessoa fictícia") e o destinatário vai na descrição. O fechamento da folha gera: líquido dos servidores (vencimento em 5 dias), previdência retida RGPS e RPPS, IRRF retido, FGTS e **encargos patronais** (`folha_inss_patronal` — CPP + RAT×FAP + terceiros; `folha_rpps_patronal` — alíquota patronal da entidade) — os recolhimentos vencem no dia 20 do mês seguinte à competência (nunca antes da emissão; INSS do 13º final vence em 20/12).

### Folha de Pagamento e eSocial (`folha` — Fase 3, ADR 092, ADR 099, `DependsOn: ["rh"]`)
- **Rubricas e incidências:** rubricas parametrizáveis por cliente (`provento`, `desconto`, `informativo`) com código eSocial (Tabela 03) e flags de incidência (`incide_inss`, `incide_irrf`, `incide_fgts`).
- **Quem entra na folha:** todo vínculo da entidade com admissão até o fim da competência e sem desligamento antes do início dela — independentemente da `situacao` (férias e afastamento não tiram o servidor da folha; quem saiu no mês recebe o proporcional). Contracheques de vínculos que deixaram de se enquadrar são removidos no recálculo.
- **Proporcionalidade (mês comercial de 30 dias):** admissão no dia X → `30 − X + 1` dias; desligamento no dia Y → `Y` dias (último dia do mês = 30). O item de salário registra os dias em `referencia`.
- **Tabelas legais versionadas por vigência e parâmetros por entidade** (`folha/domain/tabelas_legais.go` e `folha_parametros_entidade`): **INSS progressivo** 2025 e 2026 (Portaria Interministerial MPS/MF 13/2026: faixas 1.621,00 / 2.902,84 / 4.354,27 / teto 8.475,55); **IRRF** com vigências 02/2024, 05/2025 e 01/2026 (isenção 2.428,80, dedução por dependente 189,59, desconto simplificado 607,20 — usa-se a base menor) e o **redutor da Lei 15.270/2025** a partir de 2026 (zera o imposto até R$ 5.000 de rendimentos tributáveis; entre 5.000 e 7.350 reduz `978,62 − 0,133145 × renda`). **Parâmetros previdenciários e patronais por entidade** (`GET/PUT /api/v1/folha/parametros/{entidade_id}`): alíquota RPPS servidor (padrão 14%, EC 103/2019), alíquota RPPS patronal (padrão 14%), INSS patronal CPP (padrão 20%, Lei 8.212/91 art. 22), RAT (padrão 2%), FAP (0,50 a 2,00, padrão 1,00) e terceiros (padrão 5,8%, configurável para 0% em órgãos públicos diretos). Encargos patronais incidem sobre a base previdenciária integral (sem teto do segurado) na folha mensal e na parcela final do 13º, e **FGTS 8%** só para `clt`.
- **Escopo do cálculo (todos os tipos implementados):** `mensal` (com férias + 1/3, faltas homologadas da frequência e redução de dias em licença médica > 15 dias — benefício previdenciário, Lei 8.213/91 art. 60, §3º), `decimo_terceiro` (1ª parcela e final, com avos reduzidos por benefício > 15 dias), `complementar` (calcula apenas vínculos com lançamentos manuais na competência, sem relançar salário base) e `rescisao` (vínculos desligados na competência: saldo de salário, 13º proporcional descontando adiantamento pago e férias proporcionais indenizadas + 1/3 isentas de INSS/IRRF/FGTS). Líquido negativo é erro em todos os tipos (`422`).
- **13º salário (Lei 4.090/1962 e Lei 4.749/1965; gratificação natalina do estatuto, para estatutários):** competência `decimo_terceiro`.
  - **Avos:** 1/12 por mês do ano com **15 dias corridos ou mais** de vínculo. Vale o calendário, não o mês comercial: quem é admitido em 17/07 ganha julho, e quem é admitido em 18/07 não ganha.
  - **1ª parcela (mês 1 a 11):** metade do 13º projetado até dezembro (quem está no órgão o ano todo recebe metade do salário), sem INSS e sem IRRF. Entra quem tem vínculo no mês do pagamento. O FGTS (8%, CLT) incide nesse mês. Rubrica de natureza eSocial 5504. Não aceita lançamento manual (`422`).
  - **Parcela final (mês 12 ou 13):** 13º integral (salário × avos ÷ 12) mais os lançamentos manuais (médias de variáveis), com INSS/RPPS e **IRRF em tributação exclusiva**. Usa as tabelas de dezembro do ano, as mesmas deduções da folha mensal (dependentes do RH ou desconto simplificado) e o redutor de 2026. A 1ª parcela **paga** é descontada (rubrica 9214). O FGTS incide sobre o integral menos o adiantamento. Entra quem tem vínculo em dezembro; quem sai antes recebe o 13º na rescisão. Rubrica 5001.
  - **Unicidade:** uma 1ª parcela e uma parcela final por entidade e ano. Contam as competências já calculadas ou fechadas; uma competência só criada não bloqueia. Uma segunda 1ª parcela ou uma segunda final dá `409`, e uma 1ª parcela depois da final também dá `409`. A final recusa enquanto existir 1ª parcela calculada e ainda não fechada (`422`), porque só se desconta o que foi pago.
  - **Líquido negativo** (adiantamento maior que o devido, por exemplo depois de uma redução de salário) é erro (`422`).
  - **eSocial:** a parcela final gera os eventos com `ind_apuracao = 2` e `perApur` anual (`"AAAA"`). A 1ª parcela vai na apuração mensal do mês em que é paga.
  - **Financeiro:** os títulos do 13º levam `13S-` no número do documento. O INSS da parcela final vence em **20/12** do ano (DCTFWeb anual). IRRF e FGTS vencem no dia 20 do mês seguinte. O sistema não antecipa a data para o dia útil anterior: confira a data no título.
- **Férias com 1/3 (CF, art. 7º, XVII):** a folha mensal paga as férias **aprovadas no RH** (afastamento `ferias` com status `aprovado`) no mês de gozo.
  - **Dias:** contados no mês comercial de 30 dias, como o salário. Gozo até o último dia do mês conta até o dia 30, e fevereiro inteiro vale 30. Férias que atravessam dois meses entram em cada mês pelos dias de gozo daquele mês. Férias só solicitadas, recusadas ou canceladas não mudam a folha.
  - **Valores:** os dias de férias saem do salário do mês. Eles são pagos como **Férias** (salário ÷ 30 × dias, rubrica `0002`, natureza eSocial 1016) mais o **1/3 constitucional** (rubrica `0003`, natureza 1017).
  - **Previdência:** é uma só contribuição sobre a base do mês (salário + férias). No **RGPS** o 1/3 entra na base (STF, Tema 985). No **RPPS** o 1/3 fica fora (STF, Tema 163).
  - **FGTS:** incide sobre férias e 1/3 (CLT).
  - **IRRF:** o das férias é calculado **em separado** dos demais rendimentos do mês (rubrica `0903`). Ele deduz a parte da contribuição proporcional às férias e os mesmos dependentes (ou o desconto simplificado). O contracheque soma os dois IRRF.
  - **Duração:** o RH não limita a duração do período, porque os limites mudam entre a CLT e os estatutos. Ainda faltam: período aquisitivo, abono pecuniário, pagamento antecipado (CLT, art. 145) e férias em dobro.
- **Motor de cálculo idempotente:** recalcular preserva lançamentos manuais e refaz os itens automáticos.
- **Dependentes no IRRF:** a folha deduz, por dependente válido na competência, o valor da tabela vigente. Contam os dependentes com `deduz_irrf` e vigência que toca o mês. Cônjuge, companheiro, pais, avós e incapaz sob tutela contam sem limite de idade. Filho, enteado, irmão/neto/bisneto e menor sob guarda contam até o ano em que completam 21 anos (24 se universitário, exceto menor sob guarda), porque a Receita valida a idade em 31/12; incapaz conta em qualquer idade. Sem data de nascimento não se presume a idade: não conta (retém a mais, nunca a menos). Quem tem dois vínculos na entidade deduz os dependentes **uma vez só**, no primeiro vínculo pela matrícula.
- **Fechamento e eSocial:** exige permissão segregada `folha:fechar` e competência no estado `calculada` com ao menos um contracheque (`409` caso contrário). Ao fechar, gera na mesma transação os eventos periódicos `S-1200` (RGPS) / `S-1202` (RPPS), `S-1210` (pagamentos) e `S-1299` (fechamento) em `folha_eventos_esocial` e publica `folha.competencia.fechada` no Outbox. Competências `fechada` são imutáveis (`409` para recálculo, lançamento manual ou novo fechamento).

### Serviços de Plataforma (`0.4`, `0.5`, `0.8`)
- **Tabelas nacionais (`0.4`):** tabela compartilhada da plataforma (`controle.tabelas_da_plataforma()`); carga em lote (`POST /tabelas/{tabela}/lote`) restrita a operador da plataforma (`RequireOperador` + `parametros:manage`).
- **Motor de fluxo (`0.5`):** trava a instância (`FOR UPDATE`) ao decidir, impede auto-aprovação (`ator == solicitante`), falha fechado quando a chefia imediata não é resolvida e restringe `GET /fluxos/instancias/{id}` a solicitante, participantes ou gestor de parâmetros. Delegação para quem não é usuário cadastrado é recusada (`422`).
- **Importador de migração (`0.8`):** área de staging com validação CPF/CNPJ e quarentena auditável de datas fora de `[1900..2100]`; executores idempotentes nativos registrados para `pessoas`, `rh_cargos`, `rh_vinculos`, `almox_itens`, `patrimonio_bens` e `frota_veiculos` (recusando efetivação com `422` para qualquer entidade sem executor registrado). Os executores aplicam **as mesmas regras do cadastro manual**: vínculo valida por `rh.ValidarVinculo` (regime de trabalho obrigatório, RPPS só estatutário); veículo exige `ano_fabricacao` válido (sem padrão); bem exige `valor_aquisicao > 0` e `0 ≤ valor_atual ≤ valor_aquisicao`, e bem `baixado` não é alterado por reimportação; item EPI exige CA (e importa `ca_validade`). Um item inválido aborta a efetivação do lote (`422`, nada é gravado).
- **Gerador de relatórios (`0.7`):** cada relatório declara a `permissao` exigida (obrigatória no registro); catálogo, histórico e geração mostram/permitem só os relatórios cuja permissão o usuário tem (`403` ao gerar sem permissão) e cujo módulo está ligado no Kernel (`404` se desligado). `rh.vinculos_ativos` lista só vínculos `ativo`/`ferias`/`afastado`. Exportação auditada em CSV UTF-8/Excel e JSON sob RLS estrito com catálogo nativo cobrindo `plataforma.entidades`, `rh.vinculos_ativos`, `almox.posicao_estoque`, `frota.veiculos_ativos`, `oficina.ordens_servico`, `financeiro.titulos_abertos` e `folha.resumo_competencias`. Os títulos da folha, que não têm credor, aparecem em `financeiro.titulos_abertos` com a descrição no lugar do nome. Sem o registro no histórico (quem gerou, quando, parâmetros), o relatório **não é entregue**: a falha de gravação vira erro, e a exportação não sai sem trilha.
- **Documentos emitidos (`0.6`):** só documento `emitido` recebe assinatura. Documento já assinado ou revogado → `409`, e a assinatura registrada nunca é sobrescrita.
