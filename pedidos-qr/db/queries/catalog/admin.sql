-- Catálogo del panel del dueño (owner-backend). Todo corre dentro de
-- WithTenant: RLS limita cada consulta al local de auth.FromContext. Las filas
-- nuevas toman store_id de la sesión, nunca de un parámetro.

-- name: AdminListCategories :many
SELECT id, name, position, is_active
FROM categories
ORDER BY position, name, id;

-- name: AdminListProducts :many
-- Sin archivados. Incluye agotados y los de categorías inactivas.
SELECT id, category_id, name, description, price_cents, image_key, sku,
       tax_rate_bps, is_age_restricted, is_available, position
FROM products
WHERE NOT is_archived
ORDER BY position, name, id;

-- name: AdminListModifierGroups :many
SELECT g.id, g.product_id, g.name, g.min_select, g.max_select
FROM modifier_groups g
JOIN products p ON p.store_id = g.store_id AND p.id = g.product_id
WHERE NOT p.is_archived AND (sqlc.narg(product_id)::uuid IS NULL OR g.product_id = sqlc.narg(product_id))
ORDER BY g.position, g.name, g.id;

-- name: AdminListModifiers :many
SELECT m.id, m.group_id, m.name, m.price_cents, m.is_available
FROM modifiers m
JOIN modifier_groups g ON g.store_id = m.store_id AND g.id = m.group_id
WHERE sqlc.narg(product_id)::uuid IS NULL OR g.product_id = sqlc.narg(product_id)
ORDER BY m.position, m.name, m.id;

-- name: AdminGetCategory :one
SELECT id, name, position, is_active FROM categories WHERE id = @id;

-- name: AdminCreateCategory :one
INSERT INTO categories (store_id, name, position)
SELECT current_setting('app.store_id')::uuid, @name,
       coalesce((SELECT max(position) + 1 FROM categories), 0)
RETURNING id, name, position, is_active;

-- name: AdminUpdateCategory :one
UPDATE categories SET
  name      = coalesce(sqlc.narg(name), name),
  is_active = coalesce(sqlc.narg(is_active), is_active)
WHERE id = @id
RETURNING id, name, position, is_active;

-- name: AdminCountLiveProductsInCategory :one
SELECT count(*) FROM products WHERE category_id = @category_id AND NOT is_archived;

-- name: AdminDeleteUnorderedArchivedProducts :execrows
-- Borra los archivados de la categoría que ningún pedido referencia.
DELETE FROM products p
WHERE p.category_id = @category_id AND p.is_archived
  AND NOT EXISTS (SELECT 1 FROM order_items i WHERE i.store_id = p.store_id AND i.product_id = p.id);

-- name: AdminCountProductsInCategory :one
SELECT count(*) FROM products WHERE category_id = @category_id;

-- name: AdminDeleteCategory :execrows
DELETE FROM categories WHERE id = @id;

-- name: AdminSetCategoryPosition :exec
UPDATE categories SET position = @position WHERE id = @id;

-- name: AdminGetProduct :one
SELECT id, category_id, name, description, price_cents, image_key, sku,
       tax_rate_bps, is_age_restricted, is_available, position
FROM products
WHERE id = @id AND NOT is_archived;

-- name: AdminNextProductPosition :one
SELECT coalesce(max(position) + 1, 0)::integer
FROM products
WHERE category_id = @category_id AND NOT is_archived;

-- name: AdminInsertProduct :one
INSERT INTO products (
  store_id, category_id, name, description, price_cents, image_key, sku,
  tax_rate_bps, is_age_restricted, is_available, position
) VALUES (
  current_setting('app.store_id')::uuid, @category_id, @name, @description,
  @price_cents, sqlc.narg(image_key), sqlc.narg(sku), sqlc.narg(tax_rate_bps),
  @is_age_restricted, @is_available, @position
)
RETURNING id;

-- name: AdminUpdateProduct :execrows
UPDATE products SET
  category_id = @category_id, name = @name, description = @description,
  price_cents = @price_cents, image_key = sqlc.narg(image_key), sku = sqlc.narg(sku),
  tax_rate_bps = sqlc.narg(tax_rate_bps), is_age_restricted = @is_age_restricted,
  is_available = @is_available, position = @position
WHERE id = @id AND NOT is_archived;

-- name: AdminSetProductAvailable :execrows
UPDATE products SET is_available = @is_available WHERE id = @id AND NOT is_archived;

-- name: AdminArchiveProduct :execrows
-- El SKU se libera para poder reutilizarlo; los pedidos guardan su copia.
UPDATE products SET is_archived = true, sku = NULL WHERE id = @id AND NOT is_archived;

-- name: AdminListCategoryProductIDs :many
SELECT id FROM products
WHERE category_id = @category_id AND NOT is_archived
ORDER BY position, name, id;

-- name: AdminSetProductPosition :exec
UPDATE products SET position = @position WHERE id = @id;

-- name: AdminDeleteModifierGroups :exec
DELETE FROM modifier_groups WHERE product_id = @product_id;
