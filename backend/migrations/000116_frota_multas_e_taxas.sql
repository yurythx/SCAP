-- Multas de trânsito e taxas/licenciamento (IPVA, licenciamento, seguro,
-- aferição de tacógrafo) no módulo Frota, com RLS estrito por cliente_id.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.frota_multas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    veiculo_id uuid NOT NULL,
    motorista_id uuid,
    auto_infracao text DEFAULT ''::text NOT NULL,
    data_infracao date NOT NULL,
    vencimento date,
    descricao text NOT NULL,
    local_infracao text DEFAULT ''::text NOT NULL,
    pontos integer DEFAULT 0 NOT NULL,
    valor numeric(15,2) NOT NULL,
    status text DEFAULT 'aberta'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frota_multas_pkey PRIMARY KEY (id),
    CONSTRAINT frota_multas_val_check CHECK (valor > 0 AND pontos >= 0),
    CONSTRAINT frota_multas_status_check CHECK (status = ANY (ARRAY['aberta'::text, 'paga'::text, 'recorrida'::text, 'cancelada'::text])),
    CONSTRAINT frota_multas_veiculo_fkey FOREIGN KEY (veiculo_id) REFERENCES public.frota_veiculos(id) ON DELETE CASCADE,
    CONSTRAINT frota_multas_mot_fkey FOREIGN KEY (motorista_id) REFERENCES public.frota_motoristas(id) ON DELETE SET NULL,
    CONSTRAINT frota_multas_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_frota_multas_veiculo ON public.frota_multas (veiculo_id, data_infracao DESC);
ALTER TABLE public.frota_multas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frota_multas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.frota_taxas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    veiculo_id uuid NOT NULL,
    tipo text NOT NULL,
    exercicio integer NOT NULL,
    vencimento date NOT NULL,
    valor numeric(15,2) NOT NULL,
    status text DEFAULT 'aberta'::text NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frota_taxas_pkey PRIMARY KEY (id),
    CONSTRAINT frota_taxas_tipo_check CHECK (tipo = ANY (ARRAY['ipva'::text, 'licenciamento'::text, 'dpvat'::text, 'seguro'::text, 'tacografo'::text, 'outro'::text])),
    CONSTRAINT frota_taxas_status_check CHECK (status = ANY (ARRAY['aberta'::text, 'paga'::text, 'isenta'::text])),
    CONSTRAINT frota_taxas_val_check CHECK (valor >= 0 AND exercicio BETWEEN 1990 AND 2100),
    CONSTRAINT frota_taxas_veiculo_fkey FOREIGN KEY (veiculo_id) REFERENCES public.frota_veiculos(id) ON DELETE CASCADE,
    CONSTRAINT frota_taxas_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_frota_taxas_veiculo ON public.frota_taxas (veiculo_id, vencimento DESC);
ALTER TABLE public.frota_taxas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frota_taxas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.frota_taxas;
DROP TABLE public.frota_multas;
-- +goose StatementEnd
