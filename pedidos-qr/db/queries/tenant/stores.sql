-- stores no tiene RLS: estas consultas viven solo en el módulo tenant.

-- name: CreateStore :one
INSERT INTO stores (slug, name, business_type)
VALUES (@slug, @name, @business_type)
RETURNING id, slug, name, business_type, created_at;

-- name: GetStore :one
SELECT id, slug, name, business_type, created_at
FROM stores
WHERE id = @id;
