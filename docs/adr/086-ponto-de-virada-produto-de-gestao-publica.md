# 086 — Ponto de virada: de sistema da prefeitura a produto de gestão pública

- **Status:** Aceito
- **Data:** 2026-11-30
- **Relacionado:** [Ponto de virada](../PONTO_DE_VIRADA.md), [ADR 008](008-kernel-grafo-de-modulos-e-estrategia-de-testes.md), [ADR 085](085-protocolo-de-servicos.md)

## Contexto

O Projeto Nova v2 nasceu como sistema interno de uma prefeitura e chegou a um nível de engenharia de produto: núcleo de módulos, auditoria, permissão com escopo, catraca de cobertura e conformidade com LGPD, LAI e e-MAG. O objetivo agora é vender a aplicação a órgãos públicos por licitação. Os editais de gestão pública exigem módulos completos, integração com os órgãos de controle, vários clientes na mesma instalação, migração de dados e prova de conceito.

## Decisão

1. A aplicação passa a ser um **produto de gestão pública**. Cada módulo é feito do zero e completo, sem depender dos sistemas que o cliente já usa.
2. O trabalho continua num **novo repositório**. Este fica como a versão em produção na prefeitura e como fonte do que o produto aproveita. A tag `ponto-de-virada` marca o último commit antes da mudança.
3. A fundação do novo projeto tem várias entidades e municípios desde a primeira migração. Marca, fuso, feriados, numeração e regras viram configuração do cliente.
4. A ordem de construção segue os nichos licitados separadamente: fundação → processo eletrônico, ouvidoria e transparência → patrimônio, almoxarifado e frota → compras e PNCP → RH, folha e eSocial → orçamento e contabilidade → tributação.
5. A decisão anterior "integração fica de fora" deixa de valer para o produto, **pendente de confirmação** do responsável.

## Consequências

- Neste repositório não entram mais módulos novos, só manutenção da produção da prefeitura.
- O novo repositório herda o núcleo (kernel, outbox, auditoria, IAM, LGPD, transparência, gov.br) e as convenções (ADR, regras de negócio, cobertura de 100%, RFC 7807, OpenAPI gerado).
- A propriedade do software e o impedimento de licitar (Lei 9.609/98, art. 4º; Lei 14.133/21, art. 9º) precisam de parecer jurídico antes de qualquer venda.
- Os módulos de serviços de TI e de colaboração saem do produto principal e podem virar um produto à parte.
