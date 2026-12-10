-- Módulo Folha de Pagamento e eSocial (Fase 3, ADR 092, ADR 099):
-- rubricas parametrizáveis, competências por entidade, contracheques com
-- cálculo progressivo de INSS/RPPS, IRRF e FGTS, itens de folha e eventos
-- periódicos do eSocial (S-1200/S-1202/S-1210/S-1299) com RLS estrito.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.folha_rubricas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    codigo text NOT NULL,
    nome text NOT NULL,
    natureza text NOT NULL,
    codigo_esocial text DEFAULT ''::text NOT NULL,
    incide_inss boolean DEFAULT false NOT NULL,
    incide_irrf boolean DEFAULT false NOT NULL,
    incide_fgts boolean DEFAULT false NOT NULL,
    automatica boolean DEFAULT false NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT folha_rubricas_pkey PRIMARY KEY (id),
    CONSTRAINT folha_rubricas_cod_uq UNIQUE (cliente_id, codigo),
    CONSTRAINT folha_rubricas_nat_check CHECK (natureza = ANY (ARRAY['provento'::text, 'desconto'::text, 'informativo'::text])),
    CONSTRAINT folha_rubricas_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.folha_rubricas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.folha_rubricas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.folha_competencias (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    entidade_id uuid NOT NULL,
    ano integer NOT NULL,
    mes integer NOT NULL,
    tipo text DEFAULT 'mensal'::text NOT NULL,
    status text DEFAULT 'aberta'::text NOT NULL,
    total_bruto numeric(15,2) DEFAULT 0 NOT NULL,
    total_descontos numeric(15,2) DEFAULT 0 NOT NULL,
    total_liquido numeric(15,2) DEFAULT 0 NOT NULL,
    total_fgts numeric(15,2) DEFAULT 0 NOT NULL,
    fechada_em timestamp with time zone,
    fechada_por text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT folha_comp_pkey PRIMARY KEY (id),
    CONSTRAINT folha_comp_uq UNIQUE (cliente_id, entidade_id, ano, mes, tipo),
    CONSTRAINT folha_comp_ano_check CHECK (ano >= 2000 AND ano <= 2100),
    CONSTRAINT folha_comp_mes_check CHECK (mes >= 1 AND mes <= 13),
    CONSTRAINT folha_comp_tipo_check CHECK (tipo = ANY (ARRAY['mensal'::text, 'complementar'::text, 'decimo_terceiro'::text, 'rescisao'::text])),
    CONSTRAINT folha_comp_status_check CHECK (status = ANY (ARRAY['aberta'::text, 'calculada'::text, 'fechada'::text])),
    CONSTRAINT folha_comp_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id),
    CONSTRAINT folha_comp_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.folha_competencias ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.folha_competencias USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.folha_contracheques (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    competencia_id uuid NOT NULL,
    vinculo_id uuid NOT NULL,
    pessoa_id uuid NOT NULL,
    regime_trabalho text NOT NULL,
    regime_previdencia text NOT NULL,
    salario_base numeric(15,2) DEFAULT 0 NOT NULL,
    total_proventos numeric(15,2) DEFAULT 0 NOT NULL,
    total_descontos numeric(15,2) DEFAULT 0 NOT NULL,
    valor_liquido numeric(15,2) DEFAULT 0 NOT NULL,
    base_inss numeric(15,2) DEFAULT 0 NOT NULL,
    valor_inss numeric(15,2) DEFAULT 0 NOT NULL,
    base_irrf numeric(15,2) DEFAULT 0 NOT NULL,
    valor_irrf numeric(15,2) DEFAULT 0 NOT NULL,
    base_fgts numeric(15,2) DEFAULT 0 NOT NULL,
    valor_fgts numeric(15,2) DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT folha_cc_pkey PRIMARY KEY (id),
    CONSTRAINT folha_cc_uq UNIQUE (competencia_id, vinculo_id),
    CONSTRAINT folha_cc_comp_fkey FOREIGN KEY (competencia_id) REFERENCES public.folha_competencias(id) ON DELETE CASCADE,
    CONSTRAINT folha_cc_vinc_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id),
    CONSTRAINT folha_cc_pessoa_fkey FOREIGN KEY (pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT folha_cc_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_folha_cc_comp ON public.folha_contracheques (competencia_id);
ALTER TABLE public.folha_contracheques ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.folha_contracheques USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.folha_itens (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    contracheque_id uuid NOT NULL,
    rubrica_id uuid NOT NULL,
    referencia numeric(10,2) DEFAULT 0 NOT NULL,
    valor numeric(15,2) NOT NULL,
    origem text DEFAULT 'automatica'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT folha_itens_pkey PRIMARY KEY (id),
    CONSTRAINT folha_itens_val_check CHECK (valor >= 0),
    CONSTRAINT folha_itens_orig_check CHECK (origem = ANY (ARRAY['automatica'::text, 'manual'::text])),
    CONSTRAINT folha_itens_cc_fkey FOREIGN KEY (contracheque_id) REFERENCES public.folha_contracheques(id) ON DELETE CASCADE,
    CONSTRAINT folha_itens_rub_fkey FOREIGN KEY (rubrica_id) REFERENCES public.folha_rubricas(id),
    CONSTRAINT folha_itens_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_folha_itens_cc ON public.folha_itens (contracheque_id);
ALTER TABLE public.folha_itens ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.folha_itens USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.folha_eventos_esocial (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    competencia_id uuid NOT NULL,
    contracheque_id uuid,
    tipo_evento text NOT NULL,
    status text DEFAULT 'gerado'::text NOT NULL,
    protocolo text DEFAULT ''::text NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT folha_esocial_pkey PRIMARY KEY (id),
    CONSTRAINT folha_esocial_tipo_check CHECK (tipo_evento = ANY (ARRAY['S-1200'::text, 'S-1202'::text, 'S-1210'::text, 'S-1299'::text])),
    CONSTRAINT folha_esocial_status_check CHECK (status = ANY (ARRAY['gerado'::text, 'enviado'::text, 'aceito'::text, 'rejeitado'::text])),
    CONSTRAINT folha_esocial_comp_fkey FOREIGN KEY (competencia_id) REFERENCES public.folha_competencias(id) ON DELETE CASCADE,
    CONSTRAINT folha_esocial_cc_fkey FOREIGN KEY (contracheque_id) REFERENCES public.folha_contracheques(id) ON DELETE CASCADE,
    CONSTRAINT folha_esocial_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_folha_esocial_comp ON public.folha_eventos_esocial (competencia_id, tipo_evento);
ALTER TABLE public.folha_eventos_esocial ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.folha_eventos_esocial USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.folha_eventos_esocial;
DROP TABLE public.folha_itens;
DROP TABLE public.folha_contracheques;
DROP TABLE public.folha_competencias;
DROP TABLE public.folha_rubricas;
-- +goose StatementEnd
