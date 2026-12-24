-- Descartar pendientes desde la caja (agente polish). Corre dentro de
-- WithTenant: RLS limita el punto y los pedidos al local del panel.

-- name: ServicePointExists :one
-- Cualquier punto del local, activo o no (puede tener pedidos viejos).
SELECT EXISTS (SELECT 1 FROM service_points WHERE id = @id)::bool;

-- name: LockDiscardableOrders :many
-- Pedidos del punto que esperan pago en caja y no están pagados. Mismas
-- columnas que LockOrder: la máquina de estados los cancela uno por uno.
SELECT id, status, payment_method, total_cents, paid_at,
       (expires_at < now())::bool AS past_expiry
FROM orders
WHERE service_point_id = @service_point_id
  AND status = 'awaiting_payment'
  AND payment_method = 'counter'
  AND paid_at IS NULL
ORDER BY created_at, id
FOR UPDATE;
