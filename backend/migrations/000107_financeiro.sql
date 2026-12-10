-- Módulo Financeiro, Tesouraria e Contabilidade (Fase 6, ADR 099):
-- contas bancárias, plano de contas configurável (PCASP/CPC), títulos a pagar
-- e a receber (com idempotência de integração via Outbox), baixas/tesouraria
-- e lançamentos contábeis por partidas dobradas com RLS estrito por cliente_id.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.fin_contas_bancarias (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    entidade_id uuid NOT NULL,
    codigo text NOT NULL,
    nome text NOT NULL,
    banco_codigo text DEFAULT ''::text NOT NULL,
    agencia text DEFAULT ''::text NOT NULL,
    conta text DEFAULT ''::text NOT NULL,
    saldo_atual numeric(15,2) DEFAULT 0 NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fin_contas_pkey PRIMARY KEY (id),
    CONSTRAINT fin_contas_cod_uq UNIQUE (cliente_id, entidade_id, codigo),
    CONSTRAINT fin_contas_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id),
    CONSTRAINT fin_contas_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.fin_contas_bancarias ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fin_contas_bancarias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fin_plano_contas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    padrao text DEFAULT 'pcasp'::text NOT NULL,
    codigo text NOT NULL,
    nome text NOT NULL,
    tipo text NOT NULL,
    natureza text NOT NULL,
    aceita_lancamento boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fin_plano_pkey PRIMARY KEY (id),
    CONSTRAINT fin_plano_cod_uq UNIQUE (cliente_id, padrao, codigo),
    CONSTRAINT fin_plano_padrao_check CHECK (padrao = ANY (ARRAY['pcasp'::text, 'cpc'::text])),
    CONSTRAINT fin_plano_tipo_check CHECK (tipo = ANY (ARRAY['ativo'::text, 'passivo'::text, 'patrimonio_liquido'::text, 'receita'::text, 'despesa'::text])),
    CONSTRAINT fin_plano_nat_check CHECK (natureza = ANY (ARRAY['devedora'::text, 'credora'::text])),
    CONSTRAINT fin_plano_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.fin_plano_contas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fin_plano_contas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fin_titulos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    entidade_id uuid NOT NULL,
    pessoa_id uuid NOT NULL,
    tipo text NOT NULL,
    numero_documento text DEFAULT ''::text NOT NULL,
    descricao text NOT NULL,
    valor_original numeric(15,2) NOT NULL,
    valor_pago numeric(15,2) DEFAULT 0 NOT NULL,
    data_emissao date NOT NULL,
    data_vencimento date NOT NULL,
    status text DEFAULT 'aberto'::text NOT NULL,
    referencia_externa_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fin_titulos_pkey PRIMARY KEY (id),
    CONSTRAINT fin_titulos_tipo_check CHECK (tipo = ANY (ARRAY['pagar'::text, 'receber'::text])),
    CONSTRAINT fin_titulos_status_check CHECK (status = ANY (ARRAY['aberto'::text, 'parcial'::text, 'liquidado'::text, 'cancelado'::text])),
    CONSTRAINT fin_titulos_val_check CHECK (valor_original > 0 AND valor_pago >= 0 AND valor_pago <= valor_original),
    CONSTRAINT fin_titulos_venc_check CHECK (data_vencimento >= data_emissao),
    CONSTRAINT fin_titulos_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id),
    CONSTRAINT fin_titulos_pessoa_fkey FOREIGN KEY (pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT fin_titulos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE UNIQUE INDEX idx_fin_titulos_ref_ext ON public.fin_titulos (cliente_id, referencia_externa_id) WHERE referencia_externa_id IS NOT NULL;
ALTER TABLE public.fin_titulos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fin_titulos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fin_baixas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    titulo_id uuid NOT NULL,
    conta_bancaria_id uuid NOT NULL,
    data_baixa date NOT NULL,
    valor numeric(15,2) NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fin_baixas_pkey PRIMARY KEY (id),
    CONSTRAINT fin_baixas_val_check CHECK (valor > 0),
    CONSTRAINT fin_baixas_titulo_fkey FOREIGN KEY (titulo_id) REFERENCES public.fin_titulos(id) ON DELETE CASCADE,
    CONSTRAINT fin_baixas_conta_fkey FOREIGN KEY (conta_bancaria_id) REFERENCES public.fin_contas_bancarias(id),
    CONSTRAINT fin_baixas_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.fin_baixas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fin_baixas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fin_lancamentos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    entidade_id uuid NOT NULL,
    data_lancamento date NOT NULL,
    historico text NOT NULL,
    valor_total numeric(15,2) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fin_lanc_pkey PRIMARY KEY (id),
    CONSTRAINT fin_lanc_val_check CHECK (valor_total > 0),
    CONSTRAINT fin_lanc_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id),
    CONSTRAINT fin_lanc_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.fin_lancamentos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fin_lancamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fin_lancamento_itens (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    lancamento_id uuid NOT NULL,
    conta_id uuid NOT NULL,
    tipo text NOT NULL,
    valor numeric(15,2) NOT NULL,
    CONSTRAINT fin_lanc_itens_pkey PRIMARY KEY (id),
    CONSTRAINT fin_lanc_itens_tipo_check CHECK (tipo = ANY (ARRAY['debito'::text, 'credito'::text])),
    CONSTRAINT fin_lanc_itens_val_check CHECK (valor > 0),
    CONSTRAINT fin_lanc_itens_lanc_fkey FOREIGN KEY (lancamento_id) REFERENCES public.fin_lancamentos(id) ON DELETE CASCADE,
    CONSTRAINT fin_lanc_itens_conta_fkey FOREIGN KEY (conta_id) REFERENCES public.fin_plano_contas(id),
    CONSTRAINT fin_lanc_itens_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.fin_lancamento_itens ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fin_lancamento_itens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.fin_lancamento_itens;
DROP TABLE public.fin_lancamentos;
DROP TABLE public.fin_baixas;
DROP TABLE public.fin_titulos;
DROP TABLE public.fin_plano_contas;
DROP TABLE public.fin_contas_bancarias;
-- +goose StatementEnd
