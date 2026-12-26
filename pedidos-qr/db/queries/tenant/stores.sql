-- stores no tiene RLS: estas consultas viven solo en el módulo tenant y
-- filtran siempre por un local ya resuelto desde una fuente confiable.

-- name: CreateStore :one
INSERT INTO stores (slug, name, business_type)
VALUES (@slug, @name, @business_type)
RETURNING id, slug, name, business_type, created_at;

-- name: InsertStore :one
-- Alta completa de un local (seed y, en la fase 4, el registro).
INSERT INTO stores (
  slug, name, business_type, default_tax_bps, has_preparation,
  accepts_tips, accepts_online, accepts_counter, is_open, theme
) VALUES (
  @slug, @name, @business_type, @default_tax_bps, @has_preparation,
  @accepts_tips, @accepts_online, @accepts_counter, @is_open, @theme
)
RETURNING id;

-- name: GetStore :one
SELECT id, slug, name, business_type, created_at
FROM stores
WHERE id = @id;

-- name: GetStoreIDBySlug :one
SELECT id FROM stores WHERE slug = @slug;

-- name: GetPublicStore :one
-- Datos del local que ve el cliente. El id sale de resolve_qr, nunca de la petición.
SELECT id, name, business_type, currency, is_open, accepts_tips,
       accepts_online, accepts_counter, accepts_transfer, prepare_before_payment,
       has_preparation, theme
FROM stores
WHERE id = @id AND is_active;

-- name: SetStoreOpenBySlug :execrows
UPDATE stores SET is_open = @is_open WHERE slug = @slug;

-- name: ResolveQR :one
-- Única consulta pública que cruza locales: de un token a (local, punto).
SELECT r.store_id::uuid AS store_id, r.service_point_id::uuid AS service_point_id
FROM resolve_qr(@token::text) AS r;
