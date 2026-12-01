# 096 — Um SSO por instalação

- **Status:** Aceito
- **Data:** 2026-12-01
- **Decorre de:** [ADR 094](094-instalacao-dedicada-por-contratante.md) (uma instalação por contratante)
- **Revisa:** o item 13 do [ADR 093](093-pool-e-silo-com-roteamento-por-cliente.md) (realm do Keycloak por cliente) e a pendência de "cliente sem SSO" do [ADR 087](087-fundacao-do-scap.md), item 4
- **Relacionado:** [Roadmap do SCAP](../ROADMAP_SCAP.md) (entregas 0.1, 0.9 e 0.10)

## Contexto

O ADR 093 desenhou o login para várias organizações na mesma instalação:

- um realm do Keycloak por cliente;
- o emissor guardado em `controle.clientes.emissor_sso`;
- a API escolhendo o verificador pelo cliente da requisição;
- um frontend que entraria em vários realms conforme o domínio, pendente desde então.

Com o ADR 094, cada instalação atende um contratante. A prefeitura e as suas entidades (fundos, autarquias e regime próprio de previdência) entram por um mesmo login. A câmara tem a sua própria instalação. Uma instalação, portanto, nunca precisa de mais de um SSO.

O ADR 087 já dizia que a instalação usa o SSO do próprio órgão, com um client `scap` no realm dele. Ficou em aberto o órgão que não tem SSO.

## Decisão

1. **Cada instalação tem exatamente um emissor**: `KEYCLOAK_ISSUER_URL` (`keycloak_issuer_url` no Ansible). Todo usuário da instalação, de qualquer entidade, entra por ele. A entidade e a lotação vêm do cadastro e dos grupos, nunca do realm.
2. **De onde vem o SSO, em ordem de preferência:**
   1. **O SSO do órgão:** um client `scap` no realm dele (ADR 087). É o caso da instalação de referência.
   2. **Um Keycloak dentro da instalação:** para o órgão sem SSO, na mesma VM, com o banco no Postgres da instalação e o realm importado na criação. Ele federa o AD ou LDAP do órgão, se houver, e tem o gov.br como provedor de identidade (0.9). Entra no backup, na atualização e no painel como qualquer outro serviço.
   3. **Nunca um Keycloak central nosso** com um realm por órgão: ele cairia junto para todos os órgãos e juntaria as contas de todos num lugar só. Também não se devolveria a um órgão no fim do contrato com o resto da instalação.
3. **O login local continua como contingência** (`localauth`, [ADR 003](003-local-auth-rsa-hardening.md)): administrador de emergência quando o SSO estiver fora do ar, e instalação pequena que ainda não ligou o SSO.
4. **Sai o realm por cliente.** Com a confirmação do responsável pelo produto (2026-12-01), a migração 000088 removeu:
   - **o realm por cliente:** a coluna `controle.clientes.emissor_sso`, os verificadores de vários realms na API e o parâmetro `-emissor` do comando `clientes`;
   - **o roteamento entre bancos:** a tabela `controle.roteamento`, o `Provider` de banco por cliente e a janela só leitura.

   O login do frontend em vários realms sai do roadmap. A sessão local continua amarrada ao cliente. Um token do Keycloak vale em qualquer cliente da instalação, porque o verificador só aceita o emissor dela.
5. **A configuração do SSO pela tela** (`keycloakconfig`, operador da plataforma) continua. Ela configura o único SSO da instalação.

## Consequências

- **Um frontend com uma URL pública e um realm.** Saem do caminho o NextAuth por requisição, os cookies por domínio e o refresh e o logout por realm.
- **Memória.** O Keycloak dentro da instalação custa cerca de 0,5 a 1 GB de RAM. Para um órgão sem SSO, o mínimo de 4 GB fica justo, e o recomendado (8 GB) passa a ser a referência.
- **Operação.** O Keycloak da instalação roda em modo de produção, não `start-dev` (`docker-compose.sso.yml`, ligado por `sso_na_instalacao` no Ansible). O banco fica no Postgres da instalação, entra no backup (`keycloak-db.dump`) e na verificação semanal, e a atualização vem com o `implantar` e o `atualizar`. Na medição, o Keycloak usa cerca de 600 MB de RAM. O console de administração só é alcançado por túnel SSH, e o túnel da Cloudflare publica só `/realms/` e `/resources/`.
- **Falha isolada.** Um SSO fora do ar derruba o login de um órgão só, e o login local cobre a emergência.
- **gov.br.** Entra como provedor federado no SSO da instalação. Quando o SSO é o do órgão, a configuração do gov.br é feita lá e não no SCAP.
