-- +goose Up
-- Uma corrente de auditoria por cliente (ADR 093, item 6). Antes, todos os
-- clientes passavam por uma trava global (pg_advisory_xact_lock(7300101))
-- numa corrente só: a gravação de um esperava a do outro, e um cliente
-- não podia sair do banco sem quebrar a corrente dos demais.
--
-- As linhas que já existem formam a corrente do cliente principal, sem
-- recalcular nenhum hash: o cliente não entra no digest, e a posição e o
-- prev_hash de cada linha continuam os mesmos. Trocar uma linha de cliente
-- quebra os elos das duas correntes, e a verificação acusa.
--
-- O que é gravado sem cliente na sessão (rotina da plataforma) vai para a
-- corrente da plataforma, de cliente 00000000-0000-0000-0000-000000000000.

-- Com valor padrão constante, o ADD COLUMN só muda o catálogo: nenhuma
-- linha é reescrita, e as travas de imutabilidade não disparam.
-- +goose StatementBegin
DO $$
DECLARE
    v_principal uuid := (SELECT id FROM controle.clientes ORDER BY created_at, id LIMIT 1);
BEGIN
    EXECUTE format('ALTER TABLE audit_logs ADD COLUMN cliente_id uuid NOT NULL DEFAULT %L', v_principal);
END $$;
-- +goose StatementEnd
ALTER TABLE audit_logs ALTER COLUMN cliente_id DROP DEFAULT;

DROP INDEX idx_audit_logs_chain_pos;
CREATE UNIQUE INDEX idx_audit_logs_cliente_chain_pos ON audit_logs (cliente_id, chain_pos);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.audit_logs_chain() RETURNS trigger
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
-- +goose StatementEnd

DROP FUNCTION public.audit_verify_chain(bigint, bigint);

-- +goose StatementBegin
CREATE FUNCTION public.audit_verify_chain(p_cliente uuid, p_from bigint DEFAULT 1, p_limit bigint DEFAULT NULL::bigint)
    RETURNS TABLE(checked bigint, valid boolean, first_invalid_pos bigint, reason text)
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
-- +goose StatementEnd

-- +goose Down
-- Só volta enquanto houver uma corrente: com mais de um cliente, as
-- posições se repetem e o índice único global não pode voltar.
DROP FUNCTION public.audit_verify_chain(uuid, bigint, bigint);

-- +goose StatementBegin
CREATE FUNCTION public.audit_verify_chain(p_from bigint DEFAULT 1, p_limit bigint DEFAULT NULL::bigint)
    RETURNS TABLE(checked bigint, valid boolean, first_invalid_pos bigint, reason text)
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
        SELECT hash INTO v_prev FROM audit_logs WHERE chain_pos = p_from - 1;
        IF v_prev IS NULL THEN
            RETURN QUERY SELECT 0::BIGINT, false, p_from - 1, 'elo anterior ausente'::TEXT;
            RETURN;
        END IF;
    END IF;

    FOR r IN
        SELECT * FROM audit_logs WHERE chain_pos >= GREATEST(p_from, 1)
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

CREATE OR REPLACE FUNCTION public.audit_logs_chain() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    v_pos  BIGINT;
    v_hash TEXT;
BEGIN
    -- Chave fixa do lock da cadeia de auditoria do Nova.
    PERFORM pg_advisory_xact_lock(7300101);
    SELECT chain_pos, hash INTO v_pos, v_hash
      FROM audit_logs ORDER BY chain_pos DESC LIMIT 1;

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
-- +goose StatementEnd

DROP INDEX idx_audit_logs_cliente_chain_pos;
CREATE UNIQUE INDEX idx_audit_logs_chain_pos ON audit_logs (chain_pos);
-- DROP COLUMN é só catálogo (as travas de imutabilidade não disparam).
ALTER TABLE audit_logs DROP COLUMN cliente_id;
