-- Base consolidada do SCAP (M6, ADR 093): o esquema das migrações 1 a 85,
-- gerado de um banco migrado por elas (pg_dump dos schemas public e
-- controle), mais os dados de produto que elas semeavam.
--
-- Tem o número da última migração consolidada: um banco que já está na 85
-- (instalação existente) a considera aplicada e segue com as próximas; um
-- banco novo aplica a base inteira. Não se edita: mudança entra em migração
-- nova. Os dados de exemplo herdados (mudanças, problemas, projetos e
-- riscos de uma prefeitura) ficaram fora.

-- +goose Up

-- +goose StatementBegin
SET LOCAL check_function_bodies = false;
SET LOCAL search_path = '';

-- Um banco com o esquema de uma versão anterior à 85 não recebe a base por
-- cima: ele precisa chegar à 85 pela cadeia antiga primeiro.
DO $$
BEGIN
    IF to_regclass('public.users') IS NOT NULL THEN
        RAISE EXCEPTION 'base consolidada (85): este banco já tem o esquema de uma versão anterior. Atualize-o até a migração 85 com uma versão do SCAP anterior à base (até sha-0ce59cb) e só então use esta.';
    END IF;
END $$;

CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS unaccent WITH SCHEMA public;

--
-- PostgreSQL database dump
--

-- Dumped from database version 16.15 (Debian 16.15-1.pgdg12+2)
-- Dumped by pg_dump version 16.15 (Debian 16.15-1.pgdg12+2)

--
-- Name: controle; Type: SCHEMA; Schema: -; Owner: -
--

CREATE SCHEMA controle;

--
-- Name: public; Type: SCHEMA; Schema: -; Owner: -
--

--
-- Name: SCHEMA public; Type: COMMENT; Schema: -; Owner: -
--

--
-- Name: apagar_cliente(uuid, text); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.apagar_cliente(p_cliente uuid, p_confirmacao text) RETURNS bigint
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

--
-- Name: avisar_alteracao(); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.avisar_alteracao() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM pg_notify('controle_alterado', TG_TABLE_NAME);
    RETURN NULL;
END $$;

--
-- Name: cliente_atual(); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.cliente_atual() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$
    SELECT NULLIF(current_setting('app.cliente_id', true), '')::uuid
$$;

--
-- Name: cliente_unico(); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.cliente_unico() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE WHEN count(*) = 1 THEN min(id::text)::uuid END
      FROM controle.clientes WHERE ativo
$$;

--
-- Name: modo_sistema(); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.modo_sistema() RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT coalesce(current_setting('app.sistema', true), '') = 'on'
$$;

--
-- Name: provisionar_cliente(text, text[], text); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.provisionar_cliente(p_nome text, p_hosts text[] DEFAULT '{}'::text[], p_emissor_sso text DEFAULT NULL::text) RETURNS uuid
    LANGUAGE plpgsql
    AS $$
DECLARE
    v_novo   uuid;
    v_modelo uuid;
    v_oferta uuid;
BEGIN
    IF coalesce(btrim(p_nome), '') = '' THEN
        RAISE EXCEPTION 'provisionar_cliente: o nome é obrigatório';
    END IF;
    SELECT id INTO v_modelo FROM controle.clientes ORDER BY created_at, id LIMIT 1;

    INSERT INTO controle.clientes (nome, emissor_sso) VALUES (btrim(p_nome), nullif(btrim(p_emissor_sso), ''))
        RETURNING id INTO v_novo;
    INSERT INTO controle.roteamento (cliente_id) VALUES (v_novo);
    INSERT INTO controle.dominios (host, cliente_id)
        SELECT DISTINCT lower(btrim(h)), v_novo FROM unnest(p_hosts) h WHERE btrim(h) <> '';

    -- Identidade visual com os valores padrão (o órgão personaliza depois).
    INSERT INTO branding_settings (cliente_id) VALUES (v_novo);

    IF v_modelo IS NULL THEN
        RETURN v_novo;
    END IF;

    INSERT INTO perfis (cliente_id, slug, nome, descricao, permissoes, sistema, ativo)
        SELECT v_novo, slug, nome, descricao, permissoes, sistema, ativo
          FROM perfis WHERE cliente_id = v_modelo AND sistema;

    INSERT INTO quadro_colunas (cliente_id, quadro, chave, ordem, nome, cor, tom, entrada, ativa)
        SELECT v_novo, quadro, chave, ordem, nome, cor, tom, entrada, ativa
          FROM quadro_colunas WHERE cliente_id = v_modelo;
    INSERT INTO quadro_passagens (cliente_id, quadro, de, para)
        SELECT v_novo, quadro, de, para FROM quadro_passagens WHERE cliente_id = v_modelo;

    INSERT INTO tramite_tipos (cliente_id, slug, nome, descricao, ativo)
        SELECT v_novo, slug, nome, descricao, ativo FROM tramite_tipos WHERE cliente_id = v_modelo;

    INSERT INTO mercurio_rooms (cliente_id, kind, name, description)
        SELECT v_novo, kind, name, description FROM mercurio_rooms
         WHERE cliente_id = v_modelo AND kind = 'global' AND NOT archived;

    -- Usuários técnicos (autores dos chamados do monitoramento e da
    -- importação): sem senha, sem SSO.
    INSERT INTO users (cliente_id, keycloak_subject, username, email, display_name, active, roles, groups)
        SELECT v_novo, keycloak_subject, username, email, display_name, active, roles, groups
          FROM users WHERE cliente_id = v_modelo AND username LIKE 'sistema.%';

    -- SLAs gerais (sem unidade) e a oferta que recebe os alertas do
    -- monitoramento, com o SLA dela remapeado pelo nome.
    INSERT INTO atendimento_slas (cliente_id, nome, descricao, tempo_resposta_minutos, tempo_solucao_minutos,
                                  pausar_em_espera, calendario_tipo, ativa)
        SELECT v_novo, nome, descricao, tempo_resposta_minutos, tempo_solucao_minutos, pausar_em_espera, calendario_tipo, ativa
          FROM atendimento_slas WHERE cliente_id = v_modelo AND unidade_id IS NULL;

    INSERT INTO atendimento_ofertas (cliente_id, nome, descricao, ativa, tipo, campos, icone, ordem, sla_id)
        SELECT v_novo, o.nome, o.descricao, o.ativa, o.tipo, o.campos, o.icone, o.ordem,
               (SELECT n.id FROM atendimento_slas n JOIN atendimento_slas s ON s.nome = n.nome
                 WHERE s.id = o.sla_id AND n.cliente_id = v_novo LIMIT 1)
          FROM atendimento_eventos_config c JOIN atendimento_ofertas o ON o.id = c.oferta_id
         WHERE c.cliente_id = v_modelo
        RETURNING id INTO v_oferta;
    INSERT INTO atendimento_eventos_config (cliente_id, unico, oferta_id, updated_at)
        SELECT v_novo, unico, v_oferta, now() FROM atendimento_eventos_config WHERE cliente_id = v_modelo;

    RETURN v_novo;
END $$;

--
-- Name: tabelas_da_plataforma(); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.tabelas_da_plataforma() RETURNS text[]
    LANGUAGE sql IMMUTABLE
    AS $$
    SELECT ARRAY[
        -- Infraestrutura da plataforma, comum a todos os clientes.
        'goose_db_version', 'system_modules', 'processed_events', 'idempotency_keys',
        'keycloak_settings', 'audit_worm_exports', 'egress_targets', 'egress_deliveries',
        -- Sem uso no código (herdadas da base), sem dado de cliente.
        'rate_limit_buckets', 'feature_flags', 'jobs', 'integrations',
        -- Com cliente tratado na própria tabela (migrações 79, 80 e 82).
        'outbox_events', 'audit_logs', 'numeracao'
    ]
$$;

--
-- Name: uuid_v7(); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.uuid_v7() RETURNS uuid
    LANGUAGE sql
    AS $$
    SELECT encode(
        set_bit(set_bit(
            overlay(uuid_send(gen_random_uuid())
                    PLACING substring(int8send((extract(epoch FROM clock_timestamp()) * 1000)::bigint) FROM 3)
                    FROM 1 FOR 6),
            52, 1), 53, 1),
        'hex')::uuid
$$;

--
-- Name: ve_cliente(uuid); Type: FUNCTION; Schema: controle; Owner: -
--

CREATE FUNCTION controle.ve_cliente(c uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT controle.modo_sistema() OR c = controle.cliente_atual()
$$;

--
-- Name: audit_logs_chain(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.audit_logs_chain() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    v_pos  BIGINT;
    v_hash TEXT;
BEGIN
    NEW.cliente_id := COALESCE(NEW.cliente_id, controle.cliente_atual(),
                               '00000000-0000-0000-0000-000000000000'::uuid);
    -- Trava só a corrente deste cliente: clientes diferentes gravam juntos.
    PERFORM pg_advisory_xact_lock(7300101, hashtext(NEW.cliente_id::text));
    SELECT chain_pos, hash INTO v_pos, v_hash
      FROM audit_logs WHERE cliente_id = NEW.cliente_id
     ORDER BY chain_pos DESC LIMIT 1;

    NEW.chain_pos      := COALESCE(v_pos, 0) + 1;
    NEW.prev_hash      := COALESCE(v_hash, repeat('0', 64));
    -- Carimbo de tempo do SERVIDOR de banco, nunca o do cliente.
    NEW.created_at     := clock_timestamp();
    NEW.actor_roles    := COALESCE(NEW.actor_roles, '{}');
    NEW.entity_context := COALESCE(NEW.entity_context, '{}'::jsonb);
    NEW.metadata       := COALESCE(NEW.metadata, '{}'::jsonb);
    NEW.hash           := audit_row_digest(NEW);
    RETURN NEW;
END;
$$;

--
-- Name: audit_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.audit_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    actor_id uuid,
    action text NOT NULL,
    resource_type text,
    resource_id text,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    correlation_id uuid,
    ip_address inet,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    actor_subject text,
    actor_roles text[] DEFAULT '{}'::text[] NOT NULL,
    user_agent text,
    entity_context jsonb DEFAULT '{}'::jsonb NOT NULL,
    diff_before jsonb,
    diff_after jsonb,
    chain_pos bigint NOT NULL,
    prev_hash text NOT NULL,
    hash text NOT NULL,
    cliente_id uuid NOT NULL
);

--
-- Name: audit_row_digest(public.audit_logs); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.audit_row_digest(p public.audit_logs) RETURNS text
    LANGUAGE sql STABLE
    AS $$
    SELECT encode(digest(jsonb_build_array(
        p.chain_pos,
        p.id,
        p.actor_id,
        p.actor_subject,
        to_jsonb(p.actor_roles),
        host(p.ip_address),
        p.user_agent,
        p.entity_context,
        p.action,
        p.resource_type,
        p.resource_id,
        p.diff_before,
        p.diff_after,
        p.metadata,
        p.correlation_id,
        to_char(p.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
        p.prev_hash
    )::text, 'sha256'), 'hex')
$$;

--
-- Name: audit_verify_chain(uuid, bigint, bigint); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.audit_verify_chain(p_cliente uuid, p_from bigint DEFAULT 1, p_limit bigint DEFAULT NULL::bigint) RETURNS TABLE(checked bigint, valid boolean, first_invalid_pos bigint, reason text)
    LANGUAGE plpgsql STABLE
    AS $$
DECLARE
    r       audit_logs;
    v_prev  TEXT;
    v_count BIGINT := 0;
BEGIN
    IF p_from <= 1 THEN
        v_prev := repeat('0', 64);
    ELSE
        SELECT hash INTO v_prev FROM audit_logs WHERE cliente_id = p_cliente AND chain_pos = p_from - 1;
        IF v_prev IS NULL THEN
            RETURN QUERY SELECT 0::BIGINT, false, p_from - 1, 'elo anterior ausente'::TEXT;
            RETURN;
        END IF;
    END IF;

    FOR r IN
        SELECT * FROM audit_logs WHERE cliente_id = p_cliente AND chain_pos >= GREATEST(p_from, 1)
        ORDER BY chain_pos
        LIMIT p_limit
    LOOP
        v_count := v_count + 1;
        IF r.chain_pos <> GREATEST(p_from, 1) + v_count - 1 THEN
            RETURN QUERY SELECT v_count, false, r.chain_pos, 'lacuna na sequência da cadeia'::TEXT;
            RETURN;
        END IF;
        IF r.prev_hash <> v_prev THEN
            RETURN QUERY SELECT v_count, false, r.chain_pos, 'prev_hash não corresponde ao hash anterior'::TEXT;
            RETURN;
        END IF;
        IF r.hash <> audit_row_digest(r) THEN
            RETURN QUERY SELECT v_count, false, r.chain_pos, 'conteúdo alterado (hash divergente)'::TEXT;
            RETURN;
        END IF;
        v_prev := r.hash;
    END LOOP;

    RETURN QUERY SELECT v_count, true, NULL::BIGINT, NULL::TEXT;
END;
$$;

--
-- Name: log_anonymous_consent_audit(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.log_anonymous_consent_audit() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, metadata, ip_address, user_agent)
    VALUES (NULL, 'lgpd_consent_given_anon', 'anonymous_consents', NEW.device_hash,
            jsonb_build_object('term_version', NEW.term_version),
            NEW.ip_address, NEW.user_agent);
    RETURN NEW;
END;
$$;

--
-- Name: log_data_subject_request_audit(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.log_data_subject_request_audit() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, metadata, ip_address)
    VALUES (NEW.user_id, 'lgpd.data_subject_request.' || NEW.kind, 'data_subject_request', NEW.id::text,
            jsonb_build_object('kind', NEW.kind, 'status', NEW.status),
            NEW.requested_ip);
    RETURN NEW;
END;
$$;

--
-- Name: log_lgpd_consent_audit(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.log_lgpd_consent_audit() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    INSERT INTO audit_logs (actor_id, action, resource_type, resource_id, metadata, ip_address, user_agent)
    VALUES (NEW.user_id, 'lgpd_consent_given', 'user_consents', NEW.id::text,
            jsonb_build_object('term_version', NEW.term_version),
            NEW.ip_address, NEW.user_agent);
    RETURN NEW;
END;
$$;

--
-- Name: notify_system_modules_changed(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.notify_system_modules_changed() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM pg_notify('nova_modules_channel', COALESCE(NEW.key, OLD.key));
    RETURN NULL;
END;
$$;

--
-- Name: nova_nome_sem_repeticao(text); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.nova_nome_sem_repeticao(s text) RETURNS text
    LANGUAGE plpgsql IMMUTABLE
    AS $$
DECLARE
    w text[];
    n int;
    k int;
    i int;
    ok boolean;
    j int;
BEGIN
    IF s IS NULL OR btrim(s) = '' THEN
        RETURN '';
    END IF;
    w := regexp_split_to_array(btrim(regexp_replace(s, '\s+', ' ', 'g')), ' ');
    n := cardinality(w);
    IF n < 2 THEN
        RETURN w[1];
    END IF;
    k := n / 2;
    WHILE k >= 1 LOOP
        i := 1;
        WHILE i + 2 * k - 1 <= n LOOP
            ok := true;
            j := 0;
            WHILE j < k LOOP
                IF lower(w[i + j]) IS DISTINCT FROM lower(w[i + k + j]) THEN
                    ok := false;
                    EXIT;
                END IF;
                j := j + 1;
            END LOOP;
            IF ok THEN
                RETURN array_to_string(w[1:i + k - 1] || w[i + 2 * k:n], ' ');
            END IF;
            i := i + 1;
        END LOOP;
        k := k - 1;
    END LOOP;
    RETURN array_to_string(w, ' ');
END $$;

--
-- Name: nova_scope_active(uuid, uuid, uuid); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.nova_scope_active(e uuid, u uuid, d uuid) RETURNS boolean
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$
    SELECT (e IS NULL OR EXISTS (SELECT 1 FROM entidades WHERE id = e AND ativo))
       AND (u IS NULL OR EXISTS (SELECT 1 FROM unidades WHERE id = u AND ativo))
       AND (d IS NULL OR EXISTS (SELECT 1 FROM departamentos WHERE id = d AND ativo))
$$;

--
-- Name: nova_search_tsquery(regconfig, text); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.nova_search_tsquery(cfg regconfig, q text) RETURNS tsquery
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$
    SELECT websearch_to_tsquery(cfg, nova_unaccent(q)) || COALESCE((
        SELECT to_tsquery(cfg, string_agg(quote_literal(t) || ':*', ' & '))
          FROM regexp_split_to_table(lower(nova_unaccent(q)), '[^[:alnum:]]+') AS t
         WHERE length(t) >= 2
           AND q !~ '["-]'
           AND q !~* '\mor\M'
    ), ''::tsquery)
$$;

--
-- Name: nova_unaccent(text); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.nova_unaccent(txt text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$
    SELECT public.unaccent('public.unaccent'::regdictionary, txt)
$$;

--
-- Name: nova_unidades_acima(uuid); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.nova_unidades_acima(u uuid) RETURNS uuid[]
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$
    SELECT CASE WHEN u IS NULL THEN '{}'::UUID[] ELSE (
        WITH RECURSIVE acima(id, parent_id, nivel) AS (
            SELECT id, parent_id, 0 FROM unidades WHERE id = u
            UNION ALL
            SELECT x.id, x.parent_id, a.nivel + 1 FROM unidades x JOIN acima a ON x.id = a.parent_id WHERE a.nivel < 64
        )
        SELECT COALESCE(array_agg(id), '{}'::UUID[]) FROM acima)
    END
$$;

--
-- Name: nova_unidades_cobertas(uuid, uuid, uuid); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.nova_unidades_cobertas(e uuid, u uuid, d uuid) RETURNS uuid[]
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$
    SELECT CASE
        WHEN d IS NOT NULL THEN '{}'::UUID[]
        WHEN u IS NOT NULL THEN (
            WITH RECURSIVE arvore(id) AS (
                SELECT u
                UNION
                SELECT x.id FROM unidades x JOIN arvore a ON x.parent_id = a.id
            )
            SELECT array_agg(id) FROM arvore)
        WHEN e IS NOT NULL THEN COALESCE((SELECT array_agg(id) FROM unidades WHERE entidade_id = e), '{}'::UUID[])
        ELSE '{}'::UUID[]
    END
$$;

--
-- Name: nova_valid_permissions(text[]); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.nova_valid_permissions(perms text[]) RETURNS boolean
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $_$
    SELECT COALESCE(bool_and(p ~ '^(\*|[a-z_]+:(\*|[a-z_]+))$'), true) FROM unnest(perms) AS p
$_$;

--
-- Name: prevent_audit_logs_mutation(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.prevent_audit_logs_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only: % is not allowed (attempted on id=%)',
        TG_OP,
        COALESCE(OLD.id, NEW.id);
END;
$$;

--
-- Name: prevent_audit_logs_truncate(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.prevent_audit_logs_truncate() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only: TRUNCATE is not allowed';
END;
$$;

--
-- Name: prevent_audit_worm_mutation(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.prevent_audit_worm_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'audit_worm_exports is append-only: % não é permitido', TG_OP;
END;
$$;

--
-- Name: prevent_tramite_movimentos_mutation(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.prevent_tramite_movimentos_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    -- A exclusão em cascata do processo (ON DELETE CASCADE) é a única
    -- remoção admitida; o Nova nunca apaga processo pela API.
    IF TG_OP = 'DELETE' AND NOT EXISTS (SELECT 1 FROM tramite_processos WHERE id = OLD.processo_id) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'tramite_movimentos é append-only: % não é permitido', TG_OP;
END;
$$;

--
-- Name: proximo_numero(text, integer, uuid); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.proximo_numero(p_serie text, p_exercicio integer DEFAULT 0, p_entidade uuid DEFAULT NULL::uuid) RETURNS bigint
    LANGUAGE sql
    AS $$
    INSERT INTO numeracao AS n (cliente_id, entidade_id, serie, exercicio, ultimo)
    VALUES (COALESCE(controle.cliente_atual(), controle.cliente_unico(), '00000000-0000-0000-0000-000000000000'),
            COALESCE(p_entidade, '00000000-0000-0000-0000-000000000000'), p_serie, p_exercicio, 1)
    ON CONFLICT (cliente_id, entidade_id, serie, exercicio) DO UPDATE SET ultimo = n.ultimo + 1
    RETURNING ultimo
$$;

--
-- Name: set_updated_at(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.set_updated_at() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$;

--
-- Name: set_updated_at_se_omitido(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.set_updated_at_se_omitido() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.updated_at IS NOT DISTINCT FROM OLD.updated_at THEN
        NEW.updated_at = now();
    END IF;
    RETURN NEW;
END;
$$;

--
-- Name: clientes; Type: TABLE; Schema: controle; Owner: -
--

CREATE TABLE controle.clientes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    nome text NOT NULL,
    cnpj text,
    esfera text DEFAULT 'municipal'::text NOT NULL,
    codigo_ibge text,
    uf text,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    emissor_sso text,
    CONSTRAINT clientes_cnpj_check CHECK (((cnpj IS NULL) OR (cnpj ~ '^[0-9]{14}$'::text))),
    CONSTRAINT clientes_codigo_ibge_check CHECK (((codigo_ibge IS NULL) OR (codigo_ibge ~ '^[0-9]{7}$'::text))),
    CONSTRAINT clientes_emissor_sso_check CHECK (((emissor_sso IS NULL) OR (emissor_sso ~ '^https?://[^\s]+$'::text))),
    CONSTRAINT clientes_esfera_check CHECK ((esfera = ANY (ARRAY['municipal'::text, 'estadual'::text, 'federal'::text]))),
    CONSTRAINT clientes_nome_check CHECK ((btrim(nome) <> ''::text)),
    CONSTRAINT clientes_uf_check CHECK (((uf IS NULL) OR (uf ~ '^[A-Z]{2}$'::text)))
);

--
-- Name: dominios; Type: TABLE; Schema: controle; Owner: -
--

CREATE TABLE controle.dominios (
    host text NOT NULL,
    cliente_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT dominios_host_check CHECK (((host = lower(host)) AND (host !~ '[:/\s]'::text)))
);

--
-- Name: roteamento; Type: TABLE; Schema: controle; Owner: -
--

CREATE TABLE controle.roteamento (
    cliente_id uuid NOT NULL,
    banco text DEFAULT 'principal'::text NOT NULL,
    somente_leitura boolean DEFAULT false NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT roteamento_banco_check CHECK ((btrim(banco) <> ''::text))
);

--
-- Name: ad_group_mappings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ad_group_mappings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    ad_group text NOT NULL,
    perfil_id uuid NOT NULL,
    entidade_id uuid,
    unidade_id uuid,
    departamento_id uuid,
    descricao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: anonymous_consents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.anonymous_consents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    device_hash text NOT NULL,
    term_version text NOT NULL,
    ip_address inet,
    user_agent text,
    accepted_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: atendimento_apontamentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_apontamentos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    solicitacao_id uuid NOT NULL,
    usuario_id uuid NOT NULL,
    usuario_nome character varying(200) NOT NULL,
    data_apontamento date DEFAULT CURRENT_DATE NOT NULL,
    horas numeric(6,2) NOT NULL,
    descricao text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_apontamentos_horas_check CHECK (((horas > (0)::numeric) AND (horas <= (24)::numeric)))
);

--
-- Name: atendimento_aprovacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_aprovacoes (
    id uuid NOT NULL,
    solicitacao_id uuid NOT NULL,
    etapa smallint NOT NULL,
    etapa_nome text NOT NULL,
    aprovador_id uuid,
    decisao text NOT NULL,
    motivo text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_aprovacoes_check CHECK (((decisao = 'aprovada'::text) OR (length(btrim(motivo)) > 0))),
    CONSTRAINT atendimento_aprovacoes_decisao_check CHECK ((decisao = ANY (ARRAY['aprovada'::text, 'recusada'::text])))
);

--
-- Name: atendimento_atribuicoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_atribuicoes (
    id bigint NOT NULL,
    solicitacao_id uuid NOT NULL,
    responsavel_id uuid,
    equipe_id uuid,
    equipe_nome text DEFAULT ''::text NOT NULL,
    inicio timestamp with time zone NOT NULL,
    fim timestamp with time zone,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_atribuicoes_check CHECK (((fim IS NULL) OR (fim >= inicio)))
);

--
-- Name: atendimento_atribuicoes_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.atendimento_atribuicoes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

--
-- Name: atendimento_atribuicoes_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.atendimento_atribuicoes_id_seq OWNED BY public.atendimento_atribuicoes.id;

--
-- Name: atendimento_avaliacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_avaliacoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    solicitacao_id uuid NOT NULL,
    autor_id uuid NOT NULL,
    nota smallint NOT NULL,
    comentario text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    facilidade smallint,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_avaliacoes_facilidade_check CHECK (((facilidade >= 1) AND (facilidade <= 5))),
    CONSTRAINT atendimento_avaliacoes_nota_check CHECK (((nota >= 1) AND (nota <= 5)))
);

--
-- Name: atendimento_categorias; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_categorias (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    icone text DEFAULT ''::text NOT NULL,
    ordem integer DEFAULT 0 NOT NULL,
    ativa boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    sla_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_categorias_descricao_check CHECK ((char_length(descricao) <= 300)),
    CONSTRAINT atendimento_categorias_icone_check CHECK ((icone ~ '^[a-z0-9-]{0,40}$'::text)),
    CONSTRAINT atendimento_categorias_nome_check CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 80))),
    CONSTRAINT atendimento_categorias_ordem_check CHECK (((ordem >= 0) AND (ordem <= 999)))
);

--
-- Name: atendimento_comentarios; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_comentarios (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    solicitacao_id uuid NOT NULL,
    autor_id uuid,
    texto text NOT NULL,
    interno boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_comentarios_texto_chk CHECK (((char_length(btrim(texto)) >= 1) AND (char_length(btrim(texto)) <= 4000)))
);

--
-- Name: atendimento_deflexoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_deflexoes (
    usuario_id uuid NOT NULL,
    artigo_id text NOT NULL,
    dia date NOT NULL,
    unidade_id uuid,
    resolveu boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_deflexoes_artigo_chk CHECK (((char_length(artigo_id) >= 1) AND (char_length(artigo_id) <= 80)))
);

--
-- Name: atendimento_equipe_membros; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_equipe_membros (
    equipe_id uuid NOT NULL,
    user_id uuid NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: atendimento_equipes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_equipes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    unidade_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    ola_horas integer,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_equipes_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160))),
    CONSTRAINT atendimento_equipes_ola_horas_check CHECK (((ola_horas >= 1) AND (ola_horas <= 8760)))
);

--
-- Name: atendimento_eventos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_eventos (
    fingerprint text NOT NULL,
    solicitacao_id uuid NOT NULL,
    alerta text NOT NULL,
    ultimo_disparo timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_eventos_fingerprint_check CHECK (((length(fingerprint) >= 1) AND (length(fingerprint) <= 128)))
);

--
-- Name: atendimento_eventos_config; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_eventos_config (
    unico boolean DEFAULT true NOT NULL,
    oferta_id uuid,
    updated_at timestamp with time zone NOT NULL,
    updated_by uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_eventos_config_unico_check CHECK (unico)
);

--
-- Name: atendimento_evidencias; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_evidencias (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    visita_id uuid NOT NULL,
    tipo text NOT NULL,
    object_key text NOT NULL,
    content_type text NOT NULL,
    tamanho bigint NOT NULL,
    autor_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_evidencias_tipo_chk CHECK ((tipo = ANY (ARRAY['foto'::text, 'assinatura'::text])))
);

--
-- Name: atendimento_feriados; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_feriados (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    unidade_id uuid,
    data date NOT NULL,
    nome text NOT NULL,
    tipo text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_feriados_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160))),
    CONSTRAINT atendimento_feriados_tipo_chk CHECK ((tipo = ANY (ARRAY['nacional'::text, 'estadual'::text, 'municipal'::text, 'ponto_facultativo'::text])))
);

--
-- Name: atendimento_ia_sugestoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_ia_sugestoes (
    id uuid NOT NULL,
    solicitacao_id uuid NOT NULL,
    tipo text NOT NULL,
    conexao text NOT NULL,
    conteudo jsonb NOT NULL,
    pedida_por uuid,
    decisao text,
    decidida_por uuid,
    decidida_em timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_ia_sugestoes_check CHECK (((decisao IS NULL) = (decidida_em IS NULL))),
    CONSTRAINT atendimento_ia_sugestoes_decisao_check CHECK ((decisao = ANY (ARRAY['aceita'::text, 'recusada'::text]))),
    CONSTRAINT atendimento_ia_sugestoes_tipo_check CHECK ((tipo = ANY (ARRAY['classificacao'::text, 'resumo'::text, 'resolucao'::text])))
);

--
-- Name: atendimento_importacao; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_importacao (
    origem text NOT NULL,
    tipo text NOT NULL,
    id_origem text NOT NULL,
    destino uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    criado boolean DEFAULT true NOT NULL,
    versao text,
    sincronizado_em timestamp with time zone,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_importacao_id_origem_check CHECK (((length(id_origem) >= 1) AND (length(id_origem) <= 80))),
    CONSTRAINT atendimento_importacao_origem_check CHECK ((origem = 'glpi'::text)),
    CONSTRAINT atendimento_importacao_tipo_check CHECK ((tipo = ANY (ARRAY['oferta'::text, 'solicitacao'::text, 'categoria'::text, 'equipe'::text, 'politica'::text, 'feriado'::text, 'acompanhamento'::text])))
);

--
-- Name: atendimento_indicadores_dia; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_indicadores_dia (
    dia date NOT NULL,
    unidade_id uuid,
    mttr_horas double precision,
    mtbf_horas double precision,
    sla_percentual double precision,
    fcr_percentual double precision,
    csat_media double precision,
    soma_mttr_min integer DEFAULT 0 NOT NULL,
    mttr_n integer DEFAULT 0 NOT NULL,
    sla_cumprido integer DEFAULT 0 NOT NULL,
    sla_n integer DEFAULT 0 NOT NULL,
    fcr_n integer DEFAULT 0 NOT NULL,
    concluidas integer DEFAULT 0 NOT NULL,
    incidentes integer DEFAULT 0 NOT NULL,
    csat_soma integer DEFAULT 0 NOT NULL,
    csat_n integer DEFAULT 0 NOT NULL,
    truncado boolean DEFAULT false NOT NULL,
    atualizado_em timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: atendimento_oferta_etapas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_oferta_etapas (
    oferta_id uuid NOT NULL,
    ordem smallint NOT NULL,
    nome text NOT NULL,
    aprovadores uuid[] NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_oferta_etapas_aprovadores_check CHECK (((cardinality(aprovadores) >= 1) AND (cardinality(aprovadores) <= 20))),
    CONSTRAINT atendimento_oferta_etapas_nome_check CHECK (((length(btrim(nome)) >= 1) AND (length(btrim(nome)) <= 80))),
    CONSTRAINT atendimento_oferta_etapas_ordem_check CHECK (((ordem >= 0) AND (ordem <= 4)))
);

--
-- Name: atendimento_oferta_tarefas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_oferta_tarefas (
    oferta_id uuid NOT NULL,
    ordem smallint NOT NULL,
    titulo text NOT NULL,
    equipe_id uuid NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_oferta_tarefas_ordem_check CHECK (((ordem >= 0) AND (ordem <= 19))),
    CONSTRAINT atendimento_oferta_tarefas_titulo_check CHECK (((length(btrim(titulo)) >= 1) AND (length(btrim(titulo)) <= 120)))
);

--
-- Name: atendimento_ofertas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_ofertas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    produto_id uuid,
    unidade_id uuid,
    ativa boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    tipo text DEFAULT 'requisicao'::text NOT NULL,
    campos jsonb DEFAULT '[]'::jsonb NOT NULL,
    categoria_id uuid,
    icone text DEFAULT ''::text NOT NULL,
    ordem integer DEFAULT 0 NOT NULL,
    sla_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_ofertas_icone_check CHECK ((icone ~ '^[a-z0-9-]{0,40}$'::text)),
    CONSTRAINT atendimento_ofertas_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160))),
    CONSTRAINT atendimento_ofertas_ordem_check CHECK (((ordem >= 0) AND (ordem <= 999))),
    CONSTRAINT atendimento_ofertas_tipo_chk CHECK ((tipo = ANY (ARRAY['incidente'::text, 'requisicao'::text])))
);

