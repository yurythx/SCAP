-- Regime jurídico da entidade (ADR 099): permite que a mesma imagem do
-- SCAP atenda administração direta, autarquias/fundações, empresas estatais
-- e organizações privadas sem regras fixas por cliente no código.

-- +goose Up

-- +goose StatementBegin
ALTER TABLE public.entidades
    ADD COLUMN regime text DEFAULT 'administracao_direta'::text NOT NULL;

ALTER TABLE public.entidades
    ADD CONSTRAINT entidades_regime_check CHECK (
        regime = ANY (ARRAY[
            'administracao_direta'::text,
            'autarquia_fundacao'::text,
            'empresa_estatal'::text,
            'organizacao_privada'::text
        ])
    );
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
ALTER TABLE public.entidades DROP CONSTRAINT entidades_regime_check;
ALTER TABLE public.entidades DROP COLUMN regime;
-- +goose StatementEnd
