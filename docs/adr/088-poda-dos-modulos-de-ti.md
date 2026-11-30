# 088 — Poda dos módulos de serviços de TI (M4)

- **Status:** Aceito e implementado
- **Data:** 2026-11-30
- **Relacionado:** [ADR 086](086-ponto-de-virada-produto-de-gestao-publica.md), [ADR 087](087-fundacao-do-scap.md), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entrega M4)

## Contexto

O SCAP herdou do Nova v2 a gestão de serviços de TI no modelo do ITIL e do GLPI: atendimento, problemas, mudanças, projetos e o que gira em volta deles. O roadmap tira essas partes do produto de gestão pública (seção 2, "sai do produto principal"). Elas continuam no Nova v2 e podem voltar um dia como um produto separado, "SCAP Serviços de TI".

## Decisão

1. **Saem do código, do frontend e do OpenAPI** os módulos:
   - `atendimento` (com a importação e a sincronização do GLPI, `cmd/importarglpi` e `cmd/conector`);
   - `problemas`, `mudancas`, `projetos`, `produtos`, `ocorrencias` e `riscos`;
   - `mercurio`, `blog`, `wiki` e `cofre`.

   Saem também as portas de `internal/app` que os ligavam: contrato de apoio, cofre, IA do atendimento, WhatsApp e cascata de mudanças.

2. **`integracoes` também sai.** Ele era um arcabouço de migração (ADR 076), mas a única origem era o GLPI. Sem ela, viraria uma tela que não funciona. O importador de dados do roadmap (entrega 0.8) nasce do zero, sobre o cadastro único e os municípios da Fase 0.

3. **`quadros` fica, e passa a fazer parte do núcleo.** Ele não é do ITIL: guarda as colunas personalizadas de qualquer quadro, e o `ativos` já depende dele (colunas e passagens).

4. **A "central do solicitante" sai do frontend.** Era a tela de quem só abria chamados (ADR 078). Sem o atendimento, ela não tem para onde levar essa pessoa.

5. **O `ativos` fica, sem produto.** O vínculo com o produto digital passa a ser recusado e o frontend não o oferece mais. O módulo volta a ser desenhado como Patrimônio na Fase 2.

6. **O banco não muda agora.** As tabelas dos módulos removidos continuam nas migrações até a base nova da M6, que nasce sem elas. Assim, nenhuma migração destrutiva roda numa instalação que já existe.

## Consequências

- Cerca de 60 mil linhas de Go e as telas correspondentes deixam de ser mantidas no SCAP.
- Ainda há sobras, removidas junto com a M6:
  - permissões em `platform/auth/rbac.go` e `scope.go`, espelhadas em `scripts/iam-scope-report.sql`;
  - a função de IA `atendimento.assistente` em `platform/iaconfig`;
  - a chave `COFRE_MASTER_KEY` da configuração;
  - as filas de eventos de blog e projetos em `messaging/topology.go`;
  - a entrada de respostas do WhatsApp em `canais`, que ficou sem recebedor;
  - os ramos do atendimento em `notificacoes`;
  - os quadros de problemas, mudanças e projetos no catálogo do `quadros`.
- Quem precisar dessas funções usa o Nova v2. O histórico do git guarda o código.
