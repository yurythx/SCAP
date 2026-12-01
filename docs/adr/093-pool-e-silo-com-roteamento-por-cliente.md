# 093 — Banco de dados: pool e silo, com roteamento por cliente

- **Status:** Aceito; o modelo padrão foi revisado pelo [ADR 094](094-instalacao-dedicada-por-contratante.md) (instalação dedicada por contratante), e o isolamento por cliente deste ADR fica como segunda barreira e como opção de modo compartilhado; o realm do Keycloak por cliente (item 13) e o roteamento entre bancos (o `TenantDBProvider` do item 8, a tabela de roteamento do item 9 e a janela de corte do item 12) foram removidos pelo [ADR 096](096-um-sso-por-instalacao.md) (migração 000088): um SSO e um banco por instalação
- **Data:** 2026-11-30
- **Substitui:** o item 5 do [ADR 087](087-fundacao-do-scap.md), que propunha só o RLS num banco compartilhado
- **Relacionado:** [ADR 089](089-publico-e-modelo-de-cliente.md) (cliente e entidade), [ADR 013](013-permissao-com-escopo-e-heranca.md), [ADR 016](016-camada-de-aplicacao-e-transacoes.md), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entregas 0.1 e M6)

## Contexto

O ADR 087 deixou duas opções em aberto:
- **RLS num banco compartilhado:** barato, mas um cliente grande afeta os outros, e há edital que exige banco dedicado;
- **um banco por cliente:** isola tudo, mas multiplica migrações, backups e custo para um operador só.

Duas descobertas no código atual pesaram na decisão:
- **A auditoria é uma corrente de hash global.** Ela passa por um único lock (`pg_advisory_xact_lock(7300101)`). Isso serializa a gravação de todos os clientes e impede tirar um cliente sem invalidar a corrente dos outros.
- **Os números visíveis são globais.** Chamados, mudanças, problemas e projetos são numerados por sequências do banco inteiro, e não por cliente.

## Decisão

### 1. Modelo

**Pool e silo, com RLS em todos os bancos.**
- **Pool:** clientes pequenos e médios ficam juntos num banco, isolados por row-level security.
- **Silo:** um cliente que exija banco dedicado (por contrato ou por carga, como uma folha grande) ganha um banco só dele.
- **Mesmo schema e mesmas políticas nos dois.** O silo também tem RLS, para o código nunca saber em qual dos dois o cliente está.
- **O banco dedicado vira um nível de contrato.**

### 2. Feito agora, na base nova (M6) com a entrega 0.1

Este é o trabalho que sai caro se for deixado para depois.

1. **Colunas e políticas.** `cliente_id` e `entidade_id` em toda tabela de negócio, inclusive nos módulos complementares. Política RLS em todas. O papel de banco da aplicação não tem `BYPASSRLS`.
2. **Variável de sessão por transação.** O repositório abre a transação e define `SET LOCAL app.cliente_id`. Nada fica preso à conexão do pool.
3. **Chaves e índices pelo cliente.** Todo índice e toda chave única começam por `cliente_id`, como CPF ou número de processo único por cliente. Não existe unicidade no banco inteiro.
4. **UUIDv7 nas chaves primárias**, gerado no Go (`uuid.NewV7`). O Postgres 16 não tem `uuidv7()`; quando chegarmos ao 18, a função nativa substitui. O UUIDv4 sai das chaves.
5. **Números visíveis por contador.** Tudo o que o usuário vê numerado sai de uma tabela de contadores por (cliente, entidade, tipo, exercício), e não de sequência global. Vale para ofício 001/2026, protocolo, chamado, mudança e projeto.
6. **Auditoria com uma corrente por cliente.** O lock e o `prev_hash` passam a ser por cliente. Cada cliente verifica a própria trilha sozinho, o que serve ao Tribunal de Contas, e sai do banco sem quebrar a dos outros.
7. **O estado fora do Postgres também é do cliente.** O cliente se move com tudo o que é dele:
   - objetos do MinIO com o prefixo do cliente;
   - coleção ou filtro do Typesense por cliente;
   - chaves do Redis com o cliente;
   - mensagens do RabbitMQ e do outbox carregando `cliente_id`;
   - tópicos do WebSocket por cliente;
   - um realm do Keycloak por cliente.
