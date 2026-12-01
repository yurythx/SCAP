-- Cliente em todas as tabelas de negócio, com RLS (ADR 093, entrega 0.1).
--
-- Toda tabela do schema public ganha cliente_id e a política por_cliente,
-- exceto as da plataforma (controle.tabelas_da_plataforma) e as que já
-- tratam o cliente por conta própria (outbox, auditoria, numeração). Um
-- teste do CI confere que toda tabela nova nasce com cliente e política.
--
-- A política vale para o papel da aplicação (sem superusuário). Nesta
-- etapa, uma conexão sem cliente (rotina da plataforma ainda não
-- convertida) enxerga tudo; a requisição sempre tem cliente e enxerga só
-- o dela. Depois que as rotinas rodarem por cliente ou em modo sistema,
-- controle.ve_cliente passa a recusar a conexão sem cliente.
--
-- As chaves naturais (número, slug, CPF, e-mail, login, feriado) passam a
-- ser únicas por cliente, e as tabelas de linha única (identidade visual,
-- canais) passam a ter uma linha por cliente.

-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION controle.tabelas_da_plataforma() RETURNS text[]
    LANGUAGE sql IMMUTABLE AS $$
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

-- O cliente que a conexão enxerga. Sem cliente (e fora do modo sistema),
-- por enquanto enxerga tudo: ver o cabeçalho.
CREATE FUNCTION controle.ve_cliente(c uuid) RETURNS boolean
    LANGUAGE sql STABLE AS $$
    SELECT controle.modo_sistema() OR controle.cliente_atual() IS NULL OR c = controle.cliente_atual()
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    v_cliente uuid := controle.cliente_unico();
    t text;
BEGIN
    IF v_cliente IS NULL THEN
        RAISE EXCEPTION 'cliente_em_todas_as_tabelas: precisa de exatamente um cliente ativo (há %)',
            (SELECT count(*) FROM controle.clientes WHERE ativo);
    END IF;
    FOR t IN
        SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
         WHERE n.nspname = 'public' AND c.relkind = 'r'
           AND c.relname <> ALL (controle.tabelas_da_plataforma())
         ORDER BY 1
    LOOP
        -- Default constante: o Postgres não reescreve a tabela nem dispara
        -- gatilhos (a trilha do trâmite é imutável); depois vira o cliente
        -- da conexão.
        EXECUTE format('ALTER TABLE %I ADD COLUMN cliente_id uuid NOT NULL DEFAULT %L REFERENCES controle.clientes (id)', t, v_cliente);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN cliente_id SET DEFAULT coalesce(controle.cliente_atual(), controle.cliente_unico())', t);
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY por_cliente ON %I USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id))', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- Chaves naturais únicas por cliente.
ALTER TABLE anonymous_consents DROP CONSTRAINT anonymous_consents_unique,
    ADD CONSTRAINT anonymous_consents_unique UNIQUE (cliente_id, device_hash, term_version);
ALTER TABLE atendimento_feriados DROP CONSTRAINT atendimento_feriados_dia_uq,
    ADD CONSTRAINT atendimento_feriados_dia_uq UNIQUE NULLS NOT DISTINCT (cliente_id, unidade_id, data);
ALTER TABLE atendimento_indicadores_dia DROP CONSTRAINT atendimento_indicadores_dia_uq,
    ADD CONSTRAINT atendimento_indicadores_dia_uq UNIQUE NULLS NOT DISTINCT (cliente_id, dia, unidade_id);
ALTER TABLE atendimento_politicas DROP CONSTRAINT atendimento_politicas_unidade_uq,
    ADD CONSTRAINT atendimento_politicas_unidade_uq UNIQUE NULLS NOT DISTINCT (cliente_id, unidade_id);
ALTER TABLE atendimento_solicitacoes DROP CONSTRAINT atendimento_solicitacoes_numero_key,
    ADD CONSTRAINT atendimento_solicitacoes_numero_key UNIQUE (cliente_id, numero);
