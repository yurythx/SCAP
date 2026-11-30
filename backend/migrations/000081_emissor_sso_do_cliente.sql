-- +goose Up
-- O emissor do SSO de cada cliente (ADR 093, item 13): um token do Keycloak
-- só vale no cliente cujo realm o emitiu. Vazio = o emissor configurado na
-- instalação (KEYCLOAK_ISSUER_URL ou a tela do Keycloak), como até aqui.
ALTER TABLE controle.clientes
    ADD COLUMN emissor_sso text UNIQUE CHECK (emissor_sso IS NULL OR emissor_sso ~ '^https?://[^\s]+$');

-- +goose Down
ALTER TABLE controle.clientes DROP COLUMN emissor_sso;
