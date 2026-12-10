-- tabelas_nacionais (000093) é referência nacional comum a todos os clientes
-- (UFs, bancos Febraban, classes do PCASP): não tem cliente_id nem RLS por
-- desenho. Entra na lista da plataforma com o motivo (ADR 093), como pede
-- TestTodaTabelaTemClienteEPolitica.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION controle.tabelas_da_plataforma() RETURNS text[]
    LANGUAGE sql IMMUTABLE
    AS $$
    SELECT ARRAY[
        -- Infraestrutura da plataforma, comum a todos os clientes.
        'goose_db_version', 'system_modules', 'processed_events', 'idempotency_keys',
        'keycloak_settings', 'audit_worm_exports', 'egress_targets', 'egress_deliveries',
        -- Sem uso no código (herdadas da base), sem dado de cliente.
        'rate_limit_buckets', 'feature_flags', 'jobs', 'integrations',
        -- Com cliente tratado na própria tabela (migrações 79, 80 e 82).
        'outbox_events', 'audit_logs', 'numeracao',
        -- Referência nacional comum a todos os clientes (0.4, migração 93).
        'tabelas_nacionais'
    ]
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION controle.tabelas_da_plataforma() RETURNS text[]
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
-- +goose StatementEnd
