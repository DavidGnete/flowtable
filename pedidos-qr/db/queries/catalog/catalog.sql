-- Todas estas consultas corren dentro de WithTenant.
-- El store_id de las filas nuevas sale de la sesión (app.store_id), nunca de un
-- parámetro: así el código no puede escribir en otro local ni por error.

-- name: CreateCategory :one
INSERT INTO categories (store_id, name, position)
VALUES (current_setting('app.store_id')::uuid, @name, @position)
RETURNING *;

-- name: GetCategory :one
SELECT * FROM categories WHERE id = @id;

-- name: ListCategories :many
SELECT * FROM categories ORDER BY position, name;

-- name: RenameCategory :execrows
UPDATE categories SET name = @name WHERE id = @id;

-- name: DeleteCategory :execrows
DELETE FROM categories WHERE id = @id;

-- name: CreateProduct :one
INSERT INTO products (store_id, category_id, name, price_cents)
VALUES (current_setting('app.store_id')::uuid, @category_id, @name, @price_cents)
RETURNING *;

-- name: GetProduct :one
SELECT * FROM products WHERE id = @id;

-- name: ListProducts :many
SELECT * FROM products ORDER BY position, name;

-- name: SetProductPrice :execrows
UPDATE products SET price_cents = @price_cents WHERE id = @id;

-- name: DeleteProduct :execrows
DELETE FROM products WHERE id = @id;
