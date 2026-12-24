-- Catálogo público. Corre dentro de WithTenant: RLS limita todo al local.
-- Cuatro consultas por catálogo, sin importar cuántos productos tenga.

-- name: ListActiveCategories :many
SELECT id, name
FROM categories
WHERE is_active
ORDER BY position, name;

-- name: ListSellableProducts :many
-- Excluye archivados y los de categorías inactivas. Los agotados sí salen:
-- la interfaz los muestra como "Agotado".
SELECT p.id, p.category_id, p.name, p.description, p.price_cents, p.image_key,
       p.is_age_restricted, p.is_available
FROM products p
JOIN categories c ON c.store_id = p.store_id AND c.id = p.category_id
WHERE NOT p.is_archived AND c.is_active
ORDER BY p.position, p.name;

-- name: ListModifierGroups :many
SELECT id, product_id, name, min_select, max_select
FROM modifier_groups
ORDER BY position, name;

-- name: ListModifiers :many
SELECT id, group_id, name, price_cents, is_available
FROM modifiers
ORDER BY position, name;

-- name: InsertProduct :one
-- Alta completa de un producto (seed y, en la fase 4, el panel).
INSERT INTO products (
  store_id, category_id, name, description, price_cents, image_key, sku,
  tax_rate_bps, is_age_restricted, is_available, position
) VALUES (
  current_setting('app.store_id')::uuid, @category_id, @name, @description,
  @price_cents, sqlc.narg(image_key), sqlc.narg(sku), sqlc.narg(tax_rate_bps),
  @is_age_restricted, @is_available, @position
)
RETURNING id;

-- name: InsertModifierGroup :one
INSERT INTO modifier_groups (store_id, product_id, name, min_select, max_select, position)
VALUES (current_setting('app.store_id')::uuid, @product_id, @name, @min_select, @max_select, @position)
RETURNING id;

-- name: InsertModifier :one
INSERT INTO modifiers (store_id, group_id, name, price_cents, is_available, position)
VALUES (current_setting('app.store_id')::uuid, @group_id, @name, @price_cents, @is_available, @position)
RETURNING id;

-- name: SetCategoryActive :execrows
UPDATE categories SET is_active = @is_active WHERE id = @id;

-- name: SetProductArchived :execrows
UPDATE products SET is_archived = @is_archived WHERE id = @id;
