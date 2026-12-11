-- Diário de bordo de veículos e máquinas pesadas no módulo Frota:
-- saída/chegada, medidor inicial/final (km ou hora), motorista, trajeto e ocorrências,
-- com atualização do medidor atual e RLS estrito por cliente_id.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.frota_diarios (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    veiculo_id uuid NOT NULL,
    motorista_id uuid,
    saida_em timestamp with time zone NOT NULL,
    chegada_em timestamp with time zone,
    medidor_inicial numeric(15,2) NOT NULL,
    medidor_final numeric(15,2),
    origem text DEFAULT ''::text NOT NULL,
    destino text DEFAULT ''::text NOT NULL,
    observacao text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT frota_diarios_pkey PRIMARY KEY (id),
    CONSTRAINT frota_diarios_med_check CHECK (medidor_inicial >= 0 AND (medidor_final IS NULL OR medidor_final >= medidor_inicial)),
    CONSTRAINT frota_diarios_datas_check CHECK (chegada_em IS NULL OR chegada_em >= saida_em),
    CONSTRAINT frota_diarios_veiculo_fkey FOREIGN KEY (veiculo_id) REFERENCES public.frota_veiculos(id) ON DELETE CASCADE,
    CONSTRAINT frota_diarios_mot_fkey FOREIGN KEY (motorista_id) REFERENCES public.frota_motoristas(id) ON DELETE SET NULL,
    CONSTRAINT frota_diarios_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_frota_diarios_veiculo ON public.frota_diarios (veiculo_id, saida_em DESC);
ALTER TABLE public.frota_diarios ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.frota_diarios USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.frota_diarios;
-- +goose StatementEnd