8. **A conexão sai do cliente.** Uma interface no Go (`TenantDBProvider`) devolve o pool do cliente, e no começo devolve sempre o mesmo. Os repositórios usam só essa interface. A separação entre leitura e escrita também entra já na interface (`Write()` e `Read()`), apontando para o mesmo banco até existir uma réplica.
9. **As tabelas de controle ficam no schema `controle`, no mesmo banco.** São elas: clientes, domínios e subdomínios, realm do SSO por cliente, planos e o roteamento cliente → banco.
10. **O cliente é resolvido antes do banco.** O cliente sai do subdomínio ou do emissor do SSO. O mapeamento domínio ou realm → cliente fica em cache na memória do Go, invalidado por `LISTEN/NOTIFY` do schema `controle`. Assim, nenhuma requisição paga uma consulta extra antes de abrir a transação.
11. **Exportar e excluir um cliente.** Uma ferramenta copia ou apaga um cliente inteiro (banco, objetos, índice de busca e chaves), filtrando por `cliente_id`. Ela serve ao fim de contrato e à LGPD, e é a mesma que move um cliente do pool para um silo.
12. **A mudança de banco tem uma janela de corte.** Sem ela, um protocolo gravado entre a cópia e a troca do roteamento ficaria no banco antigo.
    1. O roteamento marca o cliente como "somente leitura": a API recusa as escritas dele com 503 e `Retry-After`, e os workers param de consumir as filas dele.
    2. Só então a cópia final é feita e os totais são conferidos.
    3. O roteamento troca o banco, o cache é invalidado e a escrita volta.

    A janela fica em 1 a 2 minutos e é agendada com o cliente. Os outros clientes não são afetados.
13. **O login passa só pelo Keycloak.** A API valida um único tipo de token: o do realm do cliente.
    - O gov.br (Login Único) entra como provedor de identidade federado dentro desse realm, assim como o AD ou o SSO próprio do cliente.
    - O mapeamento de grupos e permissões continua um só (ADR 013 e ADR 074).
    - Não há uma segunda porta de autenticação na API.
    - A porta atual `platform/govbr` (OAuth2 direto, usada para o contribuinte da Fazenda, ADR 084) migra para esse modelo na entrega 0.9.

### 3. Deixado para quando houver o sinal

| Peça | Quando entra | Cuidado |
|---|---|---|
| Banco de controle separado | No primeiro silo | `pg_dump -n controle` e trocar a conexão do `controle` |
| PgBouncer | Com mais de uma réplica da API | Modo transaction é compatível com `SET LOCAL` em transação explícita. O `LISTEN/NOTIFY` do kernel e o do cache de domínios precisam de **conexão dedicada, fora do pool transacional**. Os prepared statements do pgx pedem PgBouncer 1.21 ou mais novo, ou o modo `exec` |
| Réplica de leitura | Quando relatório, transparência ou painel pesarem no principal | Para ler o que acabou de gravar, a leitura vai ao principal |
| Partição por tempo (`RANGE (created_at)`) | Quando uma tabela passar de algumas dezenas de milhões de linhas | Só nas tabelas que crescem sem parar: auditoria, eventos do fluxo, frequência e eventos do eSocial. A chave de partição entra na chave primária |
| Silo | Quando um contrato exigir ou a carga de um cliente afetar os outros | Usa a ferramenta do item 11; as migrações rodam em cada banco do roteamento |

### 4. Rejeitado

**Particionar por cliente** (`PARTITION BY LIST (cliente_id)`). Cada cliente novo exigiria DDL, e o planejador de consultas perde desempenho com centenas de partições. No porte de prefeituras e órgãos públicos, índices compostos por cliente bastam, e a cópia filtrada por `cliente_id` resolve a ida para um silo.