--
-- Name: atendimento_passagens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_passagens (
    id bigint NOT NULL,
    solicitacao_id uuid NOT NULL,
    de text,
    para text NOT NULL,
    autor_id uuid,
    em timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: atendimento_passagens_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_passagens ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.atendimento_passagens_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

--
-- Name: atendimento_politicas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_politicas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    unidade_id uuid,
    fuso text DEFAULT 'America/Sao_Paulo'::text NOT NULL,
    turnos jsonb DEFAULT '[]'::jsonb NOT NULL,
    matriz jsonb DEFAULT '[]'::jsonb NOT NULL,
    metas jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: atendimento_recorrencia_aberturas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_recorrencia_aberturas (
    recorrencia_id uuid NOT NULL,
    ano integer NOT NULL,
    mes integer NOT NULL,
    solicitacao_id uuid,
    tentado_em timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: atendimento_recorrencias; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_recorrencias (
    id uuid NOT NULL,
    unidade_id uuid,
    oferta_id uuid NOT NULL,
    titulo text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    dia smallint NOT NULL,
    criado_por uuid NOT NULL,
    ativa boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_recorrencias_descricao_chk CHECK ((char_length(descricao) <= 4000)),
    CONSTRAINT atendimento_recorrencias_dia_chk CHECK (((dia >= 1) AND (dia <= 28))),
    CONSTRAINT atendimento_recorrencias_titulo_chk CHECK (((char_length(btrim(titulo)) >= 1) AND (char_length(btrim(titulo)) <= 160)))
);

--
-- Name: atendimento_regras; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_regras (
    id uuid NOT NULL,
    unidade_id uuid,
    ordem integer DEFAULT 0 NOT NULL,
    nome text NOT NULL,
    oferta_id uuid,
    palavra text DEFAULT ''::text NOT NULL,
    unidade_solicitante_id uuid,
    prioridade text DEFAULT ''::text NOT NULL,
    equipe_id uuid,
    ativa boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_regras_acao_chk CHECK (((prioridade <> ''::text) OR (equipe_id IS NOT NULL))),
    CONSTRAINT atendimento_regras_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160))),
    CONSTRAINT atendimento_regras_ordem_chk CHECK (((ordem >= 0) AND (ordem <= 999))),
    CONSTRAINT atendimento_regras_palavra_chk CHECK ((char_length(palavra) <= 80)),
    CONSTRAINT atendimento_regras_prioridade_chk CHECK ((prioridade = ANY (ARRAY[''::text, 'critica'::text, 'alta'::text, 'media'::text, 'baixa'::text])))
);

--
-- Name: atendimento_respostas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_respostas (
    oferta_id uuid NOT NULL,
    publico text DEFAULT ''::text NOT NULL,
    interna text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_respostas_texto_chk CHECK (((char_length(publico) <= 4000) AND (char_length(interna) <= 4000)))
);

--
-- Name: atendimento_slas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_slas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    tempo_resposta_minutos integer NOT NULL,
    tempo_solucao_minutos integer NOT NULL,
    pausar_em_espera boolean DEFAULT true NOT NULL,
    calendario_tipo text DEFAULT 'expediente'::text NOT NULL,
    unidade_id uuid,
    ativa boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_slas_calendario_tipo_check CHECK ((calendario_tipo = ANY (ARRAY['expediente'::text, 'corrido_24x7'::text]))),
    CONSTRAINT atendimento_slas_nome_check CHECK (((length(btrim(nome)) >= 1) AND (length(btrim(nome)) <= 120))),
    CONSTRAINT atendimento_slas_tempo_resposta_minutos_check CHECK ((tempo_resposta_minutos > 0)),
    CONSTRAINT atendimento_slas_tempo_solucao_minutos_check CHECK ((tempo_solucao_minutos > 0))
);

--
-- Name: atendimento_solicitacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_solicitacoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    numero bigint DEFAULT public.proximo_numero('atendimento.solicitacao'::text) NOT NULL,
    tipo text NOT NULL,
    estado text NOT NULL,
    titulo text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    oferta_id uuid NOT NULL,
    produto_id uuid,
    unidade_id uuid,
    solicitante_id uuid NOT NULL,
    responsavel_id uuid,
    resolvida_em timestamp with time zone,
    encerrada_em timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    impacto smallint DEFAULT 2 NOT NULL,
    urgencia smallint DEFAULT 2 NOT NULL,
    prioridade text,
    meta_resposta_min integer,
    meta_solucao_min integer,
    respostas jsonb DEFAULT '{}'::jsonb NOT NULL,
    cofre_segredo_id uuid,
    etapa_atual smallint,
    contrato_apoio_id uuid,
    contrato_apoio text DEFAULT ''::text NOT NULL,
    contrato_prazo_horas integer,
    ativo_id uuid,
    ativo_nome text DEFAULT ''::text NOT NULL,
    incidente_pai_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_solicitacoes_ativo_chk CHECK (((ativo_id IS NOT NULL) OR (ativo_nome = ''::text))),
    CONSTRAINT atendimento_solicitacoes_ativo_nome_check CHECK ((length(ativo_nome) <= 260)),
    CONSTRAINT atendimento_solicitacoes_contrato_apoio_check CHECK ((length(contrato_apoio) <= 400)),
    CONSTRAINT atendimento_solicitacoes_contrato_chk CHECK (((contrato_apoio_id IS NOT NULL) OR ((contrato_apoio = ''::text) AND (contrato_prazo_horas IS NULL)))),
    CONSTRAINT atendimento_solicitacoes_contrato_prazo_horas_check CHECK (((contrato_prazo_horas >= 1) AND (contrato_prazo_horas <= 8760))),
    CONSTRAINT atendimento_solicitacoes_descricao_chk CHECK ((char_length(descricao) <= 4000)),
    CONSTRAINT atendimento_solicitacoes_etapa_atual_check CHECK ((etapa_atual >= 0)),
    CONSTRAINT atendimento_solicitacoes_etapa_chk CHECK (((estado = 'aguardando_aprovacao'::text) = (etapa_atual IS NOT NULL))),
    CONSTRAINT atendimento_solicitacoes_impacto_chk CHECK (((impacto >= 1) AND (impacto <= 3))),
    CONSTRAINT atendimento_solicitacoes_metas_chk CHECK ((((prioridade IS NULL) AND (meta_resposta_min IS NULL) AND (meta_solucao_min IS NULL)) OR ((prioridade IS NOT NULL) AND (meta_resposta_min > 0) AND (meta_solucao_min > 0)))),
    CONSTRAINT atendimento_solicitacoes_prioridade_chk CHECK ((prioridade = ANY (ARRAY['critica'::text, 'alta'::text, 'media'::text, 'baixa'::text]))),
    CONSTRAINT atendimento_solicitacoes_tipo_estado_chk CHECK ((((tipo = 'incidente'::text) AND (estado = ANY (ARRAY['aberto'::text, 'em_atendimento'::text, 'aguardando_servidor'::text, 'aguardando_terceiro'::text, 'resolvido'::text, 'encerrado'::text, 'cancelado'::text]))) OR ((tipo = 'requisicao'::text) AND (estado = ANY (ARRAY['aguardando_aprovacao'::text, 'aberto'::text, 'em_atendimento'::text, 'aguardando_servidor'::text, 'aguardando_terceiro'::text, 'atendido'::text, 'encerrado'::text, 'cancelado'::text]))))),
    CONSTRAINT atendimento_solicitacoes_titulo_chk CHECK (((char_length(btrim(titulo)) >= 1) AND (char_length(btrim(titulo)) <= 160))),
    CONSTRAINT atendimento_solicitacoes_urgencia_chk CHECK (((urgencia >= 1) AND (urgencia <= 3)))
);

--
-- Name: atendimento_tarefas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_tarefas (
    id uuid NOT NULL,
    solicitacao_id uuid NOT NULL,
    ordem smallint NOT NULL,
    titulo text NOT NULL,
    equipe_id uuid,
    equipe_nome text NOT NULL,
    estado text DEFAULT 'pendente'::text NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    feita_por uuid,
    feita_em timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_tarefas_check CHECK (((estado = 'pendente'::text) = (feita_em IS NULL))),
    CONSTRAINT atendimento_tarefas_check1 CHECK (((estado <> 'dispensada'::text) OR (length(btrim(observacao)) > 0))),
    CONSTRAINT atendimento_tarefas_estado_check CHECK ((estado = ANY (ARRAY['pendente'::text, 'concluida'::text, 'dispensada'::text]))),
    CONSTRAINT atendimento_tarefas_observacao_check CHECK ((length(observacao) <= 1000))
);

--
-- Name: atendimento_visitas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_visitas (
    id uuid NOT NULL,
    solicitacao_id uuid NOT NULL,
    tecnico_id uuid NOT NULL,
    estado text DEFAULT 'em_andamento'::text NOT NULL,
    local text DEFAULT ''::text NOT NULL,
    base_legal text NOT NULL,
    destino_lat double precision,
    destino_lng double precision,
    destino_raio_m integer,
    inicio_em timestamp with time zone NOT NULL,
    inicio_lat double precision,
    inicio_lng double precision,
    inicio_precisao_m double precision,
    distancia_m double precision,
    fora_da_area boolean DEFAULT false NOT NULL,
    fim_em timestamp with time zone,
    fim_lat double precision,
    fim_lng double precision,
    fim_precisao_m double precision,
    assinante_nome text DEFAULT ''::text NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    localizacao_expira_em timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_visitas_assinante_chk CHECK ((char_length(assinante_nome) <= 160)),
    CONSTRAINT atendimento_visitas_destino_chk CHECK ((((destino_lat IS NULL) AND (destino_lng IS NULL) AND (destino_raio_m IS NULL)) OR ((destino_lat >= ('-90'::integer)::double precision) AND (destino_lat <= (90)::double precision) AND ((destino_lng >= ('-180'::integer)::double precision) AND (destino_lng <= (180)::double precision)) AND ((destino_raio_m >= 10) AND (destino_raio_m <= 50000))))),
    CONSTRAINT atendimento_visitas_estado_chk CHECK ((estado = ANY (ARRAY['em_andamento'::text, 'concluida'::text, 'cancelada'::text]))),
    CONSTRAINT atendimento_visitas_fim_chk CHECK (((estado = 'em_andamento'::text) = (fim_em IS NULL))),
    CONSTRAINT atendimento_visitas_local_chk CHECK ((char_length(local) <= 300)),
    CONSTRAINT atendimento_visitas_obs_chk CHECK ((char_length(observacao) <= 4000))
);

--
-- Name: atendimento_whatsapp_mensagens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_whatsapp_mensagens (
    message_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_whatsapp_mensagens_message_id_check CHECK (((char_length(message_id) >= 1) AND (char_length(message_id) <= 200)))
);

--
-- Name: atendimento_whatsapp_roteiro; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_whatsapp_roteiro (
    usuario_id uuid NOT NULL,
    etapa text NOT NULL,
    oferta_id uuid,
    titulo text DEFAULT ''::text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    respostas jsonb DEFAULT '{}'::jsonb NOT NULL,
    campo_indice integer DEFAULT 0 NOT NULL,
    pagina integer DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_whatsapp_roteiro_campo_indice_check CHECK ((campo_indice >= 0)),
    CONSTRAINT atendimento_whatsapp_roteiro_descricao_check CHECK ((char_length(descricao) <= 4000)),
    CONSTRAINT atendimento_whatsapp_roteiro_etapa_check CHECK ((etapa = ANY (ARRAY['oferta'::text, 'titulo'::text, 'descricao'::text, 'campo'::text, 'feito'::text]))),
    CONSTRAINT atendimento_whatsapp_roteiro_pagina_check CHECK ((pagina >= 0)),
    CONSTRAINT atendimento_whatsapp_roteiro_titulo_check CHECK ((char_length(titulo) <= 160))
);

--
-- Name: atendimento_xla; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.atendimento_xla (
    id boolean DEFAULT true NOT NULL,
    csat_min numeric(2,1),
    facilidade_min numeric(2,1),
    reabertura_max numeric(4,1),
    idas_max numeric(3,1),
    espera_max_horas integer,
    updated_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT atendimento_xla_csat_min_check CHECK (((csat_min >= (1)::numeric) AND (csat_min <= (5)::numeric))),
    CONSTRAINT atendimento_xla_espera_max_horas_check CHECK (((espera_max_horas >= 1) AND (espera_max_horas <= 8760))),
    CONSTRAINT atendimento_xla_facilidade_min_check CHECK (((facilidade_min >= (1)::numeric) AND (facilidade_min <= (5)::numeric))),
    CONSTRAINT atendimento_xla_id_check CHECK (id),
    CONSTRAINT atendimento_xla_idas_max_check CHECK (((idas_max >= (0)::numeric) AND (idas_max <= (20)::numeric))),
    CONSTRAINT atendimento_xla_reabertura_max_check CHECK (((reabertura_max >= (0)::numeric) AND (reabertura_max <= (100)::numeric)))
);

--
-- Name: ativo_relacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ativo_relacoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    origem_id uuid NOT NULL,
    destino_id uuid NOT NULL,
    tipo text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT ativo_relacoes_distintos_chk CHECK ((origem_id <> destino_id)),
    CONSTRAINT ativo_relacoes_tipo_chk CHECK ((tipo = ANY (ARRAY['depende'::text, 'composto'::text, 'conectado'::text])))
);

--
-- Name: ativos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ativos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    tipo text NOT NULL,
    estado text NOT NULL,
    identificador text DEFAULT ''::text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    produto_id uuid,
    unidade_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    origem text DEFAULT 'manual'::text NOT NULL,
    inventario jsonb,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT ativos_descricao_chk CHECK ((char_length(descricao) <= 4000)),
    CONSTRAINT ativos_estado_chk CHECK (((estado = ANY (ARRAY['planejado'::text, 'em_uso'::text, 'manutencao'::text, 'desativado'::text])) OR (estado ~ '^c[0-9a-f]{8}$'::text))),
    CONSTRAINT ativos_identificador_chk CHECK ((char_length(identificador) <= 80)),
    CONSTRAINT ativos_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160))),
    CONSTRAINT ativos_origem_chk CHECK ((origem = ANY (ARRAY['manual'::text, 'agente'::text]))),
    CONSTRAINT ativos_tipo_chk CHECK ((tipo = ANY (ARRAY['hardware'::text, 'software'::text, 'servico'::text, 'rede'::text, 'outro'::text])))
);

--
-- Name: ativos_credenciais; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ativos_credenciais (
    id uuid NOT NULL,
    nome text NOT NULL,
    unidade_id uuid NOT NULL,
    token_hash bytea NOT NULL,
    created_at timestamp with time zone NOT NULL,
    revogada_em timestamp with time zone,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: audit_worm_exports; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.audit_worm_exports (
    day date NOT NULL,
    row_count integer NOT NULL,
    sha256 text NOT NULL,
    prev_sha256 text DEFAULT ''::text NOT NULL,
    object_key text NOT NULL,
    exported_at timestamp with time zone DEFAULT now() NOT NULL
);

--
-- Name: blog_post_publico; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.blog_post_publico (
    post_id uuid NOT NULL,
    entidade_id uuid,
    unidade_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT blog_post_publico_um_alvo CHECK ((num_nonnulls(entidade_id, unidade_id) = 1))
);

--
-- Name: blog_posts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.blog_posts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    slug text NOT NULL,
    title text NOT NULL,
    summary text DEFAULT ''::text NOT NULL,
    body text DEFAULT ''::text NOT NULL,
    cover_object_key text DEFAULT ''::text NOT NULL,
    kind text DEFAULT 'noticia'::text NOT NULL,
    status text DEFAULT 'draft'::text NOT NULL,
    pinned boolean DEFAULT false NOT NULL,
    author_id uuid,
    published_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    search tsvector GENERATED ALWAYS AS (((setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(title)), 'A'::"char") || setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(summary)), 'B'::"char")) || setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(body)), 'C'::"char"))) STORED,
    unidade_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT blog_posts_kind_check CHECK ((kind = ANY (ARRAY['noticia'::text, 'comunicado'::text]))),
    CONSTRAINT blog_posts_published_has_date CHECK (((status <> 'published'::text) OR (published_at IS NOT NULL))),
    CONSTRAINT blog_posts_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'published'::text, 'archived'::text])))
);

--
-- Name: branding_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.branding_settings (
    id text DEFAULT 'default'::text NOT NULL,
    app_name text DEFAULT 'Projeto-nova-v2'::text NOT NULL,
    app_description text DEFAULT 'Microkernel de plug-ins: identidade, auditoria e módulos que nascem desligados.'::text NOT NULL,
    org_name text DEFAULT 'Projeto-nova-v2'::text NOT NULL,
    logo_url text DEFAULT ''::text NOT NULL,
    favicon_url text DEFAULT ''::text NOT NULL,
    support_email text DEFAULT ''::text NOT NULL,
    support_phone text DEFAULT ''::text NOT NULL,
    support_hours text DEFAULT ''::text NOT NULL,
    tokens jsonb DEFAULT '{}'::jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT branding_settings_singleton CHECK ((id = 'default'::text))
);

--
-- Name: calendar_event_publico; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.calendar_event_publico (
    event_id uuid NOT NULL,
    entidade_id uuid,
    unidade_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT calendar_event_publico_um_alvo CHECK ((num_nonnulls(entidade_id, unidade_id) = 1))
);

--
-- Name: calendar_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.calendar_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    title text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    location text DEFAULT ''::text NOT NULL,
    room_id uuid,
    starts_at timestamp with time zone NOT NULL,
    ends_at timestamp with time zone NOT NULL,
    all_day boolean DEFAULT false NOT NULL,
    visibility text DEFAULT 'internal'::text NOT NULL,
    status text DEFAULT 'confirmed'::text NOT NULL,
    organizer_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT calendar_events_range_check CHECK ((ends_at > starts_at)),
    CONSTRAINT calendar_events_status_check CHECK ((status = ANY (ARRAY['confirmed'::text, 'cancelled'::text]))),
    CONSTRAINT calendar_events_visibility_check CHECK ((visibility = ANY (ARRAY['public'::text, 'internal'::text, 'private'::text])))
);

--
-- Name: calendar_rooms; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.calendar_rooms (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    location text DEFAULT ''::text NOT NULL,
    capacity integer DEFAULT 0 NOT NULL,
    resources text[] DEFAULT '{}'::text[] NOT NULL,
    active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    unidade_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT calendar_rooms_capacity_check CHECK ((capacity >= 0))
);

--
-- Name: canais_email; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.canais_email (
    id smallint DEFAULT 1 NOT NULL,
    ativo boolean DEFAULT false NOT NULL,
    host text DEFAULT ''::text NOT NULL,
    porta integer DEFAULT 587 NOT NULL,
    usuario text DEFAULT ''::text NOT NULL,
    senha_cifrada text DEFAULT ''::text NOT NULL,
    remetente text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT canais_email_host_check CHECK ((char_length(host) <= 255)),
    CONSTRAINT canais_email_id_check CHECK ((id = 1)),
    CONSTRAINT canais_email_porta_check CHECK (((porta >= 1) AND (porta <= 65535))),
    CONSTRAINT canais_email_remetente_check CHECK ((char_length(remetente) <= 255)),
    CONSTRAINT canais_email_usuario_check CHECK ((char_length(usuario) <= 255))
);

--
-- Name: canais_whatsapp; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.canais_whatsapp (
    id smallint DEFAULT 1 NOT NULL,
    ativo boolean DEFAULT false NOT NULL,
    provedor text DEFAULT 'meta'::text NOT NULL,
    meta_numero_id text DEFAULT ''::text NOT NULL,
    meta_token_cifrado text DEFAULT ''::text NOT NULL,
    meta_modelo text DEFAULT ''::text NOT NULL,
    meta_idioma text DEFAULT 'pt_BR'::text NOT NULL,
    evolution_url text DEFAULT ''::text NOT NULL,
    evolution_instancia text DEFAULT ''::text NOT NULL,
    evolution_chave_cifrada text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by text DEFAULT ''::text NOT NULL,
    receber boolean DEFAULT false NOT NULL,
    webhook_token_cifrado text DEFAULT ''::text NOT NULL,
    meta_app_secret_cifrado text DEFAULT ''::text NOT NULL,
    gove_url text DEFAULT ''::text NOT NULL,
    gove_client_id text DEFAULT ''::text NOT NULL,
    gove_segredo_cifrado text DEFAULT ''::text NOT NULL,
    gove_modelo text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT canais_whatsapp_evolution_instancia_check CHECK ((char_length(evolution_instancia) <= 100)),
    CONSTRAINT canais_whatsapp_evolution_url_check CHECK ((char_length(evolution_url) <= 500)),
    CONSTRAINT canais_whatsapp_id_check CHECK ((id = 1)),
    CONSTRAINT canais_whatsapp_meta_idioma_check CHECK ((char_length(meta_idioma) <= 10)),
    CONSTRAINT canais_whatsapp_meta_modelo_check CHECK ((char_length(meta_modelo) <= 512)),
    CONSTRAINT canais_whatsapp_meta_numero_id_check CHECK ((meta_numero_id ~ '^[0-9]{0,32}$'::text)),
    CONSTRAINT canais_whatsapp_provedor_check CHECK ((provedor = ANY (ARRAY['meta'::text, 'evolution'::text, 'gove'::text])))
);

--
-- Name: catalog_services; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.catalog_services (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    slug text NOT NULL,
    title text NOT NULL,
    summary text DEFAULT ''::text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    category text DEFAULT 'Geral'::text NOT NULL,
    audience text DEFAULT ''::text NOT NULL,
    requirements text[] DEFAULT '{}'::text[] NOT NULL,
    steps text[] DEFAULT '{}'::text[] NOT NULL,
    channels jsonb DEFAULT '[]'::jsonb NOT NULL,
    sla text DEFAULT ''::text NOT NULL,
    cost text DEFAULT 'Gratuito'::text NOT NULL,
    icon text DEFAULT 'file-text'::text NOT NULL,
    responsible_unidade_id uuid,
    status text DEFAULT 'draft'::text NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    published_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    search tsvector GENERATED ALWAYS AS (((setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(title)), 'A'::"char") || setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(((category || ' '::text) || summary))), 'B'::"char")) || setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(description)), 'C'::"char"))) STORED,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT catalog_services_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'published'::text, 'archived'::text])))
);

--
-- Name: cofre_administra; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.cofre_administra (
    painel_id uuid NOT NULL,
    maquina_id uuid NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT cofre_administra_check CHECK ((painel_id <> maquina_id))
);

--
-- Name: cofre_pasta_membros; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.cofre_pasta_membros (
    pasta_id uuid NOT NULL,
    usuario_id uuid NOT NULL,
    pode_revelar boolean DEFAULT false NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: cofre_pastas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.cofre_pastas (
    id uuid NOT NULL,
    nome text NOT NULL,
    unidade_id uuid,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT cofre_pastas_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160)))
);

--
-- Name: cofre_retiradas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.cofre_retiradas (
    id uuid NOT NULL,
    segredo_id uuid NOT NULL,
    usuario_id uuid NOT NULL,
    nome text DEFAULT ''::text NOT NULL,
    ate timestamp with time zone NOT NULL,
    devolvida_em timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: cofre_segredos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.cofre_segredos (
    id uuid NOT NULL,
    nome text NOT NULL,
    usuario text DEFAULT ''::text NOT NULL,
    unidade_id uuid,
    versao integer DEFAULT 1 NOT NULL,
    dek_embrulhada text NOT NULL,
    segredo_cifrado text NOT NULL,
    created_by uuid,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    tipo text DEFAULT 'outro'::text NOT NULL,
    endereco text DEFAULT ''::text NOT NULL,
    rotaciona boolean DEFAULT false NOT NULL,
    rotacao_pendente boolean DEFAULT false NOT NULL,
    proxima_rotacao timestamp with time zone,
    pasta_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT cofre_segredos_tipo_chk CHECK ((tipo = ANY (ARRAY['maquina'::text, 'aplicacao'::text, 'painel'::text, 'outro'::text]))),
    CONSTRAINT cofre_segredos_versao_check CHECK ((versao >= 1))
);

--
-- Name: contact_messages; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.contact_messages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    protocol text NOT NULL,
    name text NOT NULL,
    email text NOT NULL,
    phone text DEFAULT ''::text NOT NULL,
    subject text NOT NULL,
    category text DEFAULT 'duvida'::text NOT NULL,
    message text NOT NULL,
    consent_at timestamp with time zone NOT NULL,
    ip_address inet,
    user_agent text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'new'::text NOT NULL,
    assigned_to uuid,
    notes text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    unidade_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT contact_messages_category_check CHECK ((category = ANY (ARRAY['duvida'::text, 'sugestao'::text, 'reclamacao'::text, 'elogio'::text, 'outro'::text]))),
    CONSTRAINT contact_messages_status_check CHECK ((status = ANY (ARRAY['new'::text, 'in_progress'::text, 'answered'::text, 'archived'::text])))
);

--
-- Name: contratos_contratos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.contratos_contratos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    numero text DEFAULT ''::text NOT NULL,
    titulo text NOT NULL,
    fornecedor_id uuid NOT NULL,
    inicio date NOT NULL,
    fim date NOT NULL,
    valor_centavos bigint DEFAULT 0 NOT NULL,
    unidade_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    prazo_horas integer,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT contratos_contratos_janela_chk CHECK ((fim >= inicio)),
    CONSTRAINT contratos_contratos_prazo_horas_check CHECK (((prazo_horas >= 1) AND (prazo_horas <= 8760))),
    CONSTRAINT contratos_contratos_titulo_chk CHECK (((char_length(btrim(titulo)) >= 1) AND (char_length(btrim(titulo)) <= 160))),
    CONSTRAINT contratos_contratos_valor_chk CHECK ((valor_centavos >= 0))
);

--
-- Name: contratos_fornecedores; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.contratos_fornecedores (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    email text DEFAULT ''::text NOT NULL,
    telefone text DEFAULT ''::text NOT NULL,
    unidade_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT contratos_fornecedores_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160)))
);

--
-- Name: contratos_licencas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.contratos_licencas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    fornecedor_id uuid NOT NULL,
    fim date,
    quantidade integer DEFAULT 1 NOT NULL,
    unidade_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    programa text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT contratos_licencas_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160))),
    CONSTRAINT contratos_licencas_programa_chk CHECK ((char_length(programa) <= 80)),
    CONSTRAINT contratos_licencas_qtd_chk CHECK ((quantidade >= 1))
);

--
-- Name: correio_recebidos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.correio_recebidos (
    message_id text NOT NULL,
    solicitacao_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT correio_recebidos_id_chk CHECK (((char_length(message_id) >= 1) AND (char_length(message_id) <= 200)))
);

--
-- Name: data_subject_requests; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.data_subject_requests (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    kind text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    result_object_key text,
    detail text DEFAULT ''::text NOT NULL,
    requested_ip inet,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    completed_at timestamp with time zone,
    attempts integer DEFAULT 0 NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT data_subject_requests_kind_check CHECK ((kind = ANY (ARRAY['export'::text, 'erasure'::text]))),
    CONSTRAINT data_subject_requests_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'processing'::text, 'completed'::text, 'failed'::text, 'rejected'::text])))
);

--
-- Name: departamentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.departamentos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    unidade_id uuid NOT NULL,
    nome text NOT NULL,
    sigla text DEFAULT ''::text NOT NULL,
    slug text NOT NULL,
    ad_group text DEFAULT ''::text NOT NULL,
    email text DEFAULT ''::text NOT NULL,
    telefone text DEFAULT ''::text NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: directory_profiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.directory_profiles (
    user_id uuid NOT NULL,
    job_title text DEFAULT ''::text NOT NULL,
    phone text DEFAULT ''::text NOT NULL,
    extension text DEFAULT ''::text NOT NULL,
    unidade_id uuid,
    departamento_id uuid,
    bio text DEFAULT ''::text NOT NULL,
    visible boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: egress_deliveries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.egress_deliveries (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    target_id uuid NOT NULL,
    event_id uuid NOT NULL,
    event_type text NOT NULL,
    payload jsonb NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    last_status_code integer,
    last_error text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    delivered_at timestamp with time zone,
    CONSTRAINT egress_deliveries_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'delivered'::text, 'failed'::text, 'dead'::text])))
);

--
-- Name: egress_targets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.egress_targets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    kind text DEFAULT 'webhook'::text NOT NULL,
    url text NOT NULL,
    secret_encrypted text DEFAULT ''::text NOT NULL,
    event_patterns text[] DEFAULT ARRAY['#'::text] NOT NULL,
    active boolean DEFAULT true NOT NULL,
    created_by text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT egress_targets_kind_check CHECK ((kind = ANY (ARRAY['webhook'::text, 'n8n'::text, 'zabbix'::text, 'grafana'::text])))
);

--
-- Name: entidades; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.entidades (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    sigla text DEFAULT ''::text NOT NULL,
    slug text NOT NULL,
    documento text DEFAULT ''::text NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: example_items; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.example_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    title text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'ACTIVE'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: fazenda_pecas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.fazenda_pecas (
    processo_id uuid NOT NULL,
    tipo text NOT NULL,
    object_key text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: fazenda_processos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.fazenda_processos (
    id uuid NOT NULL,
    numero text NOT NULL,
    ano integer NOT NULL,
    seq integer NOT NULL,
    programa text NOT NULL,
    entrada text NOT NULL,
    titular text NOT NULL,
    situacao text NOT NULL,
    recibo_em timestamp with time zone NOT NULL,
    codigo text NOT NULL,
    certidao text DEFAULT ''::text NOT NULL,
    aliquota bigint DEFAULT 0 NOT NULL,
    execucao text DEFAULT ''::text NOT NULL,
    exigencia_aberta timestamp with time zone,
    exigencia_prazo timestamp with time zone,
    exigencia_prorrogada boolean DEFAULT false NOT NULL,
    despacho_em timestamp with time zone,
    alerta_limite timestamp with time zone,
    destinatario uuid,
    consulta_em timestamp with time zone,
    tqc_assinado_em timestamp with time zone,
    selo_criterios integer DEFAULT 0 NOT NULL,
    isencao_fim integer DEFAULT 0 NOT NULL,
    cassacao_ciencia timestamp with time zone,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: feature_flags; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.feature_flags (
    key text NOT NULL,
    enabled boolean NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by text
);

--
-- Name: files_folder_acl; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.files_folder_acl (
    folder_id uuid NOT NULL,
    subject_type text NOT NULL,
    subject text NOT NULL,
    can_write boolean DEFAULT false NOT NULL,
    granted_by text DEFAULT ''::text NOT NULL,
    granted_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT files_folder_acl_subject_type_check CHECK ((subject_type = ANY (ARRAY['everyone'::text, 'user'::text, 'perfil'::text, 'ad_group'::text, 'unidade'::text, 'departamento'::text])))
);

--
-- Name: files_folders; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.files_folders (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    parent_id uuid,
    name text NOT NULL,
    owner_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    unidade_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT files_folders_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 200) AND (name !~ '[/\\]'::text))),
    CONSTRAINT files_folders_parent_not_self CHECK (((parent_id IS NULL) OR (parent_id <> id)))
);