ALTER TABLE blog_posts DROP CONSTRAINT blog_posts_slug_key,
    ADD CONSTRAINT blog_posts_slug_key UNIQUE (cliente_id, slug);
ALTER TABLE calendar_rooms DROP CONSTRAINT calendar_rooms_name_key,
    ADD CONSTRAINT calendar_rooms_name_key UNIQUE (cliente_id, name);
ALTER TABLE catalog_services DROP CONSTRAINT catalog_services_slug_key,
    ADD CONSTRAINT catalog_services_slug_key UNIQUE (cliente_id, slug);
ALTER TABLE contact_messages DROP CONSTRAINT contact_messages_protocol_key,
    ADD CONSTRAINT contact_messages_protocol_key UNIQUE (cliente_id, protocol);
ALTER TABLE entidades DROP CONSTRAINT entidades_slug_key,
    ADD CONSTRAINT entidades_slug_key UNIQUE (cliente_id, slug);
ALTER TABLE fazenda_processos DROP CONSTRAINT fazenda_processos_ano_seq_key,
    DROP CONSTRAINT fazenda_processos_codigo_key, DROP CONSTRAINT fazenda_processos_numero_key,
    ADD CONSTRAINT fazenda_processos_ano_seq_key UNIQUE (cliente_id, ano, seq),
    ADD CONSTRAINT fazenda_processos_codigo_key UNIQUE (cliente_id, codigo),
    ADD CONSTRAINT fazenda_processos_numero_key UNIQUE (cliente_id, numero);
ALTER TABLE ia_conexoes DROP CONSTRAINT ia_conexoes_nome_key,
    ADD CONSTRAINT ia_conexoes_nome_key UNIQUE (cliente_id, nome);
ALTER TABLE mudancas DROP CONSTRAINT mudancas_numero_key,
    ADD CONSTRAINT mudancas_numero_key UNIQUE (cliente_id, numero);
ALTER TABLE perfis DROP CONSTRAINT perfis_slug_key,
    ADD CONSTRAINT perfis_slug_key UNIQUE (cliente_id, slug);
ALTER TABLE problemas DROP CONSTRAINT problemas_numero_key,
    ADD CONSTRAINT problemas_numero_key UNIQUE (cliente_id, numero);
ALTER TABLE protocolos_pedidos DROP CONSTRAINT protocolos_pedidos_numero_key,
    ADD CONSTRAINT protocolos_pedidos_numero_key UNIQUE (cliente_id, numero);
ALTER TABLE protocolos_responsaveis DROP CONSTRAINT protocolos_responsaveis_cpf_key,
    ADD CONSTRAINT protocolos_responsaveis_cpf_key UNIQUE (cliente_id, cpf);
ALTER TABLE riscos DROP CONSTRAINT riscos_codigo_key,
    ADD CONSTRAINT riscos_codigo_key UNIQUE (cliente_id, codigo);
ALTER TABLE tramite_processos DROP CONSTRAINT tramite_processos_numero_key,
    ADD CONSTRAINT tramite_processos_numero_key UNIQUE (cliente_id, numero);
ALTER TABLE tramite_tipos DROP CONSTRAINT tramite_tipos_slug_key,
    ADD CONSTRAINT tramite_tipos_slug_key UNIQUE (cliente_id, slug);
ALTER TABLE wiki_pages DROP CONSTRAINT wiki_pages_slug_key,
    ADD CONSTRAINT wiki_pages_slug_key UNIQUE (cliente_id, slug);

DROP INDEX uq_ad_group_mappings;
CREATE UNIQUE INDEX uq_ad_group_mappings ON ad_group_mappings (cliente_id, lower(ad_group), perfil_id,
    COALESCE(entidade_id, '00000000-0000-0000-0000-000000000000'::uuid),
    COALESCE(unidade_id, '00000000-0000-0000-0000-000000000000'::uuid),
    COALESCE(departamento_id, '00000000-0000-0000-0000-000000000000'::uuid));
