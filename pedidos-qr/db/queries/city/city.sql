-- Departamentos y ciudades (contracts.md N1.1 y N1.2). Sin RLS: app_api solo
-- los lee. Una ciudad se ve si is_published; un departamento, si is_published
-- y tiene al menos una ciudad publicada. Todas las listas llevan LIMIT.

-- name: ListPublishedCities :many
SELECT c.id, c.slug, c.name, c.summary, c.cover_key,
       c.lat, c.lng, c.updated_at,
       d.slug AS department_slug, d.name AS department_name
FROM cities c
JOIN departments d ON d.id = c.department_id
WHERE c.is_published
ORDER BY c.name, c.slug
LIMIT @max_rows;

-- name: GetPublishedCity :one
SELECT c.id, c.slug, c.name, c.summary, c.cover_key,
       c.lat, c.lng, c.updated_at,
       d.slug AS department_slug, d.name AS department_name
FROM cities c
JOIN departments d ON d.id = c.department_id
WHERE c.slug = @slug AND c.is_published;

-- name: ListVisibleDepartments :many
SELECT d.id, d.slug, d.name, d.summary,
       count(c.id)::int AS city_count,
       max(c.updated_at)::timestamptz AS updated_at
FROM departments d
JOIN cities c ON c.department_id = d.id AND c.is_published
WHERE d.is_published
GROUP BY d.id
ORDER BY d.name, d.slug
LIMIT @max_rows;

-- name: GetVisibleDepartment :one
SELECT d.id, d.slug, d.name, d.summary
FROM departments d
WHERE d.slug = @slug AND d.is_published
  AND EXISTS (SELECT 1 FROM cities c WHERE c.department_id = d.id AND c.is_published);

-- name: ListPublishedCitiesByDepartment :many
SELECT c.id, c.slug, c.name, c.summary, c.cover_key,
       c.lat, c.lng, c.updated_at,
       d.slug AS department_slug, d.name AS department_name
FROM cities c
JOIN departments d ON d.id = c.department_id
WHERE c.department_id = @department_id AND c.is_published
ORDER BY c.name, c.slug
LIMIT @max_rows;
