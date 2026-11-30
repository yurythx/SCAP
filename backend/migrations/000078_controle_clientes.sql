-- +goose Up
-- Fundação do multicliente (ADR 089 e ADR 093, entrega 0.1). O schema
-- controle é o mapa da instalação: quem são os clientes, por quais
-- domínios eles entram e em qual banco ficam. Ele não tem RLS: é lido pela
-- plataforma antes de saber o cliente da requisição.

CREATE SCHEMA IF NOT EXISTS controle;

-- UUIDv7 (ordenado pelo tempo): o Postgres 16 não tem uuidv7(). Os 48 bits
-- iniciais são os milissegundos de clock_timestamp(); os bits de versão
-- passam de 0100 (v4) a 0111 (v7). O Go gera o mesmo com uuid.NewV7.
-- +goose StatementBegin
CREATE FUNCTION controle.uuid_v7() RETURNS uuid
    LANGUAGE sql VOLATILE AS $$
    SELECT encode(
        set_bit(set_bit(
            overlay(uuid_send(gen_random_uuid())
                    PLACING substring(int8send((extract(epoch FROM clock_timestamp()) * 1000)::bigint) FROM 3)
                    FROM 1 FOR 6),
            52, 1), 53, 1),
        'hex')::uuid
$$;
-- +goose StatementEnd

CREATE TABLE controle.clientes (
    id           uuid PRIMARY KEY DEFAULT controle.uuid_v7(),
    nome         text NOT NULL CHECK (btrim(nome) <> ''),
    cnpj         text CHECK (cnpj IS NULL OR cnpj ~ '^[0-9]{14}$'),
    esfera       text NOT NULL DEFAULT 'municipal' CHECK (esfera IN ('municipal', 'estadual', 'federal')),
    codigo_ibge  text CHECK (codigo_ibge IS NULL OR codigo_ibge ~ '^[0-9]{7}$'),
    uf           text CHECK (uf IS NULL OR uf ~ '^[A-Z]{2}$'),
    ativo        boolean NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Por onde o cliente entra: o host do navegador (subdomínio ou domínio
-- próprio), sempre em minúsculas e sem porta.
CREATE TABLE controle.dominios (
    host        text PRIMARY KEY CHECK (host = lower(host) AND host !~ '[:/\s]'),
    cliente_id  uuid NOT NULL REFERENCES controle.clientes (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX dominios_cliente_idx ON controle.dominios (cliente_id);

-- Em qual banco o cliente está (pool ou silo, ADR 093) e se está na janela
-- de corte de uma mudança de banco (somente leitura).
CREATE TABLE controle.roteamento (
    cliente_id       uuid PRIMARY KEY REFERENCES controle.clientes (id) ON DELETE CASCADE,
    banco            text NOT NULL DEFAULT 'principal' CHECK (btrim(banco) <> ''),
    somente_leitura  boolean NOT NULL DEFAULT false,
    updated_at       timestamptz NOT NULL DEFAULT now()
);

-- Toda mudança no mapa avisa as réplicas, que recarregam o cache.
-- +goose StatementBegin
CREATE FUNCTION controle.avisar_alteracao() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('controle_alterado', TG_TABLE_NAME);
    RETURN NULL;
END $$;
-- +goose StatementEnd

CREATE TRIGGER clientes_avisar AFTER INSERT OR UPDATE OR DELETE ON controle.clientes
    FOR EACH STATEMENT EXECUTE FUNCTION controle.avisar_alteracao();
CREATE TRIGGER dominios_avisar AFTER INSERT OR UPDATE OR DELETE ON controle.dominios
    FOR EACH STATEMENT EXECUTE FUNCTION controle.avisar_alteracao();
CREATE TRIGGER roteamento_avisar AFTER INSERT OR UPDATE OR DELETE ON controle.roteamento
    FOR EACH STATEMENT EXECUTE FUNCTION controle.avisar_alteracao();

-- Variáveis da conexão que as políticas de RLS vão ler (a aplicação as
-- define a cada vez que pega uma conexão do pool). Sem cliente, NULL:
-- política nenhuma deixa ver linha.
-- +goose StatementBegin
CREATE FUNCTION controle.cliente_atual() RETURNS uuid
    LANGUAGE sql STABLE AS $$
    SELECT NULLIF(current_setting('app.cliente_id', true), '')::uuid
$$;
CREATE FUNCTION controle.modo_sistema() RETURNS boolean
    LANGUAGE sql STABLE AS $$
    SELECT coalesce(current_setting('app.sistema', true), '') = 'on'
$$;
-- +goose StatementEnd

-- A instalação que já existe vira o primeiro cliente. Com um cliente só,
-- qualquer host entra nele (regra do cliente único no resolvedor).
INSERT INTO controle.clientes (nome) VALUES ('Cliente principal');
INSERT INTO controle.roteamento (cliente_id) SELECT id FROM controle.clientes;

-- +goose Down
DROP SCHEMA controle CASCADE;