--
-- Name: files_objects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.files_objects (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    folder_id uuid NOT NULL,
    name text NOT NULL,
    object_key text NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    content_type text DEFAULT 'application/octet-stream'::text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    owner_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    search tsvector GENERATED ALWAYS AS (to_tsvector('simple'::regconfig, public.nova_unaccent(name))) STORED,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT files_objects_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 255) AND (name !~ '[/\\]'::text))),
    CONSTRAINT files_objects_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'ready'::text])))
);

--
-- Name: ia_conexoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ia_conexoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    provedor text NOT NULL,
    endpoint text NOT NULL,
    modelo text NOT NULL,
    chave_cifrada text DEFAULT ''::text NOT NULL,
    externo boolean NOT NULL,
    timeout_segundos integer DEFAULT 30 NOT NULL,
    teste_ok boolean,
    teste_em timestamp with time zone,
    teste_latencia_ms integer,
    teste_erro text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT ia_conexoes_check CHECK ((((teste_ok IS NULL) = (teste_em IS NULL)) AND ((teste_ok IS NULL) = (teste_latencia_ms IS NULL)))),
    CONSTRAINT ia_conexoes_endpoint_check CHECK ((endpoint ~ '^https?://'::text)),
    CONSTRAINT ia_conexoes_modelo_check CHECK (((char_length(modelo) >= 1) AND (char_length(modelo) <= 120))),
    CONSTRAINT ia_conexoes_nome_check CHECK (((char_length(nome) >= 1) AND (char_length(nome) <= 80))),
    CONSTRAINT ia_conexoes_provedor_check CHECK ((provedor = ANY (ARRAY['ollama'::text, 'openai'::text, 'azure'::text, 'gemini'::text, 'anthropic'::text, 'groq'::text, 'openrouter'::text, 'mistral'::text, 'compativel'::text]))),
    CONSTRAINT ia_conexoes_timeout_segundos_check CHECK (((timeout_segundos >= 1) AND (timeout_segundos <= 300)))
);

--
-- Name: ia_uso; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ia_uso (
    funcao text NOT NULL,
    principal_id uuid,
    reserva_id uuid,
    mascarar_dados_pessoais boolean DEFAULT true NOT NULL,
    externo_autorizado_por text DEFAULT ''::text NOT NULL,
    externo_autorizado_em timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT ia_uso_check CHECK (((reserva_id IS NULL) OR ((principal_id IS NOT NULL) AND (reserva_id <> principal_id)))),
    CONSTRAINT ia_uso_funcao_check CHECK ((funcao = ANY (ARRAY['plataforma.ia'::text, 'atendimento.assistente'::text])))
);

--
-- Name: iam_sso_sincronizacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.iam_sso_sincronizacoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    iniciada_em timestamp with time zone DEFAULT now() NOT NULL,
    batida_em timestamp with time zone DEFAULT now() NOT NULL,
    terminada_em timestamp with time zone,
    relatorio jsonb DEFAULT '{}'::jsonb NOT NULL,
    erro text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: idempotency_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.idempotency_keys (
    key text NOT NULL,
    request_hash text NOT NULL,
    status text DEFAULT 'processing'::text NOT NULL,
    response_status integer,
    response_body bytea,
    content_type text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT idempotency_keys_status_check CHECK ((status = ANY (ARRAY['processing'::text, 'completed'::text, 'failed'::text])))
);

--
-- Name: integracoes_conexoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.integracoes_conexoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tipo text NOT NULL,
    nome text NOT NULL,
    modo text NOT NULL,
    url text DEFAULT ''::text NOT NULL,
    credenciais text DEFAULT ''::text NOT NULL,
    perfil text DEFAULT ''::text NOT NULL,
    fuso text DEFAULT 'America/Sao_Paulo'::text NOT NULL,
    token_hash text,
    token_em timestamp with time zone,
    extraido_em timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text DEFAULT ''::text NOT NULL,
    sincronizar boolean DEFAULT false NOT NULL,
    dono text DEFAULT 'ti'::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT integracoes_conexoes_dono_check CHECK ((dono = ANY (ARRAY['ti'::text, 'sefaz'::text]))),
    CONSTRAINT integracoes_conexoes_modo_check CHECK ((modo = ANY (ARRAY['direto'::text, 'conector'::text]))),
    CONSTRAINT integracoes_conexoes_nome_check CHECK (((length(btrim(nome)) >= 1) AND (length(btrim(nome)) <= 160))),
    CONSTRAINT integracoes_conexoes_perfil_check CHECK ((length(perfil) <= 80)),
    CONSTRAINT integracoes_conexoes_tipo_check CHECK ((tipo = ANY (ARRAY['glpi'::text, 'consulta_imobiliaria'::text]))),
    CONSTRAINT integracoes_conexoes_url_check CHECK ((length(url) <= 500))
);

--
-- Name: integracoes_depara; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.integracoes_depara (
    conexao_id uuid NOT NULL,
    secretaria text NOT NULL,
    categoria integer NOT NULL,
    categoria_nome text DEFAULT ''::text NOT NULL,
    chamados integer DEFAULT 0 NOT NULL,
    com_prazo integer DEFAULT 0 NOT NULL,
    nivel text DEFAULT ''::text NOT NULL,
    unidade_id uuid,
    oferta text NOT NULL,
    tipo text NOT NULL,
    prioridade text NOT NULL,
    catalogo text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT integracoes_depara_catalogo_check CHECK ((char_length(catalogo) <= 80)),
    CONSTRAINT integracoes_depara_categoria_check CHECK ((categoria >= '-1'::integer)),
    CONSTRAINT integracoes_depara_oferta_check CHECK (((length(btrim(oferta)) >= 1) AND (length(btrim(oferta)) <= 160))),
    CONSTRAINT integracoes_depara_prioridade_check CHECK ((prioridade = ANY (ARRAY['critica'::text, 'alta'::text, 'media'::text, 'baixa'::text]))),
    CONSTRAINT integracoes_depara_secretaria_check CHECK (((length(btrim(secretaria)) >= 1) AND (length(btrim(secretaria)) <= 160))),
    CONSTRAINT integracoes_depara_tipo_check CHECK ((tipo = ANY (ARRAY['incidente'::text, 'requisicao'::text])))
);

--
-- Name: integracoes_itens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.integracoes_itens (
    conexao_id uuid NOT NULL,
    tipo text NOT NULL,
    id_origem integer NOT NULL,
    versao text DEFAULT ''::text NOT NULL,
    nome text DEFAULT ''::text NOT NULL,
    entidade integer,
    categoria integer,
    sla integer,
    minutos integer,
    classe text DEFAULT ''::text NOT NULL,
    data text DEFAULT ''::text NOT NULL,
    dados jsonb NOT NULL,
    atualizado_em timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT integracoes_itens_tipo_check CHECK ((tipo = ANY (ARRAY['chamado'::text, 'pessoa'::text, 'categoria'::text, 'entidade'::text, 'sla'::text, 'calendario'::text, 'grupo'::text])))
);

--
-- Name: integracoes_tarefas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.integracoes_tarefas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    conexao_id uuid NOT NULL,
    tipo text NOT NULL,
    estado text DEFAULT 'pendente'::text NOT NULL,
    feitos integer DEFAULT 0 NOT NULL,
    total integer DEFAULT 0 NOT NULL,
    relatorio jsonb,
    erro text DEFAULT ''::text NOT NULL,
    pedida_por text DEFAULT ''::text NOT NULL,
    criada_em timestamp with time zone DEFAULT now() NOT NULL,
    iniciada_em timestamp with time zone,
    batida_em timestamp with time zone,
    terminada_em timestamp with time zone,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT integracoes_tarefas_estado_check CHECK ((estado = ANY (ARRAY['pendente'::text, 'em_andamento'::text, 'concluida'::text, 'falhou'::text, 'cancelada'::text]))),
    CONSTRAINT integracoes_tarefas_tipo_check CHECK ((tipo = ANY (ARRAY['extracao'::text, 'simulacao'::text, 'carga'::text, 'desfazer_simulacao'::text, 'desfazer'::text])))
);

--
-- Name: integrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.integrations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    key text NOT NULL,
    name text NOT NULL,
    type text NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    status text DEFAULT 'unknown'::text NOT NULL,
    last_check_at timestamp with time zone,
    last_success_at timestamp with time zone,
    last_error text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT integrations_status_check CHECK ((status = ANY (ARRAY['unknown'::text, 'online'::text, 'offline'::text, 'degraded'::text, 'disabled'::text])))
);

--
-- Name: jobs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.jobs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    type text NOT NULL,
    status text DEFAULT 'queued'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    result jsonb,
    error text,
    correlation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    CONSTRAINT jobs_status_check CHECK ((status = ANY (ARRAY['queued'::text, 'processing'::text, 'completed'::text, 'failed'::text, 'dead_letter'::text])))
);

--
-- Name: keycloak_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.keycloak_settings (
    id text DEFAULT 'default'::text NOT NULL,
    issuer_url text DEFAULT ''::text NOT NULL,
    realm text DEFAULT ''::text NOT NULL,
    client_id text DEFAULT ''::text NOT NULL,
    client_secret_encrypted text DEFAULT ''::text NOT NULL,
    audience text DEFAULT ''::text NOT NULL,
    frontend_client_id text DEFAULT ''::text NOT NULL,
    frontend_client_secret_encrypted text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by text DEFAULT ''::text NOT NULL,
    CONSTRAINT keycloak_settings_singleton CHECK ((id = 'default'::text))
);

--
-- Name: mercurio_messages; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mercurio_messages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    room_id uuid NOT NULL,
    author_id uuid NOT NULL,
    body text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    edited_at timestamp with time zone,
    deleted_at timestamp with time zone,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT mercurio_messages_body_len CHECK (((char_length(body) >= 1) AND (char_length(body) <= 4000)))
);

--
-- Name: mercurio_reads; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mercurio_reads (
    room_id uuid NOT NULL,
    user_id uuid NOT NULL,
    last_read_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: mercurio_room_members; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mercurio_room_members (
    room_id uuid NOT NULL,
    user_id uuid NOT NULL,
    joined_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: mercurio_rooms; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mercurio_rooms (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    kind text NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    ad_group text DEFAULT ''::text NOT NULL,
    departamento_id uuid,
    dm_key text,
    archived boolean DEFAULT false NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT mercurio_rooms_department_scope CHECK (((kind <> 'department'::text) OR (ad_group <> ''::text) OR (departamento_id IS NOT NULL))),
    CONSTRAINT mercurio_rooms_direct_has_key CHECK (((kind <> 'direct'::text) OR (dm_key IS NOT NULL))),
    CONSTRAINT mercurio_rooms_kind_check CHECK ((kind = ANY (ARRAY['global'::text, 'department'::text, 'direct'::text])))
);

--
-- Name: mudanca_congelamentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mudanca_congelamentos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    unidade_id uuid,
    inicio timestamp with time zone NOT NULL,
    fim timestamp with time zone NOT NULL,
    motivo text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT mudanca_congelamentos_janela_chk CHECK ((fim > inicio)),
    CONSTRAINT mudanca_congelamentos_motivo_chk CHECK ((char_length(motivo) <= 4000))
);

--
-- Name: mudancas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mudancas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    numero bigint DEFAULT public.proximo_numero('mudancas.mudanca'::text) NOT NULL,
    titulo text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    justificativa text DEFAULT ''::text NOT NULL,
    tipo text NOT NULL,
    risco text NOT NULL,
    estado text DEFAULT 'rascunho'::text NOT NULL,
    plano_reversao text DEFAULT ''::text NOT NULL,
    inicio_planejado timestamp with time zone,
    fim_planejado timestamp with time zone,
    resultado text DEFAULT ''::text NOT NULL,
    executada_inicio timestamp with time zone,
    executada_fim timestamp with time zone,
    produto_id uuid,
    unidade_id uuid,
    solicitante_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    risco_score smallint,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT mudancas_estado_chk CHECK (((estado = ANY (ARRAY['rascunho'::text, 'em_avaliacao'::text, 'aprovada'::text, 'rejeitada'::text, 'em_execucao'::text, 'concluida'::text, 'falhou'::text, 'cancelada'::text])) OR (estado ~ '^c[0-9a-f]{8}$'::text))),
    CONSTRAINT mudancas_janela_chk CHECK (((inicio_planejado IS NULL) OR (fim_planejado IS NULL) OR (fim_planejado > inicio_planejado))),
    CONSTRAINT mudancas_risco_chk CHECK ((risco = ANY (ARRAY['baixo'::text, 'medio'::text, 'alto'::text]))),
    CONSTRAINT mudancas_risco_score_chk CHECK (((risco_score IS NULL) OR ((risco_score >= 5) AND (risco_score <= 15)))),
    CONSTRAINT mudancas_textos_chk CHECK (((char_length(descricao) <= 4000) AND (char_length(justificativa) <= 4000) AND (char_length(plano_reversao) <= 4000) AND (char_length(resultado) <= 4000))),
    CONSTRAINT mudancas_tipo_chk CHECK ((tipo = ANY (ARRAY['padrao'::text, 'normal'::text, 'emergencial'::text]))),
    CONSTRAINT mudancas_titulo_chk CHECK (((char_length(btrim(titulo)) >= 1) AND (char_length(btrim(titulo)) <= 160)))
);

--
-- Name: mudancas_aprovacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mudancas_aprovacoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    mudanca_id uuid NOT NULL,
    aprovador_id uuid,
    decisao text NOT NULL,
    parecer text DEFAULT ''::text NOT NULL,
    em timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT mudancas_aprovacoes_decisao_chk CHECK ((decisao = ANY (ARRAY['aprovada'::text, 'rejeitada'::text, 'automatica'::text]))),
    CONSTRAINT mudancas_aprovacoes_parecer_chk CHECK ((char_length(parecer) <= 4000))
);

--
-- Name: mudancas_vinculos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mudancas_vinculos (
    mudanca_id uuid NOT NULL,
    tipo text NOT NULL,
    alvo_id uuid NOT NULL,
    rotulo text NOT NULL,
    vinculado_por uuid,
    vinculado_em timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT mudancas_vinculos_tipo_chk CHECK ((tipo = ANY (ARRAY['problema'::text, 'incidente'::text, 'ativo'::text])))
);

--
-- Name: notificacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notificacoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    modulo text NOT NULL,
    titulo text NOT NULL,
    mensagem text DEFAULT ''::text NOT NULL,
    link text DEFAULT ''::text NOT NULL,
    chave text NOT NULL,
    lida_em timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT notificacoes_chave_check CHECK (((char_length(chave) >= 1) AND (char_length(chave) <= 200))),
    CONSTRAINT notificacoes_link_check CHECK (((link = ''::text) OR (link ~ '^/[^/\\]'::text))),
    CONSTRAINT notificacoes_mensagem_check CHECK ((char_length(mensagem) <= 1000)),
    CONSTRAINT notificacoes_modulo_check CHECK (((char_length(modulo) >= 1) AND (char_length(modulo) <= 40))),
    CONSTRAINT notificacoes_titulo_check CHECK (((char_length(titulo) >= 1) AND (char_length(titulo) <= 200)))
);

--
-- Name: notificacoes_preferencias; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notificacoes_preferencias (
    user_id uuid NOT NULL,
    modulo text NOT NULL,
    ativo boolean NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: numeracao; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.numeracao (
    cliente_id uuid NOT NULL,
    entidade_id uuid DEFAULT '00000000-0000-0000-0000-000000000000'::uuid NOT NULL,
    serie text NOT NULL,
    exercicio integer NOT NULL,
    ultimo bigint NOT NULL,
    CONSTRAINT numeracao_exercicio_check CHECK ((exercicio >= 0)),
    CONSTRAINT numeracao_serie_check CHECK ((serie ~ '^[a-z][a-z0-9_.]*$'::text)),
    CONSTRAINT numeracao_ultimo_check CHECK ((ultimo >= 0))
);

--
-- Name: ocorrencias; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ocorrencias (
    id uuid NOT NULL,
    titulo text NOT NULL,
    impacto text NOT NULL,
    estado text NOT NULL,
    servicos text[] NOT NULL,
    chamado_id uuid,
    coordenador_id uuid,
    iniciada_em timestamp with time zone NOT NULL,
    resolvida_em timestamp with time zone,
    revisao text DEFAULT ''::text NOT NULL,
    revisada_em timestamp with time zone,
    updated_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT ocorrencias_check CHECK (((estado = 'resolvido'::text) = (resolvida_em IS NOT NULL))),
    CONSTRAINT ocorrencias_check1 CHECK (((revisada_em IS NULL) OR (estado = 'resolvido'::text))),
    CONSTRAINT ocorrencias_estado_check CHECK ((estado = ANY (ARRAY['investigando'::text, 'identificado'::text, 'monitorando'::text, 'resolvido'::text]))),
    CONSTRAINT ocorrencias_impacto_check CHECK ((impacto = ANY (ARRAY['degradado'::text, 'parcial'::text, 'fora'::text]))),
    CONSTRAINT ocorrencias_servicos_check CHECK (((cardinality(servicos) >= 1) AND (cardinality(servicos) <= 10))),
    CONSTRAINT ocorrencias_titulo_check CHECK (((length(btrim(titulo)) >= 1) AND (length(btrim(titulo)) <= 160)))
);

--
-- Name: ocorrencias_atualizacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ocorrencias_atualizacoes (
    id uuid NOT NULL,
    ocorrencia_id uuid NOT NULL,
    estado text NOT NULL,
    impacto text NOT NULL,
    texto text NOT NULL,
    autor_id uuid,
    created_at timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT ocorrencias_atualizacoes_estado_check CHECK ((estado = ANY (ARRAY['investigando'::text, 'identificado'::text, 'monitorando'::text, 'resolvido'::text]))),
    CONSTRAINT ocorrencias_atualizacoes_impacto_check CHECK ((impacto = ANY (ARRAY['degradado'::text, 'parcial'::text, 'fora'::text]))),
    CONSTRAINT ocorrencias_atualizacoes_texto_check CHECK (((length(btrim(texto)) >= 1) AND (length(btrim(texto)) <= 4000)))
);

--
-- Name: outbox_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.outbox_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    event_type text NOT NULL,
    aggregate_type text NOT NULL,
    aggregate_id text NOT NULL,
    payload jsonb NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    published_at timestamp with time zone,
    last_error text,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid,
    CONSTRAINT outbox_events_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'published'::text, 'failed'::text])))
);

--
-- Name: perfis; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.perfis (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    slug text NOT NULL,
    nome text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    permissoes text[] DEFAULT '{}'::text[] NOT NULL,
    sistema boolean DEFAULT false NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT ck_perfis_permissoes_formato CHECK (public.nova_valid_permissions(permissoes))
);

--
-- Name: problemas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.problemas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    numero bigint DEFAULT public.proximo_numero('problemas.problema'::text) NOT NULL,
    titulo text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    estado text DEFAULT 'registrado'::text NOT NULL,
    causa_raiz text DEFAULT ''::text NOT NULL,
    contorno text DEFAULT ''::text NOT NULL,
    produto_id uuid,
    unidade_id uuid,
    criado_por uuid,
    resolvido_em timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT problemas_erro_conhecido_chk CHECK (((estado <> 'erro_conhecido'::text) OR (btrim(contorno) <> ''::text))),
    CONSTRAINT problemas_estado_chk CHECK (((estado = ANY (ARRAY['registrado'::text, 'em_analise'::text, 'erro_conhecido'::text, 'resolvido'::text, 'encerrado'::text])) OR (estado ~ '^c[0-9a-f]{8}$'::text))),
    CONSTRAINT problemas_resolvido_chk CHECK (((estado <> ALL (ARRAY['resolvido'::text, 'encerrado'::text])) OR (btrim(causa_raiz) <> ''::text))),
    CONSTRAINT problemas_textos_chk CHECK (((char_length(descricao) <= 4000) AND (char_length(causa_raiz) <= 4000) AND (char_length(contorno) <= 4000))),
    CONSTRAINT problemas_titulo_chk CHECK (((char_length(btrim(titulo)) >= 1) AND (char_length(btrim(titulo)) <= 160)))
);

--
-- Name: problemas_ativos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.problemas_ativos (
    problema_id uuid NOT NULL,
    ativo_id uuid NOT NULL,
    vinculado_por uuid,
    vinculado_em timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: problemas_incidentes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.problemas_incidentes (
    problema_id uuid NOT NULL,
    solicitacao_id uuid NOT NULL,
    numero bigint NOT NULL,
    titulo text NOT NULL,
    vinculado_por uuid,
    vinculado_em timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: processed_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.processed_events (
    consumer text NOT NULL,
    event_id uuid NOT NULL,
    processed_at timestamp with time zone DEFAULT now() NOT NULL
);

--
-- Name: produtos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.produtos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    nome text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    estagio text NOT NULL,
    utilidade text DEFAULT ''::text NOT NULL,
    garantia text DEFAULT ''::text NOT NULL,
    unidade_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT produtos_estagio_chk CHECK ((estagio = ANY (ARRAY['descoberta'::text, 'desenho'::text, 'aquisicao'::text, 'construcao'::text, 'transicao'::text, 'operacao'::text, 'entrega'::text, 'suporte'::text]))),
    CONSTRAINT produtos_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 160)))
);

--
-- Name: projetos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    numero bigint DEFAULT public.proximo_numero('projetos.projeto'::text) NOT NULL,
    titulo text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    objetivo text DEFAULT ''::text NOT NULL,
    estado text DEFAULT 'planejado'::text NOT NULL,
    prioridade text DEFAULT 'media'::text NOT NULL,
    data_inicio_planejada timestamp with time zone,
    data_fim_planejada timestamp with time zone,
    data_inicio_real timestamp with time zone,
    data_fim_real timestamp with time zone,
    orcamento numeric(15,2) DEFAULT 0.00 NOT NULL,
    unidade_id uuid,
    produto_id uuid,
    gerente_id uuid,
    gerente_nome text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_apontamentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_apontamentos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    projeto_id uuid NOT NULL,
    tarefa_id uuid,
    usuario_id uuid NOT NULL,
    usuario_nome character varying(200) NOT NULL,
    data_apontamento date DEFAULT CURRENT_DATE NOT NULL,
    horas numeric(6,2) NOT NULL,
    descricao text NOT NULL,
    custo_hora numeric(12,2) DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT projetos_apontamentos_horas_check CHECK (((horas > (0)::numeric) AND (horas <= (24)::numeric)))
);

--
-- Name: projetos_cancelamentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_cancelamentos (
    id uuid NOT NULL,
    projeto_id uuid NOT NULL,
    motivo text NOT NULL,
    aprovador_id uuid NOT NULL,
    aprovador_nome text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_carta; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_carta (
    projeto_id uuid NOT NULL,
    onde text DEFAULT ''::text NOT NULL,
    patrocinador text DEFAULT ''::text NOT NULL,
    metodologia text DEFAULT ''::text NOT NULL,
    centro_custo text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_participantes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_participantes (
    projeto_id uuid NOT NULL,
    user_id uuid NOT NULL,
    nome text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_reaberturas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_reaberturas (
    id uuid NOT NULL,
    projeto_id uuid NOT NULL,
    motivo text NOT NULL,
    aprovador_id uuid NOT NULL,
    aprovador_nome text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_tarefa_anexos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_tarefa_anexos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tarefa_id uuid NOT NULL,
    nome text NOT NULL,
    object_key text NOT NULL,
    content_type text NOT NULL,
    tamanho bigint NOT NULL,
    autor_id uuid,
    autor_nome text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_tarefa_atualizacoes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_tarefa_atualizacoes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tarefa_id uuid NOT NULL,
    texto text NOT NULL,
    autor_id uuid,
    autor_nome text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_tarefa_movimentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_tarefa_movimentos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tarefa_id uuid NOT NULL,
    estado_antes text DEFAULT ''::text NOT NULL,
    estado_depois text DEFAULT ''::text NOT NULL,
    responsavel_antes_id uuid,
    responsavel_antes_nome text DEFAULT ''::text NOT NULL,
    responsavel_depois_id uuid,
    responsavel_depois_nome text DEFAULT ''::text NOT NULL,
    autor_id uuid,
    autor_nome text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_tarefa_pessoas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_tarefa_pessoas (
    tarefa_id uuid NOT NULL,
    user_id uuid NOT NULL,
    nome text DEFAULT ''::text NOT NULL,
    ordem integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: projetos_tarefas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_tarefas (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    projeto_id uuid NOT NULL,
    titulo text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    responsavel_nome text DEFAULT ''::text NOT NULL,
    estado text DEFAULT 'a_fazer'::text NOT NULL,
    ordem integer DEFAULT 0 NOT NULL,
    data_limite timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    origem text DEFAULT ''::text NOT NULL,
    responsavel_id uuid,
    predecessora_id uuid,
    relato text DEFAULT ''::text NOT NULL,
    pai_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT projetos_tarefas_predecessora_diferente CHECK (((predecessora_id IS NULL) OR (predecessora_id <> id)))
);

--
-- Name: projetos_vinculos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projetos_vinculos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    projeto_id uuid NOT NULL,
    tipo text NOT NULL,
    alvo_id uuid NOT NULL,
    rotulo text DEFAULT ''::text NOT NULL,
    vinculado_por text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: protocolos_agendamentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.protocolos_agendamentos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    pedido_id uuid NOT NULL,
    servico_id uuid NOT NULL,
    data date NOT NULL,
    hora text NOT NULL,
    status text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: protocolos_faltas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.protocolos_faltas (
    cpf text NOT NULL,
    quantidade integer DEFAULT 0 NOT NULL,
    ultima timestamp with time zone NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: protocolos_feriados; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.protocolos_feriados (
    data date NOT NULL,
    nome text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: protocolos_formularios; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.protocolos_formularios (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    unidade_id uuid NOT NULL,
    titulo text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    instrucao text DEFAULT ''::text NOT NULL,
    campos jsonb DEFAULT '[]'::jsonb NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: protocolos_historico; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.protocolos_historico (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    pedido_id uuid NOT NULL,
    acao text NOT NULL,
    descricao text NOT NULL,
    status text DEFAULT ''::text NOT NULL,
    usuario_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    anexos jsonb DEFAULT '[]'::jsonb NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: protocolos_pedidos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.protocolos_pedidos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    numero text NOT NULL,
    servico_id uuid NOT NULL,
    formulario_id uuid NOT NULL,
    unidade_id uuid NOT NULL,
    departamento_id uuid,
    nome text NOT NULL,
    cpf text NOT NULL,
    email text DEFAULT ''::text NOT NULL,
    telefone text DEFAULT ''::text NOT NULL,
    respostas jsonb DEFAULT '{}'::jsonb NOT NULL,
    campos jsonb DEFAULT '[]'::jsonb NOT NULL,
    status text NOT NULL,
    etapa_id text DEFAULT ''::text NOT NULL,
    prioridade text DEFAULT 'normal'::text NOT NULL,
    prazo_em timestamp with time zone,
    decisao text DEFAULT ''::text NOT NULL,
    justificativa text DEFAULT ''::text NOT NULL,
    complemento text DEFAULT ''::text NOT NULL,
    usuario_id uuid,
    responsavel_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    encaminhar_para uuid,
    encaminhar_justificativa text DEFAULT ''::text NOT NULL,
    encaminhar_prazo_dias integer DEFAULT 0 NOT NULL,
    encaminhado_por uuid,
    encaminhado_em timestamp with time zone,
    processo_sei text DEFAULT ''::text NOT NULL,
    complemento_prazo timestamp with time zone,
    complemento_avisado boolean DEFAULT false NOT NULL,
    mensagem_nova boolean DEFAULT false NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: protocolos_responsaveis; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.protocolos_responsaveis (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    cpf text NOT NULL,
    nome text NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: protocolos_servicos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.protocolos_servicos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    unidade_id uuid NOT NULL,
    formulario_id uuid NOT NULL,
    nome text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    categoria text DEFAULT ''::text NOT NULL,
    prazo_dias integer DEFAULT 0 NOT NULL,
    taxa_centavos integer DEFAULT 0 NOT NULL,
    destaque boolean DEFAULT false NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    aprova_sozinho boolean DEFAULT false NOT NULL,
    exige_agendamento boolean DEFAULT false NOT NULL,
    so_responsavel_tecnico boolean DEFAULT false NOT NULL,
    impedir_cpf_aberto boolean DEFAULT false NOT NULL,
    campo_anonimo text DEFAULT ''::text NOT NULL,
    workflow jsonb DEFAULT '{"etapas": [], "ligado": false}'::jsonb NOT NULL,
    agenda jsonb DEFAULT '{}'::jsonb NOT NULL,
    requisitos jsonb DEFAULT '[]'::jsonb NOT NULL,
    documentos jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    exige_aceite boolean DEFAULT false NOT NULL,
    exige_aprovacao boolean DEFAULT false NOT NULL,
    aprovador_id uuid,
    detalhes jsonb DEFAULT '{}'::jsonb NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: quadro_colunas; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.quadro_colunas (
    quadro text NOT NULL,
    chave text NOT NULL,
    ordem integer NOT NULL,
    nome text NOT NULL,
    cor text DEFAULT ''::text NOT NULL,
    tom text NOT NULL,
    entrada boolean DEFAULT false NOT NULL,
    ativa boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT quadro_colunas_cor_chk CHECK (((cor = ''::text) OR (cor ~ '^#[0-9a-fA-F]{6}$'::text))),
    CONSTRAINT quadro_colunas_nome_chk CHECK (((char_length(btrim(nome)) >= 1) AND (char_length(btrim(nome)) <= 80))),
    CONSTRAINT quadro_colunas_ordem_chk CHECK ((ordem >= 0)),
    CONSTRAINT quadro_colunas_quadro_chk CHECK ((quadro = ANY (ARRAY['problemas'::text, 'mudancas'::text, 'projetos'::text, 'tarefas'::text, 'ativos'::text, 'fila'::text]))),
    CONSTRAINT quadro_colunas_tom_chk CHECK ((tom = ANY (ARRAY['neutral'::text, 'info'::text, 'warning'::text, 'success'::text, 'danger'::text])))
);

--
-- Name: quadro_passagens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.quadro_passagens (
    quadro text NOT NULL,
    de text NOT NULL,
    para text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT quadro_passagens_distintas_chk CHECK ((de <> para))
);

--
-- Name: rate_limit_buckets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.rate_limit_buckets (
    bucket text NOT NULL,
    key text NOT NULL,
    window_start timestamp with time zone NOT NULL,
    count integer DEFAULT 0 NOT NULL
);

--
-- Name: riscos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.riscos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    codigo text NOT NULL,
    titulo text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    categoria text NOT NULL,
    ativo_id uuid,
    unidade_id uuid,
    probabilidade integer NOT NULL,
    impacto integer NOT NULL,
    severidade integer GENERATED ALWAYS AS ((probabilidade * impacto)) STORED,
    estrategia text DEFAULT 'mitigar'::text NOT NULL,
    plano_mitigacao text DEFAULT ''::text NOT NULL,
    mudanca_id uuid,
    projeto_id uuid,
    responsavel_id uuid,
    responsavel_nome text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'identificado'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT riscos_categoria_check CHECK ((categoria = ANY (ARRAY['seguranca_informacao'::text, 'infraestrutura'::text, 'fornecedores'::text, 'continuidade'::text, 'conformidade_lgpd'::text, 'operacional'::text]))),
    CONSTRAINT riscos_estrategia_check CHECK ((estrategia = ANY (ARRAY['mitigar'::text, 'aceitar'::text, 'transferir'::text, 'evitar'::text]))),
    CONSTRAINT riscos_impacto_check CHECK (((impacto >= 1) AND (impacto <= 5))),
    CONSTRAINT riscos_probabilidade_check CHECK (((probabilidade >= 1) AND (probabilidade <= 5))),
    CONSTRAINT riscos_status_check CHECK ((status = ANY (ARRAY['identificado'::text, 'em_analise'::text, 'em_mitigacao'::text, 'monitorado'::text, 'resolvido'::text]))),
    CONSTRAINT riscos_titulo_check CHECK (((length(btrim(titulo)) >= 3) AND (length(btrim(titulo)) <= 160)))
);

--
-- Name: signum_challenges; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.signum_challenges (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    envelope_id uuid NOT NULL,
    user_id uuid NOT NULL,
    nonce_hash character(64) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: signum_envelopes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.signum_envelopes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    title text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    document_sha256 character(64) NOT NULL,
    source_module text DEFAULT ''::text NOT NULL,
    source_ref text DEFAULT ''::text NOT NULL,
    sequential boolean DEFAULT false NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    completed_at timestamp with time zone,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT signum_envelopes_hash_format CHECK ((document_sha256 ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT signum_envelopes_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'completed'::text, 'refused'::text, 'cancelled'::text])))
);

--
-- Name: signum_signers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.signum_signers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    envelope_id uuid NOT NULL,
    user_id uuid NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    signed_at timestamp with time zone,
    signature_hash character(64),
    method text DEFAULT ''::text NOT NULL,
    ip_address inet,
    user_agent text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT signum_signers_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'signed'::text, 'refused'::text])))
);

--
-- Name: system_modules; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.system_modules (
    key text NOT NULL,
    enabled boolean NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by text DEFAULT 'system'::text NOT NULL
);

--
-- Name: tramite_acessos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tramite_acessos (
    processo_id uuid NOT NULL,
    user_id uuid NOT NULL,
    granted_by uuid NOT NULL,
    granted_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: tramite_documentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tramite_documentos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    processo_id uuid NOT NULL,
    tipo text DEFAULT 'despacho'::text NOT NULL,
    titulo text NOT NULL,
    origem text NOT NULL,
    conteudo text DEFAULT ''::text NOT NULL,
    object_key text DEFAULT ''::text NOT NULL,
    content_type text DEFAULT ''::text NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    sha256 character(64),
    status text DEFAULT 'rascunho'::text NOT NULL,
    envelope_id uuid,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT tramite_documentos_origem_check CHECK ((origem = ANY (ARRAY['redigido'::text, 'anexo'::text]))),
    CONSTRAINT tramite_documentos_status_check CHECK ((status = ANY (ARRAY['rascunho'::text, 'aguardando_assinatura'::text, 'assinado'::text, 'cancelado'::text])))
);

--
-- Name: tramite_movimentos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tramite_movimentos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    processo_id uuid NOT NULL,
    acao text NOT NULL,
    de_unidade_id uuid,
    para_unidade_id uuid,
    despacho text DEFAULT ''::text NOT NULL,
    actor_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT tramite_movimentos_acao_check CHECK ((acao = ANY (ARRAY['abertura'::text, 'tramitacao'::text, 'conclusao'::text, 'arquivamento'::text, 'reabertura'::text, 'documento'::text, 'assinatura_solicitada'::text, 'assinatura_concluida'::text, 'acesso_concedido'::text, 'acesso_revogado'::text])))
);

--
-- Name: tramite_processos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tramite_processos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    numero text NOT NULL,
    tipo_id uuid NOT NULL,
    assunto text NOT NULL,
    interessado text DEFAULT ''::text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    sigilo text DEFAULT 'publico'::text NOT NULL,
    status text DEFAULT 'aberto'::text NOT NULL,
    unidade_origem_id uuid NOT NULL,
    unidade_atual_id uuid NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    concluido_at timestamp with time zone,
    search tsvector GENERATED ALWAYS AS (((setweight(to_tsvector('simple'::regconfig, numero), 'A'::"char") || setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(assunto)), 'A'::"char")) || setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(((interessado || ' '::text) || descricao))), 'B'::"char"))) STORED,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT tramite_processos_sigilo_check CHECK ((sigilo = ANY (ARRAY['publico'::text, 'restrito'::text, 'sigiloso'::text]))),
    CONSTRAINT tramite_processos_status_check CHECK ((status = ANY (ARRAY['aberto'::text, 'em_tramitacao'::text, 'concluido'::text, 'arquivado'::text])))
);

