-- Treinamentos e capacitações de Normas Regulamentadoras (NR-10, NR-11, NR-12,
-- NR-18, NR-35 etc.) no módulo SESMT, com validade e RLS estrito por cliente_id.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.sesmt_treinamentos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    vinculo_id uuid NOT NULL,
    nr_codigo text NOT NULL,
    titulo text NOT NULL,
    carga_horaria integer NOT NULL,
    data_realizacao date NOT NULL,
    validade date,
    ministrante text DEFAULT ''::text NOT NULL,
    certificado_numero text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sesmt_treinamentos_pkey PRIMARY KEY (id),
    CONSTRAINT sesmt_treinamentos_carga_check CHECK (carga_horaria > 0),
    CONSTRAINT sesmt_treinamentos_datas_check CHECK (validade IS NULL OR validade >= data_realizacao),
    CONSTRAINT sesmt_treinamentos_vinculo_fkey FOREIGN KEY (vinculo_id) REFERENCES public.rh_vinculos(id) ON DELETE CASCADE,
    CONSTRAINT sesmt_treinamentos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_sesmt_treinamentos_vinculo ON public.sesmt_treinamentos (vinculo_id, data_realizacao DESC);
ALTER TABLE public.sesmt_treinamentos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.sesmt_treinamentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.sesmt_treinamentos;
-- +goose StatementEnd
