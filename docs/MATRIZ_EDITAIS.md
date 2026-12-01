# Matriz de editais — o que as prefeituras pedem

- **Primeira versão:** 2026-12-01, com três editais de 2024 e 2025 (Lei 14.133).
- **Para que serve:** pesar cada módulo do [roadmap](ROADMAP_SCAP.md) pelo que é cobrado de fato. A matriz cresce a cada edital lido, com prioridade para os de Mato Grosso (TCE-MT), o primeiro mercado.

## Editais lidos

| Edital | Objeto | Quem atende | Contrato | Julgamento | Preço |
|---|---|---|---|---|---|
| **Campos do Jordão/SP** | Conversão, implantação, treinamento, disponibilização e manutenção de "plataforma de sistemas de gestão pública administrativa e financeira" | Prefeitura **e Câmara** | 18 meses, prorrogável | Pregão eletrônico, **menor preço global** | — |
| **Campo Bom/RS**, PE 037/2025 | "Solução integrada de gestão pública em ambiente web": licença, implantação, migração (~1 TB), capacitação (até 700 usuários), manutenção, atualização legal, hospedagem e suporte | Prefeitura, **Câmara** e **IPASEM** (o RPPS, autarquia) | — | Pregão eletrônico | **R$ 87,6 mil por mês**, estimado |
| **Ouro Fino/MG**, 2025 | Licença de uso temporário de sistema integrado de gestão pública "em conformidade com o SIAFIC" | Prefeitura | 12 meses | Pregão eletrônico | De R$ 280 a R$ 620 **por módulo por mês**, nas cotações |

## Módulos

✅ pedido · — não pedido · **Fase** = onde está no roadmap

| Módulo | Campos do Jordão | Campo Bom | Ouro Fino | Fase no SCAP |
|---|---|---|---|---|
| Contabilidade, tesouraria e SIAFIC | ✅ | ✅ | ✅ | 6 |
| Planejamento (PPA, LDO, LOA) | ✅ | ✅ | ✅ | 6 |
| Prestação de contas ao Tribunal de Contas | ✅ (AUDESP) | ✅ (LicitaCon) | ✅ | 6 e 8 |
| Compras, licitações e contratos | ✅ | ✅ | ✅ | 5 |
| Almoxarifado | ✅ | ✅ | ✅ | 4 |
| Patrimônio | ✅ | ✅ | ✅ | 4 |
| Frota | ✅ | ✅ | ✅ | 4 |
| RH e folha | ✅ | ✅ (com eSocial) | ✅ | 1 e 3 |
| Ponto eletrônico | — | ✅ | ✅ | 1 |
| Portal do servidor e contracheque | ✅ | ✅ | ✅ | 1 e 3 |
| Portal da transparência | ✅ | ✅ | ✅ | 2 |
| Controle interno | ✅ | ✅ | ✅ | 2 |
| Protocolo e processo eletrônico | ✅ (com ofício e parecer) | ✅ | ✅ (gestão de processos) | 2 |
| Ouvidoria | ✅ | — | — | 2 |
| Tributos (IPTU, ISS, ITBI, taxas, dívida ativa) | ✅ | ✅ | — | 7 |
| Execução fiscal e protesto | ✅ | ✅ | — | 7 |
| Portal do contribuinte (serviços on-line) | ✅ | ✅ | — | 7 |
| Cemitério | ✅ | ✅ | — | **novo** |
| Convênios, emendas parlamentares e repasses ao terceiro setor | ✅ | — | — | 5 |
| Painéis gerenciais (BI, "portal do gestor") | ✅ | ✅ | — | **novo** |
| Gestão de custos | — | ✅ | — | **novo** (Fase 6) |
| Banco de preços | — | — | ✅ | **novo** (Fase 5) |
| Diário oficial eletrônico | — | — | ✅ | **novo** |
| Habitação e urbanismo | — | ✅ | — | 7 |
| Valor adicionado fiscal (VAF) | — | — | ✅ | 7 |
| Chatbot e comunicação automatizada | — | ✅ | — | complementar (`atendimento`) |
| Aplicativo móvel | ✅ | — | — | transversal |
| Assinatura digital ICP-Brasil | — | — | ✅ | 0.6 |
| Monitoramento de backup | — | — | ✅ | 0.10 |
| **Saúde** | — | ✅ | — | **fora (ADR 097)** |
| **Assistência social** | — | ✅ | ✅ | **fora (ADR 097)** |
| Gestão ambiental | — | ✅ | — | **fora** |