DROP INDEX atendimento_categorias_nome;
CREATE UNIQUE INDEX atendimento_categorias_nome ON atendimento_categorias (cliente_id, lower(btrim(nome)));
DROP INDEX uq_ativos_identificador;
CREATE UNIQUE INDEX uq_ativos_identificador ON ativos (cliente_id, identificador) WHERE identificador <> '';
DROP INDEX uq_files_folders_name;
CREATE UNIQUE INDEX uq_files_folders_name ON files_folders (cliente_id,
    COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name));
DROP INDEX idx_projetos_numero;
CREATE UNIQUE INDEX idx_projetos_numero ON projetos (cliente_id, numero);
DROP INDEX quadro_colunas_ordem_ativa;
CREATE UNIQUE INDEX quadro_colunas_ordem_ativa ON quadro_colunas (cliente_id, quadro, ordem) WHERE ativa;
DROP INDEX idx_users_email;
CREATE UNIQUE INDEX idx_users_email ON users (cliente_id, email);
DROP INDEX idx_users_keycloak_subject;
CREATE UNIQUE INDEX idx_users_keycloak_subject ON users (cliente_id, keycloak_subject);
DROP INDEX idx_users_username;
CREATE UNIQUE INDEX idx_users_username ON users (cliente_id, username);

-- Chaves primárias naturais por cliente.
ALTER TABLE atendimento_eventos DROP CONSTRAINT atendimento_eventos_pkey,
    ADD PRIMARY KEY (cliente_id, fingerprint);
ALTER TABLE atendimento_importacao DROP CONSTRAINT atendimento_importacao_pkey,
    ADD PRIMARY KEY (cliente_id, origem, tipo, id_origem);
ALTER TABLE ia_uso DROP CONSTRAINT ia_uso_pkey,
    ADD PRIMARY KEY (cliente_id, funcao);
ALTER TABLE protocolos_faltas DROP CONSTRAINT protocolos_faltas_pkey,
    ADD PRIMARY KEY (cliente_id, cpf);
ALTER TABLE protocolos_feriados DROP CONSTRAINT protocolos_feriados_pkey,
    ADD PRIMARY KEY (cliente_id, data);
ALTER TABLE quadro_passagens DROP CONSTRAINT quadro_passagens_de_fk,
    DROP CONSTRAINT quadro_passagens_para_fk, DROP CONSTRAINT quadro_passagens_pkey;
ALTER TABLE quadro_colunas DROP CONSTRAINT quadro_colunas_pkey,
    ADD PRIMARY KEY (cliente_id, quadro, chave);
ALTER TABLE quadro_passagens ADD PRIMARY KEY (cliente_id, quadro, de, para),
    ADD CONSTRAINT quadro_passagens_de_fk FOREIGN KEY (cliente_id, quadro, de) REFERENCES quadro_colunas (cliente_id, quadro, chave),
    ADD CONSTRAINT quadro_passagens_para_fk FOREIGN KEY (cliente_id, quadro, para) REFERENCES quadro_colunas (cliente_id, quadro, chave);

-- Linha única por cliente (o id fixo continua, com o cliente na chave).
ALTER TABLE atendimento_eventos_config DROP CONSTRAINT atendimento_eventos_config_pkey,
    ADD PRIMARY KEY (cliente_id, unico);
ALTER TABLE branding_settings DROP CONSTRAINT branding_settings_pkey,
    ADD PRIMARY KEY (cliente_id, id);
ALTER TABLE canais_email DROP CONSTRAINT canais_email_pkey,
    ADD PRIMARY KEY (cliente_id, id);
ALTER TABLE canais_whatsapp DROP CONSTRAINT canais_whatsapp_pkey,
    ADD PRIMARY KEY (cliente_id, id);

-- +goose Down

ALTER TABLE canais_whatsapp DROP CONSTRAINT canais_whatsapp_pkey, ADD PRIMARY KEY (id);
ALTER TABLE canais_email DROP CONSTRAINT canais_email_pkey, ADD PRIMARY KEY (id);
ALTER TABLE branding_settings DROP CONSTRAINT branding_settings_pkey, ADD PRIMARY KEY (id);
ALTER TABLE atendimento_eventos_config DROP CONSTRAINT atendimento_eventos_config_pkey, ADD PRIMARY KEY (unico);

