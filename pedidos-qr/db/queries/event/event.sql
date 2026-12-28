-- Eventos públicos (contracts.md N1.2 y N2.1). events y event_photos tienen
-- RLS: sin persona, la API solo lee los publicados y no eliminados (política
-- public_read_published). Las consultas repiten deleted_at IS NULL para que lo
-- eliminado nunca salga en público, aunque cambien las políticas.
--
-- Un evento es visible si está publicado, no eliminado, en una ciudad
-- publicada y tiene al menos una foto. Las ciudades publicadas llegan del
-- módulo city (@city_ids). Los listados solo traen los que no han terminado;
-- la página, cualquiera.

-- name: ListUpcomingEvents :many
SELECT e.id, e.slug, e.title, e.description, e.host_name, e.starts_at, e.ends_at,
       e.timezone, e.venue_name, e.address, e.lat, e.lng,
       e.page_color, e.is_example, e.city_id, e.store_id, e.limits, e.updated_at,
       e.location_kind, e.join_url
FROM events e
WHERE e.status = 'published' AND e.deleted_at IS NULL AND e.ends_at > now()
  AND e.city_id = ANY(@city_ids::uuid[])
  AND EXISTS (SELECT 1 FROM event_photos p WHERE p.event_id = e.id)
ORDER BY e.starts_at, e.id
LIMIT @max_rows OFFSET @skip_rows;

-- name: CountUpcomingEvents :one
SELECT count(*)::int
FROM events e
WHERE e.status = 'published' AND e.deleted_at IS NULL AND e.ends_at > now()
  AND e.city_id = ANY(@city_ids::uuid[])
  AND EXISTS (SELECT 1 FROM event_photos p WHERE p.event_id = e.id);

-- name: GetVisibleEvent :one
-- La página de un evento, terminado o no. La ruta debe coincidir con su ciudad.
SELECT e.id, e.slug, e.title, e.description, e.host_name, e.starts_at, e.ends_at,
       e.timezone, e.venue_name, e.address, e.lat, e.lng,
       e.page_color, e.is_example, e.city_id, e.store_id, e.limits, e.updated_at,
       e.location_kind, e.join_url
FROM events e
WHERE e.slug = @slug AND e.city_id = @city_id
  AND e.status = 'published' AND e.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM event_photos p WHERE p.event_id = e.id);

-- name: ListUpcomingEventsForSitemap :many
SELECT e.slug, e.city_id, e.updated_at
FROM events e
WHERE e.status = 'published' AND e.deleted_at IS NULL AND e.ends_at > now()
  AND e.city_id = ANY(@city_ids::uuid[])
  AND EXISTS (SELECT 1 FROM event_photos p WHERE p.event_id = e.id)
ORDER BY e.city_id, e.starts_at, e.id
LIMIT @max_rows;

-- name: ListEventPhotos :many
-- Como máximo @per_event fotos por evento, en orden de position y created_at.
SELECT r.event_id, r.image_key, r.alt
FROM (
  SELECT p.event_id, p.image_key, p.alt,
         row_number() OVER (PARTITION BY p.event_id ORDER BY p.position, p.created_at, p.id) AS rn
  FROM event_photos p
  WHERE p.event_id = ANY(@event_ids::uuid[])
) r
WHERE r.rn <= @per_event::int
ORDER BY r.event_id, r.rn;
