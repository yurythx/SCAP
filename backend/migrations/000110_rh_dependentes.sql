-- +goose Up

-- +goose StatementBegin
-- Dependentes do servidor (Lei 9.250/1995, art. 35), no cadastro único de
-- pessoas: a folha deduz do IRRF um valor fixo por dependente válido na
-- competência. Ficam ligados à pessoa do servidor, não ao vínculo: quem tem
-- dois vínculos no mesmo órgão deduz os dependentes uma vez só.
CREATE TABLE public.rh_dependentes (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    servidor_pessoa_id uuid NOT NULL,
    dependente_pessoa_id uuid NOT NULL,
    parentesco text NOT NULL,
    deduz_irrf boolean DEFAULT true NOT NULL,
    universitario boolean DEFAULT false NOT NULL,
    incapaz boolean DEFAULT false NOT NULL,
    inicio date NOT NULL,
    fim date,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT rh_dependentes_pkey PRIMARY KEY (id),
    CONSTRAINT rh_dependentes_parentesco_check CHECK (parentesco = ANY (ARRAY['conjuge'::text, 'companheiro'::text, 'filho'::text, 'enteado'::text, 'pais'::text, 'avos'::text, 'menor_guarda'::text, 'irmao_neto'::text, 'incapaz_tutela'::text])),
    CONSTRAINT rh_dependentes_datas_check CHECK (fim IS NULL OR fim >= inicio),
    CONSTRAINT rh_dependentes_distintos_check CHECK (servidor_pessoa_id <> dependente_pessoa_id),
    CONSTRAINT rh_dependentes_unico UNIQUE (cliente_id, servidor_pessoa_id, dependente_pessoa_id),
    CONSTRAINT rh_dependentes_servidor_fkey FOREIGN KEY (servidor_pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT rh_dependentes_dependente_fkey FOREIGN KEY (dependente_pessoa_id) REFERENCES public.pessoas(id),
    CONSTRAINT rh_dependentes_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_rh_dependentes_servidor ON public.rh_dependentes (cliente_id, servidor_pessoa_id);
ALTER TABLE public.rh_dependentes ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.rh_dependentes USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.rh_dependentes;
-- +goose StatementEnd