--
-- Name: tramite_tipos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tramite_tipos (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    slug text NOT NULL,
    nome text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: unidades; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.unidades (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    entidade_id uuid NOT NULL,
    parent_id uuid,
    nome text NOT NULL,
    sigla text DEFAULT ''::text NOT NULL,
    slug text NOT NULL,
    ad_group text DEFAULT ''::text NOT NULL,
    email text DEFAULT ''::text NOT NULL,
    telefone text DEFAULT ''::text NOT NULL,
    endereco text DEFAULT ''::text NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT ck_unidades_parent_not_self CHECK (((parent_id IS NULL) OR (parent_id <> id)))
);

--
-- Name: user_consents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_consents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    term_version text NOT NULL,
    ip_address inet,
    user_agent text,
    accepted_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: user_scopes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_scopes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    perfil_id uuid NOT NULL,
    entidade_id uuid,
    unidade_id uuid,
    departamento_id uuid,
    principal boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    keycloak_subject text,
    username text NOT NULL,
    email text NOT NULL,
    display_name text DEFAULT ''::text NOT NULL,
    active boolean DEFAULT true NOT NULL,
    password_hash text,
    roles text[] DEFAULT '{}'::text[] NOT NULL,
    failed_login_attempts integer DEFAULT 0 NOT NULL,
    locked_until timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    last_seen_at timestamp with time zone,
    groups text[] DEFAULT '{}'::text[] NOT NULL,
    ad_synced_at timestamp with time zone,
    contato_email text DEFAULT ''::text NOT NULL,
    contato_whatsapp text DEFAULT ''::text NOT NULL,
    contato_respondido_em timestamp with time zone,
    desativada_pelo_sso boolean DEFAULT false NOT NULL,
    avatar_key text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT users_contato_email_check CHECK ((char_length(contato_email) <= 254)),
    CONSTRAINT users_contato_whatsapp_check CHECK ((contato_whatsapp ~ '^(\+[1-9][0-9]{7,14})?$'::text)),
    CONSTRAINT users_has_auth_method CHECK (((keycloak_subject IS NOT NULL) OR (password_hash IS NOT NULL)))
);

--
-- Name: wiki_page_publico; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.wiki_page_publico (
    page_id uuid NOT NULL,
    entidade_id uuid,
    unidade_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT wiki_page_publico_um_alvo CHECK ((num_nonnulls(entidade_id, unidade_id) = 1))
);

--
-- Name: wiki_pages; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.wiki_pages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    parent_id uuid,
    slug text NOT NULL,
    title text NOT NULL,
    body text DEFAULT ''::text NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_by uuid NOT NULL,
    updated_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    search tsvector GENERATED ALWAYS AS ((setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(title)), 'A'::"char") || setweight(to_tsvector('portuguese'::regconfig, public.nova_unaccent(body)), 'C'::"char"))) STORED,
    unidade_id uuid,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT wiki_pages_parent_not_self CHECK (((parent_id IS NULL) OR (parent_id <> id)))
);

--
-- Name: wiki_revisions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.wiki_revisions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    page_id uuid NOT NULL,
    version integer NOT NULL,
    title text NOT NULL,
    body text NOT NULL,
    summary text DEFAULT ''::text NOT NULL,
    edited_by uuid NOT NULL,
    edited_at timestamp with time zone DEFAULT now() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL
);

--
-- Name: atendimento_atribuicoes id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_atribuicoes ALTER COLUMN id SET DEFAULT nextval('public.atendimento_atribuicoes_id_seq'::regclass);

--
-- Name: clientes clientes_emissor_sso_key; Type: CONSTRAINT; Schema: controle; Owner: -
--

ALTER TABLE ONLY controle.clientes
    ADD CONSTRAINT clientes_emissor_sso_key UNIQUE (emissor_sso);

--
-- Name: clientes clientes_pkey; Type: CONSTRAINT; Schema: controle; Owner: -
--

ALTER TABLE ONLY controle.clientes
    ADD CONSTRAINT clientes_pkey PRIMARY KEY (id);

--
-- Name: dominios dominios_pkey; Type: CONSTRAINT; Schema: controle; Owner: -
--

ALTER TABLE ONLY controle.dominios
    ADD CONSTRAINT dominios_pkey PRIMARY KEY (host);

--
-- Name: roteamento roteamento_pkey; Type: CONSTRAINT; Schema: controle; Owner: -
--

ALTER TABLE ONLY controle.roteamento
    ADD CONSTRAINT roteamento_pkey PRIMARY KEY (cliente_id);

--
-- Name: ad_group_mappings ad_group_mappings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_group_mappings
    ADD CONSTRAINT ad_group_mappings_pkey PRIMARY KEY (id);

--
-- Name: anonymous_consents anonymous_consents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.anonymous_consents
    ADD CONSTRAINT anonymous_consents_pkey PRIMARY KEY (id);

--
-- Name: anonymous_consents anonymous_consents_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.anonymous_consents
    ADD CONSTRAINT anonymous_consents_unique UNIQUE (cliente_id, device_hash, term_version);

--
-- Name: atendimento_apontamentos atendimento_apontamentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_apontamentos
    ADD CONSTRAINT atendimento_apontamentos_pkey PRIMARY KEY (id);

--
-- Name: atendimento_aprovacoes atendimento_aprovacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_aprovacoes
    ADD CONSTRAINT atendimento_aprovacoes_pkey PRIMARY KEY (id);

--
-- Name: atendimento_atribuicoes atendimento_atribuicoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_atribuicoes
    ADD CONSTRAINT atendimento_atribuicoes_pkey PRIMARY KEY (id);

--
-- Name: atendimento_avaliacoes atendimento_avaliacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_avaliacoes
    ADD CONSTRAINT atendimento_avaliacoes_pkey PRIMARY KEY (id);

--
-- Name: atendimento_avaliacoes atendimento_avaliacoes_solicitacao_uq; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_avaliacoes
    ADD CONSTRAINT atendimento_avaliacoes_solicitacao_uq UNIQUE (solicitacao_id);

--
-- Name: atendimento_categorias atendimento_categorias_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_categorias
    ADD CONSTRAINT atendimento_categorias_pkey PRIMARY KEY (id);

--
-- Name: atendimento_comentarios atendimento_comentarios_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_comentarios
    ADD CONSTRAINT atendimento_comentarios_pkey PRIMARY KEY (id);

--
-- Name: atendimento_deflexoes atendimento_deflexoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_deflexoes
    ADD CONSTRAINT atendimento_deflexoes_pkey PRIMARY KEY (usuario_id, artigo_id, dia);

--
-- Name: atendimento_equipe_membros atendimento_equipe_membros_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_equipe_membros
    ADD CONSTRAINT atendimento_equipe_membros_pkey PRIMARY KEY (equipe_id, user_id);

--
-- Name: atendimento_equipes atendimento_equipes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_equipes
    ADD CONSTRAINT atendimento_equipes_pkey PRIMARY KEY (id);

--
-- Name: atendimento_eventos_config atendimento_eventos_config_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_eventos_config
    ADD CONSTRAINT atendimento_eventos_config_pkey PRIMARY KEY (cliente_id, unico);

--
-- Name: atendimento_eventos atendimento_eventos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_eventos
    ADD CONSTRAINT atendimento_eventos_pkey PRIMARY KEY (cliente_id, fingerprint);

--
-- Name: atendimento_evidencias atendimento_evidencias_object_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_evidencias
    ADD CONSTRAINT atendimento_evidencias_object_key_key UNIQUE (object_key);

--
-- Name: atendimento_evidencias atendimento_evidencias_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_evidencias
    ADD CONSTRAINT atendimento_evidencias_pkey PRIMARY KEY (id);

--
-- Name: atendimento_feriados atendimento_feriados_dia_uq; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_feriados
    ADD CONSTRAINT atendimento_feriados_dia_uq UNIQUE NULLS NOT DISTINCT (cliente_id, unidade_id, data);

--
-- Name: atendimento_feriados atendimento_feriados_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_feriados
    ADD CONSTRAINT atendimento_feriados_pkey PRIMARY KEY (id);

--
-- Name: atendimento_ia_sugestoes atendimento_ia_sugestoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ia_sugestoes
    ADD CONSTRAINT atendimento_ia_sugestoes_pkey PRIMARY KEY (id);

--
-- Name: atendimento_importacao atendimento_importacao_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_importacao
    ADD CONSTRAINT atendimento_importacao_pkey PRIMARY KEY (cliente_id, origem, tipo, id_origem);

--
-- Name: atendimento_indicadores_dia atendimento_indicadores_dia_uq; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_indicadores_dia
    ADD CONSTRAINT atendimento_indicadores_dia_uq UNIQUE NULLS NOT DISTINCT (cliente_id, dia, unidade_id);

--
-- Name: atendimento_oferta_etapas atendimento_oferta_etapas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_oferta_etapas
    ADD CONSTRAINT atendimento_oferta_etapas_pkey PRIMARY KEY (oferta_id, ordem);

--
-- Name: atendimento_oferta_tarefas atendimento_oferta_tarefas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_oferta_tarefas
    ADD CONSTRAINT atendimento_oferta_tarefas_pkey PRIMARY KEY (oferta_id, ordem);

--
-- Name: atendimento_ofertas atendimento_ofertas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ofertas
    ADD CONSTRAINT atendimento_ofertas_pkey PRIMARY KEY (id);

--
-- Name: atendimento_passagens atendimento_passagens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_passagens
    ADD CONSTRAINT atendimento_passagens_pkey PRIMARY KEY (id);

--
-- Name: atendimento_politicas atendimento_politicas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_politicas
    ADD CONSTRAINT atendimento_politicas_pkey PRIMARY KEY (id);

--
-- Name: atendimento_politicas atendimento_politicas_unidade_uq; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_politicas
    ADD CONSTRAINT atendimento_politicas_unidade_uq UNIQUE NULLS NOT DISTINCT (cliente_id, unidade_id);

--
-- Name: atendimento_recorrencia_aberturas atendimento_recorrencia_aberturas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_recorrencia_aberturas
    ADD CONSTRAINT atendimento_recorrencia_aberturas_pkey PRIMARY KEY (recorrencia_id, ano, mes);

--
-- Name: atendimento_recorrencias atendimento_recorrencias_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_recorrencias
    ADD CONSTRAINT atendimento_recorrencias_pkey PRIMARY KEY (id);

--
-- Name: atendimento_regras atendimento_regras_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_regras
    ADD CONSTRAINT atendimento_regras_pkey PRIMARY KEY (id);

--
-- Name: atendimento_respostas atendimento_respostas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_respostas
    ADD CONSTRAINT atendimento_respostas_pkey PRIMARY KEY (oferta_id);

--
-- Name: atendimento_slas atendimento_slas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_slas
    ADD CONSTRAINT atendimento_slas_pkey PRIMARY KEY (id);

--
-- Name: atendimento_solicitacoes atendimento_solicitacoes_numero_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_solicitacoes
    ADD CONSTRAINT atendimento_solicitacoes_numero_key UNIQUE (cliente_id, numero);

--
-- Name: atendimento_solicitacoes atendimento_solicitacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_solicitacoes
    ADD CONSTRAINT atendimento_solicitacoes_pkey PRIMARY KEY (id);

--
-- Name: atendimento_tarefas atendimento_tarefas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_tarefas
    ADD CONSTRAINT atendimento_tarefas_pkey PRIMARY KEY (id);

--
-- Name: atendimento_tarefas atendimento_tarefas_solicitacao_id_ordem_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_tarefas
    ADD CONSTRAINT atendimento_tarefas_solicitacao_id_ordem_key UNIQUE (solicitacao_id, ordem);

--
-- Name: atendimento_visitas atendimento_visitas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_visitas
    ADD CONSTRAINT atendimento_visitas_pkey PRIMARY KEY (id);

--
-- Name: atendimento_whatsapp_mensagens atendimento_whatsapp_mensagens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_whatsapp_mensagens
    ADD CONSTRAINT atendimento_whatsapp_mensagens_pkey PRIMARY KEY (message_id);

--
-- Name: atendimento_whatsapp_roteiro atendimento_whatsapp_roteiro_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_whatsapp_roteiro
    ADD CONSTRAINT atendimento_whatsapp_roteiro_pkey PRIMARY KEY (usuario_id);

--
-- Name: atendimento_xla atendimento_xla_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_xla
    ADD CONSTRAINT atendimento_xla_pkey PRIMARY KEY (id);

--
-- Name: ativo_relacoes ativo_relacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativo_relacoes
    ADD CONSTRAINT ativo_relacoes_pkey PRIMARY KEY (id);

--
-- Name: ativo_relacoes ativo_relacoes_uq; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativo_relacoes
    ADD CONSTRAINT ativo_relacoes_uq UNIQUE (origem_id, destino_id, tipo);

--
-- Name: ativos_credenciais ativos_credenciais_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativos_credenciais
    ADD CONSTRAINT ativos_credenciais_pkey PRIMARY KEY (id);

--
-- Name: ativos_credenciais ativos_credenciais_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativos_credenciais
    ADD CONSTRAINT ativos_credenciais_token_hash_key UNIQUE (token_hash);

--
-- Name: ativos ativos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativos
    ADD CONSTRAINT ativos_pkey PRIMARY KEY (id);

--
-- Name: audit_logs audit_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);

--
-- Name: audit_worm_exports audit_worm_exports_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_worm_exports
    ADD CONSTRAINT audit_worm_exports_pkey PRIMARY KEY (day);

--
-- Name: blog_post_publico blog_post_publico_unico; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_post_publico
    ADD CONSTRAINT blog_post_publico_unico UNIQUE NULLS NOT DISTINCT (post_id, entidade_id, unidade_id);

--
-- Name: blog_posts blog_posts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_posts
    ADD CONSTRAINT blog_posts_pkey PRIMARY KEY (id);

--
-- Name: blog_posts blog_posts_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_posts
    ADD CONSTRAINT blog_posts_slug_key UNIQUE (cliente_id, slug);

--
-- Name: branding_settings branding_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.branding_settings
    ADD CONSTRAINT branding_settings_pkey PRIMARY KEY (cliente_id, id);

--
-- Name: calendar_event_publico calendar_event_publico_unico; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_event_publico
    ADD CONSTRAINT calendar_event_publico_unico UNIQUE NULLS NOT DISTINCT (event_id, entidade_id, unidade_id);

--
-- Name: calendar_events calendar_events_no_room_overlap; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_events
    ADD CONSTRAINT calendar_events_no_room_overlap EXCLUDE USING gist (room_id WITH =, tstzrange(starts_at, ends_at, '[)'::text) WITH &&) WHERE (((room_id IS NOT NULL) AND (status = 'confirmed'::text)));

--
-- Name: calendar_events calendar_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_events
    ADD CONSTRAINT calendar_events_pkey PRIMARY KEY (id);

--
-- Name: calendar_rooms calendar_rooms_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_rooms
    ADD CONSTRAINT calendar_rooms_name_key UNIQUE (cliente_id, name);

--
-- Name: calendar_rooms calendar_rooms_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_rooms
    ADD CONSTRAINT calendar_rooms_pkey PRIMARY KEY (id);

--
-- Name: canais_email canais_email_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canais_email
    ADD CONSTRAINT canais_email_pkey PRIMARY KEY (cliente_id, id);

--
-- Name: canais_whatsapp canais_whatsapp_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canais_whatsapp
    ADD CONSTRAINT canais_whatsapp_pkey PRIMARY KEY (cliente_id, id);

--
-- Name: catalog_services catalog_services_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.catalog_services
    ADD CONSTRAINT catalog_services_pkey PRIMARY KEY (id);

--
-- Name: catalog_services catalog_services_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.catalog_services
    ADD CONSTRAINT catalog_services_slug_key UNIQUE (cliente_id, slug);

--
-- Name: cofre_administra cofre_administra_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_administra
    ADD CONSTRAINT cofre_administra_pkey PRIMARY KEY (painel_id, maquina_id);

--
-- Name: cofre_pasta_membros cofre_pasta_membros_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_pasta_membros
    ADD CONSTRAINT cofre_pasta_membros_pkey PRIMARY KEY (pasta_id, usuario_id);

--
-- Name: cofre_pastas cofre_pastas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_pastas
    ADD CONSTRAINT cofre_pastas_pkey PRIMARY KEY (id);

--
-- Name: cofre_retiradas cofre_retiradas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_retiradas
    ADD CONSTRAINT cofre_retiradas_pkey PRIMARY KEY (id);

--
-- Name: cofre_segredos cofre_segredos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_segredos
    ADD CONSTRAINT cofre_segredos_pkey PRIMARY KEY (id);

--
-- Name: contact_messages contact_messages_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contact_messages
    ADD CONSTRAINT contact_messages_pkey PRIMARY KEY (id);

--
-- Name: contact_messages contact_messages_protocol_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contact_messages
    ADD CONSTRAINT contact_messages_protocol_key UNIQUE (cliente_id, protocol);

--
-- Name: contratos_contratos contratos_contratos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_contratos
    ADD CONSTRAINT contratos_contratos_pkey PRIMARY KEY (id);

--
-- Name: contratos_fornecedores contratos_fornecedores_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_fornecedores
    ADD CONSTRAINT contratos_fornecedores_pkey PRIMARY KEY (id);

--
-- Name: contratos_licencas contratos_licencas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_licencas
    ADD CONSTRAINT contratos_licencas_pkey PRIMARY KEY (id);

--
-- Name: correio_recebidos correio_recebidos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.correio_recebidos
    ADD CONSTRAINT correio_recebidos_pkey PRIMARY KEY (message_id);

--
-- Name: data_subject_requests data_subject_requests_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.data_subject_requests
    ADD CONSTRAINT data_subject_requests_pkey PRIMARY KEY (id);

--
-- Name: departamentos departamentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.departamentos
    ADD CONSTRAINT departamentos_pkey PRIMARY KEY (id);

--
-- Name: directory_profiles directory_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.directory_profiles
    ADD CONSTRAINT directory_profiles_pkey PRIMARY KEY (user_id);

--
-- Name: egress_deliveries egress_deliveries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.egress_deliveries
    ADD CONSTRAINT egress_deliveries_pkey PRIMARY KEY (id);

--
-- Name: egress_targets egress_targets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.egress_targets
    ADD CONSTRAINT egress_targets_pkey PRIMARY KEY (id);

--
-- Name: entidades entidades_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.entidades
    ADD CONSTRAINT entidades_pkey PRIMARY KEY (id);

--
-- Name: entidades entidades_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.entidades
    ADD CONSTRAINT entidades_slug_key UNIQUE (cliente_id, slug);

--
-- Name: example_items example_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.example_items
    ADD CONSTRAINT example_items_pkey PRIMARY KEY (id);

--
-- Name: fazenda_pecas fazenda_pecas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_pecas
    ADD CONSTRAINT fazenda_pecas_pkey PRIMARY KEY (processo_id, tipo);

--
-- Name: fazenda_processos fazenda_processos_ano_seq_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_processos
    ADD CONSTRAINT fazenda_processos_ano_seq_key UNIQUE (cliente_id, ano, seq);

--
-- Name: fazenda_processos fazenda_processos_codigo_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_processos
    ADD CONSTRAINT fazenda_processos_codigo_key UNIQUE (cliente_id, codigo);

--
-- Name: fazenda_processos fazenda_processos_numero_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_processos
    ADD CONSTRAINT fazenda_processos_numero_key UNIQUE (cliente_id, numero);

--
-- Name: fazenda_processos fazenda_processos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_processos
    ADD CONSTRAINT fazenda_processos_pkey PRIMARY KEY (id);

--
-- Name: feature_flags feature_flags_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.feature_flags
    ADD CONSTRAINT feature_flags_pkey PRIMARY KEY (key);

--
-- Name: files_folder_acl files_folder_acl_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_folder_acl
    ADD CONSTRAINT files_folder_acl_pkey PRIMARY KEY (folder_id, subject_type, subject);

--
-- Name: files_folders files_folders_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_folders
    ADD CONSTRAINT files_folders_pkey PRIMARY KEY (id);

--
-- Name: files_objects files_objects_object_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_objects
    ADD CONSTRAINT files_objects_object_key_key UNIQUE (object_key);

--
-- Name: files_objects files_objects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_objects
    ADD CONSTRAINT files_objects_pkey PRIMARY KEY (id);

--
-- Name: ia_conexoes ia_conexoes_nome_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ia_conexoes
    ADD CONSTRAINT ia_conexoes_nome_key UNIQUE (cliente_id, nome);

--
-- Name: ia_conexoes ia_conexoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ia_conexoes
    ADD CONSTRAINT ia_conexoes_pkey PRIMARY KEY (id);

--
-- Name: ia_uso ia_uso_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ia_uso
    ADD CONSTRAINT ia_uso_pkey PRIMARY KEY (cliente_id, funcao);

--
-- Name: iam_sso_sincronizacoes iam_sso_sincronizacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_sso_sincronizacoes
    ADD CONSTRAINT iam_sso_sincronizacoes_pkey PRIMARY KEY (id);

--
-- Name: idempotency_keys idempotency_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.idempotency_keys
    ADD CONSTRAINT idempotency_keys_pkey PRIMARY KEY (key);

--
-- Name: integracoes_conexoes integracoes_conexoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_conexoes
    ADD CONSTRAINT integracoes_conexoes_pkey PRIMARY KEY (id);

--
-- Name: integracoes_conexoes integracoes_conexoes_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_conexoes
    ADD CONSTRAINT integracoes_conexoes_token_hash_key UNIQUE (token_hash);

--
-- Name: integracoes_depara integracoes_depara_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_depara
    ADD CONSTRAINT integracoes_depara_pkey PRIMARY KEY (conexao_id, secretaria, categoria);

--
-- Name: integracoes_itens integracoes_itens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_itens
    ADD CONSTRAINT integracoes_itens_pkey PRIMARY KEY (conexao_id, tipo, id_origem);

--
-- Name: integracoes_tarefas integracoes_tarefas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_tarefas
    ADD CONSTRAINT integracoes_tarefas_pkey PRIMARY KEY (id);

--
-- Name: integrations integrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integrations
    ADD CONSTRAINT integrations_pkey PRIMARY KEY (id);

--
-- Name: jobs jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.jobs
    ADD CONSTRAINT jobs_pkey PRIMARY KEY (id);

--
-- Name: keycloak_settings keycloak_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.keycloak_settings
    ADD CONSTRAINT keycloak_settings_pkey PRIMARY KEY (id);

--
-- Name: mercurio_messages mercurio_messages_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_messages
    ADD CONSTRAINT mercurio_messages_pkey PRIMARY KEY (id);

--
-- Name: mercurio_reads mercurio_reads_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_reads
    ADD CONSTRAINT mercurio_reads_pkey PRIMARY KEY (room_id, user_id);

--
-- Name: mercurio_room_members mercurio_room_members_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_room_members
    ADD CONSTRAINT mercurio_room_members_pkey PRIMARY KEY (room_id, user_id);

--
-- Name: mercurio_rooms mercurio_rooms_dm_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_rooms
    ADD CONSTRAINT mercurio_rooms_dm_key_key UNIQUE (dm_key);

--
-- Name: mercurio_rooms mercurio_rooms_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_rooms
    ADD CONSTRAINT mercurio_rooms_pkey PRIMARY KEY (id);

--
-- Name: mudanca_congelamentos mudanca_congelamentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudanca_congelamentos
    ADD CONSTRAINT mudanca_congelamentos_pkey PRIMARY KEY (id);

--
-- Name: mudancas_aprovacoes mudancas_aprovacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas_aprovacoes
    ADD CONSTRAINT mudancas_aprovacoes_pkey PRIMARY KEY (id);

--
-- Name: mudancas mudancas_numero_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas
    ADD CONSTRAINT mudancas_numero_key UNIQUE (cliente_id, numero);

--
-- Name: mudancas mudancas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas
    ADD CONSTRAINT mudancas_pkey PRIMARY KEY (id);

--
-- Name: mudancas_vinculos mudancas_vinculos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas_vinculos
    ADD CONSTRAINT mudancas_vinculos_pkey PRIMARY KEY (mudanca_id, tipo, alvo_id);

--
-- Name: notificacoes notificacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notificacoes
    ADD CONSTRAINT notificacoes_pkey PRIMARY KEY (id);

--
-- Name: notificacoes_preferencias notificacoes_preferencias_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notificacoes_preferencias
    ADD CONSTRAINT notificacoes_preferencias_pkey PRIMARY KEY (user_id, modulo);

--
-- Name: numeracao numeracao_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.numeracao
    ADD CONSTRAINT numeracao_pkey PRIMARY KEY (cliente_id, entidade_id, serie, exercicio);

--
-- Name: ocorrencias_atualizacoes ocorrencias_atualizacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ocorrencias_atualizacoes
    ADD CONSTRAINT ocorrencias_atualizacoes_pkey PRIMARY KEY (id);

--
-- Name: ocorrencias ocorrencias_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ocorrencias
    ADD CONSTRAINT ocorrencias_pkey PRIMARY KEY (id);

--
-- Name: outbox_events outbox_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.outbox_events
    ADD CONSTRAINT outbox_events_pkey PRIMARY KEY (id);

--
-- Name: perfis perfis_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.perfis
    ADD CONSTRAINT perfis_pkey PRIMARY KEY (id);

--
-- Name: perfis perfis_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.perfis
    ADD CONSTRAINT perfis_slug_key UNIQUE (cliente_id, slug);

--
-- Name: problemas_ativos problemas_ativos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas_ativos
    ADD CONSTRAINT problemas_ativos_pkey PRIMARY KEY (problema_id, ativo_id);

--
-- Name: problemas_incidentes problemas_incidentes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas_incidentes
    ADD CONSTRAINT problemas_incidentes_pkey PRIMARY KEY (problema_id, solicitacao_id);

