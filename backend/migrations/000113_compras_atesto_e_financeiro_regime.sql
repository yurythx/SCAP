-- Evolução Compras e Financeiro (ADR 099, §6.6.2 B5 e art. 117 da Lei 14.133):
-- 1. compras_medicoes ganha fluxo explícito de atesto do fiscal (status,
--    registrador_id, atestador_id e atestada_em).
-- 2. fin_titulos ganha numero_empenho para exigir empenho prévio em pagamentos
--    de entidades públicas (administracao_direta e autarquia_fundacao, Lei 4.320).

-- +goose Up

-- +goose StatementBegin
ALTER TABLE public.compras_medicoes
    ADD COLUMN status text DEFAULT 'aprovada'::text NOT NULL,
    ADD COLUMN registrador_id uuid,
    ADD COLUMN atestador_id uuid,
    ADD COLUMN atestada_em timestamp with time zone,
    ADD CONSTRAINT compras_med_status_check CHECK (
        status = ANY (ARRAY['aguardando_atesto'::text, 'aprovada'::text, 'recusada'::text])
    );

ALTER TABLE public.fin_titulos
    ADD COLUMN numero_empenho text DEFAULT ''::text NOT NULL;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
ALTER TABLE public.fin_titulos
    DROP COLUMN numero_empenho;

ALTER TABLE public.compras_medicoes
    DROP CONSTRAINT compras_med_status_check,
    DROP COLUMN atestada_em,
    DROP COLUMN atestador_id,
    DROP COLUMN registrador_id,
    DROP COLUMN status;
-- +goose StatementEnd
