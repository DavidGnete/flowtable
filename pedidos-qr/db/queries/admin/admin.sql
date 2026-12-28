-- Administración de la plataforma (contracts.md N2.5).
--
-- Lugares: stores no tiene RLS. admin solo lee y cambia las columnas de la
-- plataforma (status, moderation_note, deleted_at, menu_enabled) y solo de
-- los lugares de la plataforma (con ciudad). place_photos tiene RLS: la foto
-- se lee después de db.SetTenant del lugar.
--
-- Eventos: events y event_photos se leen y cambian dentro de
-- db.WithPerson(..., isAdmin=true) (política admin_all).
--
-- users y memberships (sin RLS) se leen solo para el nombre del dueño, y
-- place_types.supports_menu para saber si el tipo admite menú digital.

-- name: ListPlaces :many
SELECT s.id, s.slug::text AS slug, s.name, c.slug::text AS city_slug, c.name AS city_name,
       s.status, (s.deleted_at IS NOT NULL)::boolean AS deleted, s.moderation_note,
       s.menu_enabled, coalesce(t.supports_menu, false)::boolean AS supports_menu,
       s.updated_at, s.published_at,
       coalesce((SELECT u.name FROM users u WHERE u.id = s.created_by),
                (SELECT u.name FROM memberships m JOIN users u ON u.id = m.user_id
                  WHERE m.store_id = s.id AND m.role = 'owner'
                  ORDER BY u.created_at, u.id LIMIT 1),
                '')::text AS owner_name
FROM stores s
JOIN cities c ON c.id = s.city_id
LEFT JOIN place_types t ON t.slug = s.place_type
WHERE (sqlc.narg('status')::place_status IS NULL OR s.status = sqlc.narg('status')::place_status)
  AND (s.deleted_at IS NOT NULL) = @deleted::boolean
  AND (@pattern::text = '' OR s.name ILIKE @pattern::text OR s.slug::text ILIKE @pattern::text)
ORDER BY s.updated_at DESC, s.id
LIMIT @row_limit OFFSET @row_offset;

-- name: CountPlaces :one
SELECT count(*)::int AS total
FROM stores s
JOIN cities c ON c.id = s.city_id
WHERE (sqlc.narg('status')::place_status IS NULL OR s.status = sqlc.narg('status')::place_status)
  AND (s.deleted_at IS NOT NULL) = @deleted::boolean
  AND (@pattern::text = '' OR s.name ILIKE @pattern::text OR s.slug::text ILIKE @pattern::text);

-- name: GetPlace :one
SELECT s.id, s.slug::text AS slug, s.name, c.slug::text AS city_slug, c.name AS city_name,
       s.status, (s.deleted_at IS NOT NULL)::boolean AS deleted, s.moderation_note,
       s.menu_enabled, coalesce(t.supports_menu, false)::boolean AS supports_menu,
       s.updated_at, s.published_at,
       coalesce((SELECT u.name FROM users u WHERE u.id = s.created_by),
                (SELECT u.name FROM memberships m JOIN users u ON u.id = m.user_id
                  WHERE m.store_id = s.id AND m.role = 'owner'
                  ORDER BY u.created_at, u.id LIMIT 1),
                '')::text AS owner_name
FROM stores s
JOIN cities c ON c.id = s.city_id
LEFT JOIN place_types t ON t.slug = s.place_type
WHERE s.id = @id;

-- LockPlace bloquea el lugar para cambiarlo en la misma transacción.
-- name: LockPlace :one
SELECT s.status, (s.deleted_at IS NOT NULL)::boolean AS deleted,
       coalesce((SELECT t.supports_menu FROM place_types t WHERE t.slug = s.place_type), false)::boolean AS supports_menu
FROM stores s
WHERE s.id = @id AND s.city_id IS NOT NULL
FOR UPDATE OF s;

-- name: SetPlaceModeration :exec
UPDATE stores SET status = @status, moderation_note = @note WHERE id = @id;

-- DeletePlace también apaga el menú digital: sus QR dejan de atender
-- (decisión del usuario; resolve_qr excluye deleted_at desde 00008).
-- name: DeletePlace :exec
UPDATE stores SET deleted_at = now(), menu_enabled = false WHERE id = @id AND deleted_at IS NULL;

-- name: SetPlaceMenu :exec
UPDATE stores SET menu_enabled = @enabled WHERE id = @id;

-- FirstPlacePhoto lee la primera foto; antes, db.SetTenant(store_id).
-- name: FirstPlacePhoto :one
SELECT image_key, alt FROM place_photos
WHERE store_id = @store_id
ORDER BY position, created_at, id
LIMIT 1;

