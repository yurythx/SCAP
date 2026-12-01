-- Calendário único de feriados (ADR 095, entrega 0.2). O protocolo e o
-- atendimento tinham cada um o seu cadastro; agora os dois leem e gravam
-- em public.feriados. Os nacionais são calculados no código e não entram
-- aqui (as linhas "nacional" que já existem continuam valendo).
--
-- unidade_id nulo é feriado de todo o órgão (o municipal do protocolo);
-- com unidade, vale para ela e para as unidades abaixo (o do atendimento).
--
-- A tabela do atendimento é renomeada: os ids não mudam, e o desfazer da
-- carga do GLPI continua achando os feriados que importou.

-- +goose Up

-- +goose StatementBegin
ALTER TABLE public.atendimento_feriados RENAME TO feriados;
ALTER TABLE public.feriados RENAME CONSTRAINT atendimento_feriados_pkey TO feriados_pkey;
ALTER TABLE public.feriados RENAME CONSTRAINT atendimento_feriados_dia_uq TO feriados_dia_uq;
ALTER TABLE public.feriados RENAME CONSTRAINT atendimento_feriados_nome_chk TO feriados_nome_chk;
ALTER TABLE public.feriados RENAME CONSTRAINT atendimento_feriados_tipo_chk TO feriados_tipo_chk;
ALTER TABLE public.feriados RENAME CONSTRAINT atendimento_feriados_cliente_id_fkey TO feriados_cliente_id_fkey;
ALTER TABLE public.feriados RENAME CONSTRAINT atendimento_feriados_unidade_id_fkey TO feriados_unidade_id_fkey;
ALTER INDEX public.idx_atendimento_feriados_data RENAME TO idx_feriados_data;
ALTER TABLE public.feriados ALTER COLUMN id SET DEFAULT controle.uuid_v7();

-- Os municipais do protocolo viram feriados de todo o órgão. Na mesma
-- data, o que já estava no atendimento fica.
INSERT INTO public.feriados (cliente_id, unidade_id, data, nome, tipo)
SELECT cliente_id, NULL, data, left(btrim(nome), 160), 'municipal'
FROM public.protocolos_feriados
ON CONFLICT ON CONSTRAINT feriados_dia_uq DO NOTHING;

DROP TABLE public.protocolos_feriados;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
CREATE TABLE public.protocolos_feriados (
    data date NOT NULL,
    nome text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    CONSTRAINT protocolos_feriados_pkey PRIMARY KEY (cliente_id, data),
    CONSTRAINT protocolos_feriados_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.protocolos_feriados ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.protocolos_feriados USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

-- O protocolo volta a ver os feriados de todo o órgão.
INSERT INTO public.protocolos_feriados (cliente_id, data, nome)
SELECT cliente_id, data, nome FROM public.feriados WHERE unidade_id IS NULL;

ALTER TABLE public.feriados ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER INDEX public.idx_feriados_data RENAME TO idx_atendimento_feriados_data;
ALTER TABLE public.feriados RENAME CONSTRAINT feriados_unidade_id_fkey TO atendimento_feriados_unidade_id_fkey;
ALTER TABLE public.feriados RENAME CONSTRAINT feriados_cliente_id_fkey TO atendimento_feriados_cliente_id_fkey;
ALTER TABLE public.feriados RENAME CONSTRAINT feriados_tipo_chk TO atendimento_feriados_tipo_chk;
ALTER TABLE public.feriados RENAME CONSTRAINT feriados_nome_chk TO atendimento_feriados_nome_chk;
ALTER TABLE public.feriados RENAME CONSTRAINT feriados_dia_uq TO atendimento_feriados_dia_uq;
ALTER TABLE public.feriados RENAME CONSTRAINT feriados_pkey TO atendimento_feriados_pkey;
ALTER TABLE public.feriados RENAME TO atendimento_feriados;
-- +goose StatementEnd
