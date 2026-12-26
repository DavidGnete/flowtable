-- Panel del dueño (owner-backend).
-- stores no tiene RLS: toda consulta filtra por el id del local que sale de
-- auth.FromContext, nunca de la petición. service_points sí tiene RLS: esas
-- consultas corren dentro de WithTenant.

-- name: ListStoresForDev :many
-- Solo modo de desarrollo (la ruta no existe sin PANEL_DEV_MODE).
SELECT slug, name, business_type
FROM stores
WHERE is_active
ORDER BY created_at DESC, slug;

-- name: InsertStoreIfSlugFree :one
-- Devuelve ErrNoRows si el slug ya existe (sin abortar la transacción).
INSERT INTO stores (
  slug, name, business_type, default_tax_bps, has_preparation,
  accepts_tips, accepts_online, accepts_counter, is_open, theme
) VALUES (
  @slug, @name, @business_type, @default_tax_bps, @has_preparation,
  @accepts_tips, false, true, false, @theme
)
ON CONFLICT (slug) DO NOTHING
RETURNING id;

-- name: GetPanelStore :one
SELECT slug, name, business_type, is_open, accepts_tips, has_preparation,
       accepts_counter, default_tax_bps, theme, accepts_transfer, prepare_before_payment
FROM stores
WHERE id = @id;

-- name: UpdatePanelStore :one
UPDATE stores SET
  name            = coalesce(sqlc.narg(name), name),
  is_open         = coalesce(sqlc.narg(is_open), is_open),
  accepts_tips    = coalesce(sqlc.narg(accepts_tips), accepts_tips),
  has_preparation = coalesce(sqlc.narg(has_preparation), has_preparation),
  accepts_counter = coalesce(sqlc.narg(accepts_counter), accepts_counter),
  default_tax_bps = coalesce(sqlc.narg(default_tax_bps), default_tax_bps),
  accepts_transfer       = coalesce(sqlc.narg(accepts_transfer), accepts_transfer),
  prepare_before_payment = coalesce(sqlc.narg(prepare_before_payment), prepare_before_payment)
WHERE id = @id
RETURNING slug, name, business_type, is_open, accepts_tips, has_preparation,
          accepts_counter, default_tax_bps, theme, accepts_transfer, prepare_before_payment;

-- name: SetStoreTheme :execrows
UPDATE stores SET theme = @theme WHERE id = @id;

-- name: AdminListServicePoints :many
SELECT id, label, kind, fulfillment, qr_token, is_active
FROM service_points
ORDER BY kind, length(label), label;

-- name: AdminGetServicePoint :one
SELECT id, label, kind, fulfillment, qr_token, is_active
FROM service_points
WHERE id = @id;

-- name: AdminTakenLabels :many
SELECT label FROM service_points WHERE label = ANY(@labels::text[]);

-- name: AdminCreateServicePoint :one
INSERT INTO service_points (store_id, label, kind, fulfillment, qr_token)
VALUES (current_setting('app.store_id')::uuid, @label, @kind, @fulfillment, @qr_token)
RETURNING id, label, kind, fulfillment, qr_token, is_active;

-- name: AdminUpdateServicePoint :one
UPDATE service_points SET
  label     = coalesce(sqlc.narg(label), label),
  is_active = coalesce(sqlc.narg(is_active), is_active)
WHERE id = @id
RETURNING id, label, kind, fulfillment, qr_token, is_active;

-- name: AdminSetServicePointToken :one
UPDATE service_points SET qr_token = @qr_token
WHERE id = @id
RETURNING id, label, kind, fulfillment, qr_token, is_active;
