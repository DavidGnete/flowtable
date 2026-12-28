-- Eventos de la persona (contracts.md N2.4). Todas corren dentro de
-- db.WithPerson: la RLS de events y event_photos (owner_all) solo deja ver y
-- cambiar lo de app.user_id. Además cada consulta filtra por owner_user_id,
-- porque la política public_read_published deja LEER los eventos publicados
-- de otras personas, y por deleted_at, porque lo eliminado sale de /me.

-- name: GetPublishedCityForEvent :one
-- Ciudad donde se crea el evento: debe estar publicada (como en city).
SELECT c.id, c.slug, c.name
FROM cities c
JOIN departments d ON d.id = c.department_id
WHERE c.slug = @slug AND c.is_published;

-- name: GetCityRefs :many
-- Ruta y nombre de las ciudades de los eventos de la persona (publicadas o no).
SELECT c.id, c.slug, c.name
FROM cities c
WHERE c.id = ANY(@ids::uuid[]);

-- name: InsertMyEvent :one
INSERT INTO events (city_id, owner_user_id, slug, title, starts_at, ends_at, timezone,
                    location_kind, join_url, page_color)
VALUES (@city_id, @owner_user_id, @slug, @title, @starts_at, @ends_at, @timezone,
        @location_kind, sqlc.narg('join_url'), @page_color)
RETURNING id;

-- name: GetMyEvent :one
SELECT * FROM events
WHERE slug = @slug AND owner_user_id = @owner_user_id AND deleted_at IS NULL;

-- name: LockMyEvent :one
-- Igual que GetMyEvent, pero bloquea la fila hasta el fin de la transacción
-- (cambios, fotos y publicar no se pisan entre sí).
SELECT * FROM events
WHERE slug = @slug AND owner_user_id = @owner_user_id AND deleted_at IS NULL
FOR UPDATE;

-- name: ListMyEvents :many
SELECT * FROM events
WHERE owner_user_id = @owner_user_id AND deleted_at IS NULL
ORDER BY updated_at DESC, id
LIMIT @max_rows;

-- name: UpdateMyEvent :execrows
UPDATE events
SET title = @title, page_color = @page_color, description = @description,
    host_name = @host_name, starts_at = @starts_at, ends_at = @ends_at,
    timezone = @timezone, location_kind = @location_kind, venue_name = @venue_name,
    address = @address, join_url = sqlc.narg('join_url'), store_id = sqlc.narg('store_id')
WHERE id = @id AND owner_user_id = @owner_user_id AND deleted_at IS NULL;

-- name: PublishMyEvent :execrows
UPDATE events
SET status = 'published', published_at = coalesce(published_at, now())
WHERE id = @id AND owner_user_id = @owner_user_id AND deleted_at IS NULL
  AND status <> 'suspended';

-- name: UnpublishMyEvent :execrows
UPDATE events
SET status = 'draft'
WHERE id = @id AND owner_user_id = @owner_user_id AND deleted_at IS NULL
  AND status <> 'suspended';

-- name: ListMyEventPhotos :many
SELECT id, image_key, alt, position
FROM event_photos
WHERE event_id = @event_id
ORDER BY position, created_at, id;

-- name: InsertEventPhoto :one
INSERT INTO event_photos (event_id, image_key, alt, position)
VALUES (@event_id, @image_key, @alt,
        (SELECT coalesce(max(p.position), -1) + 1 FROM event_photos p WHERE p.event_id = @event_id))
RETURNING id;

-- name: UpdateEventPhotoAlt :execrows
UPDATE event_photos SET alt = @alt WHERE id = @id AND event_id = @event_id;

-- name: SetEventPhotoPosition :execrows
UPDATE event_photos SET position = @position WHERE id = @id AND event_id = @event_id;

-- name: DeleteEventPhoto :one
DELETE FROM event_photos WHERE id = @id AND event_id = @event_id
RETURNING image_key;

-- name: LockPersonEventCreation :exec
-- Serializa las creaciones de eventos de una persona hasta el fin de la
-- transacción, para que el tope (limits.PersonEvents) no se pase por dos
-- peticiones al mismo tiempo.
SELECT pg_advisory_xact_lock(hashtextextended('events:' || @owner_user_id::uuid::text, 0));

-- name: CountMyEvents :one
-- Eventos de la persona que no fueron eliminados (cuentan para el tope).
SELECT count(*)::int FROM events
WHERE owner_user_id = @owner_user_id AND deleted_at IS NULL;
