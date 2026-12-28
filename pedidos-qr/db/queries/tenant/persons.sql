-- Personas de prueba (users.is_dev) para el modo de desarrollo sin login.
-- users no tiene RLS: solo se lee desde tenant y auth (ver sqlc.yaml).

-- name: GetDevPerson :one
SELECT id, name, is_platform_admin FROM users WHERE id = @id AND is_dev;

-- name: ListDevPersons :many
SELECT id, name, is_platform_admin FROM users WHERE is_dev ORDER BY is_platform_admin, name;
