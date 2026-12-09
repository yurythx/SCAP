-- Módulo Saúde e Segurança do Trabalho — SESMT (Fase 1, ADR 099, eSocial S-2210/S-2220/S-2240):
-- ASO/exames ocupacionais, CAT, condições ambientais/agentes nocivos e prontuário
-- de entregas de EPI (desacoplado do almoxarifado via referencia_almoxarifado_id).

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.sesmt_asos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    vinculo_id uuid NOT NULL,
    tipo text NOT NULL,
    data_exame date NOT NULL,
    validade date,
    resultado text NOT NULL,
    medico_crm text DEFAULT ''::text NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sesmt_asos_pkey PRIMARY KEY (id),
    CONSTRAINT sesmt_asos_tipo_check CHECK (tipo = ANY (ARRAY['admissional'::text, 'periodico'::text, 'retorno_trabalho'::text, 'mudanca_risco'::text, 'demissional'::text])),
    CONSTRAINT sesmt_asos_resultado_check CHECK (resultado = ANY (ARRAY['apto'::text, 'inapto'::text, 'apto_com_restricao'::text])),
    CONSTRAINT sesmt_asos_vinculo_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id) ON DELETE CASCADE,
    CONSTRAINT sesmt_asos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_sesmt_asos_vinculo ON public.sesmt_asos (vinculo_id, data_exame DESC);
ALTER TABLE public.sesmt_asos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.sesmt_asos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.sesmt_cats (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    vinculo_id uuid NOT NULL,
    data_ocorrencia timestamp with time zone NOT NULL,
    tipo text NOT NULL,
    numero_cat text DEFAULT ''::text NOT NULL,
    cid text DEFAULT ''::text NOT NULL,
    descricao text NOT NULL,
    houve_afastamento boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sesmt_cats_pkey PRIMARY KEY (id),
    CONSTRAINT sesmt_cats_tipo_check CHECK (tipo = ANY (ARRAY['tipico'::text, 'trajeto'::text, 'doenca_ocupacional'::text])),
    CONSTRAINT sesmt_cats_vinculo_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id) ON DELETE CASCADE,
    CONSTRAINT sesmt_cats_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.sesmt_cats ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.sesmt_cats USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.sesmt_ambientes_riscos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    unidade_id uuid,
    cargo_id uuid,
    agente_codigo text NOT NULL,
    agente_descricao text NOT NULL,
    intensidade text DEFAULT ''::text NOT NULL,
    epi_eficaz boolean DEFAULT false NOT NULL,
    epc_eficaz boolean DEFAULT false NOT NULL,
    vigencia_inicio date NOT NULL,
    vigencia_fim date,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sesmt_riscos_pkey PRIMARY KEY (id),
    CONSTRAINT sesmt_riscos_unidade_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL,
    CONSTRAINT sesmt_riscos_cargo_fkey FOREIGN KEY (cargo_id) REFERENCES public.rh_cargos(id) ON DELETE SET NULL,
    CONSTRAINT sesmt_riscos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.sesmt_ambientes_riscos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.sesmt_ambientes_riscos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.sesmt_epis_entregas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    vinculo_id uuid NOT NULL,
    ca_numero text NOT NULL,
    descricao_epi text NOT NULL,
    quantidade integer DEFAULT 1 NOT NULL,
    data_entrega date NOT NULL,
    validade_ca date,
    referencia_almoxarifado_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sesmt_epis_entregas_pkey PRIMARY KEY (id),
    CONSTRAINT sesmt_epis_entregas_qtd_check CHECK (quantidade > 0),
    CONSTRAINT sesmt_epis_entregas_vinculo_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id) ON DELETE CASCADE,
    CONSTRAINT sesmt_epis_entregas_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_sesmt_epis_vinculo ON public.sesmt_epis_entregas (vinculo_id, data_entrega DESC);
ALTER TABLE public.sesmt_epis_entregas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.sesmt_epis_entregas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.sesmt_epis_entregas;
DROP TABLE public.sesmt_ambientes_riscos;
DROP TABLE public.sesmt_cats;
DROP TABLE public.sesmt_asos;
-- +goose StatementEnd
