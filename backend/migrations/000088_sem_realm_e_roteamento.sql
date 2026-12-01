-- Um SSO por instalação (ADR 096) e uma instalação por contratante (ADR
-- 094): saem o realm do Keycloak por cliente (controle.clientes.emissor_sso)
-- e o roteamento do cliente entre bancos (controle.roteamento), que só
-- serviam a vários órgãos numa instalação com SSO e bancos próprios.
-- O cliente, o domínio e o RLS continuam: são a segunda barreira.

-- +goose Up

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION controle.apagar_cliente(p_cliente uuid, p_confirmacao text) RETURNS bigint
    LANGUAGE plpgsql
    AS $_$
DECLARE
    v_nome  text;
    v_total bigint := 0;
    v_n     bigint;
    t       text;
BEGIN
    SELECT nome INTO v_nome FROM controle.clientes WHERE id = p_cliente;
    IF v_nome IS NULL THEN
        RAISE EXCEPTION 'apagar_cliente: cliente % não existe', p_cliente;
    END IF;
    IF p_confirmacao IS DISTINCT FROM v_nome THEN
        RAISE EXCEPTION 'apagar_cliente: a confirmação precisa ser o nome exato do cliente';
    END IF;
    IF (SELECT count(*) FROM controle.clientes) = 1 THEN
        RAISE EXCEPTION 'apagar_cliente: não se apaga o único cliente da instalação';
    END IF;
    SET LOCAL session_replication_role = replica;
    FOR t IN
        SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
          JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'cliente_id' AND NOT a.attisdropped
         WHERE n.nspname = 'public' AND c.relkind = 'r'
    LOOP
        EXECUTE format('DELETE FROM %I WHERE cliente_id = $1', t) USING p_cliente;
        GET DIAGNOSTICS v_n = ROW_COUNT;
        v_total := v_total + v_n;
    END LOOP;
    DELETE FROM controle.dominios WHERE cliente_id = p_cliente;
    DELETE FROM controle.clientes WHERE id = p_cliente;
    RETURN v_total;
END $_$;
-- +goose StatementEnd

-- provisionar_cliente perde o emissor: o corpo é o mesmo, sem o realm e
-- sem a linha de roteamento.
-- +goose StatementBegin
DO $$
DECLARE
    v_def text := pg_get_functiondef('controle.provisionar_cliente(text, text[], text)'::regprocedure);
BEGIN
    v_def := replace(v_def, 'controle.provisionar_cliente(p_nome text, p_hosts text[] DEFAULT ''{}''::text[], p_emissor_sso text DEFAULT NULL::text)',
                            'controle.provisionar_cliente(p_nome text, p_hosts text[] DEFAULT ''{}''::text[])');
    v_def := replace(v_def, 'INSERT INTO controle.clientes (nome, emissor_sso) VALUES (btrim(p_nome), nullif(btrim(p_emissor_sso), ''''))',
                            'INSERT INTO controle.clientes (nome) VALUES (btrim(p_nome))');
    v_def := replace(v_def, E'    INSERT INTO controle.roteamento (cliente_id) VALUES (v_novo);\n', '');
    IF v_def LIKE '%emissor%' OR v_def LIKE '%roteamento%' THEN
        RAISE EXCEPTION 'provisionar_cliente: corpo inesperado, revise a migração';
    END IF;
    DROP FUNCTION controle.provisionar_cliente(text, text[], text);
    EXECUTE v_def;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE controle.roteamento;
ALTER TABLE controle.clientes DROP COLUMN emissor_sso;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
ALTER TABLE controle.clientes ADD COLUMN emissor_sso text;
ALTER TABLE controle.clientes ADD CONSTRAINT clientes_emissor_sso_check
    CHECK (((emissor_sso IS NULL) OR (emissor_sso ~ '^https?://[^\s]+$'::text)));
ALTER TABLE controle.clientes ADD CONSTRAINT clientes_emissor_sso_key UNIQUE (emissor_sso);

CREATE TABLE controle.roteamento (
    cliente_id uuid NOT NULL,
    banco text DEFAULT 'principal'::text NOT NULL,
    somente_leitura boolean DEFAULT false NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT roteamento_banco_check CHECK ((btrim(banco) <> ''::text)),
    CONSTRAINT roteamento_pkey PRIMARY KEY (cliente_id),
    CONSTRAINT roteamento_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id) ON DELETE CASCADE
);
CREATE TRIGGER roteamento_avisar AFTER INSERT OR DELETE OR UPDATE ON controle.roteamento
    FOR EACH STATEMENT EXECUTE FUNCTION controle.avisar_alteracao();
INSERT INTO controle.roteamento (cliente_id) SELECT id FROM controle.clientes;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    v_def text := pg_get_functiondef('controle.provisionar_cliente(text, text[])'::regprocedure);
BEGIN
    v_def := replace(v_def, 'controle.provisionar_cliente(p_nome text, p_hosts text[] DEFAULT ''{}''::text[])',
                            'controle.provisionar_cliente(p_nome text, p_hosts text[] DEFAULT ''{}''::text[], p_emissor_sso text DEFAULT NULL::text)');
    v_def := replace(v_def, 'INSERT INTO controle.clientes (nome) VALUES (btrim(p_nome))',
                            'INSERT INTO controle.clientes (nome, emissor_sso) VALUES (btrim(p_nome), nullif(btrim(p_emissor_sso), ''''))');
    v_def := replace(v_def, E'        RETURNING id INTO v_novo;\n',
                            E'        RETURNING id INTO v_novo;\n    INSERT INTO controle.roteamento (cliente_id) VALUES (v_novo);\n');
    DROP FUNCTION controle.provisionar_cliente(text, text[]);
    EXECUTE v_def;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION controle.apagar_cliente(p_cliente uuid, p_confirmacao text) RETURNS bigint
    LANGUAGE plpgsql
    AS $_$
DECLARE
    v_nome  text;
    v_total bigint := 0;
    v_n     bigint;
    t       text;
BEGIN
    SELECT nome INTO v_nome FROM controle.clientes WHERE id = p_cliente;
    IF v_nome IS NULL THEN
        RAISE EXCEPTION 'apagar_cliente: cliente % não existe', p_cliente;
    END IF;
    IF p_confirmacao IS DISTINCT FROM v_nome THEN
        RAISE EXCEPTION 'apagar_cliente: a confirmação precisa ser o nome exato do cliente';
    END IF;
    IF (SELECT count(*) FROM controle.clientes) = 1 THEN
        RAISE EXCEPTION 'apagar_cliente: não se apaga o único cliente da instalação';
    END IF;
    SET LOCAL session_replication_role = replica;
    FOR t IN
        SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
          JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'cliente_id' AND NOT a.attisdropped
         WHERE n.nspname = 'public' AND c.relkind = 'r'
    LOOP
        EXECUTE format('DELETE FROM %I WHERE cliente_id = $1', t) USING p_cliente;
        GET DIAGNOSTICS v_n = ROW_COUNT;
        v_total := v_total + v_n;
    END LOOP;
    DELETE FROM controle.dominios WHERE cliente_id = p_cliente;
    DELETE FROM controle.roteamento WHERE cliente_id = p_cliente;
    DELETE FROM controle.clientes WHERE id = p_cliente;
    RETURN v_total;
END $_$;
-- +goose StatementEnd