## Prova de conceito

| Edital | Como é | Mínimo para passar |
|---|---|---|
| Campos do Jordão | Uma só chance, das 9h às 17h, no equipamento do licitante e com a massa de dados dele | **100%** dos requisitos obrigatórios de cada sistema e **85%** dos essenciais |
| Campo Bom | Comissão formada por quem usa o sistema atual; SIM ou NÃO por item | **85%** das funcionalidades dos módulos, **85%** das gerais e **100%** dos requisitos técnicos. Nos 15% que faltam não pode haver obrigação legal (prestação de contas, contabilidade, lançamento e arrecadação); o que faltou é entregue em 120 dias |
| Ouro Fino | "Teste de conformidade", presencial ou remoto, antes da habilitação, com 5 dias úteis para preparar | **90%** dos itens |

## O que isso muda no roadmap

1. **O lote é único e o julgamento é pelo menor preço global.** Ninguém compra só o RH ou só o patrimônio: o edital pede o conjunto administrativo e financeiro inteiro de uma vez. As fases continuam sendo a ordem de construção, mas a venda numa prefeitura só começa quando o conjunto estiver pronto (portão P5). O portão P4, de "lote parcial", vale para órgãos menores e editais fatiados por módulo.
2. **A prova de conceito cobra de 85% a 100% de cada módulo ao vivo.** Um módulo só entra numa proposta quando estiver completo. Obrigação legal nunca pode ficar entre os itens que faltam.
3. **Câmara e RPPS entram no mesmo contrato da prefeitura** (Campos do Jordão e Campo Bom). Isso confirma o [ADR 097](adr/097-escopo-do-produto-e-siafic-unico.md): o SIAFIC do ente reúne todos os poderes e entidades.
4. **Saúde e assistência social aparecem junto em parte dos editais** (Campo Bom e Ouro Fino). O risco previsto no ADR 097 é real. A resposta é integrar com os sistemas independentes e disputar em consórcio ou com parceiro quando o edital permitir.
5. **Módulos novos para o roadmap:**
   - cemitério;
   - painéis gerenciais (BI);
   - gestão de custos;
   - banco de preços;
   - diário oficial eletrônico;
   - emendas parlamentares e repasses ao terceiro setor.
6. **Cada Tribunal de Contas tem o seu leiaute:** AUDESP (SP), LicitaCon (RS) e APLIC (MT). A Fase 8, de outros estados, é real, e o primeiro estado define a Fase 6.
7. **Os serviços pesam tanto quanto os módulos:**
   - migração de até 1 TB;
   - treinamento de centenas de usuários;
   - hospedagem com 99,9% de disponibilidade comprovada por relatório.

   É a trilha E.

## Próximos editais a ler

- **Prioridade: Mato Grosso.** Três a cinco editais de prefeituras pequenas e médias, pelo PNCP, para ver o leiaute APLIC e o tamanho típico.
- **Um edital de consórcio intermunicipal e um de autarquia.** É o caminho de entrada se o lote integrado da prefeitura for grande demais no começo.

## Fontes

- [Campos do Jordão/SP — edital](https://camposdojordao.sp.gov.br/Arquivos_Publicacoes/Licitacoes/c006c429cb8c31fd8d5249d0cf024cc3.pdf)
- [Campo Bom/RS — PE 037/2025](https://portallicitacoes.campobom.rs.gov.br/wp-content/uploads/2025/10/Edital-PE-037-2025-Sistema-de-gestao-publica.pdf)
- [Ouro Fino/MG — edital 2025](https://ourofino.mg.gov.br/wp-content/uploads/2025/04/Edital-2.pdf)
