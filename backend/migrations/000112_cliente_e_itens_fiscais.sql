-- Papel "cliente" no cadastro único (quem compra serviços do órgão: base
-- legal de execução de contrato, com guarda legal pelos registros fiscais)
-- e dados fiscais/de agrupamento do item de almoxarifado: código de barras
-- (GTIN), NCM e grupo, necessários para entrada de NF-e e relatórios.
-- A movimentação ganha a data do fato (até aqui só havia o carimbo de
-- gravação) e a referência externa, para a carga idempotente do histórico.
-- O título financeiro ganha a origem "importacao" (histórico trazido do
-- sistema anterior, com as baixas na conta bancária de então).

-- +goose Up

-- +goose StatementBegin
ALTER TABLE public.pessoas_papeis DROP CONSTRAINT pessoas_papeis_papel_check;
ALTER TABLE public.pessoas_papeis ADD CONSTRAINT pessoas_papeis_papel_check CHECK (papel = ANY (ARRAY[
    'servidor'::text, 'fornecedor'::text, 'contribuinte'::text, 'cidadao'::text,
    'dependente'::text, 'representante'::text, 'cliente'::text]));

ALTER TABLE public.almox_itens
    ADD COLUMN codigo_barras text DEFAULT ''::text NOT NULL,
    ADD COLUMN ncm text DEFAULT ''::text NOT NULL,
    ADD COLUMN grupo text DEFAULT ''::text NOT NULL,
    ADD CONSTRAINT almox_itens_codigo_barras_check CHECK (codigo_barras ~ '^(\d{8}|\d{12,14})?$'),
    ADD CONSTRAINT almox_itens_ncm_check CHECK (ncm ~ '^(\d{8})?$'),
    ADD CONSTRAINT almox_itens_grupo_check CHECK (char_length(grupo) <= 80);
CREATE INDEX idx_almox_itens_codigo_barras ON public.almox_itens (cliente_id, codigo_barras) WHERE codigo_barras <> '';

ALTER TABLE public.almox_movimentacoes
    ADD COLUMN data_movimento date,
    ADD COLUMN referencia_externa text;
UPDATE public.almox_movimentacoes SET data_movimento = created_at::date;
ALTER TABLE public.almox_movimentacoes
    ALTER COLUMN data_movimento SET DEFAULT CURRENT_DATE,
    ALTER COLUMN data_movimento SET NOT NULL;
CREATE UNIQUE INDEX idx_almox_mov_ref_ext ON public.almox_movimentacoes (cliente_id, referencia_externa) WHERE referencia_externa IS NOT NULL;
CREATE INDEX idx_almox_mov_item_data ON public.almox_movimentacoes (item_id, data_movimento DESC);

ALTER TABLE public.fin_titulos DROP CONSTRAINT fin_titulos_origem_check;
ALTER TABLE public.fin_titulos ADD CONSTRAINT fin_titulos_origem_check CHECK (origem = ANY (ARRAY[
    'manual'::text, 'compras'::text, 'folha_liquido'::text, 'folha_prev_rgps'::text,
    'folha_prev_rpps'::text, 'folha_irrf'::text, 'folha_fgts'::text, 'importacao'::text]));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
UPDATE public.fin_titulos SET origem = 'manual' WHERE origem = 'importacao';
ALTER TABLE public.fin_titulos DROP CONSTRAINT fin_titulos_origem_check;
ALTER TABLE public.fin_titulos ADD CONSTRAINT fin_titulos_origem_check CHECK (origem = ANY (ARRAY[
    'manual'::text, 'compras'::text, 'folha_liquido'::text, 'folha_prev_rgps'::text,
    'folha_prev_rpps'::text, 'folha_irrf'::text, 'folha_fgts'::text]));
DROP INDEX IF EXISTS public.idx_almox_mov_item_data;
DROP INDEX IF EXISTS public.idx_almox_mov_ref_ext;
ALTER TABLE public.almox_movimentacoes DROP COLUMN referencia_externa, DROP COLUMN data_movimento;
DROP INDEX IF EXISTS public.idx_almox_itens_codigo_barras;
ALTER TABLE public.almox_itens
    DROP CONSTRAINT almox_itens_grupo_check,
    DROP CONSTRAINT almox_itens_ncm_check,
    DROP CONSTRAINT almox_itens_codigo_barras_check,
    DROP COLUMN grupo,
    DROP COLUMN ncm,
    DROP COLUMN codigo_barras;
DELETE FROM public.pessoas_papeis WHERE papel = 'cliente';
ALTER TABLE public.pessoas_papeis DROP CONSTRAINT pessoas_papeis_papel_check;
ALTER TABLE public.pessoas_papeis ADD CONSTRAINT pessoas_papeis_papel_check CHECK (papel = ANY (ARRAY[
    'servidor'::text, 'fornecedor'::text, 'contribuinte'::text, 'cidadao'::text,
    'dependente'::text, 'representante'::text]));
-- +goose StatementEnd