## Notas de implementação

- **Variável gravada na entrega da conexão (2026-11-30).** O cliente vai para a conexão pelo gancho `PrepareConn` do pgxpool (`tenancy.PrepararPool`), regravado a cada entrega com o contexto de quem pediu (vazio sem cliente). Isso cobre as transações e as leituras fora de transação de todos os módulos sem reescrevê-los. Quando o PgBouncer entrar, vira `SET LOCAL` na abertura da transação.
- **Host do navegador.** O frontend chama a API por dentro (`api:8080`), então o cliente vem do `X-Forwarded-Host`. Com um cliente só, qualquer host cai nele. Desde 2026-11-30 o BFF do Next.js repassa o host do navegador (`forwardedHost`) no proxy autenticado, no proxy público, no login e nos Server Components autenticados. Ficam sem ele, até o segundo cliente: as buscas públicas em Server Component, que usam cache ISR e precisam de cache por host, e o refresh da sessão, que roda sem a requisição. O cabeçalho pode ser forjado e isso é aceito: nas rotas autenticadas, o token tem de ser do mesmo cliente.

- **Sessão amarrada ao cliente (2026-11-30).** O token local leva o cliente (claim `cli`), e o middleware o recusa em outro cliente. O token do Keycloak vale se o emissor é o `controle.clientes.emissor_sso` do cliente; vazio = o emissor da instalação. Sessões locais anteriores (sem `cli`) deixam de valer no deploy. Aceitar vários realms ao mesmo tempo (o verificador por emissor e o login do frontend por cliente) entra com o segundo cliente que tiver SSO próprio. A credencial de máquina (agente de inventário) ganha cliente com a etapa das tabelas.

- **Eventos e WebSocket (2026-11-30).** A linha do outbox e o envelope do evento levam o cliente; o consumidor põe o cliente do evento no contexto do handler, e a difusão em tempo real vai para o tópico `broadcast:<cliente>`.

- **Arquivos (2026-11-30).** Objeto novo vai para `c/<cliente>/<prefixo do módulo>/AAAA/MM/<uuid>.<ext>` (`modkit.PrefixoDoCliente`), e a confirmação do envio exige o prefixo do cliente da requisição. A chave sem cliente continua aceita: são os objetos de antes do multicliente, todos do primeiro cliente, ainda referenciados no banco, com nome aleatório que não se adivinha. A ferramenta de exportar ou mover um cliente leva esses objetos para a pasta dele.

- **Busca (2026-11-30).** Cada documento do Typesense leva o cliente (coleção `scap_busca_v2`). A carga roda uma vez por cliente ativo, com o contexto dele, e a limpeza da geração antiga fica restrita ao cliente. A consulta filtra pelo cliente da requisição; sem cliente, o índice não é consultado e a busca volta ao Postgres.

- **Papel da aplicação (2026-12-01).** A API e o worker conectam com `DB_APP_USER` (`scap_app`), sem `SUPERUSER` nem `BYPASSRLS`; o superusuário ignora RLS, então sem isso as políticas não valeriam. O dono das tabelas fica só com o `migrate`, que depois de migrar cria ou atualiza o papel e reaplica os privilégios: DML no `public`, leitura no `controle`, nenhum DDL. A suíte de integração inteira roda com esse papel.

- **Cliente e RLS em todas as tabelas (2026-12-01, migração 83).** As tabelas do `public` ganham `cliente_id NOT NULL` (com chave estrangeira para `controle.clientes`) e a política `por_cliente`, exceto as da plataforma, listadas em `controle.tabelas_da_plataforma()`. O default é o cliente da conexão (ou o único cliente, nas rotinas da plataforma). As chaves naturais (números, slugs, CPF, e-mail, login, feriados) passam a ser únicas por cliente, e as tabelas de linha única (identidade visual, canais) ganham uma linha por cliente. O teste do CI `TestTodaTabelaTemClienteEPolitica` recusa tabela nova sem cliente e política, e `TestRLSIsolaOsClientes` prova o isolamento com o papel da aplicação.

