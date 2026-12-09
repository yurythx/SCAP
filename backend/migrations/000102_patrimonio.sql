-- Módulo Patrimônio (Fase 4, ADR 099):
-- tombamento de bens (MCASP ou societário/CPC conforme entidades.regime),
-- transferências, depreciação, reavaliação, inventário e baixa com RLS estrito.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.patrimonio_bens (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    entidade_id uuid NOT NULL,
    unidade_id uuid,
    responsavel_pessoa_id uuid,
    tombamento text NOT NULL,
    descricao text NOT NULL,
    categoria text DEFAULT 'moveis_equipamentos'::text NOT NULL,
    padrao_contabil text DEFAULT 'mcasp'::text NOT NULL,
    data_aquisicao date NOT NULL,
    valor_aquisicao numeric(15,2) NOT NULL,
    valor_atual numeric(15,2) NOT NULL,
    taxa_depreciacao_anual numeric(6,2) DEFAULT 10 NOT NULL,
    situacao text DEFAULT 'em_uso'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT patrimonio_bens_pkey PRIMARY KEY (id),
    CONSTRAINT patrimonio_bens_tomb_uq UNIQUE (cliente_id, entidade_id, tombamento),
    CONSTRAINT patrimonio_bens_padrao_check CHECK (padrao_contabil = ANY (ARRAY['mcasp'::text, 'cpc'::text])),
    CONSTRAINT patrimonio_bens_sit_check CHECK (situacao = ANY (ARRAY['em_uso'::text, 'ocioso'::text, 'manutencao'::text, 'baixado'::text])),
    CONSTRAINT patrimonio_bens_val_check CHECK (valor_aquisicao >= 0 AND valor_atual >= 0 AND taxa_depreciacao_anual >= 0),
    CONSTRAINT patrimonio_bens_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id),
    CONSTRAINT patrimonio_bens_unidade_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL,
    CONSTRAINT patrimonio_bens_resp_fkey FOREIGN KEY (responsavel_pessoa_id) REFERENCES public.pessoas(id) ON DELETE SET NULL,
    CONSTRAINT patrimonio_bens_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.patrimonio_bens ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.patrimonio_bens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.patrimonio_movimentacoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    bem_id uuid NOT NULL,
    tipo text NOT NULL,
    unidade_destino_id uuid,
    responsavel_destino_id uuid,
    valor_ajuste numeric(15,2) DEFAULT 0 NOT NULL,
    motivo text DEFAULT ''::text NOT NULL,
    data_movimento date NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT patrimonio_mov_pkey PRIMARY KEY (id),
    CONSTRAINT patrimonio_mov_tipo_check CHECK (tipo = ANY (ARRAY['transferencia'::text, 'depreciacao'::text, 'reavaliacao'::text, 'baixa'::text, 'inventario'::text])),
    CONSTRAINT patrimonio_mov_bem_fkey FOREIGN KEY (bem_id) REFERENCES public.patrimonio_bens(id) ON DELETE CASCADE,
    CONSTRAINT patrimonio_mov_unidade_fkey FOREIGN KEY (unidade_destino_id) REFERENCES public.unidades(id) ON DELETE SET NULL,
    CONSTRAINT patrimonio_mov_resp_fkey FOREIGN KEY (responsavel_destino_id) REFERENCES public.pessoas(id) ON DELETE SET NULL,
    CONSTRAINT patrimonio_mov_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_patrimonio_mov_bem ON public.patrimonio_movimentacoes (bem_id, data_movimento DESC);
ALTER TABLE public.patrimonio_movimentacoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.patrimonio_movimentacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.patrimonio_movimentacoes;
DROP TABLE public.patrimonio_bens;
-- +goose StatementEnd
