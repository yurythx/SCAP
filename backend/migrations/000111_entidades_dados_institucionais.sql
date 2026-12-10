-- Dados institucionais completos da entidade: identificação fiscal,
-- endereço da sede, contato e responsáveis. Os textos usam '' como
-- "não informado" (mesma convenção de unidades/departamentos).
--
-- O responsável legal e o contador são referências a public.pessoas, e
-- não colunas com CPF: GET /iam/entidades é lido por qualquer usuário
-- autenticado, e o documento de uma pessoa fica sob o controle de acesso
-- do cadastro de pessoas.

-- +goose Up

-- +goose StatementBegin
ALTER TABLE public.entidades
    ADD COLUMN razao_social text DEFAULT ''::text NOT NULL,
    ADD COLUMN nome_fantasia text DEFAULT ''::text NOT NULL,
    ADD COLUMN natureza_juridica text DEFAULT ''::text NOT NULL,
    ADD COLUMN inscricao_estadual text DEFAULT ''::text NOT NULL,
    ADD COLUMN inscricao_municipal text DEFAULT ''::text NOT NULL,
    ADD COLUMN cnae_principal text DEFAULT ''::text NOT NULL,
    ADD COLUMN regime_tributario text DEFAULT ''::text NOT NULL,
    ADD COLUMN data_inicio_atividade date,
    ADD COLUMN registro_junta text DEFAULT ''::text NOT NULL,
    ADD COLUMN cep text DEFAULT ''::text NOT NULL,
    ADD COLUMN logradouro text DEFAULT ''::text NOT NULL,
    ADD COLUMN numero text DEFAULT ''::text NOT NULL,
    ADD COLUMN complemento text DEFAULT ''::text NOT NULL,
    ADD COLUMN bairro text DEFAULT ''::text NOT NULL,
    ADD COLUMN municipio_ibge text DEFAULT ''::text NOT NULL,
    ADD COLUMN municipio_nome text DEFAULT ''::text NOT NULL,
    ADD COLUMN uf text DEFAULT ''::text NOT NULL,
    ADD COLUMN telefone text DEFAULT ''::text NOT NULL,
    ADD COLUMN email text DEFAULT ''::text NOT NULL,
    ADD COLUMN site text DEFAULT ''::text NOT NULL,
    ADD COLUMN responsavel_pessoa_id uuid,
    ADD COLUMN responsavel_cargo text DEFAULT ''::text NOT NULL,
    ADD COLUMN contador_pessoa_id uuid,
    ADD COLUMN contador_crc text DEFAULT ''::text NOT NULL;

ALTER TABLE public.entidades
    ADD CONSTRAINT entidades_documento_check CHECK (documento = ''::text OR documento ~ '^[0-9]{14}$'),
    ADD CONSTRAINT entidades_natureza_juridica_check CHECK (natureza_juridica ~ '^([0-9]{4})?$'),
    ADD CONSTRAINT entidades_cnae_check CHECK (cnae_principal ~ '^([0-9]{7})?$'),
    ADD CONSTRAINT entidades_regime_tributario_check CHECK (regime_tributario = ANY (ARRAY[''::text, '1'::text, '2'::text, '3'::text, '4'::text])),
    ADD CONSTRAINT entidades_cep_check CHECK (cep ~ '^([0-9]{8})?$'),
    ADD CONSTRAINT entidades_municipio_ibge_check CHECK (municipio_ibge ~ '^([0-9]{7})?$'),
    ADD CONSTRAINT entidades_uf_check CHECK (uf ~ '^([A-Z]{2})?$'),
    ADD CONSTRAINT entidades_responsavel_fkey FOREIGN KEY (responsavel_pessoa_id) REFERENCES public.pessoas(id) ON DELETE RESTRICT,
    ADD CONSTRAINT entidades_contador_fkey FOREIGN KEY (contador_pessoa_id) REFERENCES public.pessoas(id) ON DELETE RESTRICT;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
ALTER TABLE public.entidades
    DROP CONSTRAINT entidades_contador_fkey,
    DROP CONSTRAINT entidades_responsavel_fkey,
    DROP CONSTRAINT entidades_uf_check,
    DROP CONSTRAINT entidades_municipio_ibge_check,
    DROP CONSTRAINT entidades_cep_check,
    DROP CONSTRAINT entidades_regime_tributario_check,
    DROP CONSTRAINT entidades_cnae_check,
    DROP CONSTRAINT entidades_natureza_juridica_check,
    DROP CONSTRAINT entidades_documento_check;

ALTER TABLE public.entidades
    DROP COLUMN contador_crc,
    DROP COLUMN contador_pessoa_id,
    DROP COLUMN responsavel_cargo,
    DROP COLUMN responsavel_pessoa_id,
    DROP COLUMN site,
    DROP COLUMN email,
    DROP COLUMN telefone,
    DROP COLUMN uf,
    DROP COLUMN municipio_nome,
    DROP COLUMN municipio_ibge,
    DROP COLUMN bairro,
    DROP COLUMN complemento,
    DROP COLUMN numero,
    DROP COLUMN logradouro,
    DROP COLUMN cep,
    DROP COLUMN registro_junta,
    DROP COLUMN data_inicio_atividade,
    DROP COLUMN regime_tributario,
    DROP COLUMN cnae_principal,
    DROP COLUMN inscricao_municipal,
    DROP COLUMN inscricao_estadual,
    DROP COLUMN natureza_juridica,
    DROP COLUMN nome_fantasia,
    DROP COLUMN razao_social;
-- +goose StatementEnd