--
-- Name: problemas problemas_numero_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas
    ADD CONSTRAINT problemas_numero_key UNIQUE (cliente_id, numero);

--
-- Name: problemas problemas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas
    ADD CONSTRAINT problemas_pkey PRIMARY KEY (id);

--
-- Name: processed_events processed_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.processed_events
    ADD CONSTRAINT processed_events_pkey PRIMARY KEY (consumer, event_id);

--
-- Name: produtos produtos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.produtos
    ADD CONSTRAINT produtos_pkey PRIMARY KEY (id);

--
-- Name: projetos_apontamentos projetos_apontamentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_apontamentos
    ADD CONSTRAINT projetos_apontamentos_pkey PRIMARY KEY (id);

--
-- Name: projetos_cancelamentos projetos_cancelamentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_cancelamentos
    ADD CONSTRAINT projetos_cancelamentos_pkey PRIMARY KEY (id);

--
-- Name: projetos_carta projetos_carta_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_carta
    ADD CONSTRAINT projetos_carta_pkey PRIMARY KEY (projeto_id);

--
-- Name: projetos_participantes projetos_participantes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_participantes
    ADD CONSTRAINT projetos_participantes_pkey PRIMARY KEY (projeto_id, user_id);

--
-- Name: projetos projetos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos
    ADD CONSTRAINT projetos_pkey PRIMARY KEY (id);

--
-- Name: projetos_reaberturas projetos_reaberturas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_reaberturas
    ADD CONSTRAINT projetos_reaberturas_pkey PRIMARY KEY (id);

--
-- Name: projetos_tarefa_anexos projetos_tarefa_anexos_object_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_anexos
    ADD CONSTRAINT projetos_tarefa_anexos_object_key_key UNIQUE (object_key);

--
-- Name: projetos_tarefa_anexos projetos_tarefa_anexos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_anexos
    ADD CONSTRAINT projetos_tarefa_anexos_pkey PRIMARY KEY (id);

--
-- Name: projetos_tarefa_atualizacoes projetos_tarefa_atualizacoes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_atualizacoes
    ADD CONSTRAINT projetos_tarefa_atualizacoes_pkey PRIMARY KEY (id);

--
-- Name: projetos_tarefa_movimentos projetos_tarefa_movimentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_movimentos
    ADD CONSTRAINT projetos_tarefa_movimentos_pkey PRIMARY KEY (id);

--
-- Name: projetos_tarefa_pessoas projetos_tarefa_pessoas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_pessoas
    ADD CONSTRAINT projetos_tarefa_pessoas_pkey PRIMARY KEY (tarefa_id, user_id);

--
-- Name: projetos_tarefas projetos_tarefas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefas
    ADD CONSTRAINT projetos_tarefas_pkey PRIMARY KEY (id);

--
-- Name: projetos_vinculos projetos_vinculos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_vinculos
    ADD CONSTRAINT projetos_vinculos_pkey PRIMARY KEY (id);

--
-- Name: projetos_vinculos projetos_vinculos_projeto_id_tipo_alvo_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_vinculos
    ADD CONSTRAINT projetos_vinculos_projeto_id_tipo_alvo_id_key UNIQUE (projeto_id, tipo, alvo_id);

--
-- Name: protocolos_agendamentos protocolos_agendamentos_pedido_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_agendamentos
    ADD CONSTRAINT protocolos_agendamentos_pedido_key UNIQUE (pedido_id);

--
-- Name: protocolos_agendamentos protocolos_agendamentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_agendamentos
    ADD CONSTRAINT protocolos_agendamentos_pkey PRIMARY KEY (id);

--
-- Name: protocolos_faltas protocolos_faltas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_faltas
    ADD CONSTRAINT protocolos_faltas_pkey PRIMARY KEY (cliente_id, cpf);

--
-- Name: protocolos_feriados protocolos_feriados_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_feriados
    ADD CONSTRAINT protocolos_feriados_pkey PRIMARY KEY (cliente_id, data);

--
-- Name: protocolos_formularios protocolos_formularios_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_formularios
    ADD CONSTRAINT protocolos_formularios_pkey PRIMARY KEY (id);

--
-- Name: protocolos_historico protocolos_historico_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_historico
    ADD CONSTRAINT protocolos_historico_pkey PRIMARY KEY (id);

--
-- Name: protocolos_pedidos protocolos_pedidos_numero_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_pedidos
    ADD CONSTRAINT protocolos_pedidos_numero_key UNIQUE (cliente_id, numero);

--
-- Name: protocolos_pedidos protocolos_pedidos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_pedidos
    ADD CONSTRAINT protocolos_pedidos_pkey PRIMARY KEY (id);

--
-- Name: protocolos_responsaveis protocolos_responsaveis_cpf_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_responsaveis
    ADD CONSTRAINT protocolos_responsaveis_cpf_key UNIQUE (cliente_id, cpf);

--
-- Name: protocolos_responsaveis protocolos_responsaveis_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_responsaveis
    ADD CONSTRAINT protocolos_responsaveis_pkey PRIMARY KEY (id);

--
-- Name: protocolos_servicos protocolos_servicos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_servicos
    ADD CONSTRAINT protocolos_servicos_pkey PRIMARY KEY (id);

--
-- Name: quadro_colunas quadro_colunas_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quadro_colunas
    ADD CONSTRAINT quadro_colunas_pkey PRIMARY KEY (cliente_id, quadro, chave);

--
-- Name: quadro_passagens quadro_passagens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quadro_passagens
    ADD CONSTRAINT quadro_passagens_pkey PRIMARY KEY (cliente_id, quadro, de, para);

--
-- Name: rate_limit_buckets rate_limit_buckets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.rate_limit_buckets
    ADD CONSTRAINT rate_limit_buckets_pkey PRIMARY KEY (bucket, key);

--
-- Name: riscos riscos_codigo_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.riscos
    ADD CONSTRAINT riscos_codigo_key UNIQUE (cliente_id, codigo);

--
-- Name: riscos riscos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.riscos
    ADD CONSTRAINT riscos_pkey PRIMARY KEY (id);

--
-- Name: signum_challenges signum_challenges_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_challenges
    ADD CONSTRAINT signum_challenges_pkey PRIMARY KEY (id);

--
-- Name: signum_envelopes signum_envelopes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_envelopes
    ADD CONSTRAINT signum_envelopes_pkey PRIMARY KEY (id);

--
-- Name: signum_signers signum_signers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_signers
    ADD CONSTRAINT signum_signers_pkey PRIMARY KEY (id);

--
-- Name: system_modules system_modules_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.system_modules
    ADD CONSTRAINT system_modules_pkey PRIMARY KEY (key);

--
-- Name: tramite_acessos tramite_acessos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_acessos
    ADD CONSTRAINT tramite_acessos_pkey PRIMARY KEY (processo_id, user_id);

--
-- Name: tramite_documentos tramite_documentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_documentos
    ADD CONSTRAINT tramite_documentos_pkey PRIMARY KEY (id);

--
-- Name: tramite_movimentos tramite_movimentos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_movimentos
    ADD CONSTRAINT tramite_movimentos_pkey PRIMARY KEY (id);

--
-- Name: tramite_processos tramite_processos_numero_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_processos
    ADD CONSTRAINT tramite_processos_numero_key UNIQUE (cliente_id, numero);

--
-- Name: tramite_processos tramite_processos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_processos
    ADD CONSTRAINT tramite_processos_pkey PRIMARY KEY (id);

--
-- Name: tramite_tipos tramite_tipos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_tipos
    ADD CONSTRAINT tramite_tipos_pkey PRIMARY KEY (id);

--
-- Name: tramite_tipos tramite_tipos_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_tipos
    ADD CONSTRAINT tramite_tipos_slug_key UNIQUE (cliente_id, slug);

--
-- Name: unidades unidades_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.unidades
    ADD CONSTRAINT unidades_pkey PRIMARY KEY (id);

--
-- Name: departamentos uq_departamentos_unidade_slug; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.departamentos
    ADD CONSTRAINT uq_departamentos_unidade_slug UNIQUE (unidade_id, slug);

--
-- Name: egress_deliveries uq_egress_deliveries_target_event; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.egress_deliveries
    ADD CONSTRAINT uq_egress_deliveries_target_event UNIQUE (target_id, event_id);

--
-- Name: notificacoes uq_notificacoes_chave; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notificacoes
    ADD CONSTRAINT uq_notificacoes_chave UNIQUE (user_id, chave);

--
-- Name: signum_signers uq_signum_signers_envelope_user; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_signers
    ADD CONSTRAINT uq_signum_signers_envelope_user UNIQUE (envelope_id, user_id);

--
-- Name: unidades uq_unidades_entidade_slug; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.unidades
    ADD CONSTRAINT uq_unidades_entidade_slug UNIQUE (entidade_id, slug);

--
-- Name: wiki_revisions uq_wiki_revisions_page_version; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_revisions
    ADD CONSTRAINT uq_wiki_revisions_page_version UNIQUE (page_id, version);

--
-- Name: user_consents user_consents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_consents
    ADD CONSTRAINT user_consents_pkey PRIMARY KEY (id);

--
-- Name: user_consents user_consents_version_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_consents
    ADD CONSTRAINT user_consents_version_unique UNIQUE (user_id, term_version);

--
-- Name: user_scopes user_scopes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_scopes
    ADD CONSTRAINT user_scopes_pkey PRIMARY KEY (id);

--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);

--
-- Name: wiki_page_publico wiki_page_publico_unico; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_page_publico
    ADD CONSTRAINT wiki_page_publico_unico UNIQUE NULLS NOT DISTINCT (page_id, entidade_id, unidade_id);

--
-- Name: wiki_pages wiki_pages_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_pages
    ADD CONSTRAINT wiki_pages_pkey PRIMARY KEY (id);

--
-- Name: wiki_pages wiki_pages_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_pages
    ADD CONSTRAINT wiki_pages_slug_key UNIQUE (cliente_id, slug);

--
-- Name: wiki_revisions wiki_revisions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_revisions
    ADD CONSTRAINT wiki_revisions_pkey PRIMARY KEY (id);

--
-- Name: dominios_cliente_idx; Type: INDEX; Schema: controle; Owner: -
--

CREATE INDEX dominios_cliente_idx ON controle.dominios USING btree (cliente_id);

--
-- Name: atendimento_aprovacoes_solicitacao_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_aprovacoes_solicitacao_idx ON public.atendimento_aprovacoes USING btree (solicitacao_id, created_at);

--
-- Name: atendimento_atribuicoes_aberta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX atendimento_atribuicoes_aberta_idx ON public.atendimento_atribuicoes USING btree (solicitacao_id) WHERE (fim IS NULL);

--
-- Name: atendimento_atribuicoes_equipe_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_atribuicoes_equipe_idx ON public.atendimento_atribuicoes USING btree (equipe_id, inicio);

--
-- Name: atendimento_avaliacoes_created_at_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_avaliacoes_created_at_idx ON public.atendimento_avaliacoes USING btree (created_at DESC);

--
-- Name: atendimento_categorias_nome; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX atendimento_categorias_nome ON public.atendimento_categorias USING btree (cliente_id, lower(btrim(nome)));

--
-- Name: atendimento_deflexoes_dia_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_deflexoes_dia_idx ON public.atendimento_deflexoes USING btree (dia);

--
-- Name: atendimento_ia_sugestoes_created_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_ia_sugestoes_created_idx ON public.atendimento_ia_sugestoes USING btree (created_at);

--
-- Name: atendimento_ia_sugestoes_solicitacao_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_ia_sugestoes_solicitacao_idx ON public.atendimento_ia_sugestoes USING btree (solicitacao_id, created_at DESC);

--
-- Name: atendimento_indicadores_dia_dia_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_indicadores_dia_dia_idx ON public.atendimento_indicadores_dia USING btree (dia);

--
-- Name: atendimento_ofertas_categoria; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_ofertas_categoria ON public.atendimento_ofertas USING btree (categoria_id);

--
-- Name: atendimento_regras_unidade_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_regras_unidade_idx ON public.atendimento_regras USING btree (unidade_id, ordem, id);

--
-- Name: atendimento_solicitacoes_contrato_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_solicitacoes_contrato_idx ON public.atendimento_solicitacoes USING btree (contrato_apoio_id, created_at) WHERE (contrato_apoio_id IS NOT NULL);

--
-- Name: atendimento_tarefas_equipe_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX atendimento_tarefas_equipe_idx ON public.atendimento_tarefas USING btree (equipe_id, created_at);

--
-- Name: cofre_administra_maquina_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX cofre_administra_maquina_id_idx ON public.cofre_administra USING btree (maquina_id);

--
-- Name: cofre_retiradas_aberta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX cofre_retiradas_aberta_idx ON public.cofre_retiradas USING btree (segredo_id) WHERE (devolvida_em IS NULL);

--
-- Name: cofre_segredos_pasta_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX cofre_segredos_pasta_idx ON public.cofre_segredos USING btree (pasta_id);

--
-- Name: cofre_segredos_proxima_rotacao_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX cofre_segredos_proxima_rotacao_idx ON public.cofre_segredos USING btree (proxima_rotacao) WHERE (rotaciona AND (NOT rotacao_pendente) AND (proxima_rotacao IS NOT NULL));

--
-- Name: cofre_segredos_unidade_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX cofre_segredos_unidade_id_idx ON public.cofre_segredos USING btree (unidade_id);

--
-- Name: contratos_contratos_fim_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX contratos_contratos_fim_idx ON public.contratos_contratos USING btree (fim);

--
-- Name: contratos_licencas_fim_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX contratos_licencas_fim_idx ON public.contratos_licencas USING btree (fim);

--
-- Name: fazenda_processos_titular_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX fazenda_processos_titular_idx ON public.fazenda_processos USING btree (titular, recibo_em);

--
-- Name: iam_sso_sincronizacoes_recentes; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX iam_sso_sincronizacoes_recentes ON public.iam_sso_sincronizacoes USING btree (iniciada_em DESC);

--
-- Name: idx_ad_group_mappings_group; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ad_group_mappings_group ON public.ad_group_mappings USING btree (lower(ad_group));

--
-- Name: idx_anonymous_consents_accepted_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_anonymous_consents_accepted_at ON public.anonymous_consents USING btree (accepted_at DESC);

--
-- Name: idx_atendimento_apontamentos_data; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_apontamentos_data ON public.atendimento_apontamentos USING btree (data_apontamento);

--
-- Name: idx_atendimento_apontamentos_solic; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_apontamentos_solic ON public.atendimento_apontamentos USING btree (solicitacao_id);

--
-- Name: idx_atendimento_comentarios_solicitacao; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_comentarios_solicitacao ON public.atendimento_comentarios USING btree (solicitacao_id, created_at);

--
-- Name: idx_atendimento_equipes_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_equipes_unidade ON public.atendimento_equipes USING btree (unidade_id);

--
-- Name: idx_atendimento_evidencias_visita; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_evidencias_visita ON public.atendimento_evidencias USING btree (visita_id, created_at);

--
-- Name: idx_atendimento_feriados_data; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_feriados_data ON public.atendimento_feriados USING btree (data);

--
-- Name: idx_atendimento_ofertas_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_ofertas_unidade ON public.atendimento_ofertas USING btree (unidade_id);

--
-- Name: idx_atendimento_passagens_solicitacao; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_passagens_solicitacao ON public.atendimento_passagens USING btree (solicitacao_id, em);

--
-- Name: idx_atendimento_solicitacoes_abertas; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_abertas ON public.atendimento_solicitacoes USING btree (estado, updated_at DESC, id) WHERE ((estado <> 'encerrado'::text) AND (estado <> 'cancelado'::text));

--
-- Name: idx_atendimento_solicitacoes_ativo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_ativo ON public.atendimento_solicitacoes USING btree (ativo_id, created_at DESC) WHERE (ativo_id IS NOT NULL);

--
-- Name: idx_atendimento_solicitacoes_descricao_trgm; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_descricao_trgm ON public.atendimento_solicitacoes USING gin (descricao public.gin_trgm_ops);

--
-- Name: idx_atendimento_solicitacoes_fila; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_fila ON public.atendimento_solicitacoes USING btree (unidade_id, estado, created_at);

--
-- Name: idx_atendimento_solicitacoes_pai; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_pai ON public.atendimento_solicitacoes USING btree (incidente_pai_id);

--
-- Name: idx_atendimento_solicitacoes_prazo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_prazo ON public.atendimento_solicitacoes USING btree (estado) WHERE ((prioridade IS NOT NULL) AND (estado = ANY (ARRAY['aberto'::text, 'em_atendimento'::text])));

--
-- Name: idx_atendimento_solicitacoes_responsavel; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_responsavel ON public.atendimento_solicitacoes USING btree (responsavel_id, estado) WHERE (responsavel_id IS NOT NULL);

--
-- Name: idx_atendimento_solicitacoes_solicitante; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_solicitante ON public.atendimento_solicitacoes USING btree (solicitante_id, created_at DESC);

--
-- Name: idx_atendimento_solicitacoes_titulo_trgm; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_solicitacoes_titulo_trgm ON public.atendimento_solicitacoes USING gin (titulo public.gin_trgm_ops);

--
-- Name: idx_atendimento_visitas_andamento; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_visitas_andamento ON public.atendimento_visitas USING btree (estado) WHERE (estado = 'em_andamento'::text);

--
-- Name: idx_atendimento_visitas_expira; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_visitas_expira ON public.atendimento_visitas USING btree (localizacao_expira_em) WHERE ((inicio_lat IS NOT NULL) OR (fim_lat IS NOT NULL) OR (destino_lat IS NOT NULL));

--
-- Name: idx_atendimento_visitas_solicitacao; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_atendimento_visitas_solicitacao ON public.atendimento_visitas USING btree (solicitacao_id, inicio_em);

--
-- Name: idx_ativos_produto; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ativos_produto ON public.ativos USING btree (produto_id) WHERE (produto_id IS NOT NULL);

--
-- Name: idx_ativos_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ativos_unidade ON public.ativos USING btree (unidade_id, nome);

--
-- Name: idx_audit_logs_action; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_action ON public.audit_logs USING btree (action);

--
-- Name: idx_audit_logs_actor_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_actor_id ON public.audit_logs USING btree (actor_id);

--
-- Name: idx_audit_logs_cliente_chain_pos; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_audit_logs_cliente_chain_pos ON public.audit_logs USING btree (cliente_id, chain_pos);

--
-- Name: idx_audit_logs_correlation_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_correlation_id ON public.audit_logs USING btree (correlation_id);

--
-- Name: idx_audit_logs_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_created_at ON public.audit_logs USING btree (created_at DESC);

--
-- Name: idx_audit_logs_resource; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_resource ON public.audit_logs USING btree (resource_type, resource_id);

--
-- Name: idx_audit_worm_exports_exported_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_worm_exports_exported_at ON public.audit_worm_exports USING btree (exported_at DESC);

--
-- Name: idx_blog_posts_search; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_blog_posts_search ON public.blog_posts USING gin (search);

--
-- Name: idx_blog_posts_status_published; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_blog_posts_status_published ON public.blog_posts USING btree (status, published_at DESC);

--
-- Name: idx_blog_posts_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_blog_posts_unidade ON public.blog_posts USING btree (unidade_id) WHERE (unidade_id IS NOT NULL);

--
-- Name: idx_calendar_events_organizer; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_calendar_events_organizer ON public.calendar_events USING btree (organizer_id);

--
-- Name: idx_calendar_events_range; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_calendar_events_range ON public.calendar_events USING gist (tstzrange(starts_at, ends_at, '[)'::text));

--
-- Name: idx_calendar_rooms_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_calendar_rooms_unidade ON public.calendar_rooms USING btree (unidade_id) WHERE (unidade_id IS NOT NULL);

--
-- Name: idx_catalog_services_search; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_catalog_services_search ON public.catalog_services USING gin (search);

--
-- Name: idx_catalog_services_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_catalog_services_status ON public.catalog_services USING btree (status, category, "position");

--
-- Name: idx_contact_messages_status_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_contact_messages_status_created ON public.contact_messages USING btree (status, created_at DESC);

--
-- Name: idx_contact_messages_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_contact_messages_unidade ON public.contact_messages USING btree (unidade_id, created_at DESC) WHERE (unidade_id IS NOT NULL);

--
-- Name: idx_data_subject_requests_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_data_subject_requests_created_at ON public.data_subject_requests USING btree (created_at DESC);

--
-- Name: idx_data_subject_requests_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_data_subject_requests_status ON public.data_subject_requests USING btree (status) WHERE (status = ANY (ARRAY['pending'::text, 'processing'::text]));

--
-- Name: idx_data_subject_requests_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_data_subject_requests_user_id ON public.data_subject_requests USING btree (user_id);

--
-- Name: idx_departamentos_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_departamentos_unidade ON public.departamentos USING btree (unidade_id);

--
-- Name: idx_directory_profiles_departamento; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_directory_profiles_departamento ON public.directory_profiles USING btree (departamento_id);

--
-- Name: idx_directory_profiles_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_directory_profiles_unidade ON public.directory_profiles USING btree (unidade_id);

--
-- Name: idx_egress_deliveries_due; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_egress_deliveries_due ON public.egress_deliveries USING btree (next_attempt_at) WHERE (status = ANY (ARRAY['pending'::text, 'failed'::text]));

--
-- Name: idx_egress_deliveries_target_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_egress_deliveries_target_created ON public.egress_deliveries USING btree (target_id, created_at DESC);

--
-- Name: idx_example_items_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_example_items_created_at ON public.example_items USING btree (created_at DESC);

--
-- Name: idx_files_folders_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_files_folders_unidade ON public.files_folders USING btree (unidade_id) WHERE (unidade_id IS NOT NULL);

--
-- Name: idx_files_objects_folder; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_files_objects_folder ON public.files_objects USING btree (folder_id, name);

--
-- Name: idx_files_objects_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_files_objects_pending ON public.files_objects USING btree (created_at) WHERE (status = 'pending'::text);

--
-- Name: idx_files_objects_search; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_files_objects_search ON public.files_objects USING gin (search);

--
-- Name: idx_idempotency_keys_updated_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_idempotency_keys_updated_at ON public.idempotency_keys USING btree (updated_at);

--
-- Name: idx_integrations_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_integrations_key ON public.integrations USING btree (key);

--
-- Name: idx_integrations_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_integrations_type ON public.integrations USING btree (type);

--
-- Name: idx_jobs_correlation_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_jobs_correlation_id ON public.jobs USING btree (correlation_id);

--
-- Name: idx_jobs_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_jobs_created_at ON public.jobs USING btree (created_at DESC);

--
-- Name: idx_jobs_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_jobs_status ON public.jobs USING btree (status);

--
-- Name: idx_jobs_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_jobs_type ON public.jobs USING btree (type);

--
-- Name: idx_jobs_type_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_jobs_type_status ON public.jobs USING btree (type, status);

--
-- Name: idx_mercurio_messages_room_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mercurio_messages_room_created ON public.mercurio_messages USING btree (room_id, created_at DESC);

--
-- Name: idx_mercurio_room_members_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mercurio_room_members_user ON public.mercurio_room_members USING btree (user_id);

--
-- Name: idx_mercurio_rooms_ad_group; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mercurio_rooms_ad_group ON public.mercurio_rooms USING btree (lower(ad_group)) WHERE (kind = 'department'::text);

--
-- Name: idx_mercurio_rooms_kind; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mercurio_rooms_kind ON public.mercurio_rooms USING btree (kind) WHERE (NOT archived);

--
-- Name: idx_mudancas_aprovacoes_mudanca; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mudancas_aprovacoes_mudanca ON public.mudancas_aprovacoes USING btree (mudanca_id, em);

--
-- Name: idx_mudancas_janela; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mudancas_janela ON public.mudancas USING btree (inicio_planejado) WHERE (estado = ANY (ARRAY['aprovada'::text, 'em_execucao'::text]));

--
-- Name: idx_mudancas_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mudancas_unidade ON public.mudancas USING btree (unidade_id, estado, created_at);

--
-- Name: idx_mudancas_vinculos_alvo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mudancas_vinculos_alvo ON public.mudancas_vinculos USING btree (tipo, alvo_id);

--
-- Name: idx_notificacoes_caixa; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_notificacoes_caixa ON public.notificacoes USING btree (user_id, created_at DESC);

--
-- Name: idx_notificacoes_nao_lidas; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_notificacoes_nao_lidas ON public.notificacoes USING btree (user_id) WHERE (lida_em IS NULL);

--
-- Name: idx_outbox_events_aggregate; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_outbox_events_aggregate ON public.outbox_events USING btree (aggregate_type, aggregate_id);

--
-- Name: idx_outbox_events_correlation_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_outbox_events_correlation_id ON public.outbox_events USING btree (((payload ->> 'correlation_id'::text)));

--
-- Name: idx_outbox_events_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_outbox_events_pending ON public.outbox_events USING btree (next_attempt_at, created_at) WHERE (status = 'pending'::text);

--
-- Name: idx_problemas_erro_conhecido; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_problemas_erro_conhecido ON public.problemas USING btree (unidade_id) WHERE (estado = 'erro_conhecido'::text);

--
-- Name: idx_problemas_incidentes_solicitacao; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_problemas_incidentes_solicitacao ON public.problemas_incidentes USING btree (solicitacao_id);

--
-- Name: idx_problemas_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_problemas_unidade ON public.problemas USING btree (unidade_id, estado, created_at);

--
-- Name: idx_processed_events_processed_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_processed_events_processed_at ON public.processed_events USING btree (processed_at);

--
-- Name: idx_produtos_nome; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_produtos_nome ON public.produtos USING btree (nome);

--
-- Name: idx_produtos_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_produtos_unidade ON public.produtos USING btree (unidade_id);

--
-- Name: idx_projetos_apontamentos_data; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_apontamentos_data ON public.projetos_apontamentos USING btree (data_apontamento);

--
-- Name: idx_projetos_apontamentos_projeto; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_apontamentos_projeto ON public.projetos_apontamentos USING btree (projeto_id);

--
-- Name: idx_projetos_apontamentos_tarefa; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_apontamentos_tarefa ON public.projetos_apontamentos USING btree (tarefa_id);

--
-- Name: idx_projetos_apontamentos_usuario; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_apontamentos_usuario ON public.projetos_apontamentos USING btree (usuario_id);

--
-- Name: idx_projetos_cancelamentos_projeto; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_cancelamentos_projeto ON public.projetos_cancelamentos USING btree (projeto_id, created_at DESC);

--
-- Name: idx_projetos_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_created_at ON public.projetos USING btree (created_at DESC);

--
-- Name: idx_projetos_estado; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_estado ON public.projetos USING btree (estado);

--
-- Name: idx_projetos_numero; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_projetos_numero ON public.projetos USING btree (cliente_id, numero);

--
-- Name: idx_projetos_reaberturas_projeto; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_reaberturas_projeto ON public.projetos_reaberturas USING btree (projeto_id, created_at DESC);

--
-- Name: idx_projetos_tarefa_anexos_tarefa; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_tarefa_anexos_tarefa ON public.projetos_tarefa_anexos USING btree (tarefa_id, created_at);

--
-- Name: idx_projetos_tarefa_atualizacoes_tarefa; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_tarefa_atualizacoes_tarefa ON public.projetos_tarefa_atualizacoes USING btree (tarefa_id, created_at);

--
-- Name: idx_projetos_tarefa_movimentos_tarefa; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_tarefa_movimentos_tarefa ON public.projetos_tarefa_movimentos USING btree (tarefa_id, created_at DESC);

--
-- Name: idx_projetos_tarefa_pessoas_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_tarefa_pessoas_user ON public.projetos_tarefa_pessoas USING btree (user_id);

--
-- Name: idx_projetos_tarefas_pai; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_tarefas_pai ON public.projetos_tarefas USING btree (pai_id);

--
-- Name: idx_projetos_tarefas_prazo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_tarefas_prazo ON public.projetos_tarefas USING btree (data_limite) WHERE (data_limite IS NOT NULL);

--
-- Name: idx_projetos_tarefas_predecessora; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_tarefas_predecessora ON public.projetos_tarefas USING btree (predecessora_id);

--
-- Name: idx_projetos_tarefas_projeto; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_tarefas_projeto ON public.projetos_tarefas USING btree (projeto_id, ordem);

--
-- Name: idx_projetos_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_unidade ON public.projetos USING btree (unidade_id);

--
-- Name: idx_projetos_vinculos_alvo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_vinculos_alvo ON public.projetos_vinculos USING btree (tipo, alvo_id);

--
-- Name: idx_projetos_vinculos_proj; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projetos_vinculos_proj ON public.projetos_vinculos USING btree (projeto_id);

--
-- Name: idx_protocolos_pedidos_complemento_prazo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_protocolos_pedidos_complemento_prazo ON public.protocolos_pedidos USING btree (complemento_prazo) WHERE (complemento_prazo IS NOT NULL);

--
-- Name: idx_protocolos_pedidos_cpf; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_protocolos_pedidos_cpf ON public.protocolos_pedidos USING btree (servico_id, cpf);

--
-- Name: idx_protocolos_pedidos_encaminhar; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_protocolos_pedidos_encaminhar ON public.protocolos_pedidos USING btree (encaminhar_para) WHERE (encaminhar_para IS NOT NULL);

--
-- Name: idx_protocolos_pedidos_prazo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_protocolos_pedidos_prazo ON public.protocolos_pedidos USING btree (prazo_em) WHERE (prazo_em IS NOT NULL);

--
-- Name: idx_protocolos_pedidos_responsavel; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_protocolos_pedidos_responsavel ON public.protocolos_pedidos USING btree (responsavel_id) WHERE (responsavel_id IS NOT NULL);

--
-- Name: idx_protocolos_pedidos_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_protocolos_pedidos_unidade ON public.protocolos_pedidos USING btree (unidade_id, created_at DESC);

--
-- Name: idx_rate_limit_buckets_window_start; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_rate_limit_buckets_window_start ON public.rate_limit_buckets USING btree (window_start);

--
-- Name: idx_riscos_categoria; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_riscos_categoria ON public.riscos USING btree (categoria);

--
-- Name: idx_riscos_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_riscos_status ON public.riscos USING btree (status);

--
-- Name: idx_riscos_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_riscos_unidade ON public.riscos USING btree (unidade_id);

--
-- Name: idx_signum_challenges_lookup; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_signum_challenges_lookup ON public.signum_challenges USING btree (envelope_id, user_id) WHERE (used_at IS NULL);

--
-- Name: idx_signum_envelopes_source; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_signum_envelopes_source ON public.signum_envelopes USING btree (source_module, source_ref);

--
-- Name: idx_signum_signers_user_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_signum_signers_user_status ON public.signum_signers USING btree (user_id, status);

--
-- Name: idx_tramite_documentos_processo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tramite_documentos_processo ON public.tramite_documentos USING btree (processo_id, created_at);

--
-- Name: idx_tramite_movimentos_processo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tramite_movimentos_processo ON public.tramite_movimentos USING btree (processo_id, created_at);

--
-- Name: idx_tramite_processos_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tramite_processos_created ON public.tramite_processos USING btree (created_at DESC);

--
-- Name: idx_tramite_processos_search; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tramite_processos_search ON public.tramite_processos USING gin (search);

--
-- Name: idx_tramite_processos_unidade_atual; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tramite_processos_unidade_atual ON public.tramite_processos USING btree (unidade_atual_id, status);

