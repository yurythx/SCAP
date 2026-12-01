# 087 — Fundação do SCAP: repositório, identidade, primeira instalação e isolamento

- **Status:** Aceito (itens 1 a 4); item 5 substituído pelo [ADR 093](093-pool-e-silo-com-roteamento-por-cliente.md); o órgão sem SSO (item 4) resolvido pelo [ADR 096](096-um-sso-por-instalacao.md)
- **Data:** 2026-11-30
- **Relacionado:** [ADR 086](086-ponto-de-virada-produto-de-gestao-publica.md), [ADR 046](046-produto-novo.md), [ADR 013](013-permissao-com-escopo-e-heranca.md), [Roadmap do SCAP](../ROADMAP_SCAP.md)

## Contexto

O ADR 086 decidiu levar o Projeto Nova v2 para um novo repositório e transformá-lo em produto de gestão pública. Este ADR registra as escolhas feitas ao criar esse repositório (SCAP, Sistema Central de Administração Pública) e a primeira instalação, e propõe o modelo de isolamento entre clientes que a Fase 0 vai implementar.

## Decisão

1. **Repositório.** `github.com/yurythx/SCAP`, público. O módulo Go é `github.com/yurythx/scap`. Os dados da prefeitura de origem ficam fora do git:
   - seeds;
   - estrutura e grupos do AD;
   - material da Fazenda;
   - state e inventário da infraestrutura.

   Valores de um cliente (emissor do SSO, realm) entram por `secrets.yml`, nunca no código.

2. **Identidade.** O que fica gravado numa instalação usa o nome do produto desde o primeiro deploy:
   - projeto e rede do compose;
   - banco, usuário e vhost;
   - buckets e coleção de busca;
   - marca (migrações 000076 e 000077).

   A sigla significa **Sistema Central de Administração Pública** (decidido em 2026-11-30, no lugar de "Central Administrativa de Prefeituras", que restringia o produto às prefeituras). A página pública e a página Sobre listam as áreas e os módulos com o estágio de cada um, tirado do roadmap.

   O restante (variáveis `NOVA_*`, roles e métricas) muda na M3b, sem pressa, porque não fica gravado em dados.

3. **Primeira instalação.** A produção do SCAP roda no mesmo host Proxmox do Nova (pve1). Os recursos são **divididos por igual**: VM 240 (Nova) e VM 250 (SCAP), com 6 vCPU, 4 GB de RAM e 60 GB cada. O host fica com cerca de 3 GB. As duas VMs mudam juntas: aumentar uma sem a outra exige nova decisão.
   - **Domínio:** `scap.projetonova.cloud`, pelo túnel da Cloudflare que já existe (LXC 101).
   - **Hosts:** um nível só (`api-scap`, `arquivos-scap`), por causa do certificado universal.

4. **SSO do cliente.** A instalação usa o Keycloak do próprio cliente, com um client OIDC `scap` no realm dele, e não um Keycloak do SCAP.
   - **Configuração do client:** confidencial, fluxo padrão e senha direta (a reautenticação do Signum precisa dela).
   - **Service account:** com `view-users`.
   - **Mappers:** `groups` e audiência `scap`.
   - **Novos clientes:** cada um ganha o mesmo client no SSO dele. Cliente sem SSO usa o login local, ou um Keycloak do SCAP, a decidir quando o caso aparecer.

5. **Isolamento entre clientes (substituído pelo [ADR 093](093-pool-e-silo-com-roteamento-por-cliente.md), que mantém o RLS e acrescenta o roteamento por cliente).** Banco único com **row-level security**:
   - **Esquema:** `municipio_id` e `entidade_id` em toda tabela de negócio.
   - **Sessão:** a variável de sessão é definida por transação no pool do pgx.
   - **Papel do banco:** o papel da aplicação não tem `BYPASSRLS`.
   - **Teste:** um teste de vazamento roda no CI para cada repositório.
   - **Base de migração:** as migrações são consolidadas numa base nova, como no ADR 046, já com essas colunas.
   - **Alternativa rejeitada:** um banco por cliente. Isola mais, mas multiplica migrações, backups e conexões, e não se paga numa operação de uma pessoa. Fica como opção para um cliente que a exija em contrato.

## Consequências

- Rodar Terraform ou Ansible do SCAP contra a VM 240 é erro. As cópias de state e inventário do Nova saíram deste repositório.
- A folga de memória é pequena: o Nova usava 6,7 GB e passou a ter 4 GB. Se faltar memória, a resposta é ampliar a RAM do host, mantendo a divisão igual.
- O SCAP depende do SSO da prefeitura em produção. O client é revogável no Keycloak sem afetar os outros sistemas.
- A questão jurídica do ADR 086 (propriedade e impedimento) continua aberta. Hospedar no host do Nova e usar o SSO da prefeitura não resolve nem agrava essa questão, mas qualquer venda depende do parecer (portão P0).
