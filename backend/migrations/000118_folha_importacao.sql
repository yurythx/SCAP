-- Importação de folha histórica vinda de outro sistema (Domínio):
-- 1) folha_competencias passa a aceitar o tipo 'ferias' (folha de pagamento de
--    férias, que o Domínio mantém como processo próprio — TIPO_PROCESS 60);
-- 2) folha_itens passa a aceitar a origem 'importacao', para distinguir os itens
--    carregados do histórico dos lançados manualmente ou calculados pelo motor.

-- +goose Up

-- +goose StatementBegin
ALTER TABLE public.folha_competencias
    DROP CONSTRAINT folha_comp_tipo_check;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE public.folha_competencias
    ADD CONSTRAINT folha_comp_tipo_check CHECK (tipo = ANY (ARRAY['mensal'::text, 'complementar'::text, 'decimo_terceiro'::text, 'rescisao'::text, 'ferias'::text]));
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE public.folha_itens
    DROP CONSTRAINT folha_itens_orig_check;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE public.folha_itens
    ADD CONSTRAINT folha_itens_orig_check CHECK (origem = ANY (ARRAY['automatica'::text, 'manual'::text, 'importacao'::text]));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
ALTER TABLE public.folha_itens
    DROP CONSTRAINT folha_itens_orig_check;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE public.folha_itens
    ADD CONSTRAINT folha_itens_orig_check CHECK (origem = ANY (ARRAY['automatica'::text, 'manual'::text]));
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE public.folha_competencias
    DROP CONSTRAINT folha_comp_tipo_check;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE public.folha_competencias
    ADD CONSTRAINT folha_comp_tipo_check CHECK (tipo = ANY (ARRAY['mensal'::text, 'complementar'::text, 'decimo_terceiro'::text, 'rescisao'::text]));
-- +goose StatementEnd
