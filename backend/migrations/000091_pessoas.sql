-- Cadastro único de pessoas (ADR 098, entrega 0.3): a pessoa física ou
-- jurídica do órgão, com documento único por cliente, endereços e os
-- papéis que os módulos lhe dão (servidor, fornecedor, contribuinte...).
-- A conta de acesso (users) pode apontar para a pessoa.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.pessoas (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    tipo text NOT NULL,
    documento_tipo text NOT NULL,
    documento text NOT NULL,
    nome text NOT NULL,
    nome_social text DEFAULT ''::text NOT NULL,
    nome_fantasia text DEFAULT ''::text NOT NULL,
    nascimento date,
    email text DEFAULT ''::text NOT NULL,
    telefone text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT pessoas_pkey PRIMARY KEY (id),
    CONSTRAINT pessoas_documento_uq UNIQUE (cliente_id, documento_tipo, documento),
    CONSTRAINT pessoas_tipo_check CHECK (tipo = ANY (ARRAY['fisica'::text, 'juridica'::text])),
    CONSTRAINT pessoas_documento_tipo_check CHECK (
        (documento_tipo = 'cpf' AND documento ~ '^\d{11}$' AND tipo = 'fisica') OR
        (documento_tipo = 'cnpj' AND documento ~ '^\d{14}$' AND tipo = 'juridica') OR
        (documento_tipo = 'estrangeiro' AND documento ~ '^[A-Z0-9]{5,30}$' AND tipo = 'fisica')),
    CONSTRAINT pessoas_nome_check CHECK (char_length(nome) BETWEEN 2 AND 160),
    CONSTRAINT pessoas_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_pessoas_nome ON public.pessoas (cliente_id, lower(nome));
ALTER TABLE public.pessoas ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.pessoas USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.pessoas_enderecos (
    pessoa_id uuid NOT NULL,
    ordem integer NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    cep text NOT NULL,
    logradouro text NOT NULL,
    numero text DEFAULT ''::text NOT NULL,
    complemento text DEFAULT ''::text NOT NULL,
    bairro text DEFAULT ''::text NOT NULL,
    municipio_ibge text NOT NULL,
    uf text NOT NULL,
    principal boolean DEFAULT false NOT NULL,
    CONSTRAINT pessoas_enderecos_pkey PRIMARY KEY (pessoa_id, ordem),
    CONSTRAINT pessoas_enderecos_cep_check CHECK (cep ~ '^\d{8}$'),
    CONSTRAINT pessoas_enderecos_ibge_check CHECK (municipio_ibge ~ '^\d{7}$'),
    CONSTRAINT pessoas_enderecos_uf_check CHECK (uf ~ '^[A-Z]{2}$'),
    CONSTRAINT pessoas_enderecos_pessoa_fkey FOREIGN KEY (pessoa_id) REFERENCES public.pessoas(id) ON DELETE CASCADE,
    CONSTRAINT pessoas_enderecos_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE UNIQUE INDEX uq_pessoas_enderecos_principal ON public.pessoas_enderecos (pessoa_id) WHERE principal;
ALTER TABLE public.pessoas_enderecos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.pessoas_enderecos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.pessoas_papeis (
    pessoa_id uuid NOT NULL,
    papel text NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    origem text NOT NULL,
    base_legal text NOT NULL,
    desde timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT pessoas_papeis_pkey PRIMARY KEY (pessoa_id, papel),
    CONSTRAINT pessoas_papeis_papel_check CHECK (papel = ANY (ARRAY['servidor'::text, 'fornecedor'::text, 'contribuinte'::text, 'cidadao'::text, 'dependente'::text, 'representante'::text])),
    CONSTRAINT pessoas_papeis_pessoa_fkey FOREIGN KEY (pessoa_id) REFERENCES public.pessoas(id) ON DELETE CASCADE,
    CONSTRAINT pessoas_papeis_cliente_id_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_pessoas_papeis_papel ON public.pessoas_papeis (papel);
ALTER TABLE public.pessoas_papeis ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.pessoas_papeis USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

-- A conta de acesso pode ser de uma pessoa (ADR 098); a técnica não é.
ALTER TABLE public.users ADD COLUMN pessoa_id uuid REFERENCES public.pessoas(id) ON DELETE SET NULL;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
ALTER TABLE public.users DROP COLUMN pessoa_id;
DROP TABLE public.pessoas_papeis;
DROP TABLE public.pessoas_enderecos;
DROP TABLE public.pessoas;
-- +goose StatementEnd
