# 095 — Fuso e calendário da instalação

- **Status:** Aceito e implementado (fuso, feriados nacionais calculados e tabela única de feriados, migração 000087)
- **Data:** 2026-12-01
- **Decorre de:** [ADR 094](094-instalacao-dedicada-por-contratante.md) (uma instalação por contratante)
- **Relacionado:** [ADR 051](051-fuso-da-serie-e-inventario-local.md) (fuso da série), [ADR 091](091-motor-de-fluxo-e-aprovacao.md) (prazos em dias úteis), [Roadmap do SCAP](../ROADMAP_SCAP.md) (entrega 0.2)

## Contexto

O código fixava o fuso em três lugares diferentes:

- **Cuiabá (UTC−4):** o protocolo e a fazenda (recibo, prazo, agendamento, data legal).
- **Brasília:** o atendimento (série e deflexão) e os prazos de projetos. Nos projetos, o fuso estava escrito no SQL.
- **UTC−3 fixo:** o "hoje" da chefia (0.12).

Os feriados também aparecem duas vezes, com regras diferentes. O protocolo tem uma lista municipal só com a data. O atendimento tem feriados por unidade, com tipo (nacional, estadual, municipal e ponto facultativo). Nenhum dos dois conhece os feriados nacionais sem que alguém os cadastre.

Para o motor de fluxo (0.5), um prazo em dias úteis precisa de um fuso e de um calendário só.

## Decisão

1. **O fuso é da instalação.** Como cada instalação atende um contratante (ADR 094), o fuso vem de `SCAP_FUSO` (nome IANA, ex.: `America/Cuiaba`), em `app_fuso` no Ansible. Sem a variável, vale Brasília.
2. **Um pacote só responde pelo fuso:** `internal/platform/fuso`. O pacote expõe `fuso.Local()`, `fuso.Nome()` (para o `AT TIME ZONE` do SQL, sempre por parâmetro) e `fuso.Hoje()`. Nenhum módulo fixa fuso no código.
3. **Um fuso inválido para a subida.** `config.Load` recusa um nome desconhecido ou fora do Brasil: um fuso trocado mudaria todo prazo sem nenhum erro visível.
4. **O fuso da unidade continua onde já existia.** A política de prazo do atendimento pode ter fuso próprio (ADR 051), útil para um órgão com unidades em outro estado. Sem política, vale o da instalação.
5. **Os feriados terão um calendário só da plataforma.** O primeiro passo já está feito: `internal/platform/calendario` calcula os nacionais, e o protocolo e o atendimento os somam aos que têm cadastrados:
   - **Nacionais:** calculados no código, incluindo os móveis pela Páscoa (Carnaval e Corpus Christi como ponto facultativo, Sexta-feira Santa como feriado). Ninguém precisa cadastrá-los.
   - **Estaduais e municipais:** cadastrados pelo órgão, com abrangência opcional por unidade.
   - **Os dois calendários atuais migraram para ele** (`public.feriados`, migração 000087). A tabela do atendimento foi renomeada, então os ids não mudam e o desfazer da carga do GLPI continua achando os feriados que importou. Os municipais do protocolo viraram feriados de todo o órgão (`unidade_id` nulo). A tela Configuração > Feriados (`GET /feriados?ano=` para qualquer sessão, `POST` e `DELETE /feriados` com `feriados:manage`, com auditoria) mostra o ano inteiro, com os nacionais calculados e os cadastrados, e cadastra para todo o órgão ou para uma unidade. As telas e rotas dos dois módulos continuam e gravam no mesmo lugar.

6. **Numeração por série, exercício e escopo** (migração 000089, `internal/platform/numeracao`):
   - **Séries:** cada módulo registra as suas com um padrão. O de processos do Trâmite é `{seq:6}/{ano}`, contado para todo o órgão.
   - **Configuração do órgão:** na tela Configuração > Numeração, o órgão escolhe se a série conta para todo o órgão, por entidade (o fundo e o RPPS numeram separado da prefeitura) ou por unidade. Escolhe também o formato, com os marcadores `{seq}`, `{seq:N}`, `{ano}`, `{entidade}` e `{unidade}`, e se a contagem recomeça a cada ano. A permissão é `numeracao:manage`, e a mudança vai para a auditoria.
   - **Formato:** contando por entidade ou unidade, a sigla dela precisa estar no formato, senão dois escopos dariam o mesmo número. Recomeçando a cada ano, o `{ano}` precisa estar.
   - **Contador:** continua o de `proximo_numero`, sem lacunas e na transação de quem numera. O exercício é o ano no fuso da instalação. Antes era o ano em UTC, o que numerava com o ano seguinte nas últimas horas de 31/12.

7. **Parâmetros por módulo** (migração 000090, `internal/platform/parametros`):
   - **O que são:** os valores de negócio que variam de um órgão para outro e que o código fixava, como prazos, limites e contagens.
   - **Registro:** cada módulo registra os seus com a faixa aceita e o padrão legal ou usual.
   - **Na tela:** o órgão muda pela Configuração > Parâmetros (`parametros:manage`), e a auditoria guarda o valor de antes e o de depois. "Restaurar padrão" apaga o valor do órgão.
   - **Primeiro uso:** o bloqueio do agendamento do protocolo. As 2 faltas e os 30 dias de bloqueio viraram `protocolos.faltas_para_bloquear` e `protocolos.dias_de_bloqueio`.
   - **Por ora, só inteiros.** Outros tipos entram quando um módulo precisar.

## Alternativas descartadas

- **Fuso por cliente numa coluna de `controle.clientes`.** Só faria diferença no modo compartilhado, que o ADR 094 tornou opcional. E obrigaria cada função de data a receber o cliente. Se o modo compartilhado tiver órgãos em fusos diferentes, a coluna volta como sobreposição do valor da instalação.
- **Usar `TZ` e `time.Local`.** Mudaria também os logs e as bibliotecas, sem deixar claro, no código, onde a data legal depende do fuso.

## Consequências

- **Configuração.** A instalação de referência passa a declarar `app_fuso: America/Cuiaba`, que é o fuso que o protocolo e a fazenda já usavam. Lá, o atendimento sem política e a chefia mudam de Brasília para Cuiabá; a diferença é de uma hora perto da meia-noite.
- **Horário de verão.** Com o nome IANA, um eventual horário de verão vem da base de fusos, que vai no binário (`time/tzdata`). Antes, o deslocamento era fixo.
- **Prazos do protocolo.** Com os nacionais somados, a Sexta-feira Santa, o Carnaval e o Corpus Christi deixam de contar como dia útil nos prazos e na agenda. Antes, só contavam os feriados cadastrados.
- **Testes.** Os pacotes escritos com Cuiabá fixam `SCAP_FUSO` no `TestMain`, e `fuso.ParaTeste` troca o fuso num caso.
