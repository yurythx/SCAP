-- Numeração por série, exercício e escopo (ADR 095, entrega 0.2): o órgão
-- escolhe, para cada série registrada por um módulo, se ela conta para
-- todo o órgão, por entidade ou por unidade, o formato do número e se
-- recomeça a cada ano. Sem linha aqui, vale o padrão do módulo. O
-- contador continua em public.numeracao (proximo_numero); a coluna
-- entidade_id de lá guarda o escopo (nulo, a entidade ou a unidade).

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.numeracao_series (
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    serie text NOT NULL,
    escopo text DEFAULT 'orgao'::text NOT NULL,
    formato text NOT NULL,
    anual boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by uuid,
    CONSTRAINT numeracao_series_pkey PRIMARY KEY (cliente_id, serie),
    CONSTRAINT numeracao_series_serie_check CHECK ((serie ~ '^[a-z][a-z0-9_.]*$'::text)),
    CONSTRAINT numeracao_series_escopo_check CHECK ((escopo = ANY (ARRAY['orgao'::text, 'entidade'::text, 'unidade'::text]))),
    CONSTRAINT numeracao_series_formato_check CHECK (((char_length(formato) >= 5) AND (char_length(formato) <= 80))),
    CONSTRAINT numeracao_series_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id),
    CONSTRAINT numeracao_series_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL
);
ALTER TABLE public.numeracao_series ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.numeracao_series USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.numeracao_series;
-- +goose StatementEnd
