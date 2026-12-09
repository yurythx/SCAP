-- Módulo Frota e Maquinário Pesado (Fase 4, ADR 099):
-- veículos e máquinas (hodômetro e horímetro), motoristas/operadores com CNH
-- e abastecimentos com atualização do medidor e RLS estrito por cliente_id.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.frota_veiculos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    entidade_id uuid NOT NULL,
    codigo_frota text NOT NULL,
    placa text DEFAULT ''::text NOT NULL,
    tipo text DEFAULT 'leve'::text NOT NULL,
    marca_modelo text NOT NULL,
    ano_fabricacao integer DEFAULT 2020 NOT NULL,
    medidor_tipo text DEFAULT 'hodometro'::text NOT NULL,
    medidor_atual numeric(15,2) DEFAULT 0 NOT NULL,
    situacao text DEFAULT 'disponivel'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frota_veiculos_pkey PRIMARY KEY (id),
    CONSTRAINT frota_veiculos_cod_uq UNIQUE (cliente_id, entidade_id, codigo_frota),
    CONSTRAINT frota_veiculos_tipo_check CHECK (tipo = ANY (ARRAY['leve'::text, 'caminhao'::text, 'maquina_pesada'::text, 'moto'::text, 'onibus'::text, 'outro'::text])),
    CONSTRAINT frota_veiculos_med_tipo_check CHECK (medidor_tipo = ANY (ARRAY['hodometro'::text, 'horimetro'::text])),
    CONSTRAINT frota_veiculos_sit_check CHECK (situacao = ANY (ARRAY['disponivel'::text, 'em_viagem'::text, 'manutencao'::text, 'baixado'::text])),
    CONSTRAINT frota_veiculos_med_check CHECK (medidor_atual >= 0),
    CONSTRAINT frota_veiculos_entidade_fkey FOREIGN KEY (entidade_id) REFERENCES public.entidades(id),
    CONSTRAINT frota_veiculos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.frota_veiculos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frota_veiculos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.frota_motoristas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    pessoa_id uuid NOT NULL,
    cnh_numero text NOT NULL,
    cnh_categoria text NOT NULL,
    cnh_validade date NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frota_motoristas_pkey PRIMARY KEY (id),
    CONSTRAINT frota_motoristas_cnh_uq UNIQUE (cliente_id, cnh_numero),
    CONSTRAINT frota_motoristas_pessoa_fkey FOREIGN KEY (pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT frota_motoristas_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.frota_motoristas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frota_motoristas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.frota_abastecimentos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    veiculo_id uuid NOT NULL,
    motorista_id uuid,
    data_hora timestamp with time zone NOT NULL,
    combustivel text NOT NULL,
    litros numeric(12,3) NOT NULL,
    valor_total numeric(15,2) NOT NULL,
    medidor_leitura numeric(15,2) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frota_abast_pkey PRIMARY KEY (id),
    CONSTRAINT frota_abast_val_check CHECK (litros > 0 AND valor_total >= 0 AND medidor_leitura >= 0),
    CONSTRAINT frota_abast_veiculo_fkey FOREIGN KEY (veiculo_id) REFERENCES public.frota_veiculos(id) ON DELETE CASCADE,
    CONSTRAINT frota_abast_mot_fkey FOREIGN KEY (motorista_id) REFERENCES public.frota_motoristas(id) ON DELETE SET NULL,
    CONSTRAINT frota_abast_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_frota_abast_veiculo ON public.frota_abastecimentos (veiculo_id, data_hora DESC);
ALTER TABLE public.frota_abastecimentos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frota_abastecimentos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.frota_abastecimentos;
DROP TABLE public.frota_motoristas;
DROP TABLE public.frota_veiculos;
-- +goose StatementEnd
