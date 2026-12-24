-- Resolución de identidades públicas y del panel (coordinador).
-- stores no tiene RLS: estas consultas viven solo en el módulo tenant.

-- name: ResolveTracking :one
-- Del token de seguimiento a (local, pedido). Cruza locales: solo devuelve IDs.
SELECT r.store_id::uuid AS store_id, r.order_id::uuid AS order_id
FROM resolve_tracking(@token::text) AS r;

-- name: GetActiveStoreIDBySlug :one
-- Modo de desarrollo del panel: el local sale del encabezado X-Store-Slug.
SELECT id FROM stores WHERE slug = @slug AND is_active;
