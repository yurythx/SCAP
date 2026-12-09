-- Tabelas nacionais versionadas por exercício (entrega 0.4): IBGE (UFs e
-- municípios), CBO, CNAE, PCASP, naturezas de receita/despesa e bancos
-- (Febraban). São dados de referência comuns a todos os clientes da
-- instalação e aceitam carga versionada sem migração de código.

-- +goose Up

-- +goose StatementBegin
CREATE TABLE public.tabelas_nacionais (
    tabela text NOT NULL,
    exercicio integer DEFAULT 0 NOT NULL,
    codigo text NOT NULL,
    descricao text NOT NULL,
    uf text DEFAULT ''::text NOT NULL,
    metadados jsonb DEFAULT '{}'::jsonb NOT NULL,
    ativo boolean DEFAULT true NOT NULL,
    versao text DEFAULT '2026.1'::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tabelas_nacionais_pkey PRIMARY KEY (tabela, exercicio, codigo),
    CONSTRAINT tabelas_nacionais_tabela_check CHECK (
        tabela = ANY (ARRAY[
            'uf'::text,
            'municipio_ibge'::text,
            'cbo'::text,
            'cnae'::text,
            'pcasp'::text,
            'natureza_receita'::text,
            'natureza_despesa'::text,
            'banco'::text
        ])
    ),
    CONSTRAINT tabelas_nacionais_exercicio_check CHECK (exercicio >= 0 AND exercicio <= 2100),
    CONSTRAINT tabelas_nacionais_codigo_check CHECK (char_length(codigo) BETWEEN 1 AND 40),
    CONSTRAINT tabelas_nacionais_descricao_check CHECK (char_length(descricao) BETWEEN 1 AND 300)
);

CREATE INDEX idx_tabelas_nacionais_busca
    ON public.tabelas_nacionais (tabela, exercicio, lower(descricao));

CREATE INDEX idx_tabelas_nacionais_uf
    ON public.tabelas_nacionais (tabela, uf) WHERE uf <> '';

-- Carga base das 27 UFs do IBGE.
INSERT INTO public.tabelas_nacionais (tabela, exercicio, codigo, descricao, uf, versao) VALUES
    ('uf', 0, 'AC', 'Acre', 'AC', '2026.1'),
    ('uf', 0, 'AL', 'Alagoas', 'AL', '2026.1'),
    ('uf', 0, 'AP', 'Amapá', 'AP', '2026.1'),
    ('uf', 0, 'AM', 'Amazonas', 'AM', '2026.1'),
    ('uf', 0, 'BA', 'Bahia', 'BA', '2026.1'),
    ('uf', 0, 'CE', 'Ceará', 'CE', '2026.1'),
    ('uf', 0, 'DF', 'Distrito Federal', 'DF', '2026.1'),
    ('uf', 0, 'ES', 'Espírito Santo', 'ES', '2026.1'),
    ('uf', 0, 'GO', 'Goiás', 'GO', '2026.1'),
    ('uf', 0, 'MA', 'Maranhão', 'MA', '2026.1'),
    ('uf', 0, 'MT', 'Mato Grosso', 'MT', '2026.1'),
    ('uf', 0, 'MS', 'Mato Grosso do Sul', 'MS', '2026.1'),
    ('uf', 0, 'MG', 'Minas Gerais', 'MG', '2026.1'),
    ('uf', 0, 'PA', 'Pará', 'PA', '2026.1'),
    ('uf', 0, 'PB', 'Paraíba', 'PB', '2026.1'),
    ('uf', 0, 'PR', 'Paraná', 'PR', '2026.1'),
    ('uf', 0, 'PE', 'Pernambuco', 'PE', '2026.1'),
    ('uf', 0, 'PI', 'Piauí', 'PI', '2026.1'),
    ('uf', 0, 'RJ', 'Rio de Janeiro', 'RJ', '2026.1'),
    ('uf', 0, 'RN', 'Rio Grande do Norte', 'RN', '2026.1'),
    ('uf', 0, 'RS', 'Rio Grande do Sul', 'RS', '2026.1'),
    ('uf', 0, 'RO', 'Rondônia', 'RO', '2026.1'),
    ('uf', 0, 'RR', 'Roraima', 'RR', '2026.1'),
    ('uf', 0, 'SC', 'Santa Catarina', 'SC', '2026.1'),
    ('uf', 0, 'SP', 'São Paulo', 'SP', '2026.1'),
    ('uf', 0, 'SE', 'Sergipe', 'SE', '2026.1'),
    ('uf', 0, 'TO', 'Tocantins', 'TO', '2026.1');

-- Carga base de bancos Febraban mais usados no setor público e empresarial.
INSERT INTO public.tabelas_nacionais (tabela, exercicio, codigo, descricao, versao) VALUES
    ('banco', 0, '001', 'Banco do Brasil S.A.', '2026.1'),
    ('banco', 0, '033', 'Banco Santander (Brasil) S.A.', '2026.1'),
    ('banco', 0, '104', 'Caixa Econômica Federal', '2026.1'),
    ('banco', 0, '237', 'Banco Bradesco S.A.', '2026.1'),
    ('banco', 0, '341', 'Itaú Unibanco S.A.', '2026.1'),
    ('banco', 0, '748', 'Banco Cooperativo Sicredi S.A.', '2026.1'),
    ('banco', 0, '756', 'Banco Cooperativo Sicoob S.A.', '2026.1');

-- Classes-raiz do PCASP (exercício 2026).
INSERT INTO public.tabelas_nacionais (tabela, exercicio, codigo, descricao, versao) VALUES
    ('pcasp', 2026, '1', 'Ativo', '2026.1'),
    ('pcasp', 2026, '2', 'Passivo e Patrimônio Líquido', '2026.1'),
    ('pcasp', 2026, '3', 'Variação Patrimonial Diminutiva', '2026.1'),
    ('pcasp', 2026, '4', 'Variação Patrimonial Aumentativa', '2026.1'),
    ('pcasp', 2026, '5', 'Controles da Aprovação do Planejamento e Orçamento', '2026.1'),
    ('pcasp', 2026, '6', 'Controles da Execução do Planejamento e Orçamento', '2026.1'),
    ('pcasp', 2026, '7', 'Controles Devedores', '2026.1'),
    ('pcasp', 2026, '8', 'Controles Credores', '2026.1');
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
DROP TABLE public.tabelas_nacionais;
-- +goose StatementEnd
