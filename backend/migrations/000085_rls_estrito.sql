-- Modo estrito do RLS (ADR 093): a conexão sem cliente e fora do modo
-- sistema não enxerga nenhuma linha de negócio. Antes, enxergava tudo,
-- na transição em que as rotinas ainda não tinham cliente; a medição de
-- produção (scap_db_conexao_sem_cliente_total) zerou antes desta troca.
--
-- Voltar atrás é só recriar a função com o corpo anterior: as políticas
-- chamam controle.ve_cliente e não mudam.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION controle.ve_cliente(c uuid) RETURNS boolean
    LANGUAGE sql STABLE AS $$
    SELECT controle.modo_sistema() OR c = controle.cliente_atual()
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION controle.ve_cliente(c uuid) RETURNS boolean
    LANGUAGE sql STABLE AS $$
    SELECT controle.modo_sistema() OR controle.cliente_atual() IS NULL OR c = controle.cliente_atual()
$$;
-- +goose StatementEnd
