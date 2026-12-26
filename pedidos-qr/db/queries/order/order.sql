-- Consultas del módulo order (agente orders-backend).
-- Todas las tablas de aquí tienen RLS: corren dentro de WithTenant. La única
-- excepción es GetOrderStoreSettings (stores, sin RLS), de solo lectura y
-- filtrada por un local ya resuelto desde una fuente confiable.

-- name: GetOrderStoreSettings :one
-- Tarifa por defecto, preparación y fecha de negocio (zona horaria del local).
SELECT default_tax_bps, has_preparation, prepare_before_payment,
       (now() AT TIME ZONE timezone)::date AS business_date
FROM stores
WHERE id = @id AND is_active;

-- name: GetOrderByIdempotencyKey :one
SELECT id, tracking_token, number, status, total_cents
FROM orders
WHERE idempotency_key = @idempotency_key;

-- name: ListProductsForOrder :many
-- Vendible = disponible, sin archivar y en una categoría activa (lo mismo que
-- muestra el catálogo público).
SELECT p.id, p.name, p.price_cents, p.tax_rate_bps, p.is_age_restricted,
       (p.is_available AND NOT p.is_archived AND c.is_active)::bool AS sellable
FROM products p
JOIN categories c ON c.id = p.category_id
WHERE p.id = ANY(@ids::uuid[]);

-- name: ListModifierGroupsForProducts :many
SELECT id, product_id, name, min_select, max_select
FROM modifier_groups
WHERE product_id = ANY(@product_ids::uuid[])
ORDER BY product_id, position, id;

-- name: ListModifiersForProducts :many
SELECT m.id, m.group_id, m.name, m.price_cents, m.is_available
FROM modifiers m
JOIN modifier_groups g ON g.id = m.group_id
WHERE g.product_id = ANY(@product_ids::uuid[])
ORDER BY g.position, g.id, m.position, m.id;

-- name: NextOrderNumber :one
-- Consecutivo por local y día. Bloquea la fila del contador hasta el final
-- de la transacción: si el pedido no se crea, el número no se pierde.
INSERT INTO order_counters (store_id, business_date, last_number)
VALUES (current_setting('app.store_id')::uuid, @business_date, 1)
ON CONFLICT (store_id, business_date)
DO UPDATE SET last_number = order_counters.last_number + 1
RETURNING last_number;

-- name: InsertOrder :one
-- Sin fila de vuelta = otra petición ya creó el pedido con esa llave.
INSERT INTO orders (
  store_id, service_point_id, point_label, fulfillment, business_date, number,
  tracking_token, idempotency_key, customer_name, notes, payment_method,
  subtotal_cents, tax_cents, tip_cents, total_cents, expires_at
) VALUES (
  current_setting('app.store_id')::uuid, @service_point_id, @point_label, @fulfillment,
  @business_date, @number, @tracking_token, @idempotency_key, @customer_name, @notes,
  @payment_method, @subtotal_cents, @tax_cents, @tip_cents, @total_cents,
  now() + interval '20 minutes'
)
ON CONFLICT (store_id, idempotency_key) DO NOTHING
RETURNING id, tracking_token, number, status, total_cents;

-- name: InsertOrderItem :exec
INSERT INTO order_items (
  id, store_id, order_id, product_id, product_name, unit_price_cents,
  tax_rate_bps, quantity, modifiers, notes, is_age_restricted
) VALUES (
  @id, current_setting('app.store_id')::uuid, @order_id, @product_id, @product_name,
  @unit_price_cents, @tax_rate_bps, @quantity, @modifiers, @notes, @is_age_restricted
);

-- name: GetServicePointForOrder :one
SELECT id, label, kind, fulfillment
FROM service_points
WHERE id = @id AND is_active;


-- name: LockOrder :one
-- claim_stale: el "Ya pagué" lleva más de 2 horas sin revisar
-- (order.ClaimReviewWindow, igual que stores_with_expired_orders()) y ya no
-- protege al pedido de vencer.
SELECT id, status, payment_method, total_cents, paid_at,
       (expires_at < now())::bool AS past_expiry,
       (payment_claimed_at IS NOT NULL)::bool AS payment_claimed,
       coalesce(payment_claimed_at < now() - interval '2 hours', false)::bool AS claim_stale