--
-- Name: idx_unidades_entidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_unidades_entidade ON public.unidades USING btree (entidade_id);

--
-- Name: idx_unidades_parent; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_unidades_parent ON public.unidades USING btree (parent_id);

--
-- Name: idx_user_consents_accepted_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_consents_accepted_at ON public.user_consents USING btree (accepted_at DESC);

--
-- Name: idx_user_consents_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_consents_user_id ON public.user_consents USING btree (user_id);

--
-- Name: idx_user_scopes_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_scopes_user ON public.user_scopes USING btree (user_id);

--
-- Name: idx_users_active; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_users_active ON public.users USING btree (active);

--
-- Name: idx_users_email; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_email ON public.users USING btree (cliente_id, email);

--
-- Name: idx_users_groups; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_users_groups ON public.users USING gin (groups);

--
-- Name: idx_users_keycloak_subject; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_keycloak_subject ON public.users USING btree (cliente_id, keycloak_subject);

--
-- Name: idx_users_search; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_users_search ON public.users USING gin (public.nova_unaccent(lower(((((display_name || ' '::text) || username) || ' '::text) || email))) public.gin_trgm_ops);

--
-- Name: idx_users_username; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_username ON public.users USING btree (cliente_id, username);

--
-- Name: idx_wiki_pages_parent; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_wiki_pages_parent ON public.wiki_pages USING btree (parent_id, "position", title);

--
-- Name: idx_wiki_pages_search; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_wiki_pages_search ON public.wiki_pages USING gin (search);

--
-- Name: idx_wiki_pages_unidade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_wiki_pages_unidade ON public.wiki_pages USING btree (unidade_id) WHERE (unidade_id IS NOT NULL);

--
-- Name: integracoes_tarefa_ativa; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX integracoes_tarefa_ativa ON public.integracoes_tarefas USING btree (conexao_id) WHERE (estado = ANY (ARRAY['pendente'::text, 'em_andamento'::text]));

--
-- Name: integracoes_tarefas_conexao; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX integracoes_tarefas_conexao ON public.integracoes_tarefas USING btree (conexao_id, criada_em DESC);

--
-- Name: mudanca_congelamentos_janela_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX mudanca_congelamentos_janela_idx ON public.mudanca_congelamentos USING btree (inicio, fim);

--
-- Name: ocorrencias_abertas_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ocorrencias_abertas_idx ON public.ocorrencias USING btree (iniciada_em DESC) WHERE (estado <> 'resolvido'::text);

--
-- Name: ocorrencias_atualizacoes_ocorrencia_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ocorrencias_atualizacoes_ocorrencia_idx ON public.ocorrencias_atualizacoes USING btree (ocorrencia_id, created_at);

--
-- Name: ocorrencias_resolvidas_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX ocorrencias_resolvidas_idx ON public.ocorrencias USING btree (resolvida_em DESC) WHERE (estado = 'resolvido'::text);

--
-- Name: outbox_events_cliente_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX outbox_events_cliente_idx ON public.outbox_events USING btree (cliente_id) WHERE (cliente_id IS NOT NULL);

--
-- Name: protocolos_agendamentos_vaga_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX protocolos_agendamentos_vaga_key ON public.protocolos_agendamentos USING btree (servico_id, data, hora) WHERE (status = ANY (ARRAY['agendado'::text, 'confirmado'::text, 'falta'::text]));

--
-- Name: quadro_colunas_ordem_ativa; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX quadro_colunas_ordem_ativa ON public.quadro_colunas USING btree (cliente_id, quadro, ordem) WHERE ativa;

--
-- Name: uq_ad_group_mappings; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_ad_group_mappings ON public.ad_group_mappings USING btree (cliente_id, lower(ad_group), perfil_id, COALESCE(entidade_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(unidade_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(departamento_id, '00000000-0000-0000-0000-000000000000'::uuid));

--
-- Name: uq_atendimento_visitas_aberta; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_atendimento_visitas_aberta ON public.atendimento_visitas USING btree (solicitacao_id, tecnico_id) WHERE (estado = 'em_andamento'::text);

--
-- Name: uq_ativos_identificador; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_ativos_identificador ON public.ativos USING btree (cliente_id, identificador) WHERE (identificador <> ''::text);

--
-- Name: uq_files_folders_name; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_files_folders_name ON public.files_folders USING btree (cliente_id, COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name));

--
-- Name: uq_tramite_documentos_envelope; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_tramite_documentos_envelope ON public.tramite_documentos USING btree (envelope_id) WHERE (envelope_id IS NOT NULL);

--
-- Name: uq_user_scopes; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_user_scopes ON public.user_scopes USING btree (user_id, perfil_id, COALESCE(entidade_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(unidade_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(departamento_id, '00000000-0000-0000-0000-000000000000'::uuid));

--
-- Name: clientes clientes_avisar; Type: TRIGGER; Schema: controle; Owner: -
--

CREATE TRIGGER clientes_avisar AFTER INSERT OR DELETE OR UPDATE ON controle.clientes FOR EACH STATEMENT EXECUTE FUNCTION controle.avisar_alteracao();

--
-- Name: dominios dominios_avisar; Type: TRIGGER; Schema: controle; Owner: -
--

CREATE TRIGGER dominios_avisar AFTER INSERT OR DELETE OR UPDATE ON controle.dominios FOR EACH STATEMENT EXECUTE FUNCTION controle.avisar_alteracao();

--
-- Name: roteamento roteamento_avisar; Type: TRIGGER; Schema: controle; Owner: -
--

CREATE TRIGGER roteamento_avisar AFTER INSERT OR DELETE OR UPDATE ON controle.roteamento FOR EACH STATEMENT EXECUTE FUNCTION controle.avisar_alteracao();

--
-- Name: anonymous_consents trg_anonymous_consents_audit; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_anonymous_consents_audit AFTER INSERT ON public.anonymous_consents FOR EACH ROW EXECUTE FUNCTION public.log_anonymous_consent_audit();

--
-- Name: atendimento_equipes trg_atendimento_equipes_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_atendimento_equipes_updated BEFORE UPDATE ON public.atendimento_equipes FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: atendimento_ofertas trg_atendimento_ofertas_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_atendimento_ofertas_updated BEFORE UPDATE ON public.atendimento_ofertas FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: atendimento_politicas trg_atendimento_politicas_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_atendimento_politicas_updated BEFORE UPDATE ON public.atendimento_politicas FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: atendimento_solicitacoes trg_atendimento_solicitacoes_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_atendimento_solicitacoes_updated BEFORE UPDATE ON public.atendimento_solicitacoes FOR EACH ROW EXECUTE FUNCTION public.set_updated_at_se_omitido();

--
-- Name: atendimento_visitas trg_atendimento_visitas_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_atendimento_visitas_updated BEFORE UPDATE ON public.atendimento_visitas FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: ativos trg_ativos_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_ativos_updated BEFORE UPDATE ON public.ativos FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: audit_logs trg_audit_logs_chain; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_audit_logs_chain BEFORE INSERT ON public.audit_logs FOR EACH ROW EXECUTE FUNCTION public.audit_logs_chain();

--
-- Name: audit_logs trg_audit_logs_immutable; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_audit_logs_immutable BEFORE DELETE OR UPDATE ON public.audit_logs FOR EACH ROW EXECUTE FUNCTION public.prevent_audit_logs_mutation();

--
-- Name: audit_logs trg_audit_logs_immutable_truncate; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_audit_logs_immutable_truncate BEFORE TRUNCATE ON public.audit_logs FOR EACH STATEMENT EXECUTE FUNCTION public.prevent_audit_logs_truncate();

--
-- Name: audit_worm_exports trg_audit_worm_exports_immutable; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_audit_worm_exports_immutable BEFORE DELETE OR UPDATE ON public.audit_worm_exports FOR EACH ROW EXECUTE FUNCTION public.prevent_audit_worm_mutation();

--
-- Name: blog_posts trg_blog_posts_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_blog_posts_set_updated_at BEFORE UPDATE ON public.blog_posts FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: calendar_events trg_calendar_events_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_calendar_events_set_updated_at BEFORE UPDATE ON public.calendar_events FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: calendar_rooms trg_calendar_rooms_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_calendar_rooms_set_updated_at BEFORE UPDATE ON public.calendar_rooms FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: catalog_services trg_catalog_services_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_catalog_services_set_updated_at BEFORE UPDATE ON public.catalog_services FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: contact_messages trg_contact_messages_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_contact_messages_set_updated_at BEFORE UPDATE ON public.contact_messages FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: data_subject_requests trg_data_subject_requests_audit; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_data_subject_requests_audit AFTER INSERT ON public.data_subject_requests FOR EACH ROW EXECUTE FUNCTION public.log_data_subject_request_audit();

--
-- Name: data_subject_requests trg_data_subject_requests_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_data_subject_requests_set_updated_at BEFORE UPDATE ON public.data_subject_requests FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: departamentos trg_departamentos_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_departamentos_set_updated_at BEFORE UPDATE ON public.departamentos FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: directory_profiles trg_directory_profiles_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_directory_profiles_set_updated_at BEFORE UPDATE ON public.directory_profiles FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: egress_targets trg_egress_targets_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_egress_targets_set_updated_at BEFORE UPDATE ON public.egress_targets FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: entidades trg_entidades_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_entidades_set_updated_at BEFORE UPDATE ON public.entidades FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: files_folders trg_files_folders_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_files_folders_set_updated_at BEFORE UPDATE ON public.files_folders FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: files_objects trg_files_objects_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_files_objects_set_updated_at BEFORE UPDATE ON public.files_objects FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: integrations trg_integrations_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_integrations_set_updated_at BEFORE UPDATE ON public.integrations FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: mercurio_rooms trg_mercurio_rooms_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_mercurio_rooms_set_updated_at BEFORE UPDATE ON public.mercurio_rooms FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: mudancas trg_mudancas_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_mudancas_updated BEFORE UPDATE ON public.mudancas FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: perfis trg_perfis_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_perfis_set_updated_at BEFORE UPDATE ON public.perfis FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: problemas trg_problemas_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_problemas_updated BEFORE UPDATE ON public.problemas FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: produtos trg_produtos_updated; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_produtos_updated BEFORE UPDATE ON public.produtos FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: system_modules trg_system_modules_notify; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_system_modules_notify AFTER INSERT OR DELETE OR UPDATE ON public.system_modules FOR EACH ROW EXECUTE FUNCTION public.notify_system_modules_changed();

--
-- Name: tramite_documentos trg_tramite_documentos_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_tramite_documentos_set_updated_at BEFORE UPDATE ON public.tramite_documentos FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: tramite_movimentos trg_tramite_movimentos_immutable; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_tramite_movimentos_immutable BEFORE DELETE OR UPDATE ON public.tramite_movimentos FOR EACH ROW EXECUTE FUNCTION public.prevent_tramite_movimentos_mutation();

--
-- Name: tramite_processos trg_tramite_processos_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_tramite_processos_set_updated_at BEFORE UPDATE ON public.tramite_processos FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: unidades trg_unidades_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_unidades_set_updated_at BEFORE UPDATE ON public.unidades FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: user_consents trg_user_consents_audit; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_user_consents_audit AFTER INSERT ON public.user_consents FOR EACH ROW EXECUTE FUNCTION public.log_lgpd_consent_audit();

--
-- Name: users trg_users_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER trg_users_set_updated_at BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();

--
-- Name: dominios dominios_cliente_id_fkey; Type: FK CONSTRAINT; Schema: controle; Owner: -
--

ALTER TABLE ONLY controle.dominios
    ADD CONSTRAINT dominios_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id) ON DELETE CASCADE;

--
-- Name: roteamento roteamento_cliente_id_fkey; Type: FK CONSTRAINT; Schema: controle; Owner: -
--

ALTER TABLE ONLY controle.roteamento
    ADD CONSTRAINT roteamento_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id) ON DELETE CASCADE;

--
-- Name: ad_group_mappings ad_group_mappings_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_group_mappings
    ADD CONSTRAINT ad_group_mappings_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: ad_group_mappings ad_group_mappings_departamento_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_group_mappings
    ADD CONSTRAINT ad_group_mappings_departamento_id_fkey FOREIGN KEY (departamento_id) REFERENCES public.departamentos(id) ON DELETE RESTRICT;

--
-- Name: ad_group_mappings ad_group_mappings_entidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_group_mappings
    ADD CONSTRAINT ad_group_mappings_entidade_id_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id) ON DELETE RESTRICT;

--
-- Name: ad_group_mappings ad_group_mappings_perfil_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_group_mappings
    ADD CONSTRAINT ad_group_mappings_perfil_id_fkey FOREIGN KEY (perfil_id) REFERENCES public.perfis(id) ON DELETE RESTRICT;

