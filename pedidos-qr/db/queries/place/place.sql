-- Lugares públicos (contracts.md N1.2). stores no tiene RLS: aquí solo se
-- leen sus columnas públicas y siempre con status = 'published' y sin
-- deleted_at (lo eliminado por un administrador nunca es público, N2.1).
--
-- Un lugar es visible si está publicado, activo, en una ciudad publicada y
-- tiene al menos una foto. Las ciudades publicadas llegan del módulo city
-- (@city_ids): este módulo no lee la tabla cities.
--
-- place_photos, place_hours y place_special_days tienen RLS: se leen sin
-- WithTenant gracias a la política public_read_published.

-- name: ListPlaceTypes :many
SELECT slug, name, name_plural, path_segment, schema_type
FROM place_types
ORDER BY position, slug
LIMIT 100;

-- name: ListVisiblePlaces :many
-- Sin @place_type trae todos los tipos. Primero los que no son ejemplo.
SELECT s.id, s.slug, s.name, s.place_type::text AS place_type, s.description,
       s.page_color, s.address, s.lat, s.lng,
       s.is_example, s.timezone, s.city_id::uuid AS city_id, s.menu_enabled,
       s.limits,
       s.updated_at
FROM stores s
WHERE s.status = 'published' AND s.is_active AND s.deleted_at IS NULL
  AND s.city_id = ANY(@city_ids::uuid[])
  AND (sqlc.narg(place_type)::text IS NULL OR s.place_type = sqlc.narg(place_type)::text)
  AND EXISTS (SELECT 1 FROM place_photos p WHERE p.store_id = s.id)
ORDER BY s.is_example, s.published_at DESC NULLS LAST, s.name, s.id
LIMIT @max_rows OFFSET @skip_rows;

-- name: CountVisiblePlaces :one
SELECT count(*)::int
FROM stores s
WHERE s.status = 'published' AND s.is_active AND s.deleted_at IS NULL
  AND s.city_id = ANY(@city_ids::uuid[])
  AND (sqlc.narg(place_type)::text IS NULL OR s.place_type = sqlc.narg(place_type)::text)
  AND EXISTS (SELECT 1 FROM place_photos p WHERE p.store_id = s.id);

-- name: CountVisiblePlacesByType :many
SELECT s.place_type::text AS place_type, count(*)::int AS places
FROM stores s
WHERE s.status = 'published' AND s.is_active AND s.deleted_at IS NULL
  AND s.city_id = ANY(@city_ids::uuid[])
  AND EXISTS (SELECT 1 FROM place_photos p WHERE p.store_id = s.id)
GROUP BY s.place_type;

-- name: GetVisiblePlace :one
-- La página de un lugar: la ruta /<ciudad>/<slug> debe coincidir con su ciudad.
SELECT s.id, s.slug, s.name, s.place_type::text AS place_type, s.description,
       s.page_color, s.address, s.lat, s.lng,
       s.is_example, s.timezone, s.city_id::uuid AS city_id, s.menu_enabled,
       s.limits,
       s.updated_at
FROM stores s
WHERE s.slug = @slug AND s.city_id = @city_id
  AND s.status = 'published' AND s.is_active AND s.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM place_photos p WHERE p.store_id = s.id);

-- name: GetVisiblePlaceByID :one
SELECT s.id, s.slug, s.name, s.place_type::text AS place_type, s.description,
       s.page_color, s.address, s.lat, s.lng,
       s.is_example, s.timezone, s.city_id::uuid AS city_id, s.menu_enabled,
       s.limits,
       s.updated_at
FROM stores s
WHERE s.id = @id AND s.city_id = ANY(@city_ids::uuid[])
  AND s.status = 'published' AND s.is_active AND s.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM place_photos p WHERE p.store_id = s.id);

-- name: ListVisiblePlacesForSitemap :many
SELECT s.slug, s.place_type::text AS place_type, s.city_id::uuid AS city_id,
       s.updated_at
FROM stores s
WHERE s.status = 'published' AND s.is_active AND s.deleted_at IS NULL
  AND s.city_id = ANY(@city_ids::uuid[])
  AND EXISTS (SELECT 1 FROM place_photos p WHERE p.store_id = s.id)
ORDER BY s.city_id, s.slug
LIMIT @max_rows;

-- name: ListPlacePhotos :many
-- Como máximo @per_place fotos por lugar, en orden de position y created_at.
SELECT r.store_id, r.image_key, r.alt
FROM (
  SELECT p.store_id, p.image_key, p.alt,
         row_number() OVER (PARTITION BY p.store_id ORDER BY p.position, p.created_at, p.id) AS rn
  FROM place_photos p
  WHERE p.store_id = ANY(@store_ids::uuid[])
) r
WHERE r.rn <= @per_place::int
ORDER BY r.store_id, r.rn;

-- name: ListPlaceHours :many
-- Horario regular; closes < opens cruza la medianoche.
SELECT h.store_id, h.weekday, h.opens, h.closes
FROM place_hours h
WHERE h.store_id = ANY(@store_ids::uuid[])
ORDER BY h.store_id, h.weekday, h.opens
LIMIT 5000;

-- name: ListPlaceSpecialDays :many
-- De dos días antes a los próximos 62 días (margen para cualquier zona
-- horaria); el servicio filtra los 60 días del lugar.
SELECT d.store_id, to_char(d.day, 'YYYY-MM-DD') AS day, d.closed,
       d.opens, d.closes, d.note
FROM place_special_days d
WHERE d.store_id = ANY(@store_ids::uuid[])
  AND d.day BETWEEN current_date - 2 AND current_date + 62
ORDER BY d.store_id, d.day, d.opens
LIMIT 5000;
