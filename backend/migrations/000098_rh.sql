-- Módulo Gestão de Pessoas / RH (Fase 1, ADR 092, ADR 098, ADR 099):
-- cargos (com CBO da 0.4), vínculos funcionais prontos para RPPS/Estatutário
-- e RGPS/CLT (admissão, CTPS, NIT/PIS, remuneração, lotação) e afastamentos
-- (férias e licenças) com RLS estrito por cliente_id.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.rh_cargos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    codigo text NOT NULL,
    nome text NOT NULL,
    cbo text DEFAULT ''::text NOT NULL,
    salario_base numeric(15,2) DEFAULT 0 NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT rh_cargos_pkey PRIMARY KEY (id),
    CONSTRAINT rh_cargos_codigo_uq UNIQUE (cliente_id, codigo),
    CONSTRAINT rh_cargos_salario_check CHECK (salario_base >= 0),
    CONSTRAINT rh_cargos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.rh_cargos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.rh_cargos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.rh_vinculos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    pessoa_id uuid NOT NULL,
    entidade_id uuid NOT NULL,
    unidade_id uuid,
    departamento_id uuid,
    cargo_id uuid NOT NULL,
    matricula text NOT NULL,
    regime_trabalho text NOT NULL,
    regime_previdencia text NOT NULL,
    carga_horaria_semanal integer DEFAULT 40 NOT NULL,
    salario_mensal numeric(15,2) DEFAULT 0 NOT NULL,
    data_admissao date NOT NULL,
    data_desligamento date,
    situacao text DEFAULT 'ativo'::text NOT NULL,
    ctps_numero text DEFAULT ''::text NOT NULL,
    ctps_serie text DEFAULT ''::text NOT NULL,
    nit_pis text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT rh_vinculos_pkey PRIMARY KEY (id),
    CONSTRAINT rh_vinculos_mat_uq UNIQUE (cliente_id, entidade_id, matricula),
    CONSTRAINT rh_vinculos_regime_trab_check CHECK (regime_trabalho = ANY (ARRAY['estatutario'::text, 'clt'::text, 'comissionado'::text, 'temporario'::text, 'estagiario'::text])),
    CONSTRAINT rh_vinculos_regime_prev_check CHECK (regime_previdencia = ANY (ARRAY['rpps'::text, 'rgps'::text])),
    CONSTRAINT rh_vinculos_situacao_check CHECK (situacao = ANY (ARRAY['ativo'::text, 'afastado'::text, 'ferias'::text, 'desligado'::text])),
    CONSTRAINT rh_vinculos_carga_check CHECK (carga_horaria_semanal > 0 AND carga_horaria_semanal <= 60),
    CONSTRAINT rh_vinculos_salario_check CHECK (salario_mensal >= 0),
    CONSTRAINT rh_vinculos_deslig_check CHECK (data_desligamento IS NULL OR data_desligamento >= data_admissao),
    CONSTRAINT rh_vinculos_pessoa_fkey FOREIGN KEY (pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT rh_vinculos_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id),
    CONSTRAINT rh_vinculos_unidade_fkey FOREIGN KEY (unidade_id) REFERENCES public.unidades(id) ON DELETE SET NULL,
    CONSTRAINT rh_vinculos_depto_fkey FOREIGN KEY (departamento_id) REFERENCES public.departamentos(id) ON DELETE SET NULL,
    CONSTRAINT rh_vinculos_cargo_fkey FOREIGN KEY (cargo_id) REFERENCES public.rh_cargos(id),
    CONSTRAINT rh_vinculos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_rh_vinculos_pessoa ON public.rh_vinculos (cliente_id, pessoa_id);
ALTER TABLE public.rh_vinculos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.rh_vinculos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.rh_afastamentos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    vinculo_id uuid NOT NULL,
    tipo text NOT NULL,
    inicio date NOT NULL,
    fim date NOT NULL,
    status text DEFAULT 'solicitado'::text NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    fluxo_instancia_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT rh_afastamentos_pkey PRIMARY KEY (id),
    CONSTRAINT rh_afastamentos_tipo_check CHECK (tipo = ANY (ARRAY['ferias'::text, 'licenca_medica'::text, 'licenca_premio'::text, 'licenca_maternidade'::text, 'licenca_paternidade'::text, 'outro'::text])),
    CONSTRAINT rh_afastamentos_status_check CHECK (status = ANY (ARRAY['solicitado'::text, 'aprovado'::text, 'recusado'::text, 'cancelado'::text])),
    CONSTRAINT rh_afastamentos_datas_check CHECK (fim >= inicio),
    CONSTRAINT rh_afastamentos_vinculo_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id) ON DELETE CASCADE,
    CONSTRAINT rh_afastamentos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_rh_afastamentos_vinculo ON public.rh_afastamentos (vinculo_id, inicio DESC);
ALTER TABLE public.rh_afastamentos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.rh_afastamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.rh_afastamentos;
DROP TABLE public.rh_vinculos;
DROP TABLE public.rh_cargos;
-- +goose StatementEnd
