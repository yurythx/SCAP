-- +goose Up
-- O evento sabe de que cliente é (ADR 093, item 7): o worker que o
-- consome trabalha no contexto desse cliente, e a exportação de um
-- cliente leva os eventos dele. Vazio = evento da plataforma.
ALTER TABLE outbox_events ADD COLUMN cliente_id uuid;
CREATE INDEX outbox_events_cliente_idx ON outbox_events (cliente_id) WHERE cliente_id IS NOT NULL;

-- +goose Down
ALTER TABLE outbox_events DROP COLUMN cliente_id;
