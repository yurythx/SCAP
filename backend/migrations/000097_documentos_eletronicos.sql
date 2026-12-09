-- Documento eletrônico como serviço (entrega 0.6): modelos parametrizados
-- por órgão, emissão numerada com hash SHA-256, registro de assinatura
-- eletrônica / ICP-Brasil (A1/A3) e verificação pública de autenticidade.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.documento_modelos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    codigo text NOT NULL,
    nome text NOT NULL,
    tipo text NOT NULL,
    serie_numeracao text DEFAULT ''::text NOT NULL,
    template_corpo text NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT documento_modelos_pkey PRIMARY KEY (id),
    CONSTRAINT documento_modelos_codigo_uq UNIQUE (cliente_id, codigo),
    CONSTRAINT documento_modelos_tipo_check CHECK (tipo = ANY (ARRAY['oficio'::text, 'memorando'::text, 'portaria'::text, 'despacho'::text, 'termo'::text, 'declaracao'::text, 'outro'::text])),
    CONSTRAINT documento_modelos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
ALTER TABLE public.documento_modelos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.documento_modelos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));

CREATE TABLE public.documentos_emitidos (
    id uuid DEFAULT controle.uuid_v7() NOT NULL,
    cliente_id uuid DEFAULT COALESCE(controle.cliente_atual(), controle.cliente_unico()) NOT NULL,
    modelo_id uuid,
    tipo text NOT NULL,
    numero text DEFAULT ''::text NOT NULL,
    exercicio integer NOT NULL,
    entidade_id uuid,
    unidade_id uuid,
    titulo text NOT NULL,
    corpo_renderizado text NOT NULL,
    hash_sha256 text NOT NULL,
    codigo_verificacao text NOT NULL,
    status text DEFAULT 'emitido'::text NOT NULL,
    assinatura_tipo text DEFAULT ''::text NOT NULL,
    assinatura_titular text DEFAULT ''::text NOT NULL,
    assinatura_certificado text DEFAULT ''::text NOT NULL,
    assinado_em timestamp with time zone,
    emitido_por uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT documentos_emitidos_pkey PRIMARY KEY (id),
    CONSTRAINT documentos_emitidos_codigo_uq UNIQUE (codigo_verificacao),
    CONSTRAINT documentos_emitidos_status_check CHECK (status = ANY (ARRAY['emitido'::text, 'assinado'::text, 'revogado'::text])),
    CONSTRAINT documentos_emitidos_assinatura_tipo_check CHECK (assinatura_tipo = ANY (ARRAY[''::text, 'eletronica'::text, 'icp_brasil_a1'::text, 'icp_brasil_a3'::text])),
    CONSTRAINT documentos_emitidos_modelo_fkey FOREIGN KEY (modelo_id) REFERENCES public.documento_modelos(id) ON DELETE SET NULL,
    CONSTRAINT documentos_emitidos_user_fkey FOREIGN KEY (emitido_por) REFERENCES public.users(id) ON DELETE SET NULL,
    CONSTRAINT documentos_emitidos_cliente_fkey FOREIGN KEY (cliente_id) REFERENCES controle.clientes(id)
);
CREATE INDEX idx_documentos_emitidos_verif ON public.documentos_emitidos (codigo_verificacao);
ALTER TABLE public.documentos_emitidos ENABLE ROW LEVEL SECURITY;
CREATE POLICY por_cliente ON public.documentos_emitidos USING (controle.ve_cliente(cliente_id)) WITH CHECK (controle.ve_cliente(cliente_id));
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.documentos_emitidos;
DROP TABLE public.documento_modelos;
-- +goose StatementEnd