- **Modo estrito (2026-12-01, migração 85).** Na transição, `controle.ve_cliente` deixava a conexão sem cliente ver tudo. Agora ela não vê nada: só o modo sistema atravessa clientes. A troca veio depois de a medição de produção (`scap_db_conexao_sem_cliente_total`, com aviso da origem no log) zerar em regime. Para voltar, basta recriar a função com o corpo anterior. Os comandos de administração sem `-cliente` rodam em modo sistema: com um cliente só gravam nele, e com vários a gravação falha até o operador dizer o cliente.

- **Rotinas de segundo plano (2026-12-01).** O supervisor do kernel roda cada worker de módulo uma vez por cliente ativo (`tenancy.PorCliente`), e acompanha os clientes que entram e saem. O worker marcado `Plataforma` (envio de eventos para SIEM) roda uma vez, em modo sistema. No processo worker, o relay do outbox e a cópia WORM da trilha rodam em modo sistema, e a anonimização LGPD roda por cliente. Os consumidores de fila recebem o cliente no evento.

- **Operador da plataforma (2026-12-01).** As configurações que valem para a instalação inteira passam a exigir, além da permissão que já pediam, uma de duas condições: a instalação ter um cliente só (o administrador dele é também o operador, como antes) ou o papel `scap-plataforma` no token (`auth.RequireOperador`). São elas o SSO (`keycloak_settings`), os destinos de envio para SIEM (egress) e ligar ou desligar módulos. Com vários clientes, nenhum administrador de órgão altera o que afeta os outros sem receber esse papel de propósito. É a separação usual entre operador do SaaS e administrador do inquilino. Os módulos por cliente (ADR 088) tiram o liga e desliga dessa lista.

- **Realm por cliente na API (2026-12-01).** Quando o cliente da requisição tem `emissor_sso` próprio, o token do Keycloak é validado contra esse realm, com verificador descoberto na primeira vez e guardado. Um realm fora do ar fica 30s sem nova tentativa. O emissor vem sempre do controle, pelo contexto, e nunca do `iss` do token. O realm usa o mesmo client e a mesma audiência da instalação.

- **Reimportação (2026-12-01).** `clientes importar` recria o cliente exportado, com o mesmo id, roteamento, domínios e linhas, e confere tabela a tabela. É o caminho para mover um cliente para um silo.

- **Base consolidada (M6, 2026-12-01).** As migrações 1 a 85 viraram `000085_base.sql`, gerada de um banco migrado por elas. O schema de um banco criado pela base é idêntico, por `pg_dump`, ao da cadeia antiga, e os dados de produto também. Tem o número da última consolidada: a instalação que já está na 85 a considera aplicada, e o banco novo aplica a base inteira. Num banco com schema de uma versão anterior, ela se recusa e explica o caminho. Os dados de exemplo herdados de uma prefeitura (mudanças, problemas, projetos, riscos) ficaram fora.

- **Pendente antes do segundo cliente com SSO próprio.** O frontend em vários domínios. O NextAuth v4 usa uma URL pública só, então são necessários opções por requisição, realm por host, refresh e logout no realm guardado no token, e cookies por domínio. Com o SSO da instalação, qualquer cliente já entra. Índices com o cliente na frente, quando houver volume.

## Consequências

- O primeiro deploy multicliente roda num banco só, com o mesmo custo de hoje.
- Mudar um cliente de banco passa a ser operação, e não reescrita.
- A base nova (M6) fica maior. Ela precisa de testes que garantam:
  - o vazamento entre clientes, em todo repositório;
  - a corrente de auditoria por cliente;
  - os contadores sem colisão sob concorrência;
  - a exportação seguida de importação de um cliente, comparando totais.
- As migrações precisam ser compatíveis para trás (expandir e depois contrair), porque vão rodar em mais de um banco.
