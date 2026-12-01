-- Parâmetros por órgão (ADR 095, entrega 0.2): os valores de negócio que
-- variam por órgão e que o código fixava (prazos, limites, contagens). Os
-- módulos registram cada um com o padrão e a faixa; aqui fica só o valor
-- que o órgão escolheu. Sem linha, vale o padrão.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.parametros (
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    chave text NOT NULL,
    valor integer NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by uuid,
    CONSTRAINT parametros_pkey PRIMARY KEY (cliente_id, chave),
    CONSTRAINT parametros_chave_check CHECK ((chave ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.]*$'::text)),
    CONSTRAINT parametros_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id),
    CONSTRAINT parametros_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL
);
ALTER TABLE public.parametros ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.parametros USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.parametros;
-- +goose StatementEnd