--
-- Name: ad_group_mappings ad_group_mappings_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_group_mappings
    ADD CONSTRAINT ad_group_mappings_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: anonymous_consents anonymous_consents_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.anonymous_consents
    ADD CONSTRAINT anonymous_consents_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_apontamentos atendimento_apontamentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_apontamentos
    ADD CONSTRAINT atendimento_apontamentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_apontamentos atendimento_apontamentos_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_apontamentos
    ADD CONSTRAINT atendimento_apontamentos_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_aprovacoes atendimento_aprovacoes_aprovador_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_aprovacoes
    ADD CONSTRAINT atendimento_aprovacoes_aprovador_id_fkey FOREIGN KEY (aprovador_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_aprovacoes atendimento_aprovacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_aprovacoes
    ADD CONSTRAINT atendimento_aprovacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_aprovacoes atendimento_aprovacoes_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_aprovacoes
    ADD CONSTRAINT atendimento_aprovacoes_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_atribuicoes atendimento_atribuicoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_atribuicoes
    ADD CONSTRAINT atendimento_atribuicoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_atribuicoes atendimento_atribuicoes_equipe_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_atribuicoes
    ADD CONSTRAINT atendimento_atribuicoes_equipe_id_fkey FOREIGN KEY (equipe_id) REFERENCES public.atendimento_equipes(id) ON DELETE SET NULL;

--
-- Name: atendimento_atribuicoes atendimento_atribuicoes_responsavel_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_atribuicoes
    ADD CONSTRAINT atendimento_atribuicoes_responsavel_id_fkey FOREIGN KEY (responsavel_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_atribuicoes atendimento_atribuicoes_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_atribuicoes
    ADD CONSTRAINT atendimento_atribuicoes_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_avaliacoes atendimento_avaliacoes_autor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_avaliacoes
    ADD CONSTRAINT atendimento_avaliacoes_autor_id_fkey FOREIGN KEY (autor_id) REFERENCES public.users(id);

--
-- Name: atendimento_avaliacoes atendimento_avaliacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_avaliacoes
    ADD CONSTRAINT atendimento_avaliacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_avaliacoes atendimento_avaliacoes_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_avaliacoes
    ADD CONSTRAINT atendimento_avaliacoes_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_categorias atendimento_categorias_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_categorias
    ADD CONSTRAINT atendimento_categorias_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_categorias atendimento_categorias_sla_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_categorias
    ADD CONSTRAINT atendimento_categorias_sla_id_fkey FOREIGN KEY (sla_id) REFERENCES public.atendimento_slas(id) ON DELETE SET NULL;

--
-- Name: atendimento_comentarios atendimento_comentarios_autor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_comentarios
    ADD CONSTRAINT atendimento_comentarios_autor_id_fkey FOREIGN KEY (autor_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_comentarios atendimento_comentarios_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_comentarios
    ADD CONSTRAINT atendimento_comentarios_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_comentarios atendimento_comentarios_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_comentarios
    ADD CONSTRAINT atendimento_comentarios_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_deflexoes atendimento_deflexoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_deflexoes
    ADD CONSTRAINT atendimento_deflexoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_deflexoes atendimento_deflexoes_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_deflexoes
    ADD CONSTRAINT atendimento_deflexoes_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: atendimento_deflexoes atendimento_deflexoes_usuario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_deflexoes
    ADD CONSTRAINT atendimento_deflexoes_usuario_id_fkey FOREIGN KEY (usuario_id) REFERENCES public.users(id);

--
-- Name: atendimento_equipe_membros atendimento_equipe_membros_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_equipe_membros
    ADD CONSTRAINT atendimento_equipe_membros_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_equipe_membros atendimento_equipe_membros_equipe_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_equipe_membros
    ADD CONSTRAINT atendimento_equipe_membros_equipe_id_fkey FOREIGN KEY (equipe_id) REFERENCES public.atendimento_equipes(id) ON DELETE CASCADE;

--
-- Name: atendimento_equipe_membros atendimento_equipe_membros_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_equipe_membros
    ADD CONSTRAINT atendimento_equipe_membros_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: atendimento_equipes atendimento_equipes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_equipes
    ADD CONSTRAINT atendimento_equipes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_equipes atendimento_equipes_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_equipes
    ADD CONSTRAINT atendimento_equipes_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: atendimento_eventos atendimento_eventos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_eventos
    ADD CONSTRAINT atendimento_eventos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_eventos_config atendimento_eventos_config_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_eventos_config
    ADD CONSTRAINT atendimento_eventos_config_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_eventos_config atendimento_eventos_config_oferta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_eventos_config
    ADD CONSTRAINT atendimento_eventos_config_oferta_id_fkey FOREIGN KEY (oferta_id) REFERENCES public.atendimento_ofertas(id) ON DELETE SET NULL;

--
-- Name: atendimento_eventos_config atendimento_eventos_config_updated_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_eventos_config
    ADD CONSTRAINT atendimento_eventos_config_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_eventos atendimento_eventos_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_eventos
    ADD CONSTRAINT atendimento_eventos_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_evidencias atendimento_evidencias_autor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_evidencias
    ADD CONSTRAINT atendimento_evidencias_autor_id_fkey FOREIGN KEY (autor_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_evidencias atendimento_evidencias_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_evidencias
    ADD CONSTRAINT atendimento_evidencias_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_evidencias atendimento_evidencias_visita_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_evidencias
    ADD CONSTRAINT atendimento_evidencias_visita_id_fkey FOREIGN KEY (visita_id) REFERENCES public.atendimento_visitas(id) ON DELETE CASCADE;

--
-- Name: atendimento_feriados atendimento_feriados_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_feriados
    ADD CONSTRAINT atendimento_feriados_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_feriados atendimento_feriados_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_feriados
    ADD CONSTRAINT atendimento_feriados_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE CASCADE;

--
-- Name: atendimento_ia_sugestoes atendimento_ia_sugestoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ia_sugestoes
    ADD CONSTRAINT atendimento_ia_sugestoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_ia_sugestoes atendimento_ia_sugestoes_decidida_por_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ia_sugestoes
    ADD CONSTRAINT atendimento_ia_sugestoes_decidida_por_fkey FOREIGN KEY (decidida_por) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_ia_sugestoes atendimento_ia_sugestoes_pedida_por_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ia_sugestoes
    ADD CONSTRAINT atendimento_ia_sugestoes_pedida_por_fkey FOREIGN KEY (pedida_por) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_ia_sugestoes atendimento_ia_sugestoes_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ia_sugestoes
    ADD CONSTRAINT atendimento_ia_sugestoes_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_importacao atendimento_importacao_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_importacao
    ADD CONSTRAINT atendimento_importacao_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_indicadores_dia atendimento_indicadores_dia_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_indicadores_dia
    ADD CONSTRAINT atendimento_indicadores_dia_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_indicadores_dia atendimento_indicadores_dia_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_indicadores_dia
    ADD CONSTRAINT atendimento_indicadores_dia_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE CASCADE;

--
-- Name: atendimento_oferta_etapas atendimento_oferta_etapas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_oferta_etapas
    ADD CONSTRAINT atendimento_oferta_etapas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_oferta_etapas atendimento_oferta_etapas_oferta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_oferta_etapas
    ADD CONSTRAINT atendimento_oferta_etapas_oferta_id_fkey FOREIGN KEY (oferta_id) REFERENCES public.atendimento_ofertas(id) ON DELETE CASCADE;

--
-- Name: atendimento_oferta_tarefas atendimento_oferta_tarefas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_oferta_tarefas
    ADD CONSTRAINT atendimento_oferta_tarefas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_oferta_tarefas atendimento_oferta_tarefas_equipe_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_oferta_tarefas
    ADD CONSTRAINT atendimento_oferta_tarefas_equipe_id_fkey FOREIGN KEY (equipe_id) REFERENCES public.atendimento_equipes(id) ON DELETE CASCADE;

--
-- Name: atendimento_oferta_tarefas atendimento_oferta_tarefas_oferta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_oferta_tarefas
    ADD CONSTRAINT atendimento_oferta_tarefas_oferta_id_fkey FOREIGN KEY (oferta_id) REFERENCES public.atendimento_ofertas(id) ON DELETE CASCADE;

--
-- Name: atendimento_ofertas atendimento_ofertas_categoria_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ofertas
    ADD CONSTRAINT atendimento_ofertas_categoria_id_fkey FOREIGN KEY (categoria_id) REFERENCES public.atendimento_categorias(id) ON DELETE SET NULL;

--
-- Name: atendimento_ofertas atendimento_ofertas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ofertas
    ADD CONSTRAINT atendimento_ofertas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_ofertas atendimento_ofertas_sla_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ofertas
    ADD CONSTRAINT atendimento_ofertas_sla_id_fkey FOREIGN KEY (sla_id) REFERENCES public.atendimento_slas(id) ON DELETE SET NULL;

--
-- Name: atendimento_ofertas atendimento_ofertas_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_ofertas
    ADD CONSTRAINT atendimento_ofertas_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: atendimento_passagens atendimento_passagens_autor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_passagens
    ADD CONSTRAINT atendimento_passagens_autor_id_fkey FOREIGN KEY (autor_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_passagens atendimento_passagens_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_passagens
    ADD CONSTRAINT atendimento_passagens_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_passagens atendimento_passagens_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_passagens
    ADD CONSTRAINT atendimento_passagens_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_politicas atendimento_politicas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_politicas
    ADD CONSTRAINT atendimento_politicas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_politicas atendimento_politicas_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_politicas
    ADD CONSTRAINT atendimento_politicas_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE CASCADE;

--
-- Name: atendimento_recorrencia_aberturas atendimento_recorrencia_aberturas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_recorrencia_aberturas
    ADD CONSTRAINT atendimento_recorrencia_aberturas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_recorrencia_aberturas atendimento_recorrencia_aberturas_recorrencia_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_recorrencia_aberturas
    ADD CONSTRAINT atendimento_recorrencia_aberturas_recorrencia_id_fkey FOREIGN KEY (recorrencia_id) REFERENCES public.atendimento_recorrencias(id) ON DELETE CASCADE;

--
-- Name: atendimento_recorrencias atendimento_recorrencias_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_recorrencias
    ADD CONSTRAINT atendimento_recorrencias_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_recorrencias atendimento_recorrencias_criado_por_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_recorrencias
    ADD CONSTRAINT atendimento_recorrencias_criado_por_fkey FOREIGN KEY (criado_por) REFERENCES public.users(id);

--
-- Name: atendimento_recorrencias atendimento_recorrencias_oferta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_recorrencias
    ADD CONSTRAINT atendimento_recorrencias_oferta_id_fkey FOREIGN KEY (oferta_id) REFERENCES public.atendimento_ofertas(id) ON DELETE CASCADE;

--
-- Name: atendimento_recorrencias atendimento_recorrencias_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_recorrencias
    ADD CONSTRAINT atendimento_recorrencias_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: atendimento_regras atendimento_regras_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_regras
    ADD CONSTRAINT atendimento_regras_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_regras atendimento_regras_equipe_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_regras
    ADD CONSTRAINT atendimento_regras_equipe_id_fkey FOREIGN KEY (equipe_id) REFERENCES public.atendimento_equipes(id) ON DELETE SET NULL;

--
-- Name: atendimento_regras atendimento_regras_oferta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_regras
    ADD CONSTRAINT atendimento_regras_oferta_id_fkey FOREIGN KEY (oferta_id) REFERENCES public.atendimento_ofertas(id) ON DELETE CASCADE;

--
-- Name: atendimento_regras atendimento_regras_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_regras
    ADD CONSTRAINT atendimento_regras_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: atendimento_regras atendimento_regras_unidade_solicitante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_regras
    ADD CONSTRAINT atendimento_regras_unidade_solicitante_id_fkey FOREIGN KEY (unidade_solicitante_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: atendimento_respostas atendimento_respostas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_respostas
    ADD CONSTRAINT atendimento_respostas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_respostas atendimento_respostas_oferta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_respostas
    ADD CONSTRAINT atendimento_respostas_oferta_id_fkey FOREIGN KEY (oferta_id) REFERENCES public.atendimento_ofertas(id) ON DELETE CASCADE;

--
-- Name: atendimento_slas atendimento_slas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_slas
    ADD CONSTRAINT atendimento_slas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_slas atendimento_slas_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_slas
    ADD CONSTRAINT atendimento_slas_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE CASCADE;

--
-- Name: atendimento_solicitacoes atendimento_solicitacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_solicitacoes
    ADD CONSTRAINT atendimento_solicitacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_solicitacoes atendimento_solicitacoes_incidente_pai_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_solicitacoes
    ADD CONSTRAINT atendimento_solicitacoes_incidente_pai_id_fkey FOREIGN KEY (incidente_pai_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE SET NULL;

--
-- Name: atendimento_solicitacoes atendimento_solicitacoes_oferta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_solicitacoes
    ADD CONSTRAINT atendimento_solicitacoes_oferta_id_fkey FOREIGN KEY (oferta_id) REFERENCES public.atendimento_ofertas(id) ON DELETE RESTRICT;

--
-- Name: atendimento_solicitacoes atendimento_solicitacoes_responsavel_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_solicitacoes
    ADD CONSTRAINT atendimento_solicitacoes_responsavel_id_fkey FOREIGN KEY (responsavel_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_solicitacoes atendimento_solicitacoes_solicitante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_solicitacoes
    ADD CONSTRAINT atendimento_solicitacoes_solicitante_id_fkey FOREIGN KEY (solicitante_id) REFERENCES public.users(id) ON DELETE RESTRICT;

--
-- Name: atendimento_solicitacoes atendimento_solicitacoes_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_solicitacoes
    ADD CONSTRAINT atendimento_solicitacoes_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: atendimento_tarefas atendimento_tarefas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_tarefas
    ADD CONSTRAINT atendimento_tarefas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_tarefas atendimento_tarefas_equipe_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_tarefas
    ADD CONSTRAINT atendimento_tarefas_equipe_id_fkey FOREIGN KEY (equipe_id) REFERENCES public.atendimento_equipes(id) ON DELETE SET NULL;

--
-- Name: atendimento_tarefas atendimento_tarefas_feita_por_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_tarefas
    ADD CONSTRAINT atendimento_tarefas_feita_por_fkey FOREIGN KEY (feita_por) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: atendimento_tarefas atendimento_tarefas_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_tarefas
    ADD CONSTRAINT atendimento_tarefas_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_visitas atendimento_visitas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_visitas
    ADD CONSTRAINT atendimento_visitas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_visitas atendimento_visitas_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_visitas
    ADD CONSTRAINT atendimento_visitas_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: atendimento_visitas atendimento_visitas_tecnico_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_visitas
    ADD CONSTRAINT atendimento_visitas_tecnico_id_fkey FOREIGN KEY (tecnico_id) REFERENCES public.users(id) ON DELETE RESTRICT;

--
-- Name: atendimento_whatsapp_mensagens atendimento_whatsapp_mensagens_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_whatsapp_mensagens
    ADD CONSTRAINT atendimento_whatsapp_mensagens_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_whatsapp_roteiro atendimento_whatsapp_roteiro_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_whatsapp_roteiro
    ADD CONSTRAINT atendimento_whatsapp_roteiro_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_whatsapp_roteiro atendimento_whatsapp_roteiro_oferta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_whatsapp_roteiro
    ADD CONSTRAINT atendimento_whatsapp_roteiro_oferta_id_fkey FOREIGN KEY (oferta_id) REFERENCES public.atendimento_ofertas(id) ON DELETE CASCADE;

--
-- Name: atendimento_whatsapp_roteiro atendimento_whatsapp_roteiro_usuario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_whatsapp_roteiro
    ADD CONSTRAINT atendimento_whatsapp_roteiro_usuario_id_fkey FOREIGN KEY (usuario_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: atendimento_xla atendimento_xla_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_xla
    ADD CONSTRAINT atendimento_xla_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: atendimento_xla atendimento_xla_updated_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.atendimento_xla
    ADD CONSTRAINT atendimento_xla_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: ativo_relacoes ativo_relacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativo_relacoes
    ADD CONSTRAINT ativo_relacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: ativo_relacoes ativo_relacoes_destino_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativo_relacoes
    ADD CONSTRAINT ativo_relacoes_destino_id_fkey FOREIGN KEY (destino_id) REFERENCES public.ativos(id) ON DELETE CASCADE;

--
-- Name: ativo_relacoes ativo_relacoes_origem_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativo_relacoes
    ADD CONSTRAINT ativo_relacoes_origem_id_fkey FOREIGN KEY (origem_id) REFERENCES public.ativos(id) ON DELETE CASCADE;

--
-- Name: ativos ativos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativos
    ADD CONSTRAINT ativos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: ativos_credenciais ativos_credenciais_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativos_credenciais
    ADD CONSTRAINT ativos_credenciais_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: ativos_credenciais ativos_credenciais_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativos_credenciais
    ADD CONSTRAINT ativos_credenciais_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id);

--
-- Name: ativos ativos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ativos
    ADD CONSTRAINT ativos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: blog_post_publico blog_post_publico_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_post_publico
    ADD CONSTRAINT blog_post_publico_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: blog_post_publico blog_post_publico_entidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_post_publico
    ADD CONSTRAINT blog_post_publico_entidade_id_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id) ON DELETE RESTRICT;

--
-- Name: blog_post_publico blog_post_publico_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_post_publico
    ADD CONSTRAINT blog_post_publico_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.blog_posts(id) ON DELETE CASCADE;

--
-- Name: blog_post_publico blog_post_publico_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_post_publico
    ADD CONSTRAINT blog_post_publico_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: blog_posts blog_posts_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_posts
    ADD CONSTRAINT blog_posts_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: blog_posts blog_posts_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_posts
    ADD CONSTRAINT blog_posts_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: branding_settings branding_settings_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.branding_settings
    ADD CONSTRAINT branding_settings_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: calendar_event_publico calendar_event_publico_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_event_publico
    ADD CONSTRAINT calendar_event_publico_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: calendar_event_publico calendar_event_publico_entidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_event_publico
    ADD CONSTRAINT calendar_event_publico_entidade_id_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id) ON DELETE RESTRICT;

--
-- Name: calendar_event_publico calendar_event_publico_event_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_event_publico
    ADD CONSTRAINT calendar_event_publico_event_id_fkey FOREIGN KEY (event_id) REFERENCES public.calendar_events(id) ON DELETE CASCADE;

--
-- Name: calendar_event_publico calendar_event_publico_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_event_publico
    ADD CONSTRAINT calendar_event_publico_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: calendar_events calendar_events_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_events
    ADD CONSTRAINT calendar_events_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: calendar_events calendar_events_room_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_events
    ADD CONSTRAINT calendar_events_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.calendar_rooms(id) ON DELETE SET NULL;

--
-- Name: calendar_rooms calendar_rooms_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_rooms
    ADD CONSTRAINT calendar_rooms_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: calendar_rooms calendar_rooms_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_rooms
    ADD CONSTRAINT calendar_rooms_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: canais_email canais_email_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canais_email
    ADD CONSTRAINT canais_email_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: canais_whatsapp canais_whatsapp_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canais_whatsapp
    ADD CONSTRAINT canais_whatsapp_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: catalog_services catalog_services_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.catalog_services
    ADD CONSTRAINT catalog_services_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: catalog_services catalog_services_responsible_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.catalog_services
    ADD CONSTRAINT catalog_services_responsible_unidade_id_fkey FOREIGN KEY (responsible_unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: cofre_administra cofre_administra_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_administra
    ADD CONSTRAINT cofre_administra_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: cofre_administra cofre_administra_maquina_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_administra
    ADD CONSTRAINT cofre_administra_maquina_id_fkey FOREIGN KEY (maquina_id) REFERENCES public.cofre_segredos(id) ON DELETE CASCADE;

--
-- Name: cofre_administra cofre_administra_painel_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_administra
    ADD CONSTRAINT cofre_administra_painel_id_fkey FOREIGN KEY (painel_id) REFERENCES public.cofre_segredos(id) ON DELETE CASCADE;

--
-- Name: cofre_pasta_membros cofre_pasta_membros_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_pasta_membros
    ADD CONSTRAINT cofre_pasta_membros_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: cofre_pasta_membros cofre_pasta_membros_pasta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_pasta_membros
    ADD CONSTRAINT cofre_pasta_membros_pasta_id_fkey FOREIGN KEY (pasta_id) REFERENCES public.cofre_pastas(id) ON DELETE CASCADE;

--
-- Name: cofre_pasta_membros cofre_pasta_membros_usuario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_pasta_membros
    ADD CONSTRAINT cofre_pasta_membros_usuario_id_fkey FOREIGN KEY (usuario_id) REFERENCES public.users(id);

--
-- Name: cofre_pastas cofre_pastas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_pastas
    ADD CONSTRAINT cofre_pastas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: cofre_pastas cofre_pastas_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_pastas
    ADD CONSTRAINT cofre_pastas_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: cofre_retiradas cofre_retiradas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_retiradas
    ADD CONSTRAINT cofre_retiradas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: cofre_retiradas cofre_retiradas_segredo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_retiradas
    ADD CONSTRAINT cofre_retiradas_segredo_id_fkey FOREIGN KEY (segredo_id) REFERENCES public.cofre_segredos(id) ON DELETE CASCADE;

--
-- Name: cofre_segredos cofre_segredos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_segredos
    ADD CONSTRAINT cofre_segredos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: cofre_segredos cofre_segredos_pasta_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_segredos
    ADD CONSTRAINT cofre_segredos_pasta_id_fkey FOREIGN KEY (pasta_id) REFERENCES public.cofre_pastas(id) ON DELETE SET NULL;

--
-- Name: cofre_segredos cofre_segredos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.cofre_segredos
    ADD CONSTRAINT cofre_segredos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: contact_messages contact_messages_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contact_messages
    ADD CONSTRAINT contact_messages_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: contact_messages contact_messages_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contact_messages
    ADD CONSTRAINT contact_messages_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: contratos_contratos contratos_contratos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_contratos
    ADD CONSTRAINT contratos_contratos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: contratos_contratos contratos_contratos_fornecedor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_contratos
    ADD CONSTRAINT contratos_contratos_fornecedor_id_fkey FOREIGN KEY (fornecedor_id) REFERENCES public.contratos_fornecedores(id);

--
-- Name: contratos_contratos contratos_contratos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_contratos
    ADD CONSTRAINT contratos_contratos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: contratos_fornecedores contratos_fornecedores_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_fornecedores
    ADD CONSTRAINT contratos_fornecedores_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: contratos_fornecedores contratos_fornecedores_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_fornecedores
    ADD CONSTRAINT contratos_fornecedores_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: contratos_licencas contratos_licencas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_licencas
    ADD CONSTRAINT contratos_licencas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: contratos_licencas contratos_licencas_fornecedor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_licencas
    ADD CONSTRAINT contratos_licencas_fornecedor_id_fkey FOREIGN KEY (fornecedor_id) REFERENCES public.contratos_fornecedores(id);

--
-- Name: contratos_licencas contratos_licencas_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contratos_licencas
    ADD CONSTRAINT contratos_licencas_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: correio_recebidos correio_recebidos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.correio_recebidos
    ADD CONSTRAINT correio_recebidos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: correio_recebidos correio_recebidos_solicitacao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.correio_recebidos
    ADD CONSTRAINT correio_recebidos_solicitacao_id_fkey FOREIGN KEY (solicitacao_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE CASCADE;

--
-- Name: data_subject_requests data_subject_requests_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.data_subject_requests
    ADD CONSTRAINT data_subject_requests_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: data_subject_requests data_subject_requests_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.data_subject_requests
    ADD CONSTRAINT data_subject_requests_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: departamentos departamentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.departamentos
    ADD CONSTRAINT departamentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: departamentos departamentos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.departamentos
    ADD CONSTRAINT departamentos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: directory_profiles directory_profiles_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.directory_profiles
    ADD CONSTRAINT directory_profiles_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: directory_profiles directory_profiles_departamento_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.directory_profiles
    ADD CONSTRAINT directory_profiles_departamento_id_fkey FOREIGN KEY (departamento_id) REFERENCES public.departamentos(id) ON DELETE SET NULL;

--
-- Name: directory_profiles directory_profiles_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.directory_profiles
    ADD CONSTRAINT directory_profiles_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: directory_profiles directory_profiles_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.directory_profiles
    ADD CONSTRAINT directory_profiles_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: egress_deliveries egress_deliveries_target_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.egress_deliveries
    ADD CONSTRAINT egress_deliveries_target_id_fkey FOREIGN KEY (target_id) REFERENCES public.egress_targets(id) ON DELETE CASCADE;

--
-- Name: entidades entidades_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.entidades
    ADD CONSTRAINT entidades_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: example_items example_items_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.example_items
    ADD CONSTRAINT example_items_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: fazenda_pecas fazenda_pecas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_pecas
    ADD CONSTRAINT fazenda_pecas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: fazenda_pecas fazenda_pecas_processo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_pecas
    ADD CONSTRAINT fazenda_pecas_processo_id_fkey FOREIGN KEY (processo_id) REFERENCES public.fazenda_processos(id) ON DELETE CASCADE;

--
-- Name: fazenda_processos fazenda_processos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_processos
    ADD CONSTRAINT fazenda_processos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: fazenda_processos fazenda_processos_destinatario_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fazenda_processos
    ADD CONSTRAINT fazenda_processos_destinatario_fkey FOREIGN KEY (destinatario) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: files_folder_acl files_folder_acl_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_folder_acl
    ADD CONSTRAINT files_folder_acl_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: files_folder_acl files_folder_acl_folder_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_folder_acl
    ADD CONSTRAINT files_folder_acl_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES public.files_folders(id) ON DELETE CASCADE;

--
-- Name: files_folders files_folders_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_folders
    ADD CONSTRAINT files_folders_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: files_folders files_folders_parent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_folders
    ADD CONSTRAINT files_folders_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.files_folders(id) ON DELETE CASCADE;

--
-- Name: files_folders files_folders_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_folders
    ADD CONSTRAINT files_folders_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: files_objects files_objects_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_objects
    ADD CONSTRAINT files_objects_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: files_objects files_objects_folder_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.files_objects
    ADD CONSTRAINT files_objects_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES public.files_folders(id) ON DELETE CASCADE;

--
-- Name: ia_conexoes ia_conexoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ia_conexoes
    ADD CONSTRAINT ia_conexoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: ia_uso ia_uso_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ia_uso
    ADD CONSTRAINT ia_uso_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: ia_uso ia_uso_principal_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ia_uso
    ADD CONSTRAINT ia_uso_principal_id_fkey FOREIGN KEY (principal_id) REFERENCES public.ia_conexoes(id) ON DELETE RESTRICT;

--
-- Name: ia_uso ia_uso_reserva_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ia_uso
    ADD CONSTRAINT ia_uso_reserva_id_fkey FOREIGN KEY (reserva_id) REFERENCES public.ia_conexoes(id) ON DELETE RESTRICT;

--
-- Name: iam_sso_sincronizacoes iam_sso_sincronizacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iam_sso_sincronizacoes
    ADD CONSTRAINT iam_sso_sincronizacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: integracoes_conexoes integracoes_conexoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_conexoes
    ADD CONSTRAINT integracoes_conexoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: integracoes_depara integracoes_depara_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_depara
    ADD CONSTRAINT integracoes_depara_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: integracoes_depara integracoes_depara_conexao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_depara
    ADD CONSTRAINT integracoes_depara_conexao_id_fkey FOREIGN KEY (conexao_id) REFERENCES public.integracoes_conexoes(id) ON DELETE CASCADE;

--
-- Name: integracoes_depara integracoes_depara_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_depara
    ADD CONSTRAINT integracoes_depara_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: integracoes_itens integracoes_itens_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_itens
    ADD CONSTRAINT integracoes_itens_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: integracoes_itens integracoes_itens_conexao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_itens
    ADD CONSTRAINT integracoes_itens_conexao_id_fkey FOREIGN KEY (conexao_id) REFERENCES public.integracoes_conexoes(id) ON DELETE CASCADE;

--
-- Name: integracoes_tarefas integracoes_tarefas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_tarefas
    ADD CONSTRAINT integracoes_tarefas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: integracoes_tarefas integracoes_tarefas_conexao_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.integracoes_tarefas
    ADD CONSTRAINT integracoes_tarefas_conexao_id_fkey FOREIGN KEY (conexao_id) REFERENCES public.integracoes_conexoes(id) ON DELETE CASCADE;

--
-- Name: mercurio_messages mercurio_messages_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_messages
    ADD CONSTRAINT mercurio_messages_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id);

--
-- Name: mercurio_messages mercurio_messages_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_messages
    ADD CONSTRAINT mercurio_messages_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: mercurio_messages mercurio_messages_room_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_messages
    ADD CONSTRAINT mercurio_messages_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.mercurio_rooms(id) ON DELETE CASCADE;

--
-- Name: mercurio_reads mercurio_reads_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_reads
    ADD CONSTRAINT mercurio_reads_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: mercurio_reads mercurio_reads_room_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_reads
    ADD CONSTRAINT mercurio_reads_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.mercurio_rooms(id) ON DELETE CASCADE;

--
-- Name: mercurio_reads mercurio_reads_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_reads
    ADD CONSTRAINT mercurio_reads_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: mercurio_room_members mercurio_room_members_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_room_members
    ADD CONSTRAINT mercurio_room_members_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: mercurio_room_members mercurio_room_members_room_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_room_members
    ADD CONSTRAINT mercurio_room_members_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.mercurio_rooms(id) ON DELETE CASCADE;

--
-- Name: mercurio_room_members mercurio_room_members_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_room_members
    ADD CONSTRAINT mercurio_room_members_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: mercurio_rooms mercurio_rooms_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_rooms
    ADD CONSTRAINT mercurio_rooms_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: mercurio_rooms mercurio_rooms_departamento_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mercurio_rooms
    ADD CONSTRAINT mercurio_rooms_departamento_id_fkey FOREIGN KEY (departamento_id) REFERENCES public.departamentos(id) ON DELETE SET NULL;

--
-- Name: mudanca_congelamentos mudanca_congelamentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudanca_congelamentos
    ADD CONSTRAINT mudanca_congelamentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: mudanca_congelamentos mudanca_congelamentos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudanca_congelamentos
    ADD CONSTRAINT mudanca_congelamentos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE CASCADE;

--
-- Name: mudancas_aprovacoes mudancas_aprovacoes_aprovador_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas_aprovacoes
    ADD CONSTRAINT mudancas_aprovacoes_aprovador_id_fkey FOREIGN KEY (aprovador_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: mudancas_aprovacoes mudancas_aprovacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas_aprovacoes
    ADD CONSTRAINT mudancas_aprovacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: mudancas_aprovacoes mudancas_aprovacoes_mudanca_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas_aprovacoes
    ADD CONSTRAINT mudancas_aprovacoes_mudanca_id_fkey FOREIGN KEY (mudanca_id) REFERENCES public.mudancas(id) ON DELETE CASCADE;

--
-- Name: mudancas mudancas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas
    ADD CONSTRAINT mudancas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: mudancas mudancas_solicitante_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas
    ADD CONSTRAINT mudancas_solicitante_id_fkey FOREIGN KEY (solicitante_id) REFERENCES public.users(id) ON DELETE RESTRICT;

--
-- Name: mudancas mudancas_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas
    ADD CONSTRAINT mudancas_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: mudancas_vinculos mudancas_vinculos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas_vinculos
    ADD CONSTRAINT mudancas_vinculos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: mudancas_vinculos mudancas_vinculos_mudanca_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas_vinculos
    ADD CONSTRAINT mudancas_vinculos_mudanca_id_fkey FOREIGN KEY (mudanca_id) REFERENCES public.mudancas(id) ON DELETE CASCADE;

--
-- Name: mudancas_vinculos mudancas_vinculos_vinculado_por_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mudancas_vinculos
    ADD CONSTRAINT mudancas_vinculos_vinculado_por_fkey FOREIGN KEY (vinculado_por) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: notificacoes notificacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notificacoes
    ADD CONSTRAINT notificacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: notificacoes_preferencias notificacoes_preferencias_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notificacoes_preferencias
    ADD CONSTRAINT notificacoes_preferencias_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: notificacoes_preferencias notificacoes_preferencias_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notificacoes_preferencias
    ADD CONSTRAINT notificacoes_preferencias_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: notificacoes notificacoes_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notificacoes
    ADD CONSTRAINT notificacoes_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: ocorrencias_atualizacoes ocorrencias_atualizacoes_autor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ocorrencias_atualizacoes
    ADD CONSTRAINT ocorrencias_atualizacoes_autor_id_fkey FOREIGN KEY (autor_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: ocorrencias_atualizacoes ocorrencias_atualizacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ocorrencias_atualizacoes
    ADD CONSTRAINT ocorrencias_atualizacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: ocorrencias_atualizacoes ocorrencias_atualizacoes_ocorrencia_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ocorrencias_atualizacoes
    ADD CONSTRAINT ocorrencias_atualizacoes_ocorrencia_id_fkey FOREIGN KEY (ocorrencia_id) REFERENCES public.ocorrencias(id) ON DELETE CASCADE;

--
-- Name: ocorrencias ocorrencias_chamado_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ocorrencias
    ADD CONSTRAINT ocorrencias_chamado_id_fkey FOREIGN KEY (chamado_id) REFERENCES public.atendimento_solicitacoes(id) ON DELETE SET NULL;

--
-- Name: ocorrencias ocorrencias_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ocorrencias
    ADD CONSTRAINT ocorrencias_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: ocorrencias ocorrencias_coordenador_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ocorrencias
    ADD CONSTRAINT ocorrencias_coordenador_id_fkey FOREIGN KEY (coordenador_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: perfis perfis_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.perfis
    ADD CONSTRAINT perfis_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: problemas_ativos problemas_ativos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas_ativos
    ADD CONSTRAINT problemas_ativos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: problemas_ativos problemas_ativos_problema_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas_ativos
    ADD CONSTRAINT problemas_ativos_problema_id_fkey FOREIGN KEY (problema_id) REFERENCES public.problemas(id) ON DELETE CASCADE;

--
-- Name: problemas_ativos problemas_ativos_vinculado_por_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas_ativos
    ADD CONSTRAINT problemas_ativos_vinculado_por_fkey FOREIGN KEY (vinculado_por) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: problemas problemas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas
    ADD CONSTRAINT problemas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: problemas problemas_criado_por_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas
    ADD CONSTRAINT problemas_criado_por_fkey FOREIGN KEY (criado_por) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: problemas_incidentes problemas_incidentes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas_incidentes
    ADD CONSTRAINT problemas_incidentes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: problemas_incidentes problemas_incidentes_problema_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas_incidentes
    ADD CONSTRAINT problemas_incidentes_problema_id_fkey FOREIGN KEY (problema_id) REFERENCES public.problemas(id) ON DELETE CASCADE;

--
-- Name: problemas_incidentes problemas_incidentes_vinculado_por_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas_incidentes
    ADD CONSTRAINT problemas_incidentes_vinculado_por_fkey FOREIGN KEY (vinculado_por) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: problemas problemas_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.problemas
    ADD CONSTRAINT problemas_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: produtos produtos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.produtos
    ADD CONSTRAINT produtos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: produtos produtos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.produtos
    ADD CONSTRAINT produtos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: projetos_apontamentos projetos_apontamentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_apontamentos
    ADD CONSTRAINT projetos_apontamentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_apontamentos projetos_apontamentos_projeto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_apontamentos
    ADD CONSTRAINT projetos_apontamentos_projeto_id_fkey FOREIGN KEY (projeto_id) REFERENCES public.projetos(id) ON DELETE CASCADE;

--
-- Name: projetos_apontamentos projetos_apontamentos_tarefa_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_apontamentos
    ADD CONSTRAINT projetos_apontamentos_tarefa_id_fkey FOREIGN KEY (tarefa_id) REFERENCES public.projetos_tarefas(id) ON DELETE SET NULL;

--
-- Name: projetos_cancelamentos projetos_cancelamentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_cancelamentos
    ADD CONSTRAINT projetos_cancelamentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_cancelamentos projetos_cancelamentos_projeto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_cancelamentos
    ADD CONSTRAINT projetos_cancelamentos_projeto_id_fkey FOREIGN KEY (projeto_id) REFERENCES public.projetos(id) ON DELETE CASCADE;

--
-- Name: projetos_carta projetos_carta_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_carta
    ADD CONSTRAINT projetos_carta_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_carta projetos_carta_projeto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_carta
    ADD CONSTRAINT projetos_carta_projeto_id_fkey FOREIGN KEY (projeto_id) REFERENCES public.projetos(id) ON DELETE CASCADE;

--
-- Name: projetos projetos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos
    ADD CONSTRAINT projetos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_participantes projetos_participantes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_participantes
    ADD CONSTRAINT projetos_participantes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_participantes projetos_participantes_projeto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_participantes
    ADD CONSTRAINT projetos_participantes_projeto_id_fkey FOREIGN KEY (projeto_id) REFERENCES public.projetos(id) ON DELETE CASCADE;

--
-- Name: projetos_reaberturas projetos_reaberturas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_reaberturas
    ADD CONSTRAINT projetos_reaberturas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_reaberturas projetos_reaberturas_projeto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_reaberturas
    ADD CONSTRAINT projetos_reaberturas_projeto_id_fkey FOREIGN KEY (projeto_id) REFERENCES public.projetos(id) ON DELETE CASCADE;

--
-- Name: projetos_tarefa_anexos projetos_tarefa_anexos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_anexos
    ADD CONSTRAINT projetos_tarefa_anexos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_tarefa_anexos projetos_tarefa_anexos_tarefa_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_anexos
    ADD CONSTRAINT projetos_tarefa_anexos_tarefa_id_fkey FOREIGN KEY (tarefa_id) REFERENCES public.projetos_tarefas(id) ON DELETE CASCADE;

--
-- Name: projetos_tarefa_atualizacoes projetos_tarefa_atualizacoes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_atualizacoes
    ADD CONSTRAINT projetos_tarefa_atualizacoes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_tarefa_atualizacoes projetos_tarefa_atualizacoes_tarefa_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_atualizacoes
    ADD CONSTRAINT projetos_tarefa_atualizacoes_tarefa_id_fkey FOREIGN KEY (tarefa_id) REFERENCES public.projetos_tarefas(id) ON DELETE CASCADE;

--
-- Name: projetos_tarefa_movimentos projetos_tarefa_movimentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_movimentos
    ADD CONSTRAINT projetos_tarefa_movimentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_tarefa_movimentos projetos_tarefa_movimentos_tarefa_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_movimentos
    ADD CONSTRAINT projetos_tarefa_movimentos_tarefa_id_fkey FOREIGN KEY (tarefa_id) REFERENCES public.projetos_tarefas(id) ON DELETE CASCADE;

--
-- Name: projetos_tarefa_pessoas projetos_tarefa_pessoas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_pessoas
    ADD CONSTRAINT projetos_tarefa_pessoas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_tarefa_pessoas projetos_tarefa_pessoas_tarefa_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefa_pessoas
    ADD CONSTRAINT projetos_tarefa_pessoas_tarefa_id_fkey FOREIGN KEY (tarefa_id) REFERENCES public.projetos_tarefas(id) ON DELETE CASCADE;

--
-- Name: projetos_tarefas projetos_tarefas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefas
    ADD CONSTRAINT projetos_tarefas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_tarefas projetos_tarefas_pai_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefas
    ADD CONSTRAINT projetos_tarefas_pai_id_fkey FOREIGN KEY (pai_id) REFERENCES public.projetos_tarefas(id) ON DELETE CASCADE;

--
-- Name: projetos_tarefas projetos_tarefas_predecessora_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefas
    ADD CONSTRAINT projetos_tarefas_predecessora_id_fkey FOREIGN KEY (predecessora_id) REFERENCES public.projetos_tarefas(id) ON DELETE SET NULL;

--
-- Name: projetos_tarefas projetos_tarefas_projeto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_tarefas
    ADD CONSTRAINT projetos_tarefas_projeto_id_fkey FOREIGN KEY (projeto_id) REFERENCES public.projetos(id) ON DELETE CASCADE;

--
-- Name: projetos_vinculos projetos_vinculos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_vinculos
    ADD CONSTRAINT projetos_vinculos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: projetos_vinculos projetos_vinculos_projeto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projetos_vinculos
    ADD CONSTRAINT projetos_vinculos_projeto_id_fkey FOREIGN KEY (projeto_id) REFERENCES public.projetos(id) ON DELETE CASCADE;

--
-- Name: protocolos_agendamentos protocolos_agendamentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_agendamentos
    ADD CONSTRAINT protocolos_agendamentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: protocolos_agendamentos protocolos_agendamentos_pedido_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_agendamentos
    ADD CONSTRAINT protocolos_agendamentos_pedido_id_fkey FOREIGN KEY (pedido_id) REFERENCES public.protocolos_pedidos(id) ON DELETE CASCADE;

--
-- Name: protocolos_faltas protocolos_faltas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_faltas
    ADD CONSTRAINT protocolos_faltas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: protocolos_feriados protocolos_feriados_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_feriados
    ADD CONSTRAINT protocolos_feriados_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: protocolos_formularios protocolos_formularios_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_formularios
    ADD CONSTRAINT protocolos_formularios_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: protocolos_formularios protocolos_formularios_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_formularios
    ADD CONSTRAINT protocolos_formularios_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id);

--
-- Name: protocolos_historico protocolos_historico_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_historico
    ADD CONSTRAINT protocolos_historico_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: protocolos_historico protocolos_historico_pedido_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_historico
    ADD CONSTRAINT protocolos_historico_pedido_id_fkey FOREIGN KEY (pedido_id) REFERENCES public.protocolos_pedidos(id) ON DELETE CASCADE;

--
-- Name: protocolos_pedidos protocolos_pedidos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_pedidos
    ADD CONSTRAINT protocolos_pedidos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: protocolos_pedidos protocolos_pedidos_encaminhar_para_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_pedidos
    ADD CONSTRAINT protocolos_pedidos_encaminhar_para_fkey FOREIGN KEY (encaminhar_para) REFERENCES public.unidades(id);

--
-- Name: protocolos_pedidos protocolos_pedidos_servico_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_pedidos
    ADD CONSTRAINT protocolos_pedidos_servico_id_fkey FOREIGN KEY (servico_id) REFERENCES public.protocolos_servicos(id);

--
-- Name: protocolos_pedidos protocolos_pedidos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_pedidos
    ADD CONSTRAINT protocolos_pedidos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id);

--
-- Name: protocolos_responsaveis protocolos_responsaveis_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_responsaveis
    ADD CONSTRAINT protocolos_responsaveis_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: protocolos_servicos protocolos_servicos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_servicos
    ADD CONSTRAINT protocolos_servicos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: protocolos_servicos protocolos_servicos_formulario_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_servicos
    ADD CONSTRAINT protocolos_servicos_formulario_id_fkey FOREIGN KEY (formulario_id) REFERENCES public.protocolos_formularios(id);

--
-- Name: protocolos_servicos protocolos_servicos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.protocolos_servicos
    ADD CONSTRAINT protocolos_servicos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id);

--
-- Name: quadro_colunas quadro_colunas_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quadro_colunas
    ADD CONSTRAINT quadro_colunas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: quadro_passagens quadro_passagens_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quadro_passagens
    ADD CONSTRAINT quadro_passagens_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: quadro_passagens quadro_passagens_de_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quadro_passagens
    ADD CONSTRAINT quadro_passagens_de_fk FOREIGN KEY (cliente_id, quadro, de) REFERENCES public.quadro_colunas(cliente_id, quadro, chave);

--
-- Name: quadro_passagens quadro_passagens_para_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quadro_passagens
    ADD CONSTRAINT quadro_passagens_para_fk FOREIGN KEY (cliente_id, quadro, para) REFERENCES public.quadro_colunas(cliente_id, quadro, chave);

--
-- Name: riscos riscos_ativo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.riscos
    ADD CONSTRAINT riscos_ativo_id_fkey FOREIGN KEY (ativo_id) REFERENCES public.ativos(id) ON DELETE SET NULL;

--
-- Name: riscos riscos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.riscos
    ADD CONSTRAINT riscos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: riscos riscos_mudanca_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.riscos
    ADD CONSTRAINT riscos_mudanca_id_fkey FOREIGN KEY (mudanca_id) REFERENCES public.mudancas(id) ON DELETE SET NULL;

--
-- Name: riscos riscos_projeto_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.riscos
    ADD CONSTRAINT riscos_projeto_id_fkey FOREIGN KEY (projeto_id) REFERENCES public.projetos(id) ON DELETE SET NULL;

--
-- Name: riscos riscos_responsavel_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.riscos
    ADD CONSTRAINT riscos_responsavel_id_fkey FOREIGN KEY (responsavel_id) REFERENCES public.users(id) ON DELETE SET NULL;

--
-- Name: riscos riscos_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.riscos
    ADD CONSTRAINT riscos_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE CASCADE;

--
-- Name: signum_challenges signum_challenges_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_challenges
    ADD CONSTRAINT signum_challenges_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: signum_challenges signum_challenges_envelope_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_challenges
    ADD CONSTRAINT signum_challenges_envelope_id_fkey FOREIGN KEY (envelope_id) REFERENCES public.signum_envelopes(id) ON DELETE CASCADE;

--
-- Name: signum_envelopes signum_envelopes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_envelopes
    ADD CONSTRAINT signum_envelopes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: signum_signers signum_signers_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_signers
    ADD CONSTRAINT signum_signers_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: signum_signers signum_signers_envelope_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_signers
    ADD CONSTRAINT signum_signers_envelope_id_fkey FOREIGN KEY (envelope_id) REFERENCES public.signum_envelopes(id) ON DELETE CASCADE;

--
-- Name: signum_signers signum_signers_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.signum_signers
    ADD CONSTRAINT signum_signers_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);

--
-- Name: tramite_acessos tramite_acessos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_acessos
    ADD CONSTRAINT tramite_acessos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: tramite_acessos tramite_acessos_processo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_acessos
    ADD CONSTRAINT tramite_acessos_processo_id_fkey FOREIGN KEY (processo_id) REFERENCES public.tramite_processos(id) ON DELETE CASCADE;

--
-- Name: tramite_acessos tramite_acessos_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_acessos
    ADD CONSTRAINT tramite_acessos_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: tramite_documentos tramite_documentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_documentos
    ADD CONSTRAINT tramite_documentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: tramite_documentos tramite_documentos_processo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_documentos
    ADD CONSTRAINT tramite_documentos_processo_id_fkey FOREIGN KEY (processo_id) REFERENCES public.tramite_processos(id) ON DELETE CASCADE;

--
-- Name: tramite_movimentos tramite_movimentos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_movimentos
    ADD CONSTRAINT tramite_movimentos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: tramite_movimentos tramite_movimentos_de_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_movimentos
    ADD CONSTRAINT tramite_movimentos_de_unidade_id_fkey FOREIGN KEY (de_unidade_id) REFERENCES public.unidades(id);

--
-- Name: tramite_movimentos tramite_movimentos_para_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_movimentos
    ADD CONSTRAINT tramite_movimentos_para_unidade_id_fkey FOREIGN KEY (para_unidade_id) REFERENCES public.unidades(id);

--
-- Name: tramite_movimentos tramite_movimentos_processo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_movimentos
    ADD CONSTRAINT tramite_movimentos_processo_id_fkey FOREIGN KEY (processo_id) REFERENCES public.tramite_processos(id) ON DELETE CASCADE;

--
-- Name: tramite_processos tramite_processos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_processos
    ADD CONSTRAINT tramite_processos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: tramite_processos tramite_processos_tipo_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_processos
    ADD CONSTRAINT tramite_processos_tipo_id_fkey FOREIGN KEY (tipo_id) REFERENCES public.tramite_tipos(id);

--
-- Name: tramite_processos tramite_processos_unidade_atual_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_processos
    ADD CONSTRAINT tramite_processos_unidade_atual_id_fkey FOREIGN KEY (unidade_atual_id) REFERENCES public.unidades(id);

--
-- Name: tramite_processos tramite_processos_unidade_origem_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_processos
    ADD CONSTRAINT tramite_processos_unidade_origem_id_fkey FOREIGN KEY (unidade_origem_id) REFERENCES public.unidades(id);

--
-- Name: tramite_tipos tramite_tipos_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tramite_tipos
    ADD CONSTRAINT tramite_tipos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: unidades unidades_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.unidades
    ADD CONSTRAINT unidades_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: unidades unidades_entidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.unidades
    ADD CONSTRAINT unidades_entidade_id_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id) ON DELETE RESTRICT;

--
-- Name: unidades unidades_parent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.unidades
    ADD CONSTRAINT unidades_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: user_consents user_consents_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_consents
    ADD CONSTRAINT user_consents_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: user_consents user_consents_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_consents
    ADD CONSTRAINT user_consents_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: user_scopes user_scopes_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_scopes
    ADD CONSTRAINT user_scopes_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: user_scopes user_scopes_departamento_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_scopes
    ADD CONSTRAINT user_scopes_departamento_id_fkey FOREIGN KEY (departamento_id) REFERENCES public.departamentos(id) ON DELETE RESTRICT;

--
-- Name: user_scopes user_scopes_entidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_scopes
    ADD CONSTRAINT user_scopes_entidade_id_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id) ON DELETE RESTRICT;

--
-- Name: user_scopes user_scopes_perfil_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_scopes
    ADD CONSTRAINT user_scopes_perfil_id_fkey FOREIGN KEY (perfil_id) REFERENCES public.perfis(id) ON DELETE RESTRICT;

--
-- Name: user_scopes user_scopes_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_scopes
    ADD CONSTRAINT user_scopes_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: user_scopes user_scopes_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_scopes
    ADD CONSTRAINT user_scopes_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

--
-- Name: users users_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: wiki_page_publico wiki_page_publico_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_page_publico
    ADD CONSTRAINT wiki_page_publico_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: wiki_page_publico wiki_page_publico_entidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_page_publico
    ADD CONSTRAINT wiki_page_publico_entidade_id_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id) ON DELETE RESTRICT;

--
-- Name: wiki_page_publico wiki_page_publico_page_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_page_publico
    ADD CONSTRAINT wiki_page_publico_page_id_fkey FOREIGN KEY (page_id) REFERENCES public.wiki_pages(id) ON DELETE CASCADE;

--
-- Name: wiki_page_publico wiki_page_publico_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_page_publico
    ADD CONSTRAINT wiki_page_publico_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT;

--
-- Name: wiki_pages wiki_pages_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_pages
    ADD CONSTRAINT wiki_pages_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: wiki_pages wiki_pages_parent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_pages
    ADD CONSTRAINT wiki_pages_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.wiki_pages(id) ON DELETE RESTRICT;

--
-- Name: wiki_pages wiki_pages_unidade_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_pages
    ADD CONSTRAINT wiki_pages_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL;

--
-- Name: wiki_revisions wiki_revisions_cliente_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_revisions
    ADD CONSTRAINT wiki_revisions_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id);

--
-- Name: wiki_revisions wiki_revisions_page_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.wiki_revisions
    ADD CONSTRAINT wiki_revisions_page_id_fkey FOREIGN KEY (page_id) REFERENCES public.wiki_pages(id) ON DELETE CASCADE;

--
-- Name: ad_group_mappings; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.ad_group_mappings ENABLE ROW LEVEL SECURITY;

--
-- Name: anonymous_consents; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.anonymous_consents ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_apontamentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_apontamentos ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_aprovacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_aprovacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_atribuicoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_atribuicoes ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_avaliacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_avaliacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_categorias; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_categorias ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_comentarios; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_comentarios ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_deflexoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_deflexoes ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_equipe_membros; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_equipe_membros ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_equipes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_equipes ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_eventos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_eventos ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_eventos_config; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_eventos_config ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_evidencias; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_evidencias ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_feriados; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_feriados ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_ia_sugestoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_ia_sugestoes ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_importacao; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_importacao ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_indicadores_dia; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_indicadores_dia ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_oferta_etapas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_oferta_etapas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_oferta_tarefas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_oferta_tarefas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_ofertas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_ofertas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_passagens; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_passagens ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_politicas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_politicas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_recorrencia_aberturas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_recorrencia_aberturas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_recorrencias; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_recorrencias ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_regras; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_regras ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_respostas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_respostas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_slas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_slas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_solicitacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_solicitacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_tarefas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_tarefas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_visitas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_visitas ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_whatsapp_mensagens; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_whatsapp_mensagens ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_whatsapp_roteiro; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_whatsapp_roteiro ENABLE ROW LEVEL SECURITY;

--
-- Name: atendimento_xla; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.atendimento_xla ENABLE ROW LEVEL SECURITY;

--
-- Name: ativo_relacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.ativo_relacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: ativos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.ativos ENABLE ROW LEVEL SECURITY;

--
-- Name: ativos_credenciais; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.ativos_credenciais ENABLE ROW LEVEL SECURITY;

--
-- Name: blog_post_publico; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.blog_post_publico ENABLE ROW LEVEL SECURITY;

--
-- Name: blog_posts; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.blog_posts ENABLE ROW LEVEL SECURITY;

--
-- Name: branding_settings; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.branding_settings ENABLE ROW LEVEL SECURITY;

--
-- Name: calendar_event_publico; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.calendar_event_publico ENABLE ROW LEVEL SECURITY;

--
-- Name: calendar_events; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.calendar_events ENABLE ROW LEVEL SECURITY;

--
-- Name: calendar_rooms; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.calendar_rooms ENABLE ROW LEVEL SECURITY;

--
-- Name: canais_email; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.canais_email ENABLE ROW LEVEL SECURITY;

--
-- Name: canais_whatsapp; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.canais_whatsapp ENABLE ROW LEVEL SECURITY;

--
-- Name: catalog_services; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.catalog_services ENABLE ROW LEVEL SECURITY;

--
-- Name: cofre_administra; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.cofre_administra ENABLE ROW LEVEL SECURITY;

--
-- Name: cofre_pasta_membros; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.cofre_pasta_membros ENABLE ROW LEVEL SECURITY;

--
-- Name: cofre_pastas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.cofre_pastas ENABLE ROW LEVEL SECURITY;

--
-- Name: cofre_retiradas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.cofre_retiradas ENABLE ROW LEVEL SECURITY;

--
-- Name: cofre_segredos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.cofre_segredos ENABLE ROW LEVEL SECURITY;

--
-- Name: contact_messages; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.contact_messages ENABLE ROW LEVEL SECURITY;

--
-- Name: contratos_contratos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.contratos_contratos ENABLE ROW LEVEL SECURITY;

--
-- Name: contratos_fornecedores; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.contratos_fornecedores ENABLE ROW LEVEL SECURITY;

--
-- Name: contratos_licencas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.contratos_licencas ENABLE ROW LEVEL SECURITY;

--
-- Name: correio_recebidos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.correio_recebidos ENABLE ROW LEVEL SECURITY;

--
-- Name: data_subject_requests; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.data_subject_requests ENABLE ROW LEVEL SECURITY;

--
-- Name: departamentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.departamentos ENABLE ROW LEVEL SECURITY;

--
-- Name: directory_profiles; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.directory_profiles ENABLE ROW LEVEL SECURITY;

--
-- Name: entidades; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.entidades ENABLE ROW LEVEL SECURITY;

--
-- Name: example_items; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.example_items ENABLE ROW LEVEL SECURITY;

--
-- Name: fazenda_pecas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.fazenda_pecas ENABLE ROW LEVEL SECURITY;

--
-- Name: fazenda_processos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.fazenda_processos ENABLE ROW LEVEL SECURITY;

--
-- Name: files_folder_acl; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.files_folder_acl ENABLE ROW LEVEL SECURITY;

--
-- Name: files_folders; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.files_folders ENABLE ROW LEVEL SECURITY;

--
-- Name: files_objects; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.files_objects ENABLE ROW LEVEL SECURITY;

--
-- Name: ia_conexoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.ia_conexoes ENABLE ROW LEVEL SECURITY;

--
-- Name: ia_uso; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.ia_uso ENABLE ROW LEVEL SECURITY;

--
-- Name: iam_sso_sincronizacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.iam_sso_sincronizacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: integracoes_conexoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.integracoes_conexoes ENABLE ROW LEVEL SECURITY;

--
-- Name: integracoes_depara; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.integracoes_depara ENABLE ROW LEVEL SECURITY;

--
-- Name: integracoes_itens; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.integracoes_itens ENABLE ROW LEVEL SECURITY;

--
-- Name: integracoes_tarefas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.integracoes_tarefas ENABLE ROW LEVEL SECURITY;

--
-- Name: mercurio_messages; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.mercurio_messages ENABLE ROW LEVEL SECURITY;

--
-- Name: mercurio_reads; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.mercurio_reads ENABLE ROW LEVEL SECURITY;

--
-- Name: mercurio_room_members; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.mercurio_room_members ENABLE ROW LEVEL SECURITY;

--
-- Name: mercurio_rooms; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.mercurio_rooms ENABLE ROW LEVEL SECURITY;

--
-- Name: mudanca_congelamentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.mudanca_congelamentos ENABLE ROW LEVEL SECURITY;

--
-- Name: mudancas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.mudancas ENABLE ROW LEVEL SECURITY;

--
-- Name: mudancas_aprovacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.mudancas_aprovacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: mudancas_vinculos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.mudancas_vinculos ENABLE ROW LEVEL SECURITY;

--
-- Name: notificacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.notificacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: notificacoes_preferencias; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.notificacoes_preferencias ENABLE ROW LEVEL SECURITY;

--
-- Name: ocorrencias; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.ocorrencias ENABLE ROW LEVEL SECURITY;

--
-- Name: ocorrencias_atualizacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.ocorrencias_atualizacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: perfis; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.perfis ENABLE ROW LEVEL SECURITY;

--
-- Name: ad_group_mappings por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.ad_group_mappings USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: anonymous_consents por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.anonymous_consents USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_apontamentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_apontamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_aprovacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_aprovacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_atribuicoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_atribuicoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_avaliacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_avaliacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_categorias por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_categorias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_comentarios por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_comentarios USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_deflexoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_deflexoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_equipe_membros por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_equipe_membros USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_equipes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_equipes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_eventos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_eventos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_eventos_config por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_eventos_config USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_evidencias por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_evidencias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_feriados por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_feriados USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_ia_sugestoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_ia_sugestoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_importacao por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_importacao USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_indicadores_dia por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_indicadores_dia USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_oferta_etapas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_oferta_etapas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_oferta_tarefas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_oferta_tarefas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_ofertas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_ofertas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_passagens por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_passagens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_politicas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_politicas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_recorrencia_aberturas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_recorrencia_aberturas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_recorrencias por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_recorrencias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_regras por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_regras USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_respostas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_respostas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_slas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_slas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_solicitacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_solicitacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_tarefas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_tarefas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_visitas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_visitas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_whatsapp_mensagens por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_whatsapp_mensagens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_whatsapp_roteiro por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_whatsapp_roteiro USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: atendimento_xla por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.atendimento_xla USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: ativo_relacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.ativo_relacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: ativos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.ativos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: ativos_credenciais por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.ativos_credenciais USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: blog_post_publico por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.blog_post_publico USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: blog_posts por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.blog_posts USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: branding_settings por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.branding_settings USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: calendar_event_publico por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.calendar_event_publico USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: calendar_events por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.calendar_events USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: calendar_rooms por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.calendar_rooms USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: canais_email por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.canais_email USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: canais_whatsapp por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.canais_whatsapp USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: catalog_services por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.catalog_services USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: cofre_administra por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.cofre_administra USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: cofre_pasta_membros por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.cofre_pasta_membros USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: cofre_pastas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.cofre_pastas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: cofre_retiradas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.cofre_retiradas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: cofre_segredos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.cofre_segredos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: contact_messages por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.contact_messages USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: contratos_contratos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.contratos_contratos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: contratos_fornecedores por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.contratos_fornecedores USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: contratos_licencas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.contratos_licencas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: correio_recebidos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.correio_recebidos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: data_subject_requests por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.data_subject_requests USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: departamentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.departamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: directory_profiles por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.directory_profiles USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: entidades por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.entidades USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: example_items por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.example_items USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: fazenda_pecas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.fazenda_pecas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: fazenda_processos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.fazenda_processos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: files_folder_acl por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.files_folder_acl USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: files_folders por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.files_folders USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: files_objects por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.files_objects USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: ia_conexoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.ia_conexoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: ia_uso por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.ia_uso USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: iam_sso_sincronizacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.iam_sso_sincronizacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: integracoes_conexoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.integracoes_conexoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: integracoes_depara por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.integracoes_depara USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: integracoes_itens por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.integracoes_itens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: integracoes_tarefas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.integracoes_tarefas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: mercurio_messages por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.mercurio_messages USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: mercurio_reads por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.mercurio_reads USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: mercurio_room_members por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.mercurio_room_members USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: mercurio_rooms por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.mercurio_rooms USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: mudanca_congelamentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.mudanca_congelamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: mudancas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.mudancas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: mudancas_aprovacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.mudancas_aprovacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: mudancas_vinculos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.mudancas_vinculos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: notificacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.notificacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: notificacoes_preferencias por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.notificacoes_preferencias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: ocorrencias por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.ocorrencias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: ocorrencias_atualizacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.ocorrencias_atualizacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: perfis por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.perfis USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: problemas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.problemas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: problemas_ativos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.problemas_ativos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: problemas_incidentes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.problemas_incidentes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: produtos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.produtos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_apontamentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_apontamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_cancelamentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_cancelamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_carta por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_carta USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_participantes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_participantes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_reaberturas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_reaberturas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_tarefa_anexos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_tarefa_anexos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_tarefa_atualizacoes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_tarefa_atualizacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_tarefa_movimentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_tarefa_movimentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_tarefa_pessoas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_tarefa_pessoas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_tarefas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_tarefas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: projetos_vinculos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.projetos_vinculos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: protocolos_agendamentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.protocolos_agendamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: protocolos_faltas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.protocolos_faltas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: protocolos_feriados por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.protocolos_feriados USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: protocolos_formularios por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.protocolos_formularios USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: protocolos_historico por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.protocolos_historico USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: protocolos_pedidos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.protocolos_pedidos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: protocolos_responsaveis por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.protocolos_responsaveis USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: protocolos_servicos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.protocolos_servicos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: quadro_colunas por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.quadro_colunas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: quadro_passagens por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.quadro_passagens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: riscos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.riscos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: signum_challenges por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.signum_challenges USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: signum_envelopes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.signum_envelopes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: signum_signers por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.signum_signers USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: tramite_acessos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.tramite_acessos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: tramite_documentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.tramite_documentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: tramite_movimentos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.tramite_movimentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: tramite_processos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.tramite_processos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: tramite_tipos por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.tramite_tipos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: unidades por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.unidades USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: user_consents por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.user_consents USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: user_scopes por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.user_scopes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: users por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.users USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: wiki_page_publico por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.wiki_page_publico USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: wiki_pages por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.wiki_pages USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: wiki_revisions por_cliente; Type: POLICY; Schema: public; Owner: -
--

CREATE POLICY por_cliente ON public.wiki_revisions USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

--
-- Name: problemas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.problemas ENABLE ROW LEVEL SECURITY;

--
-- Name: problemas_ativos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.problemas_ativos ENABLE ROW LEVEL SECURITY;

--
-- Name: problemas_incidentes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.problemas_incidentes ENABLE ROW LEVEL SECURITY;

--
-- Name: produtos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.produtos ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_apontamentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_apontamentos ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_cancelamentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_cancelamentos ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_carta; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_carta ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_participantes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_participantes ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_reaberturas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_reaberturas ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_tarefa_anexos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_tarefa_anexos ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_tarefa_atualizacoes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_tarefa_atualizacoes ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_tarefa_movimentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_tarefa_movimentos ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_tarefa_pessoas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_tarefa_pessoas ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_tarefas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_tarefas ENABLE ROW LEVEL SECURITY;

--
-- Name: projetos_vinculos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.projetos_vinculos ENABLE ROW LEVEL SECURITY;

--
-- Name: protocolos_agendamentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.protocolos_agendamentos ENABLE ROW LEVEL SECURITY;

--
-- Name: protocolos_faltas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.protocolos_faltas ENABLE ROW LEVEL SECURITY;

--
-- Name: protocolos_feriados; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.protocolos_feriados ENABLE ROW LEVEL SECURITY;

--
-- Name: protocolos_formularios; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.protocolos_formularios ENABLE ROW LEVEL SECURITY;

--
-- Name: protocolos_historico; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.protocolos_historico ENABLE ROW LEVEL SECURITY;

--
-- Name: protocolos_pedidos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.protocolos_pedidos ENABLE ROW LEVEL SECURITY;

--
-- Name: protocolos_responsaveis; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.protocolos_responsaveis ENABLE ROW LEVEL SECURITY;

--
-- Name: protocolos_servicos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.protocolos_servicos ENABLE ROW LEVEL SECURITY;

--
-- Name: quadro_colunas; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.quadro_colunas ENABLE ROW LEVEL SECURITY;

--
-- Name: quadro_passagens; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.quadro_passagens ENABLE ROW LEVEL SECURITY;

--
-- Name: riscos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.riscos ENABLE ROW LEVEL SECURITY;

--
-- Name: signum_challenges; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.signum_challenges ENABLE ROW LEVEL SECURITY;

--
-- Name: signum_envelopes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.signum_envelopes ENABLE ROW LEVEL SECURITY;

--
-- Name: signum_signers; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.signum_signers ENABLE ROW LEVEL SECURITY;

--
-- Name: tramite_acessos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.tramite_acessos ENABLE ROW LEVEL SECURITY;

--
-- Name: tramite_documentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.tramite_documentos ENABLE ROW LEVEL SECURITY;

--
-- Name: tramite_movimentos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.tramite_movimentos ENABLE ROW LEVEL SECURITY;

--
-- Name: tramite_processos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.tramite_processos ENABLE ROW LEVEL SECURITY;

--
-- Name: tramite_tipos; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.tramite_tipos ENABLE ROW LEVEL SECURITY;

--
-- Name: unidades; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.unidades ENABLE ROW LEVEL SECURITY;

--
-- Name: user_consents; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.user_consents ENABLE ROW LEVEL SECURITY;

--
-- Name: user_scopes; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.user_scopes ENABLE ROW LEVEL SECURITY;

--
-- Name: users; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.users ENABLE ROW LEVEL SECURITY;

--
-- Name: wiki_page_publico; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.wiki_page_publico ENABLE ROW LEVEL SECURITY;

--
-- Name: wiki_pages; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.wiki_pages ENABLE ROW LEVEL SECURITY;

--
-- Name: wiki_revisions; Type: ROW SECURITY; Schema: public; Owner: -
--

ALTER TABLE public.wiki_revisions ENABLE ROW LEVEL SECURITY;

--
-- PostgreSQL database dump complete
--

-- +goose StatementEnd

-- Dados de produto. O primeiro cliente nasce aqui; as linhas a seguir
-- recebem o cliente pelo default da coluna (o único cliente).
-- +goose StatementBegin
SET LOCAL search_path = public;

INSERT INTO controle.clientes (nome) VALUES ('Cliente principal');
INSERT INTO controle.roteamento (cliente_id) SELECT id FROM controle.clientes;

INSERT INTO public.users (id, keycloak_subject, username, email, display_name, active, password_hash, roles, failed_login_attempts, locked_until, created_at, updated_at, last_seen_at, groups, ad_synced_at, contato_email, contato_whatsapp, contato_respondido_em, desativada_pelo_sso, avatar_key) VALUES ('6d6f6e69-746f-4072-a000-6d656e746f00', 'sistema:monitoramento', 'sistema.monitoramento', 'monitoramento@sistema.invalid', 'Monitoramento', false, NULL, '{}', 0, NULL, '2026-12-01 04:44:47.413873+00', '2026-12-01 04:44:47.563494+00', NULL, '{}', NULL, '', '', NULL, true, '');
INSERT INTO public.users (id, keycloak_subject, username, email, display_name, active, password_hash, roles, failed_login_attempts, locked_until, created_at, updated_at, last_seen_at, groups, ad_synced_at, contato_email, contato_whatsapp, contato_respondido_em, desativada_pelo_sso, avatar_key) VALUES ('696d706f-7274-4163-a000-676c70690000', 'sistema:importacao', 'sistema.importacao', 'importacao@sistema.invalid', 'Importação', false, NULL, '{}', 0, NULL, '2026-12-01 04:44:47.46665+00', '2026-12-01 04:44:47.563494+00', NULL, '{}', NULL, '', '', NULL, true, '');
INSERT INTO public.perfis (id, slug, nome, descricao, permissoes, sistema, ativo, created_at, updated_at) VALUES ('1fc7629d-f599-4b24-beab-251652f12a38', 'administrador', 'Administrador da Plataforma', 'Acesso total: módulos, identidade, estrutura organizacional e todos os plugins.', '{*}', true, true, '2026-12-01 04:44:46.445696+00', '2026-12-01 04:44:46.445696+00');
INSERT INTO public.perfis (id, slug, nome, descricao, permissoes, sistema, ativo, created_at, updated_at) VALUES ('35f2d427-1191-4586-bab4-d515b3790382', 'auditor', 'Auditor', 'Leitura da trilha de auditoria, verificação da cadeia de integridade e consulta de usuários.', '{audit:read,audit:verify,users:read,monitoring:read}', true, true, '2026-12-01 04:44:46.445696+00', '2026-12-01 04:44:46.445696+00');
INSERT INTO public.perfis (id, slug, nome, descricao, permissoes, sistema, ativo, created_at, updated_at) VALUES ('8ef855ff-9df3-4a4b-9a73-014fb039618b', 'gestor-iam', 'Gestor de Identidade', 'Administra usuários, lotações, perfis e o mapeamento de grupos do AD.', '{users:read,users:manage,iam:manage}', true, true, '2026-12-01 04:44:46.445696+00', '2026-12-01 04:44:46.445696+00');
INSERT INTO public.perfis (id, slug, nome, descricao, permissoes, sistema, ativo, created_at, updated_at) VALUES ('a51c905b-8b5d-424f-b57d-462dbd3d96bd', 'gestor-conteudo', 'Gestor de Conteúdo', 'Publica comunicados, mantém o catálogo de serviços e modera a wiki.', '{blog:manage,catalog:manage,wiki:manage,contact:read,contact:manage}', true, true, '2026-12-01 04:44:46.445696+00', '2026-12-01 04:44:46.445696+00');
INSERT INTO public.perfis (id, slug, nome, descricao, permissoes, sistema, ativo, created_at, updated_at) VALUES ('c0d5e60f-b869-4b23-ad9e-c6cddc4babd2', 'servidor', 'Servidor', 'Perfil básico de colaborador autenticado (sem permissões administrativas).', '{atendimento:abrir}', true, true, '2026-12-01 04:44:46.445696+00', '2026-12-01 04:44:47.486492+00');
INSERT INTO public.perfis (id, slug, nome, descricao, permissoes, sistema, ativo, created_at, updated_at) VALUES ('4e90df92-0b28-4be6-a95f-bbcac3d1ac52', 'tecnico', 'Técnico de Atendimento', 'Atende a fila de chamados da unidade, assume e resolve solicitações, gerencia ativos, problemas e mudanças.', '{atendimento:abrir,atendimento:atender,atendimento:manage,problemas:read,problemas:manage,mudancas:manage,ativos:read,ativos:manage,projetos:read}', true, true, '2026-12-01 04:44:47.578732+00', '2026-12-01 04:44:47.578732+00');
INSERT INTO public.perfis (id, slug, nome, descricao, permissoes, sistema, ativo, created_at, updated_at) VALUES ('ebe2d933-87d8-4b2a-b2cc-fc54b7b1b2a1', 'protocolo', 'Protocolo', 'Abre e tramita processos administrativos.', '{tramite:create,tramite:route,protocolos:tratar,protocolos:abrir}', true, true, '2026-12-01 04:44:46.445696+00', '2026-12-01 04:44:47.819295+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('problemas', 'registrado', 0, 'Registrados', '', 'info', true, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('problemas', 'em_analise', 1, 'Em análise', '', 'info', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('problemas', 'erro_conhecido', 2, 'Erros conhecidos', '', 'warning', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('problemas', 'resolvido', 3, 'Resolvidos', '', 'success', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('problemas', 'encerrado', 4, 'Encerrados', '', 'neutral', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('mudancas', 'rascunho', 0, 'Rascunho', '', 'neutral', true, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('mudancas', 'em_avaliacao', 1, 'Em avaliação', '', 'info', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('mudancas', 'aprovada', 2, 'Aprovadas', '', 'success', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('mudancas', 'em_execucao', 3, 'Em execução', '', 'info', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('mudancas', 'concluida', 4, 'Concluídas', '', 'success', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('mudancas', 'fechada', 5, 'Rejeitada / Falhou', '', 'danger', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('projetos', 'planejado', 0, 'Planejados', '', 'info', true, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('projetos', 'em_andamento', 1, 'Em andamento', '', 'warning', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('projetos', 'suspenso', 2, 'Suspensos', '', 'danger', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('projetos', 'concluido', 3, 'Concluídos', '', 'success', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('projetos', 'cancelado', 4, 'Cancelados', '', 'neutral', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('tarefas', 'a_fazer', 0, 'A fazer', '', 'neutral', true, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('tarefas', 'em_andamento', 1, 'Em andamento', '', 'info', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('tarefas', 'concluida', 2, 'Concluída', '', 'success', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('tarefas', 'bloqueada', 3, 'Bloqueada', '', 'danger', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('ativos', 'planejado', 0, 'Planejado', '', 'info', true, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('ativos', 'em_uso', 1, 'Em uso', '', 'success', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('ativos', 'manutencao', 2, 'Em manutenção', '', 'warning', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('ativos', 'desativado', 3, 'Desativado', '', 'neutral', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('fila', 'aberto', 1, 'Abertas', '', 'info', true, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('fila', 'em_atendimento', 2, 'Em atendimento', '', 'info', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('fila', 'aguardando_servidor', 3, 'Aguardando o servidor', '', 'warning', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('fila', 'aguardando_terceiro', 4, 'Aguardando terceiro', '', 'warning', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('fila', 'concluida', 5, 'Concluídas', '', 'success', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('fila', 'encerrado', 6, 'Encerradas', '', 'neutral', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('fila', 'cancelado', 7, 'Canceladas', '', 'danger', false, true, '2026-12-01 04:44:47.366513+00');
INSERT INTO public.quadro_colunas (quadro, chave, ordem, nome, cor, tom, entrada, ativa, updated_at) VALUES ('fila', 'aguardando_aprovacao', 0, 'Aguardando aprovação', '', 'warning', false, true, '2026-12-01 04:44:47.424561+00');
INSERT INTO public.tramite_tipos (id, slug, nome, descricao, ativo) VALUES ('81cc5f39-54a1-4032-a830-a3344c7ac4cc', 'requerimento', 'Requerimento', 'Pedido formal de um interessado.', true);
INSERT INTO public.tramite_tipos (id, slug, nome, descricao, ativo) VALUES ('26b7addb-36cd-4cac-9c03-b0eb88e6335a', 'memorando', 'Memorando', 'Comunicação interna entre unidades.', true);
INSERT INTO public.tramite_tipos (id, slug, nome, descricao, ativo) VALUES ('f0fa60b0-d292-4d6f-94af-0b5de53f0aa1', 'oficio', 'Ofício', 'Comunicação oficial com órgãos externos.', true);
INSERT INTO public.tramite_tipos (id, slug, nome, descricao, ativo) VALUES ('3d39fc49-0078-458f-8874-15553e0ae12f', 'contratacao', 'Contratação', 'Instrução de processo de contratação.', true);
INSERT INTO public.tramite_tipos (id, slug, nome, descricao, ativo) VALUES ('6cadc23c-ae0a-428b-82e3-9885b8bb3dad', 'outros', 'Outros', 'Demais processos administrativos.', true);
INSERT INTO public.mercurio_rooms (id, kind, name, description, ad_group, departamento_id, dm_key, archived, created_by, created_at, updated_at) VALUES ('d271ae49-0514-43ec-a7f9-e634360cff76', 'global', 'Geral', 'Canal aberto a todos os colaboradores autenticados.', '', NULL, NULL, false, NULL, '2026-12-01 04:44:46.445696+00', '2026-12-01 04:44:46.445696+00');
INSERT INTO public.atendimento_slas (id, nome, descricao, tempo_resposta_minutos, tempo_solucao_minutos, pausar_em_espera, calendario_tipo, unidade_id, ativa, created_at, updated_at) VALUES ('a0000001-0000-0000-0000-000000000001', 'SLA N1 - Alta Prioridade (4h)', 'Atendimento em até 30 min e Solução em até 4 horas úteis (GLPI N1)', 30, 240, true, 'expediente', NULL, true, '2026-12-01 04:44:47.584647+00', '2026-12-01 04:44:47.584647+00');
INSERT INTO public.atendimento_slas (id, nome, descricao, tempo_resposta_minutos, tempo_solucao_minutos, pausar_em_espera, calendario_tipo, unidade_id, ativa, created_at, updated_at) VALUES ('a0000001-0000-0000-0000-000000000002', 'SLA N2 - Média Prioridade (24h)', 'Atendimento em até 2 horas e Solução em até 24 horas úteis (GLPI N2)', 120, 1440, true, 'expediente', NULL, true, '2026-12-01 04:44:47.584647+00', '2026-12-01 04:44:47.584647+00');
INSERT INTO public.atendimento_slas (id, nome, descricao, tempo_resposta_minutos, tempo_solucao_minutos, pausar_em_espera, calendario_tipo, unidade_id, ativa, created_at, updated_at) VALUES ('a0000001-0000-0000-0000-000000000003', 'SLA N3 - Baixa Prioridade (36h)', 'Atendimento em até 2 horas e Solução em até 36 horas úteis (GLPI N3)', 120, 2160, true, 'expediente', NULL, true, '2026-12-01 04:44:47.584647+00', '2026-12-01 04:44:47.584647+00');
INSERT INTO public.atendimento_ofertas (id, nome, descricao, produto_id, unidade_id, ativa, created_at, updated_at, tipo, campos, categoria_id, icone, ordem, sla_id) VALUES ('6d6f6e69-746f-4072-a000-6f6665727461', 'Alerta do Monitoramento', 'Abertura automática de incidente gerado por alertas de infraestrutura e serviços (Alertmanager / Prometheus).', NULL, NULL, true, '2026-12-01 04:44:47.582616+00', '2026-12-01 04:44:47.582616+00', 'incidente', '[]', NULL, 'alert-triangle', 999, NULL);
INSERT INTO public.atendimento_eventos_config (unico, oferta_id, updated_at, updated_by) VALUES (true, '6d6f6e69-746f-4072-a000-6f6665727461', '2026-12-01 04:44:47.582616+00', NULL);
INSERT INTO public.branding_settings (id, app_name, app_description, org_name, logo_url, favicon_url, support_email, support_phone, support_hours, tokens, updated_at, updated_by) VALUES ('default', 'SCAP', 'Sistema Central de Administração Pública: processo eletrônico, ouvidoria, transparência, bens, compras, pessoas, finanças e tributação numa plataforma só.', 'SCAP', '', '', '', '', '', '{}', '2026-12-01 04:44:47.843638+00', '');
INSERT INTO public.feature_flags (key, enabled, description, updated_at, updated_by) VALUES ('module_exemplos_enabled', true, 'Habilita a exibição e uso do Módulo Modelo (Exemplo Blueprint).', '2026-12-01 04:44:46.445696+00', NULL);
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP SCHEMA controle CASCADE;
DO $$
DECLARE r record;
BEGIN
    -- Tudo do schema public, menos o controle de versão do goose.
    FOR r IN SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
              WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v', 'm')
                AND c.relname <> 'goose_db_version'
    LOOP
        EXECUTE format('DROP TABLE IF EXISTS public.%I CASCADE', r.relname);
    END LOOP;
    FOR r IN SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
              WHERE n.nspname = 'public' AND c.relkind = 'S' AND c.relname <> 'goose_db_version_id_seq'
    LOOP
        EXECUTE format('DROP SEQUENCE IF EXISTS public.%I CASCADE', r.relname);
    END LOOP;
    FOR r IN SELECT p.oid::regprocedure AS f FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
              LEFT JOIN pg_depend d ON d.objid = p.oid AND d.deptype = 'e'
              WHERE n.nspname = 'public' AND d.objid IS NULL
    LOOP
        EXECUTE format('DROP FUNCTION IF EXISTS %s CASCADE', r.f);
    END LOOP;
    FOR r IN SELECT t.typname FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
              LEFT JOIN pg_depend d ON d.objid = t.oid AND d.deptype = 'e'
              WHERE n.nspname = 'public' AND t.typtype IN ('e', 'd', 'c') AND d.objid IS NULL
                AND NOT EXISTS (SELECT 1 FROM pg_class c WHERE c.reltype = t.oid)
    LOOP
        EXECUTE format('DROP TYPE IF EXISTS public.%I CASCADE', r.typname);
    END LOOP;
END $$;
-- +goose StatementEnd
