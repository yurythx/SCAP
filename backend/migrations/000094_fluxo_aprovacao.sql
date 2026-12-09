-- Motor de fluxo e aprovação na plataforma (ADR 091, entrega 0.5):
-- definições de fluxo por tipo, etapas com papel/prazo/alçada/vencimento,
-- delegações com vigência, instâncias e histórico de decisões na mesma
-- transação do módulo consumidor (ADR 016).

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.fluxo_definicoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    tipo text NOT NULL,
    nome text NOT NULL,
    descricao text DEFAULT ''::text NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fluxo_definicoes_pkey PRIMARY KEY (id),
    CONSTRAINT fluxo_definicoes_tipo_uq UNIQUE (cliente_id, tipo),
    CONSTRAINT fluxo_definicoes_tipo_check CHECK (tipo ~ '^[a-z][a-z0-9_.-]{1,60}$'),
    CONSTRAINT fluxo_definicoes_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.fluxo_definicoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fluxo_definicoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fluxo_etapas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    definicao_id uuid NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    ordem integer NOT NULL,
    nome text NOT NULL,
    aprovador_tipo text NOT NULL,
    aprovador_ref text DEFAULT ''::text NOT NULL,
    prazo_dias_uteis integer DEFAULT 0 NOT NULL,
    alcada_valor_min numeric(15,2),
    ao_vencer text DEFAULT 'avisar'::text NOT NULL,
    CONSTRAINT fluxo_etapas_pkey PRIMARY KEY (id),
    CONSTRAINT fluxo_etapas_ordem_uq UNIQUE (definicao_id, ordem),
    CONSTRAINT fluxo_etapas_ordem_check CHECK (ordem >= 1),
    CONSTRAINT fluxo_etapas_prazo_check CHECK (prazo_dias_uteis >= 0),
    CONSTRAINT fluxo_etapas_aprovador_tipo_check CHECK (aprovador_tipo = ANY (ARRAY['chefia_imediata'::text, 'perfil_unidade'::text, 'usuario'::text])),
    CONSTRAINT fluxo_etapas_ao_vencer_check CHECK (ao_vencer = ANY (ARRAY['avisar'::text, 'escalar'::text, 'seguir'::text])),
    CONSTRAINT fluxo_etapas_def_fkey FOREIGN KEY (definicao_id) REFERENCES public.fluxo_definicoes(id) ON DELETE CASCADE,
    CONSTRAINT fluxo_etapas_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.fluxo_etapas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fluxo_etapas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fluxo_delegacoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    delegante_id uuid NOT NULL,
    delegado_id uuid NOT NULL,
    tipo text DEFAULT ''::text NOT NULL,
    inicio date NOT NULL,
    fim date NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fluxo_delegacoes_pkey PRIMARY KEY (id),
    CONSTRAINT fluxo_delegacoes_datas_check CHECK (fim >= inicio),
    CONSTRAINT fluxo_delegacoes_pessoas_check CHECK (delegante_id <> delegado_id),
    CONSTRAINT fluxo_delegacoes_delegante_fkey FOREIGN KEY (delegante_id) REFERENCES public.users(id) ON DELETE CASCADE,
    CONSTRAINT fluxo_delegacoes_delegado_fkey FOREIGN KEY (delegado_id) REFERENCES public.users(id) ON DELETE CASCADE,
    CONSTRAINT fluxo_delegacoes_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_fluxo_delegacoes_vigencia ON public.fluxo_delegacoes (cliente_id, delegante_id, inicio, fim) WHERE ativo;
ALTER TABLE public.fluxo_delegacoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fluxo_delegacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fluxo_instancias (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    definicao_id uuid NOT NULL,
    tipo text NOT NULL,
    referencia_id text NOT NULL,
    solicitante_id uuid NOT NULL,
    unidade_id uuid,
    valor numeric(15,2),
    etapa_atual integer DEFAULT 1 NOT NULL,
    status text DEFAULT 'em_andamento'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fluxo_instancias_pkey PRIMARY KEY (id),
    CONSTRAINT fluxo_instancias_status_check CHECK (status = ANY (ARRAY['em_andamento'::text, 'aprovado'::text, 'recusado'::text, 'cancelado'::text])),
    CONSTRAINT fluxo_instancias_def_fkey FOREIGN KEY (definicao_id) REFERENCES public.fluxo_definicoes(id),
    CONSTRAINT fluxo_instancias_solicitante_fkey FOREIGN KEY (solicitante_id) REFERENCES public.users(id),
    CONSTRAINT fluxo_instancias_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_fluxo_instancias_ref ON public.fluxo_instancias (cliente_id, tipo, referencia_id);
ALTER TABLE public.fluxo_instancias ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fluxo_instancias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.fluxo_decisoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    instancia_id uuid NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    ordem integer NOT NULL,
    etapa_nome text NOT NULL,
    aprovador_esperado_id uuid,
    decidido_por_id uuid NOT NULL,
    em_nome_de_id uuid,
    decisao text NOT NULL,
    justificativa text DEFAULT ''::text NOT NULL,
    prazo_em timestamp with time zone,
    decidido_em timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fluxo_decisoes_pkey PRIMARY KEY (id),
    CONSTRAINT fluxo_decisoes_decisao_check CHECK (decisao = ANY (ARRAY['aprovado'::text, 'recusado'::text])),
    CONSTRAINT fluxo_decisoes_inst_fkey FOREIGN KEY (instancia_id) REFERENCES public.fluxo_instancias(id) ON DELETE CASCADE,
    CONSTRAINT fluxo_decisoes_decidido_fkey FOREIGN KEY (decidido_por_id) REFERENCES public.users(id),
    CONSTRAINT fluxo_decisoes_em_nome_fkey FOREIGN KEY (em_nome_de_id) REFERENCES public.users(id),
    CONSTRAINT fluxo_decisoes_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_fluxo_decisoes_inst ON public.fluxo_decisoes (instancia_id, ordem);
ALTER TABLE public.fluxo_decisoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.fluxo_decisoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.fluxo_decisoes;
DROP TABLE public.fluxo_instancias;
DROP TABLE public.fluxo_delegacoes;
DROP TABLE public.fluxo_etapas;
DROP TABLE public.fluxo_definicoes;
-- +goose StatementEnd
