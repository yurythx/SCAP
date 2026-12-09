# 098 — Cadastro único de pessoas

- **Status:** Aceito e implementado (migração `000091`, módulo núcleo `pessoas`, testes HTTP/domínio/repositório e tela `/pessoas` verificados em 2026-12-09)
- **Data:** 2026-12-01
- **Relacionado:** [ADR 013](013-permissao-com-escopo-e-heranca.md) (escopo), [ADR 089](089-publico-e-modelo-de-cliente.md) (cliente e entidade), [ADR 092](092-folha-de-pagamento-no-produto.md) (folha), [ADR 095](095-fuso-e-calendario-da-instalacao.md) (configuração do órgão), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entrega 0.3)

## Contexto

Cada módulo guarda pessoas do seu jeito:

- o fornecedor dos contratos tem só nome, e-mail e telefone;
- o protocolo guarda o CPF e o nome do solicitante em cada pedido;
- a fazenda guarda o contribuinte no processo;
- o usuário do IAM é uma conta de acesso, não uma pessoa.

A mesma pessoa aparece várias vezes, com grafias diferentes, e nenhuma tela responde "o que o órgão sabe desta pessoa". Para a LGPD, isso também impede atender o titular por inteiro.

As fases seguintes dependem de um cadastro só: o servidor da Fase 1, o fornecedor da Fase 5, o contribuinte da Fase 7 e o interessado do processo da Fase 2.

## Decisão

1. **Um módulo do núcleo, `pessoas`.**
   - Gerado pelo `make new-module` e com `Core: true` no Manifest, como o IAM: nunca se desliga, porque os outros dependem dele.
   - Os outros módulos não importam o pacote. Falam com ele por uma porta no domínio de quem consome, com o adaptador ligado em `internal/app` (guia de módulos).
2. **A pessoa é do órgão, não da unidade.**
   - O cadastro vale para o cliente inteiro, sem unidade dona. Uma pessoa atendida por duas secretarias é a mesma.
   - O documento é único por cliente: uma pessoa por CPF, por CNPJ ou por documento estrangeiro.
3. **O que se guarda:**
   - **Tipo:** física ou jurídica.
   - **Documento:** CPF ou CNPJ com dígito verificador conferido e só os dígitos guardados. A pessoa estrangeira sem CPF usa outro tipo de documento (passaporte ou RNM).
   - **Nome:** nome civil, nome social (Decreto 8.727/2016) e razão social e nome fantasia da jurídica.
   - **Dados básicos:** nascimento ou abertura, e-mail e telefones.
   - **Endereços:** vários, um principal. Cada um tem CEP, logradouro, número, complemento, bairro, município pelo código IBGE e UF. O município fica no código de 7 dígitos já conferido, e a tabela do IBGE vem com a 0.4.
   - **Papéis:** servidor, fornecedor, contribuinte, cidadão, dependente e representante legal. Cada papel registra o módulo que o deu e desde quando. Uma pessoa tem vários papéis, e o papel é o que dá a base legal do tratamento.
4. **A conta e a pessoa são coisas diferentes.**
   - A conta do IAM (`users`) pode apontar para uma pessoa (`users.pessoa_id`), mas há conta sem pessoa (as técnicas) e pessoa sem conta (a maioria dos cidadãos e fornecedores).
5. **Encontrar antes de criar.**
   - Quem cadastra digita o documento primeiro. Se a pessoa já existe, o módulo usa a mesma e só acrescenta o papel.
   - A porta oferece `Encontrar` por documento e `Garantir`, que encontra ou cria e acrescenta o papel.
   - A unificação de duplicados entra depois, com auditoria.
6. **LGPD:**
   - **Mascaramento:** quem tem `pessoas:read` vê o documento mascarado (`***.456.789-**`). O documento inteiro só aparece para `pessoas:manage` ou quando o módulo precisa dele para o ato.
   - **Auditoria:** toda criação, alteração e acréscimo de papel vai para a auditoria.
   - **Base legal:** o papel diz qual é: execução de política pública, obrigação legal ou contrato (art. 7º, II, III e V).
   - **Eliminação:** a pessoa só é anonimizada se nenhum papel tiver guarda legal (servidor, contribuinte e fornecedor têm). Os dados de quem tem papel ficam pelo prazo da obrigação.
7. **Migração gradual.** Os cadastros que já existem (fornecedores, solicitantes do protocolo, contribuintes da fazenda) passam a apontar para a pessoa quando cada módulo for reescrito na sua fase (2, 5 e 7). A 0.3 entrega o cadastro, a porta e a tela, não a migração de todos.

## Consequências

- **Um registro serve a todos:** o critério de pronto da 0.3 é que o RH, as compras e o protocolo usem a mesma pessoa.
- **O módulo do núcleo cresce:** IAM, Auditoria e agora Pessoas. Desligar `pessoas` não é opção.
- **Duplicado antigo continua possível** até cada módulo migrar. A busca por documento e a unificação reduzem o problema.
- **O município pelo código** fica pronto para a tabela do IBGE da 0.4, sem migração de dados.
