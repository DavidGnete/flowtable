-- +goose Up
-- B1 (docs/SEGURIDAD-HALLAZGOS.md): los registros de auditoría solo crecen y
-- la API no borra locales. Un error o una inyección futura no puede borrar
-- ni editar la historia de pedidos y pagos.
REVOKE UPDATE, DELETE ON order_events, payment_events FROM app_api;
REVOKE DELETE ON stores FROM app_api;

-- +goose Down
GRANT UPDATE, DELETE ON order_events, payment_events TO app_api;
GRANT DELETE ON stores TO app_api;
