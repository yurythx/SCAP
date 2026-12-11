-- Parâmetros previdenciários por entidade (alíquota RPPS servidor/patronal e
-- INSS patronal CPP/RAT/FAP/Terceiros) e encargos patronais na folha +
-- origens patronais em fin_titulos (HANDOFF §6.6.2 item 4).

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.folha_parametros_entidade (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    entidade_id uuid NOT NULL,
    aliquota_rpps_servidor numeric(6,4) DEFAULT 0.1400 NOT NULL,
    aliquota_rpps_patronal numeric(6,4) DEFAULT 0.1400 NOT NULL,
    aliquota_inss_patronal numeric(6,4) DEFAULT 0.2000 NOT NULL,
    aliquota_rat numeric(6,4) DEFAULT 0.0200 NOT NULL,
    fap numeric(6,4) DEFAULT 1.0000 NOT NULL,
    aliquota_terceiros numeric(6,4) DEFAULT 0.0580 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT folha_param_ent_pkey PRIMARY KEY (id),
    CONSTRAINT folha_param_ent_unico UNIQUE (cliente_id, entidade_id),
    CONSTRAINT folha_param_ent_rpps_serv_check CHECK (aliquota_rpps_servidor >= 0 AND aliquota_rpps_servidor <= 0.5),
    CONSTRAINT folha_param_ent_rpps_pat_check CHECK (aliquota_rpps_patronal >= 0 AND aliquota_rpps_patronal <= 0.5),
    CONSTRAINT folha_param_ent_inss_pat_check CHECK (aliquota_inss_patronal >= 0 AND aliquota_inss_patronal <= 0.5),
    CONSTRAINT folha_param_ent_rat_check CHECK (aliquota_rat >= 0 AND aliquota_rat <= 0.1),
    CONSTRAINT folha_param_ent_fap_check CHECK (fap >= 0.5 AND fap <= 2.0),
    CONSTRAINT folha_param_ent_terc_check CHECK (aliquota_terceiros >= 0 AND aliquota_terceiros <= 0.2),
    CONSTRAINT folha_param_ent_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id) ON DELETE CASCADE,
    CONSTRAINT folha_param_ent_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_folha_param_ent_entidade ON public.folha_parametros_entidade (cliente_id, entidade_id);
ALTER TABLE public.folha_parametros_entidade ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.folha_parametros_entidade USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

ALTER TABLE public.folha_contracheques
    ADD COLUMN valor_inss_patronal numeric(14,2) DEFAULT 0 NOT NULL,
    ADD COLUMN valor_rpps_patronal numeric(14,2) DEFAULT 0 NOT NULL;

ALTER TABLE public.folha_competencias
    ADD COLUMN total_inss_patronal numeric(14,2) DEFAULT 0 NOT NULL,
    ADD COLUMN total_rpps_patronal numeric(14,2) DEFAULT 0 NOT NULL;

ALTER TABLE public.fin_titulos DROP CONSTRAINT fin_titulos_origem_check;
ALTER TABLE public.fin_titulos ADD CONSTRAINT fin_titulos_origem_check CHECK (origem = ANY (ARRAY[
    'manual'::text, 'compras'::text, 'folha_liquido'::text, 'folha_prev_rgps'::text,
    'folha_prev_rpps'::text, 'folha_irrf'::text, 'folha_fgts'::text,
    'folha_inss_patronal'::text, 'folha_rpps_patronal'::text, 'importacao'::text]));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DELETE FROM public.fin_titulos WHERE origem IN ('folha_inss_patronal', 'folha_rpps_patronal');
ALTER TABLE public.fin_titulos DROP CONSTRAINT fin_titulos_origem_check;
ALTER TABLE public.fin_titulos ADD CONSTRAINT fin_titulos_origem_check CHECK (origem = ANY (ARRAY[
    'manual'::text, 'compras'::text, 'folha_liquido'::text, 'folha_prev_rgps'::text,
    'folha_prev_rpps'::text, 'folha_irrf'::text, 'folha_fgts'::text, 'importacao'::text]));

ALTER TABLE public.folha_competencias
    DROP COLUMN total_rpps_patronal,
    DROP COLUMN total_inss_patronal;

ALTER TABLE public.folha_contracheques
    DROP COLUMN valor_rpps_patronal,
    DROP COLUMN valor_inss_patronal;

DROP TABLE public.folha_parametros_entidade;
-- +goose StatementEnd
