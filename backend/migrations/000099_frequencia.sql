-- Módulo Frequência e Ponto Eletrônico (Fase 1, Portaria 671):
-- marcações de ponto, solicitações de abono e homologação mensal de espelho
-- com RLS estrito por cliente_id.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.frequencia_marcacoes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    vinculo_id uuid NOT NULL,
    data_hora timestamp with time zone NOT NULL,
    tipo text NOT NULL,
    origem text DEFAULT 'web'::text NOT NULL,
    nsr text DEFAULT ''::text NOT NULL,
    justificativa text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frequencia_marcacoes_pkey PRIMARY KEY (id),
    CONSTRAINT frequencia_marcacoes_tipo_check CHECK (tipo = ANY (ARRAY['entrada'::text, 'saida_intervalo'::text, 'retorno_intervalo'::text, 'saida'::text])),
    CONSTRAINT frequencia_marcacoes_origem_check CHECK (origem = ANY (ARRAY['web'::text, 'rep_p'::text, 'rep_c'::text, 'manual'::text, 'ajuste'::text])),
    CONSTRAINT frequencia_marcacoes_vinculo_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id) ON DELETE CASCADE,
    CONSTRAINT frequencia_marcacoes_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_frequencia_marcacoes_vinculo ON public.frequencia_marcacoes (vinculo_id, data_hora DESC);
ALTER TABLE public.frequencia_marcacoes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frequencia_marcacoes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.frequencia_abonos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    vinculo_id uuid NOT NULL,
    data_referencia date NOT NULL,
    minutos_abonados integer NOT NULL,
    motivo text NOT NULL,
    status text DEFAULT 'solicitado'::text NOT NULL,
    observacao_decisao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frequencia_abonos_pkey PRIMARY KEY (id),
    CONSTRAINT frequencia_abonos_minutos_check CHECK (minutos_abonados > 0 AND minutos_abonados <= 1440),
    CONSTRAINT frequencia_abonos_status_check CHECK (status = ANY (ARRAY['solicitado'::text, 'aprovado'::text, 'recusado'::text])),
    CONSTRAINT frequencia_abonos_vinculo_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id) ON DELETE CASCADE,
    CONSTRAINT frequencia_abonos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_frequencia_abonos_vinculo ON public.frequencia_abonos (vinculo_id, data_referencia DESC);
ALTER TABLE public.frequencia_abonos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frequencia_abonos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.frequencia_espelhos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    vinculo_id uuid NOT NULL,
    competencia text NOT NULL,
    horas_previstas numeric(8,2) DEFAULT 0 NOT NULL,
    horas_trabalhadas numeric(8,2) DEFAULT 0 NOT NULL,
    horas_extras numeric(8,2) DEFAULT 0 NOT NULL,
    horas_falta numeric(8,2) DEFAULT 0 NOT NULL,
    status text DEFAULT 'aberto'::text NOT NULL,
    homologado_por text DEFAULT ''::text NOT NULL,
    homologado_em timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frequencia_espelhos_pkey PRIMARY KEY (id),
    CONSTRAINT frequencia_espelhos_comp_uq UNIQUE (cliente_id, vinculo_id, competencia),
    CONSTRAINT frequencia_espelhos_comp_check CHECK (competencia ~ '^[0-9]{4}-[0-9]{2}$'),
    CONSTRAINT frequencia_espelhos_status_check CHECK (status = ANY (ARRAY['aberto'::text, 'homologado'::text])),
    CONSTRAINT frequencia_espelhos_horas_check CHECK (horas_previstas >= 0 AND horas_trabalhadas >= 0 AND horas_extras >= 0 AND horas_falta >= 0),
    CONSTRAINT frequencia_espelhos_vinculo_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id) ON DELETE CASCADE,
    CONSTRAINT frequencia_espelhos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.frequencia_espelhos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frequencia_espelhos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.frequencia_espelhos;
DROP TABLE public.frequencia_abonos;
DROP TABLE public.frequencia_marcacoes;
-- +goose StatementEnd
