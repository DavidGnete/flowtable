-- +goose Up
-- Copia de "+18" del producto en cada ítem (regla 7: el pedido no cambia si
-- se edita la carta). La caja muestra "Verificar edad" con esta columna.
ALTER TABLE order_items ADD COLUMN is_age_restricted boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE order_items DROP COLUMN is_age_restricted;