FROM orders
WHERE id = @id
FOR UPDATE;

-- name: UpdateOrderStatus :exec
UPDATE orders
SET status = @status,
    late_payment = late_payment OR @late_payment::bool,
    paid_at = CASE WHEN @mark_paid::bool THEN coalesce(paid_at, now()) ELSE paid_at END
WHERE id = @id;

-- name: InsertOrderEvent :exec
INSERT INTO order_events (store_id, order_id, from_status, to_status, actor_user_id, reason)
VALUES (
  current_setting('app.store_id')::uuid, @order_id, sqlc.narg(from_status),
  @to_status, sqlc.narg(actor_user_id), @reason
);

-- name: NotifyOrder :exec
-- Carga útil del canal "orders" (contracts.md, sección 3).
SELECT pg_notify('orders', json_build_object(
  'store_id', current_setting('app.store_id')::uuid,
  'order_id', @order_id::uuid
)::text);

-- name: InsertManualPayment :exec
-- Pago confirmado por una persona del local (en caja o por transferencia):
-- sin cuenta de pasarela; confirmed_by NULL mientras no hay login.
INSERT INTO payments (store_id, order_id, account_id, reference, status, amount_cents, confirmed_by)
VALUES (
  current_setting('app.store_id')::uuid, @order_id, NULL, @reference, 'approved',
  @amount_cents, sqlc.narg(confirmed_by)
);


-- name: StoresWithExpiredOrders :many
-- Cruza locales (SECURITY DEFINER): solo devuelve IDs.
SELECT stores_with_expired_orders()::uuid AS store_id;

-- name: LockExpiredOrderIDs :many
SELECT id
FROM orders
WHERE status = 'awaiting_payment' AND expires_at < now()
  -- Un "Ya pagué" sin revisar lo protege solo 2 horas (order.ClaimReviewWindow,
  -- contracts.md §6.4; la misma regla que stores_with_expired_orders()).
  AND (payment_claimed_at IS NULL OR payment_claimed_at < now() - interval '2 hours')
ORDER BY expires_at
LIMIT 100
FOR UPDATE SKIP LOCKED;


-- name: GetTrackingOrder :one
SELECT o.number, o.status, o.payment_method, o.late_payment, o.point_label,
       o.fulfillment, sp.kind AS point_kind, sp.qr_token, sp.is_active AS point_active,
       o.customer_name, o.subtotal_cents, o.tax_cents, o.tip_cents, o.total_cents,
       o.created_at, o.expires_at,
       (o.paid_at IS NOT NULL)::bool AS paid,
       (o.payment_claimed_at IS NOT NULL)::bool AS payment_claimed,
       o.payment_rejected_at, o.payment_rejected_reason,
       (SELECT count(*) FROM payment_proofs p WHERE p.order_id = o.id)::int AS proof_count,
       (SELECT count(*) FROM order_events e
        WHERE e.order_id = o.id AND e.reason = 'payment_claimed')::int AS claim_count
FROM orders o
JOIN service_points sp ON sp.id = o.service_point_id
WHERE o.id = @id
  -- Seguimiento con vencimiento (B3): pedidos viejos responden 404.
  AND o.created_at > now() - make_interval(days => @max_age_days::int);

-- name: ListBoardOrders :many
-- Tablero de caja (contracts.md §2 y §6.2): por cobrar (caja o transferencia)
-- sin vencer o con "Ya pagué" sin revisar, activos, entregados de las últimas
-- 3 horas, entregados sin pagar (sin límite) y vencidos con "Ya pagué" sin
-- revisar de las últimas 24 h. Los pedidos en línea sin pagar no se muestran.
SELECT o.id, o.number, o.status, o.service_point_id, o.point_label, sp.kind AS point_kind, o.fulfillment,
       o.customer_name, o.payment_method, (o.paid_at IS NOT NULL)::bool AS paid,
       o.late_payment,
       EXISTS (SELECT 1 FROM order_items i WHERE i.order_id = o.id AND i.is_age_restricted)::bool AS verify_age,
       o.notes, o.total_cents, o.created_at, o.expires_at,
       (o.payment_claimed_at IS NOT NULL)::bool AS payment_claimed
