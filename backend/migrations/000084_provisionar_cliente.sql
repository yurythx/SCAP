-- Provisionar um cliente novo (ADR 093): cria o cliente, o roteamento e os
-- domínios, e copia do cliente mais antigo (o modelo) só os dados de
-- produto que as migrações semearam. Os dados do órgão (unidades,
-- pessoas, chamados, processos) não vão.
--
-- Roda com o dono das tabelas (comando clientes): o papel da aplicação não
-- grava no controle e por isso não consegue provisionar.

-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION controle.provisionar_cliente(p_nome text, p_hosts text[] DEFAULT '{}', p_emissor_sso text DEFAULT NULL)
    RETURNS uuid
    LANGUAGE plpgsql AS $$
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
-- +goose StatementEnd

-- Apagar um cliente inteiro (depois de exportado): as linhas dele em todas
-- as tabelas, na trilha, no outbox, na numeração e no controle. Os
-- gatilhos (trilha imutável) e as chaves estrangeiras ficam desligados só
-- nesta transação; exige superusuário e o nome exato como confirmação.
-- +goose StatementBegin
CREATE FUNCTION controle.apagar_cliente(p_cliente uuid, p_confirmacao text)
    RETURNS bigint
    LANGUAGE plpgsql AS $$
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
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION controle.apagar_cliente(uuid, text);
DROP FUNCTION controle.provisionar_cliente(text, text[], text);
