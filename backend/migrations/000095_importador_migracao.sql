-- Importador genérico de migração (entrega 0.8, ADR 099): área de
-- preparação (staging), normalização de documentos, quarentena auditável
-- de datas corrompidas ou duplicidades, conferência de totais e
-- efetivação idempotente.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.importador_lotes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    origem text NOT NULL,
    entidade_destino text NOT NULL,
    status text DEFAULT 'validado'::text NOT NULL,
    total_linhas integer DEFAULT 0 NOT NULL,
    total_validas integer DEFAULT 0 NOT NULL,
    total_quarentena integer DEFAULT 0 NOT NULL,
    total_efetivadas integer DEFAULT 0 NOT NULL,
    resumo jsonb DEFAULT '{}'::jsonb NOT NULL,
    criado_por uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT importador_lotes_pkey PRIMARY KEY (id),
    CONSTRAINT importador_lotes_status_check CHECK (status = ANY (ARRAY['validado'::text, 'efetivado'::text, 'falhou'::text])),
    CONSTRAINT importador_lotes_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id),
    CONSTRAINT importador_lotes_user_fkey FOREIGN KEY (criado_por) REFERENCES public.users(id) ON DELETE SET NULL
);
ALTER TABLE public.importador_lotes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.importador_lotes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.importador_itens (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    lote_id uuid NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    linha integer NOT NULL,
    chave_origem text DEFAULT ''::text NOT NULL,
    payload jsonb NOT NULL,
    normalizado jsonb DEFAULT '{}'::jsonb NOT NULL,
    status text NOT NULL,
    motivo_quarentena text DEFAULT ''::text NOT NULL,
    destino_id text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT importador_itens_pkey PRIMARY KEY (id),
    CONSTRAINT importador_itens_lote_linha_uq UNIQUE (lote_id, linha),
    CONSTRAINT importador_itens_status_check CHECK (status = ANY (ARRAY['valido'::text, 'quarentena'::text, 'efetivado'::text])),
    CONSTRAINT importador_itens_lote_fkey FOREIGN KEY (lote_id) REFERENCES public.importador_lotes(id) ON DELETE CASCADE,
    CONSTRAINT importador_itens_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_importador_itens_status ON public.importador_itens (lote_id, status);
ALTER TABLE public.importador_itens ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.importador_itens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.importador_itens;
DROP TABLE public.importador_lotes;
-- +goose StatementEnd