-- name: ListEvents :many
SELECT e.id, e.slug::text AS slug, e.title, c.slug::text AS city_slug, c.name AS city_name,
       e.status, (e.deleted_at IS NOT NULL)::boolean AS deleted, e.moderation_note,
       e.updated_at, e.published_at,
       coalesce((SELECT u.name FROM users u WHERE u.id = e.owner_user_id), '')::text AS owner_name,
       coalesce((SELECT p.image_key FROM event_photos p WHERE p.event_id = e.id
                  ORDER BY p.position, p.created_at, p.id LIMIT 1), '')::text AS photo_key,
       coalesce((SELECT p.alt FROM event_photos p WHERE p.event_id = e.id
                  ORDER BY p.position, p.created_at, p.id LIMIT 1), '')::text AS photo_alt
FROM events e
JOIN cities c ON c.id = e.city_id
WHERE (sqlc.narg('status')::place_status IS NULL OR e.status = sqlc.narg('status')::place_status)
  AND (e.deleted_at IS NOT NULL) = @deleted::boolean
  AND (@pattern::text = '' OR e.title ILIKE @pattern::text OR e.slug::text ILIKE @pattern::text)
ORDER BY e.updated_at DESC, e.id
LIMIT @row_limit OFFSET @row_offset;

-- name: CountEvents :one
SELECT count(*)::int AS total
FROM events e
WHERE (sqlc.narg('status')::place_status IS NULL OR e.status = sqlc.narg('status')::place_status)
  AND (e.deleted_at IS NOT NULL) = @deleted::boolean
  AND (@pattern::text = '' OR e.title ILIKE @pattern::text OR e.slug::text ILIKE @pattern::text);

-- name: GetEvent :one
SELECT e.id, e.slug::text AS slug, e.title, c.slug::text AS city_slug, c.name AS city_name,
       e.status, (e.deleted_at IS NOT NULL)::boolean AS deleted, e.moderation_note,
       e.updated_at, e.published_at,
       coalesce((SELECT u.name FROM users u WHERE u.id = e.owner_user_id), '')::text AS owner_name,
       coalesce((SELECT p.image_key FROM event_photos p WHERE p.event_id = e.id
                  ORDER BY p.position, p.created_at, p.id LIMIT 1), '')::text AS photo_key,
       coalesce((SELECT p.alt FROM event_photos p WHERE p.event_id = e.id
                  ORDER BY p.position, p.created_at, p.id LIMIT 1), '')::text AS photo_alt
FROM events e
JOIN cities c ON c.id = e.city_id
WHERE e.id = @id;

-- name: LockEvent :one
SELECT e.status, (e.deleted_at IS NOT NULL)::boolean AS deleted
FROM events e
WHERE e.id = @id
FOR UPDATE;

-- name: SetEventModeration :exec
UPDATE events SET status = @status, moderation_note = @note WHERE id = @id;

-- name: DeleteEvent :exec
UPDATE events SET deleted_at = now() WHERE id = @id AND deleted_at IS NULL;

-- name: InsertAction :exec
INSERT INTO admin_actions (admin_user_id, target_kind, target_id, action, reason)
VALUES (@admin_user_id, @target_kind, @target_id, @action, @reason);

-- ListActions: el registro, lo más nuevo primero. Va dentro de
-- db.WithPerson(..., isAdmin=true) para poder leer el título de los eventos.
-- name: ListActions :many
SELECT a.id, a.target_kind, a.target_id, a.action, a.reason, a.created_at,
       coalesce(u.name, '')::text AS admin_name,
       coalesce(s.name, e.title, '')::text AS target_name,
       coalesce(s.slug::text, e.slug::text, '')::text AS target_slug,
       coalesce(sc.slug::text, ec.slug::text, '')::text AS target_city_slug
FROM admin_actions a
LEFT JOIN users u ON u.id = a.admin_user_id
LEFT JOIN stores s ON a.target_kind = 'place' AND s.id = a.target_id
LEFT JOIN cities sc ON sc.id = s.city_id
LEFT JOIN events e ON a.target_kind = 'event' AND e.id = a.target_id
LEFT JOIN cities ec ON ec.id = e.city_id
ORDER BY a.created_at DESC, a.id
LIMIT @row_limit;

-- Llaves de las fotos de lo que se elimina: sus archivos se borran después
-- del commit. Solo place_photos y event_photos: nunca fotos de productos.
-- PlacePhotoKeys va después de db.SetTenant(store_id).
-- name: PlacePhotoKeys :many
SELECT image_key FROM place_photos WHERE store_id = @store_id;

-- EventPhotoKeys va dentro de db.WithPerson(..., isAdmin=true).
-- name: EventPhotoKeys :many
SELECT image_key FROM event_photos WHERE event_id = @event_id;
