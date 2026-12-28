-- Lugares de la persona (contracts.md N2.3). stores no tiene RLS: cada
-- consulta comprueba que la persona es dueña (memberships con rol owner) y
-- que el lugar no está eliminado. Fotos, horario y días especiales tienen
-- RLS por local: se leen y escriben dentro de db.WithTenant.
--
-- Solo cuentan los lugares de la plataforma (con ciudad y tipo); los locales
-- del menú digital sin ciudad siguen en "Mis locales".
--
-- place no puede usar el módulo city (city importa place): lee de cities
-- solo la ruta y el nombre de una ciudad publicada.

-- name: GetPublishedCityBySlug :one
SELECT c.id, c.slug::text AS slug, c.name
FROM cities c
WHERE c.slug = @slug::text AND c.is_published;

-- name: GetPlaceType :one
SELECT slug, name, name_plural, path_segment, schema_type
FROM place_types
WHERE slug = @slug;

-- name: PageSlugTaken :one
-- Una ruta está ocupada si es una subruta de ciudad, o la usa un lugar o un
-- evento visible para este rol (el índice único y el trigger cubren el resto).
SELECT (is_reserved_city_subpath(@slug::text)
     OR EXISTS (SELECT 1 FROM stores s WHERE s.slug = @slug::text)
     OR EXISTS (SELECT 1 FROM events e WHERE e.slug = @slug::text))::boolean AS taken;

-- name: InsertPlace :one
INSERT INTO stores (slug, name, city_id, place_type, page_color, status,
                    menu_enabled, is_active, created_by)
VALUES (@slug, @name, @city_id, @place_type, @page_color, 'draft',
        false, true, @created_by)
RETURNING id;

-- name: InsertOwnerMembership :exec
INSERT INTO memberships (store_id, user_id, role)
VALUES (@store_id, @user_id, 'owner');

-- name: GetOwnedPlaceID :one
SELECT s.id
FROM stores s
WHERE s.slug = @slug::text AND s.deleted_at IS NULL
  AND s.city_id IS NOT NULL AND s.place_type IS NOT NULL
  AND EXISTS (SELECT 1 FROM memberships m
              WHERE m.store_id = s.id AND m.user_id = @user_id AND m.role = 'owner');

-- name: ListOwnedPlaces :many
SELECT s.id, s.slug::text AS slug, s.name, s.page_color, s.status::text AS status, s.updated_at,
       t.slug AS type_slug, t.name AS type_name, t.name_plural, t.path_segment, t.schema_type,
       c.slug::text AS city_slug, c.name AS city_name
FROM stores s
JOIN memberships m ON m.store_id = s.id AND m.user_id = @user_id AND m.role = 'owner'
JOIN cities c ON c.id = s.city_id
JOIN place_types t ON t.slug = s.place_type
WHERE s.deleted_at IS NULL
ORDER BY s.updated_at DESC, s.id
LIMIT @max_rows;

-- name: LockOwnedPlace :one
-- Bloquea la fila del lugar hasta el fin de la transacción y pone updated_at
-- al día (trigger): cambiar fotos u horario también cambia la página.
UPDATE stores s SET updated_at = now()
WHERE s.id = @id AND s.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM memberships m
              WHERE m.store_id = s.id AND m.user_id = @user_id AND m.role = 'owner')
RETURNING s.status::text AS status, s.limits, s.timezone;

-- name: GetEditablePlace :one
SELECT s.id, s.slug::text AS slug, s.name, s.page_color, s.description, s.address,
       s.lat, s.lng, s.status::text AS status, s.moderation_note, s.limits,
       s.menu_enabled, s.timezone, s.created_at, s.updated_at,
       t.slug AS type_slug, t.name AS type_name, t.name_plural, t.path_segment, t.schema_type,
       c.slug::text AS city_slug, c.name AS city_name
FROM stores s
JOIN cities c ON c.id = s.city_id
JOIN place_types t ON t.slug = s.place_type
WHERE s.id = @id AND s.deleted_at IS NULL;

