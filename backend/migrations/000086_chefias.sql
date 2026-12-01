-- Chefia na estrutura organizacional (ADR 090, entrega 0.12): cada unidade
-- e cada departamento têm um titular e, opcionalmente, substitutos, com a
-- vigência e o ato que os designou. O histórico não se apaga: uma
-- designação termina com a data de fim.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.chefias (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    unidade_id uuid,
    departamento_id uuid,
    user_id uuid NOT NULL,
    papel text NOT NULL,
    -- ordem dos substitutos: o de menor ordem assume primeiro.
    ordem smallint DEFAULT 1 NOT NULL,
    inicio date NOT NULL,
    -- último dia da designação (inclusive); NULL = sem fim previsto.
    fim date,
    ato text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by text DEFAULT ''::text NOT NULL,
    encerrada_por text DEFAULT ''::text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT chefias_pkey PRIMARY KEY (id),
    CONSTRAINT chefias_posicao CHECK ((unidade_id IS NULL) <> (departamento_id IS NULL)),
    CONSTRAINT chefias_papel CHECK (papel IN ('titular', 'substituto')),
    CONSTRAINT chefias_ordem CHECK (ordem BETWEEN 1 AND 99),
    CONSTRAINT chefias_vigencia CHECK (fim IS NULL OR fim >= inicio),
    CONSTRAINT chefias_ato CHECK (char_length(ato) <= 300),
    -- Um titular por vez em cada posição.
    CONSTRAINT chefias_um_titular EXCLUDE USING gist (
        (COALESCE(unidade_id, departamento_id)) WITH =,
        daterange(inicio, fim, '[]') WITH &&
    ) WHERE (papel = 'titular'),
    -- A mesma pessoa não é designada duas vezes ao mesmo tempo na mesma posição.
    CONSTRAINT chefias_uma_por_pessoa EXCLUDE USING gist (
        (COALESCE(unidade_id, departamento_id)) WITH =,
        user_id WITH =,
        daterange(inicio, fim, '[]') WITH &&
    ),
    CONSTRAINT chefias_unidade_id_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE RESTRICT,
    CONSTRAINT chefias_departamento_id_fkey FOREIGN KEY (departamento_id) REFERENCES public.departamentos(id) ON DELETE RESTRICT,
    CONSTRAINT chefias_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE RESTRICT,
    CONSTRAINT chefias_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);

CREATE INDEX idx_chefias_unidade ON public.chefias USING btree (unidade_id, inicio) WHERE unidade_id IS NOT NULL;
CREATE INDEX idx_chefias_departamento ON public.chefias USING btree (departamento_id, inicio) WHERE departamento_id IS NOT NULL;
CREATE INDEX idx_chefias_user ON public.chefias USING btree (user_id);

ALTER TABLE public.chefias ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.chefias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.chefias;
-- +goose StatementEnd
