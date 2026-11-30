-- +goose Up
-- Números visíveis por contador (ADR 093, item 5): tudo o que o usuário vê
-- numerado sai de numeracao, por (cliente, entidade, série, exercício), e
-- não de sequência global. Antes eram quatro mecanismos: tabelas por ano
-- (trâmite e Fazenda), IDENTITY global (chamado, mudança, problema),
-- BIGSERIAL (projeto) e SEQUENCE (protocolo do contato).
--
-- O incremento é INSERT ... ON CONFLICT na transação de quem grava: a
-- linha do contador fica travada até o fim, e um rollback devolve o
-- número. A numeração oficial não tem lacuna nem repetição.

CREATE TABLE numeracao (
    cliente_id  uuid   NOT NULL,
    entidade_id uuid   NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    serie       text   NOT NULL CHECK (serie ~ '^[a-z][a-z0-9_.]*$'),
    exercicio   int    NOT NULL CHECK (exercicio >= 0),
    ultimo      bigint NOT NULL CHECK (ultimo >= 0),
    PRIMARY KEY (cliente_id, entidade_id, serie, exercicio)
);

-- Cliente único: sem cliente na sessão, uma instalação com um cliente só
-- numera para ele (a mesma regra do resolvedor). Com mais clientes, quem
-- grava sem cliente cai no cliente nulo, e o número não colide com os
-- deles: é sinal de rotina que precisa levar o cliente.
-- +goose StatementBegin
CREATE FUNCTION controle.cliente_unico() RETURNS uuid
    LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN count(*) = 1 THEN min(id::text)::uuid END
      FROM controle.clientes WHERE ativo
$$;

CREATE FUNCTION proximo_numero(p_serie text, p_exercicio int DEFAULT 0, p_entidade uuid DEFAULT NULL)
    RETURNS bigint LANGUAGE sql VOLATILE AS $$
    INSERT INTO numeracao AS n (cliente_id, entidade_id, serie, exercicio, ultimo)
    VALUES (COALESCE(controle.cliente_atual(), controle.cliente_unico(), '00000000-0000-0000-0000-000000000000'),
            COALESCE(p_entidade, '00000000-0000-0000-0000-000000000000'), p_serie, p_exercicio, 1)
    ON CONFLICT (cliente_id, entidade_id, serie, exercicio) DO UPDATE SET ultimo = n.ultimo + 1
    RETURNING ultimo
$$;
-- +goose StatementEnd

-- Os contadores do cliente principal continuam de onde estavam.
INSERT INTO numeracao (cliente_id, serie, exercicio, ultimo)
SELECT c.id, s.serie, s.exercicio, s.ultimo
  FROM (SELECT id FROM controle.clientes ORDER BY created_at, id LIMIT 1) c
 CROSS JOIN (
    SELECT 'tramite.processo' AS serie, ano AS exercicio, ultimo::bigint AS ultimo FROM tramite_numeracao
    UNION ALL SELECT 'fazenda.processo', ano, ultimo FROM fazenda_sequencia
    UNION ALL SELECT 'contato.mensagem', extract(year FROM now())::int, last_value
      FROM contact_protocol_seq WHERE is_called
    UNION ALL SELECT 'atendimento.solicitacao', 0, max(numero) FROM atendimento_solicitacoes HAVING max(numero) IS NOT NULL
    UNION ALL SELECT 'mudancas.mudanca', 0, max(numero) FROM mudancas HAVING max(numero) IS NOT NULL
    UNION ALL SELECT 'problemas.problema', 0, max(numero) FROM problemas HAVING max(numero) IS NOT NULL
    UNION ALL SELECT 'projetos.projeto', 0, max(numero) FROM projetos HAVING max(numero) IS NOT NULL
 ) s;

-- Os números sem ano passam a vir do contador, pelo DEFAULT da coluna:
-- o código dos módulos não muda.
ALTER TABLE atendimento_solicitacoes ALTER COLUMN numero DROP IDENTITY;
ALTER TABLE atendimento_solicitacoes ALTER COLUMN numero SET DEFAULT proximo_numero('atendimento.solicitacao');
ALTER TABLE mudancas ALTER COLUMN numero DROP IDENTITY;
ALTER TABLE mudancas ALTER COLUMN numero SET DEFAULT proximo_numero('mudancas.mudanca');
ALTER TABLE problemas ALTER COLUMN numero DROP IDENTITY;
ALTER TABLE problemas ALTER COLUMN numero SET DEFAULT proximo_numero('problemas.problema');
ALTER TABLE projetos ALTER COLUMN numero SET DEFAULT proximo_numero('projetos.projeto');
DROP SEQUENCE projetos_numero_seq;

DROP TABLE tramite_numeracao;
DROP TABLE fazenda_sequencia;
DROP SEQUENCE contact_protocol_seq;

-- +goose Down
CREATE SEQUENCE contact_protocol_seq;
SELECT setval('contact_protocol_seq', GREATEST(coalesce(max(ultimo), 1), 1), max(ultimo) IS NOT NULL)
  FROM numeracao WHERE serie = 'contato.mensagem';

CREATE TABLE fazenda_sequencia (
    ano INT PRIMARY KEY,
    ultimo INT NOT NULL
);
INSERT INTO fazenda_sequencia (ano, ultimo)
SELECT exercicio, max(ultimo) FROM numeracao WHERE serie = 'fazenda.processo' GROUP BY exercicio;

CREATE TABLE tramite_numeracao (
    ano integer NOT NULL,
    ultimo integer DEFAULT 0 NOT NULL,
    CONSTRAINT tramite_numeracao_pkey PRIMARY KEY (ano)
);
INSERT INTO tramite_numeracao (ano, ultimo)
SELECT exercicio, max(ultimo) FROM numeracao WHERE serie = 'tramite.processo' GROUP BY exercicio;

CREATE SEQUENCE projetos_numero_seq OWNED BY projetos.numero;
ALTER TABLE projetos ALTER COLUMN numero SET DEFAULT nextval('projetos_numero_seq');
SELECT setval('projetos_numero_seq', GREATEST(coalesce(max(numero), 1), 1), max(numero) IS NOT NULL) FROM projetos;

ALTER TABLE atendimento_solicitacoes ALTER COLUMN numero DROP DEFAULT;
ALTER TABLE atendimento_solicitacoes ALTER COLUMN numero ADD GENERATED ALWAYS AS IDENTITY (SEQUENCE NAME atendimento_solicitacoes_numero_seq);
SELECT setval('atendimento_solicitacoes_numero_seq', GREATEST(coalesce(max(numero), 1), 1), max(numero) IS NOT NULL) FROM atendimento_solicitacoes;
ALTER TABLE mudancas ALTER COLUMN numero DROP DEFAULT;
ALTER TABLE mudancas ALTER COLUMN numero ADD GENERATED ALWAYS AS IDENTITY (SEQUENCE NAME mudancas_numero_seq);
SELECT setval('mudancas_numero_seq', GREATEST(coalesce(max(numero), 1), 1), max(numero) IS NOT NULL) FROM mudancas;
ALTER TABLE problemas ALTER COLUMN numero DROP DEFAULT;
ALTER TABLE problemas ALTER COLUMN numero ADD GENERATED ALWAYS AS IDENTITY (SEQUENCE NAME problemas_numero_seq);
SELECT setval('problemas_numero_seq', GREATEST(coalesce(max(numero), 1), 1), max(numero) IS NOT NULL) FROM problemas;

DROP FUNCTION proximo_numero(text, int, uuid);
DROP FUNCTION controle.cliente_unico();
DROP TABLE numeracao;