ALTER TABLE quadro_passagens DROP CONSTRAINT quadro_passagens_de_fk,
    DROP CONSTRAINT quadro_passagens_para_fk, DROP CONSTRAINT quadro_passagens_pkey;
ALTER TABLE quadro_colunas DROP CONSTRAINT quadro_colunas_pkey, ADD PRIMARY KEY (quadro, chave);
ALTER TABLE quadro_passagens ADD PRIMARY KEY (quadro, de, para),
    ADD CONSTRAINT quadro_passagens_de_fk FOREIGN KEY (quadro, de) REFERENCES quadro_colunas (quadro, chave),
    ADD CONSTRAINT quadro_passagens_para_fk FOREIGN KEY (quadro, para) REFERENCES quadro_colunas (quadro, chave);
ALTER TABLE protocolos_feriados DROP CONSTRAINT protocolos_feriados_pkey, ADD PRIMARY KEY (data);
ALTER TABLE protocolos_faltas DROP CONSTRAINT protocolos_faltas_pkey, ADD PRIMARY KEY (cpf);
ALTER TABLE ia_uso DROP CONSTRAINT ia_uso_pkey, ADD PRIMARY KEY (funcao);
ALTER TABLE atendimento_importacao DROP CONSTRAINT atendimento_importacao_pkey, ADD PRIMARY KEY (origem, tipo, id_origem);
ALTER TABLE atendimento_eventos DROP CONSTRAINT atendimento_eventos_pkey, ADD PRIMARY KEY (fingerprint);

DROP INDEX idx_users_username;
CREATE UNIQUE INDEX idx_users_username ON users (username);
DROP INDEX idx_users_keycloak_subject;
CREATE UNIQUE INDEX idx_users_keycloak_subject ON users (keycloak_subject);
DROP INDEX idx_users_email;
CREATE UNIQUE INDEX idx_users_email ON users (email);
DROP INDEX quadro_colunas_ordem_ativa;
CREATE UNIQUE INDEX quadro_colunas_ordem_ativa ON quadro_colunas (quadro, ordem) WHERE ativa;
DROP INDEX idx_projetos_numero;
CREATE UNIQUE INDEX idx_projetos_numero ON projetos (numero);
DROP INDEX uq_files_folders_name;
CREATE UNIQUE INDEX uq_files_folders_name ON files_folders (COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name));
DROP INDEX uq_ativos_identificador;
CREATE UNIQUE INDEX uq_ativos_identificador ON ativos (identificador) WHERE identificador <> '';
DROP INDEX atendimento_categorias_nome;
CREATE UNIQUE INDEX atendimento_categorias_nome ON atendimento_categorias (lower(btrim(nome)));
DROP INDEX uq_ad_group_mappings;
CREATE UNIQUE INDEX uq_ad_group_mappings ON ad_group_mappings (lower(ad_group), perfil_id,
    COALESCE(entidade_id, '00000000-0000-0000-0000-000000000000'::uuid),
    COALESCE(unidade_id, '00000000-0000-0000-0000-000000000000'::uuid),
    COALESCE(departamento_id, '00000000-0000-0000-0000-000000000000'::uuid));

