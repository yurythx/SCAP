-- Módulo Compras, Licitações e Contratos (Fase 5, ADR 099):
-- perfis configuráveis (lei_14133, lei_13303, privado), requisições com
-- máquina de estados, cotações de fornecedores, ordens de fornecimento
-- numeradas (platform/numeracao) e medições com teto de saldo e RLS estrito.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.compras_requisicoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    entidade_id uuid NOT NULL,
    unidade_id uuid,
    perfil_contratacao text NOT NULL,
    objeto text NOT NULL,
    justificativa text DEFAULT ''::text NOT NULL,
    valor_estimado numeric(15,2) NOT NULL,
    status text DEFAULT 'rascunho'::text NOT NULL,
    solicitante_id uuid NOT NULL,
    aprovador_id uuid,
    fluxo_instancia_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT compras_req_pkey PRIMARY KEY (id),
    CONSTRAINT compras_req_perfil_check CHECK (perfil_contratacao = ANY (ARRAY['lei_14133'::text, 'lei_13303'::text, 'privado'::text])),
    CONSTRAINT compras_req_status_check CHECK (status = ANY (ARRAY['rascunho'::text, 'em_aprovacao'::text, 'aprovada'::text, 'recusada'::text, 'cancelada'::text])),
    CONSTRAINT compras_req_valor_check CHECK (valor_estimado > 0),
    CONSTRAINT compras_req_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id),
    CONSTRAINT compras_req_unidade_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL,
    CONSTRAINT compras_req_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_compras_req_entidade ON public.compras_requisicoes (cliente_id, entidade_id, created_at DESC);
ALTER TABLE public.compras_requisicoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.compras_requisicoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.compras_cotacoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    requisicao_id uuid NOT NULL,
    fornecedor_pessoa_id uuid NOT NULL,
    valor_total numeric(15,2) NOT NULL,
    prazo_entrega_dias integer DEFAULT 0 NOT NULL,
    vencedora boolean DEFAULT false NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT compras_cot_pkey PRIMARY KEY (id),
    CONSTRAINT compras_cot_val_check CHECK (valor_total > 0 AND prazo_entrega_dias >= 0),
    CONSTRAINT compras_cot_req_fkey FOREIGN KEY (requisicao_id) REFERENCES public.compras_requisicoes(id) ON DELETE CASCADE,
    CONSTRAINT compras_cot_forn_fkey FOREIGN KEY (fornecedor_pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT compras_cot_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_compras_cot_req ON public.compras_cotacoes (requisicao_id);
ALTER TABLE public.compras_cotacoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.compras_cotacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.compras_ordens (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    requisicao_id uuid NOT NULL,
    fornecedor_pessoa_id uuid NOT NULL,
    numero text NOT NULL,
    valor_total numeric(15,2) NOT NULL,
    valor_medido numeric(15,2) DEFAULT 0 NOT NULL,
    status text DEFAULT 'emitida'::text NOT NULL,
    emitida_em timestamp with time zone DEFAULT now() NOT NULL,
    concluida_em timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT compras_ord_pkey PRIMARY KEY (id),
    CONSTRAINT compras_ord_num_uq UNIQUE (cliente_id, numero),
    CONSTRAINT compras_ord_status_check CHECK (status = ANY (ARRAY['emitida'::text, 'em_execucao'::text, 'concluida'::text, 'cancelada'::text])),
    CONSTRAINT compras_ord_val_check CHECK (valor_total > 0 AND valor_medido >= 0 AND valor_medido <= valor_total),
    CONSTRAINT compras_ord_req_fkey FOREIGN KEY (requisicao_id) REFERENCES public.compras_requisicoes(id),
    CONSTRAINT compras_ord_forn_fkey FOREIGN KEY (fornecedor_pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT compras_ord_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.compras_ordens ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.compras_ordens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.compras_medicoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    ordem_id uuid NOT NULL,
    numero_medicao integer NOT NULL,
    data_medicao date NOT NULL,
    valor_medido numeric(15,2) NOT NULL,
    nota_fiscal text DEFAULT ''::text NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT compras_med_pkey PRIMARY KEY (id),
    CONSTRAINT compras_med_num_uq UNIQUE (ordem_id, numero_medicao),
    CONSTRAINT compras_med_val_check CHECK (valor_medido > 0 AND numero_medicao > 0),
    CONSTRAINT compras_med_ord_fkey FOREIGN KEY (ordem_id) REFERENCES public.compras_ordens(id) ON DELETE CASCADE,
    CONSTRAINT compras_med_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.compras_medicoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.compras_medicoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.compras_medicoes;
DROP TABLE public.compras_ordens;
DROP TABLE public.compras_cotacoes;
DROP TABLE public.compras_requisicoes;
-- +goose StatementEnd
