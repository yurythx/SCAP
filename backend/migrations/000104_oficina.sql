-- Módulo Oficina Mecânica (Fase 4, ADR 099 — plug-in opcional):
-- ordens de serviço preventivas/corretivas/lubrificação, apontamento de peças
-- e mão de obra e controle de pneus (número de fogo, sulco, recapagem).

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.oficina_ordens_servico (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    veiculo_id uuid NOT NULL,
    numero text NOT NULL,
    tipo text DEFAULT 'corretiva'::text NOT NULL,
    status text DEFAULT 'aberta'::text NOT NULL,
    medidor_abertura numeric(15,2) DEFAULT 0 NOT NULL,
    descricao_problema text NOT NULL,
    custo_pecas numeric(15,2) DEFAULT 0 NOT NULL,
    custo_mao_obra numeric(15,2) DEFAULT 0 NOT NULL,
    aberta_em timestamp with time zone DEFAULT now() NOT NULL,
    concluida_em timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT oficina_os_pkey PRIMARY KEY (id),
    CONSTRAINT oficina_os_num_uq UNIQUE (cliente_id, numero),
    CONSTRAINT oficina_os_tipo_check CHECK (tipo = ANY (ARRAY['preventiva'::text, 'corretiva'::text, 'revisao'::text, 'lubrificacao'::text])),
    CONSTRAINT oficina_os_status_check CHECK (status = ANY (ARRAY['aberta'::text, 'em_execucao'::text, 'concluida'::text, 'cancelada'::text])),
    CONSTRAINT oficina_os_veiculo_fkey FOREIGN KEY (veiculo_id) REFERENCES public.frota_veiculos(id),
    CONSTRAINT oficina_os_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.oficina_ordens_servico ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.oficina_ordens_servico USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.oficina_os_itens (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    os_id uuid NOT NULL,
    tipo text NOT NULL,
    almox_item_id uuid,
    descricao text NOT NULL,
    quantidade numeric(15,3) DEFAULT 1 NOT NULL,
    valor_unitario numeric(15,4) DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT oficina_os_itens_pkey PRIMARY KEY (id),
    CONSTRAINT oficina_os_itens_tipo_check CHECK (tipo = ANY (ARRAY['peca'::text, 'mao_obra'::text])),
    CONSTRAINT oficina_os_itens_qtd_check CHECK (quantidade > 0 AND valor_unitario >= 0),
    CONSTRAINT oficina_os_itens_os_fkey FOREIGN KEY (os_id) REFERENCES public.oficina_ordens_servico(id) ON DELETE CASCADE,
    CONSTRAINT oficina_os_itens_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_oficina_os_itens_os ON public.oficina_os_itens (os_id);
ALTER TABLE public.oficina_os_itens ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.oficina_os_itens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.oficina_pneus (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    numero_fogo text NOT NULL,
    marca_modelo text NOT NULL,
    medida text NOT NULL,
    dot text DEFAULT ''::text NOT NULL,
    veiculo_id uuid,
    posicao text DEFAULT ''::text NOT NULL,
    sulco_mm numeric(5,2) DEFAULT 0 NOT NULL,
    recapagens integer DEFAULT 0 NOT NULL,
    situacao text DEFAULT 'estoque'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT oficina_pneus_pkey PRIMARY KEY (id),
    CONSTRAINT oficina_pneus_fogo_uq UNIQUE (cliente_id, numero_fogo),
    CONSTRAINT oficina_pneus_sit_check CHECK (situacao = ANY (ARRAY['estoque'::text, 'montado'::text, 'recapagem'::text, 'sucateado'::text])),
    CONSTRAINT oficina_pneus_veiculo_fkey FOREIGN KEY (veiculo_id) REFERENCES public.frota_veiculos(id) ON DELETE SET NULL,
    CONSTRAINT oficina_pneus_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.oficina_pneus ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.oficina_pneus USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.oficina_pneus;
DROP TABLE public.oficina_os_itens;
DROP TABLE public.oficina_ordens_servico;
-- +goose StatementEnd