ALTER TABLE wiki_pages DROP CONSTRAINT wiki_pages_slug_key, ADD CONSTRAINT wiki_pages_slug_key UNIQUE (slug);
ALTER TABLE tramite_tipos DROP CONSTRAINT tramite_tipos_slug_key, ADD CONSTRAINT tramite_tipos_slug_key UNIQUE (slug);
ALTER TABLE tramite_processos DROP CONSTRAINT tramite_processos_numero_key, ADD CONSTRAINT tramite_processos_numero_key UNIQUE (numero);
ALTER TABLE riscos DROP CONSTRAINT riscos_codigo_key, ADD CONSTRAINT riscos_codigo_key UNIQUE (codigo);
ALTER TABLE protocolos_responsaveis DROP CONSTRAINT protocolos_responsaveis_cpf_key, ADD CONSTRAINT protocolos_responsaveis_cpf_key UNIQUE (cpf);
ALTER TABLE protocolos_pedidos DROP CONSTRAINT protocolos_pedidos_numero_key, ADD CONSTRAINT protocolos_pedidos_numero_key UNIQUE (numero);
ALTER TABLE problemas DROP CONSTRAINT problemas_numero_key, ADD CONSTRAINT problemas_numero_key UNIQUE (numero);
ALTER TABLE perfis DROP CONSTRAINT perfis_slug_key, ADD CONSTRAINT perfis_slug_key UNIQUE (slug);
ALTER TABLE mudancas DROP CONSTRAINT mudancas_numero_key, ADD CONSTRAINT mudancas_numero_key UNIQUE (numero);
ALTER TABLE ia_conexoes DROP CONSTRAINT ia_conexoes_nome_key, ADD CONSTRAINT ia_conexoes_nome_key UNIQUE (nome);
ALTER TABLE fazenda_processos DROP CONSTRAINT fazenda_processos_ano_seq_key,
    DROP CONSTRAINT fazenda_processos_codigo_key, DROP CONSTRAINT fazenda_processos_numero_key,
    ADD CONSTRAINT fazenda_processos_ano_seq_key UNIQUE (ano, seq),
    ADD CONSTRAINT fazenda_processos_codigo_key UNIQUE (codigo),
    ADD CONSTRAINT fazenda_processos_numero_key UNIQUE (numero);
ALTER TABLE entidades DROP CONSTRAINT entidades_slug_key, ADD CONSTRAINT entidades_slug_key UNIQUE (slug);
ALTER TABLE contact_messages DROP CONSTRAINT contact_messages_protocol_key, ADD CONSTRAINT contact_messages_protocol_key UNIQUE (protocol);
ALTER TABLE catalog_services DROP CONSTRAINT catalog_services_slug_key, ADD CONSTRAINT catalog_services_slug_key UNIQUE (slug);
ALTER TABLE calendar_rooms DROP CONSTRAINT calendar_rooms_name_key, ADD CONSTRAINT calendar_rooms_name_key UNIQUE (name);
ALTER TABLE blog_posts DROP CONSTRAINT blog_posts_slug_key, ADD CONSTRAINT blog_posts_slug_key UNIQUE (slug);
ALTER TABLE atendimento_solicitacoes DROP CONSTRAINT atendimento_solicitacoes_numero_key, ADD CONSTRAINT atendimento_solicitacoes_numero_key UNIQUE (numero);
ALTER TABLE atendimento_politicas DROP CONSTRAINT atendimento_politicas_unidade_uq,
    ADD CONSTRAINT atendimento_politicas_unidade_uq UNIQUE NULLS NOT DISTINCT (unidade_id);
ALTER TABLE atendimento_indicadores_dia DROP CONSTRAINT atendimento_indicadores_dia_uq,
    ADD CONSTRAINT atendimento_indicadores_dia_uq UNIQUE NULLS NOT DISTINCT (dia, unidade_id);
ALTER TABLE atendimento_feriados DROP CONSTRAINT atendimento_feriados_dia_uq,
    ADD CONSTRAINT atendimento_feriados_dia_uq UNIQUE NULLS NOT DISTINCT (unidade_id, data);
ALTER TABLE anonymous_consents DROP CONSTRAINT anonymous_consents_unique,
    ADD CONSTRAINT anonymous_consents_unique UNIQUE (device_hash, term_version);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOR t IN
        SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
         WHERE n.nspname = 'public' AND c.relkind = 'r'
           AND c.relname <> ALL (controle.tabelas_da_plataforma())
    LOOP
        EXECUTE format('DROP POLICY IF EXISTS por_cliente ON %I', t);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I DROP COLUMN IF EXISTS cliente_id', t);
    END LOOP;
END $$;
-- +goose StatementEnd

DROP FUNCTION controle.ve_cliente(uuid);
DROP FUNCTION controle.tabelas_da_plataforma();
