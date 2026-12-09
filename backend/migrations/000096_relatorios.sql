-- Gerador de relatórios parametrizados (entrega 0.7): registro auditado
-- das execuções de relatórios por cliente, com RLS estrito.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.relatorios_execucoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    chave text NOT NULL,
    formato text NOT NULL,
    parametros jsonb DEFAULT '{}'::jsonb NOT NULL,
    total_linhas integer DEFAULT 0 NOT NULL,
    solicitado_por uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT relatorios_execucoes_pkey PRIMARY KEY (id),
    CONSTRAINT relatorios_execucoes_formato_check CHECK (formato = ANY (ARRAY['csv'::text, 'json'::text, 'xlsx'::text, 'pdf'::text])),
    CONSTRAINT relatorios_execucoes_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id),
    CONSTRAINT relatorios_execucoes_user_fkey FOREIGN KEY (solicitado_por) REFERENCES public.users(id) ON DELETE SET NULL
);
CREATE INDEX idx_relatorios_execucoes_chave ON public.relatorios_execucoes (cliente_id, chave, created_at DESC);
ALTER TABLE public.relatorios_execucoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.relatorios_execucoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.relatorios_execucoes;
-- +goose StatementEnd
