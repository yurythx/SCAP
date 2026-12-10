-- 2ª auditoria (B3/B4): títulos gerados pela folha deixam de usar uma
-- "pessoa" fictícia no cadastro único (ADR 098) e passam a ter credor
-- opcional e origem explícita. Uma competência fechada gera um título por
-- natureza (líquido, previdência RGPS, previdência RPPS, IRRF, FGTS): a
-- unicidade da referência externa passa a ser por (referência, origem).

-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.fin_titulos
    ADD COLUMN origem text DEFAULT 'manual'::text NOT NULL,
    ALTER COLUMN pessoa_id DROP NOT NULL;

ALTER TABLE public.fin_titulos
    ADD CONSTRAINT fin_titulos_origem_check CHECK (origem = ANY (ARRAY[
        'manual'::text, 'compras'::text, 'folha_liquido'::text, 'folha_prev_rgps'::text,
        'folha_prev_rpps'::text, 'folha_irrf'::text, 'folha_fgts'::text])),
    -- Só título da folha pode nascer sem credor (o credor é o conjunto dos
    -- servidores ou o órgão arrecadador, descrito no próprio título).
    ADD CONSTRAINT fin_titulos_credor_check CHECK (pessoa_id IS NOT NULL OR origem LIKE 'folha\_%');

-- Origem dos títulos já existentes.
UPDATE public.fin_titulos SET origem = 'compras'
 WHERE referencia_externa_id IN (SELECT id FROM public.compras_medicoes);
UPDATE public.fin_titulos SET origem = 'folha_liquido', pessoa_id = NULL
 WHERE pessoa_id IN (SELECT id FROM public.pessoas
                      WHERE documento_tipo = 'estrangeiro' AND documento LIKE 'FOLHA%'
                        AND nome = 'Folha de Pagamento (Crédito em Conta)');

DROP INDEX IF EXISTS public.idx_fin_titulos_ref_ext;
CREATE UNIQUE INDEX idx_fin_titulos_ref_ext ON public.fin_titulos (cliente_id, referencia_externa_id, origem)
    WHERE referencia_externa_id IS NOT NULL;

-- Remove a pessoa fictícia quando nada mais a referencia.
DO $$
DECLARE p record;
BEGIN
    FOR p IN SELECT id FROM public.pessoas
              WHERE documento_tipo = 'estrangeiro' AND documento LIKE 'FOLHA%'
                AND nome = 'Folha de Pagamento (Crédito em Conta)'
    LOOP
        BEGIN
            DELETE FROM public.pessoas WHERE id = p.id;
        EXCEPTION WHEN foreign_key_violation THEN
            RAISE NOTICE 'pessoa fictícia % ainda referenciada; mantida', p.id;
        END;
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS public.idx_fin_titulos_ref_ext;
DELETE FROM public.fin_titulos WHERE origem IN ('folha_prev_rgps', 'folha_prev_rpps', 'folha_irrf', 'folha_fgts');
CREATE UNIQUE INDEX idx_fin_titulos_ref_ext ON public.fin_titulos (cliente_id, referencia_externa_id)
    WHERE referencia_externa_id IS NOT NULL;
ALTER TABLE public.fin_titulos
    DROP CONSTRAINT fin_titulos_credor_check,
    DROP CONSTRAINT fin_titulos_origem_check,
    DROP COLUMN origem;
-- Falha de propósito se houver título da folha sem credor: reverter exige
-- decidir o credor desses títulos antes.
ALTER TABLE public.fin_titulos ALTER COLUMN pessoa_id SET NOT NULL;
-- +goose StatementEnd