-- name: UpdatePlace :exec
UPDATE stores SET
  name        = coalesce(sqlc.narg(name)::text, name),
  place_type  = coalesce(sqlc.narg(place_type)::text, place_type),
  page_color  = coalesce(sqlc.narg(page_color)::text, page_color),
  description = coalesce(sqlc.narg(description)::text, description),
  address     = coalesce(sqlc.narg(address)::text, address)
WHERE id = @id;

-- name: PublishPlace :exec
UPDATE stores SET status = 'published', published_at = coalesce(published_at, now())
WHERE id = @id;

-- name: UnpublishPlace :exec
UPDATE stores SET status = 'draft'
WHERE id = @id;

-- ---------- Fotos (WithTenant) ----------

-- name: ListEditablePhotos :many
SELECT id, image_key, alt, position
FROM place_photos
WHERE store_id = @store_id
ORDER BY position, created_at, id
LIMIT 50;

-- name: FirstPlacePhoto :one
SELECT image_key, alt
FROM place_photos
WHERE store_id = @store_id
ORDER BY position, created_at, id
LIMIT 1;

-- name: CountPlacePhotos :one
SELECT count(*)::int FROM place_photos WHERE store_id = @store_id;

-- name: InsertPlacePhoto :one
INSERT INTO place_photos (store_id, image_key, alt, position)
VALUES (@store_id, @image_key, @alt,
        (SELECT coalesce(max(p.position), 0) + 1 FROM place_photos p WHERE p.store_id = @store_id))
RETURNING id;

-- name: UpdatePlacePhotoAlt :execrows
UPDATE place_photos SET alt = @alt
WHERE id = @id AND store_id = @store_id;

-- name: SetPlacePhotoPosition :execrows
UPDATE place_photos SET position = @position
WHERE id = @id AND store_id = @store_id;

-- name: DeletePlacePhoto :one
-- Devuelve la llave para borrar el archivo después de confirmar.
DELETE FROM place_photos
WHERE id = @id AND store_id = @store_id
RETURNING image_key;

-- ---------- Horario y días especiales (WithTenant) ----------

-- name: DeletePlaceHours :exec
DELETE FROM place_hours WHERE store_id = @store_id;

-- name: InsertPlaceHour :exec
INSERT INTO place_hours (store_id, weekday, opens, closes)
VALUES (@store_id, @weekday, (@opens::text)::time, (@closes::text)::time);

-- name: DeletePlaceSpecialDays :exec
DELETE FROM place_special_days WHERE store_id = @store_id;

-- name: InsertPlaceSpecialDay :exec
INSERT INTO place_special_days (store_id, day, closed, opens, closes, note)
VALUES (@store_id, (@day::text)::date, @closed,
        (sqlc.narg(opens)::text)::time, (sqlc.narg(closes)::text)::time, @note);

-- name: ListEditableSpecialDays :many
-- De from_day (hoy en la zona del lugar) en adelante.
SELECT id, to_char(day, 'YYYY-MM-DD') AS day, closed, opens, closes, note
FROM place_special_days
WHERE store_id = @store_id AND day >= (@from_day::text)::date
ORDER BY day, opens NULLS FIRST, id
LIMIT 200;

-- name: LockPersonPlaceCreation :exec
-- Serializa las creaciones de lugares de una persona hasta el fin de la
-- transacción, para que el tope (limits.PersonPlaces) no se pase por dos
-- peticiones al mismo tiempo.
SELECT pg_advisory_xact_lock(hashtextextended('places:' || @user_id::uuid::text, 0));

-- name: CountOwnedPlaces :one
-- Lugares de la persona que no fueron eliminados (cuentan para el tope).
SELECT count(*)::int
FROM stores s
JOIN memberships m ON m.store_id = s.id AND m.user_id = @user_id AND m.role = 'owner'
WHERE s.deleted_at IS NULL;
