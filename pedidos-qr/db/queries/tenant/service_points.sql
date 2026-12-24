-- Puntos QR. Tabla con RLS: todo corre dentro de WithTenant.

-- name: CreateServicePoint :one
INSERT INTO service_points (store_id, label, kind, fulfillment, qr_token)
VALUES (current_setting('app.store_id')::uuid, @label, @kind, @fulfillment, @qr_token)
RETURNING id, label, kind, qr_token;

-- name: GetServicePoint :one
SELECT id, label, kind, fulfillment
FROM service_points
WHERE id = @id AND is_active;

-- name: ListActiveServicePoints :many
SELECT id, label, kind, qr_token
FROM service_points
WHERE is_active
ORDER BY kind, length(label), label;