FROM orders o
JOIN service_points sp ON sp.id = o.service_point_id
WHERE (o.status = 'awaiting_payment' AND o.payment_method IN ('counter', 'transfer')
        AND (o.expires_at > now() OR o.payment_claimed_at IS NOT NULL))
   OR o.status IN ('received', 'preparing', 'ready')
   OR (o.status = 'delivered' AND o.paid_at IS NULL)
   OR (o.status = 'delivered' AND EXISTS (
         SELECT 1 FROM order_events e
         WHERE e.order_id = o.id AND e.to_status = 'delivered'
           -- La entrega, no un pago registrado después (from = to).
           AND e.from_status IS DISTINCT FROM 'delivered'
           AND e.created_at > now() - interval '3 hours'))
   OR (o.status = 'expired' AND o.paid_at IS NULL
       AND o.payment_claimed_at > now() - interval '24 hours')
ORDER BY o.created_at, o.number;

-- name: GetBoardOrder :one
SELECT o.id, o.number, o.status, o.service_point_id, o.point_label, sp.kind AS point_kind, o.fulfillment,
       o.customer_name, o.payment_method, (o.paid_at IS NOT NULL)::bool AS paid,
       o.late_payment,
       EXISTS (SELECT 1 FROM order_items i WHERE i.order_id = o.id AND i.is_age_restricted)::bool AS verify_age,
       o.notes, o.total_cents, o.created_at, o.expires_at,
       (o.payment_claimed_at IS NOT NULL)::bool AS payment_claimed
FROM orders o
JOIN service_points sp ON sp.id = o.service_point_id
WHERE o.id = @id;

-- name: ListOrderItems :many
-- Los ítems usan UUIDv7: ordenar por id conserva el orden del carrito.
SELECT order_id, product_name, quantity, unit_price_cents, modifiers, notes
FROM order_items
WHERE order_id = ANY(@order_ids::uuid[])
ORDER BY order_id, id;


-- name: CountPendingOrders :one
-- Pedidos sin pagar y sin vencer, en el punto y en todo el local (tope contra
-- pedidos falsos). Corre después de NextOrderNumber, que bloquea el contador
-- del local y del día: dos creaciones a la vez en el mismo local cuentan en orden.
SELECT count(*) FILTER (WHERE service_point_id = @service_point_id)::int AS at_point,
       count(*)::int AS in_store
FROM orders
WHERE status = 'awaiting_payment'
  -- Con "Ya pagué" de menos de 2 horas (order.ClaimReviewWindow) aún no
  -- vence: cuenta aunque pasó su plazo. Uno más viejo ya no cuenta.
  AND (expires_at > now() OR payment_claimed_at >= now() - interval '2 hours');

-- name: GetOrderStreamState :one
-- Para el stream público: estado, si el pedido es reciente y si venció hace
-- poco (aún puede llegar un pago tardío).
SELECT status,
       (paid_at IS NOT NULL)::bool AS paid,
       (payment_claimed_at IS NOT NULL)::bool AS payment_claimed,
       (created_at > now() - make_interval(days => @max_age_days::int))::bool AS recent,
       (expires_at > now() - make_interval(mins => @late_payment_minutes::int))::bool AS recently_expired
FROM orders
WHERE id = @id;

-- name: ListStoreIDs :many
-- Tarea de retención: stores no tiene RLS; solo se leen los IDs.
SELECT id FROM stores ORDER BY id;

-- name: ScrubOldCustomerNames :execrows
-- Retención de datos personales (Ley 1581): borra el nombre del cliente de
-- los pedidos viejos, por lotes.
UPDATE orders SET customer_name = ''
WHERE id IN (
  SELECT o.id FROM orders o
  WHERE o.customer_name <> ''
    AND o.created_at < now() - make_interval(days => @max_age_days::int)
  ORDER BY o.created_at
  LIMIT @batch_size::int
  FOR UPDATE SKIP LOCKED
);
