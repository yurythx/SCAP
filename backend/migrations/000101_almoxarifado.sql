-- Módulo Almoxarifado com extensão de EPIs (Fase 4, ADR 099):
-- itens com custo médio ponderado e atributos de EPI (CA, validade, vida útil),
-- movimentações (entrada NF-e, saída, baixa oficina, ajuste) e ficha de entrega
-- de EPIs com baixa atômica e publicação no outbox para o SESMT.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.almox_itens (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    codigo text NOT NULL,
    descricao text NOT NULL,
    unidade_medida text DEFAULT 'UN'::text NOT NULL,
    categoria text DEFAULT 'consumo'::text NOT NULL,
    estoque_minimo numeric(15,3) DEFAULT 0 NOT NULL,
    saldo_atual numeric(15,3) DEFAULT 0 NOT NULL,
    custo_medio numeric(15,4) DEFAULT 0 NOT NULL,
    eh_epi boolean DEFAULT false NOT NULL,
    ca_numero text DEFAULT ''::text NOT NULL,
    ca_validade date,
    vida_util_dias integer DEFAULT 0 NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT almox_itens_pkey PRIMARY KEY (id),
    CONSTRAINT almox_itens_codigo_uq UNIQUE (cliente_id, codigo),
    CONSTRAINT almox_itens_cat_check CHECK (categoria = ANY (ARRAY['consumo'::text, 'peca_oficina'::text, 'epi'::text, 'combustivel'::text, 'outro'::text])),
    CONSTRAINT almox_itens_saldo_check CHECK (saldo_atual >= 0 AND estoque_minimo >= 0 AND custo_medio >= 0),
    CONSTRAINT almox_itens_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.almox_itens ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.almox_itens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.almox_movimentacoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    item_id uuid NOT NULL,
    tipo text NOT NULL,
    quantidade numeric(15,3) NOT NULL,
    valor_unitario numeric(15,4) DEFAULT 0 NOT NULL,
    documento_ref text DEFAULT ''::text NOT NULL,
    chave_nfe text DEFAULT ''::text NOT NULL,
    unidade_destino_id uuid,
    observacao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT almox_mov_pkey PRIMARY KEY (id),
    CONSTRAINT almox_mov_tipo_check CHECK (tipo = ANY (ARRAY['entrada'::text, 'saida'::text, 'ajuste_entrada'::text, 'ajuste_saida'::text, 'baixa_oficina'::text])),
    CONSTRAINT almox_mov_qtd_check CHECK (quantidade > 0 AND valor_unitario >= 0),
    CONSTRAINT almox_mov_item_fkey FOREIGN KEY (item_id) REFERENCES public.almox_itens(id),
    CONSTRAINT almox_mov_unidade_fkey FOREIGN KEY (unidade_destino_id) REFERENCES public.unidades(id) ON DELETE SET NULL,
    CONSTRAINT almox_mov_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_almox_mov_item ON public.almox_movimentacoes (item_id, created_at DESC);
ALTER TABLE public.almox_movimentacoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.almox_movimentacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.almox_epi_entregas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    item_id uuid NOT NULL,
    pessoa_id uuid NOT NULL,
    quantidade numeric(15,3) DEFAULT 1 NOT NULL,
    data_entrega date NOT NULL,
    ca_numero text NOT NULL,
    ca_validade date,
    tamanho text DEFAULT ''::text NOT NULL,
    termo_assinado boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT almox_epi_pkey PRIMARY KEY (id),
    CONSTRAINT almox_epi_qtd_check CHECK (quantidade > 0),
    CONSTRAINT almox_epi_item_fkey FOREIGN KEY (item_id) REFERENCES public.almox_itens(id),
    CONSTRAINT almox_epi_pessoa_fkey FOREIGN KEY (pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT almox_epi_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_almox_epi_pessoa ON public.almox_epi_entregas (pessoa_id, data_entrega DESC);
ALTER TABLE public.almox_epi_entregas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.almox_epi_entregas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.almox_epi_entregas;
DROP TABLE public.almox_movimentacoes;
DROP TABLE public.almox_itens;
-- +goose StatementEnd
