-- Pago por transferencia con comprobante (contracts.md §6.2, agente
-- pay-orders-backend). Todo corre dentro de WithTenant (RLS), salvo
-- StoresWithOldProofs, que cruza locales y solo devuelve IDs.

-- name: ListActivePaymentMethods :many
-- A dónde transfiere el cliente: medios activos del local, en su orden.
SELECT provider, account_type, account_number, holder_name, qr_image_key, note
FROM store_payment_methods
WHERE is_active
ORDER BY position, created_at, id;

-- name: CountOrderProofs :one
SELECT count(*)::int FROM payment_proofs WHERE order_id = @order_id;

-- name: CountOrderClaims :one
-- Cuántos "Ya pagué" lleva el pedido (contracts.md §6.4: máximo 3).
SELECT count(*)::int FROM order_events
WHERE order_id = @order_id AND reason = 'payment_claimed';

-- name: FindProofDuplicate :one
-- Al subir una captura (contracts.md §6.4): otro pedido del local (RLS), de
-- los últimos 30 días, con una captura igual (mismo sha256: exact) o casi
-- igual (huella visual a distancia de Hamming <= 6, la misma regla que
-- media.HammingDistance: similar). Gana la igual; luego la más reciente.
SELECT o.number, (p.sha256 = @sha256::bytea)::bool AS exact
FROM payment_proofs p
JOIN orders o ON o.id = p.order_id
WHERE p.order_id <> @order_id
  AND p.created_at > now() - interval '30 days'
  AND (p.sha256 = @sha256::bytea
       OR bit_count((p.dhash # @dhash::bigint)::bit(64)) <= 6)
ORDER BY (p.sha256 = @sha256::bytea) DESC, p.created_at DESC, p.id
LIMIT 1;

-- name: InsertPaymentProof :one
INSERT INTO payment_proofs (store_id, order_id, image_key, sha256, dhash, duplicate_of_number, duplicate_kind)
VALUES (current_setting('app.store_id')::uuid, @order_id, @image_key, @sha256, @dhash,
        sqlc.narg(duplicate_of_number)::int, sqlc.narg(duplicate_kind)::text)
RETURNING id;

-- name: HasNewerPendingProof :one
-- "No llegó" con lo que la caja tenía en pantalla (contracts.md §6.4): hay
-- una captura pendiente más nueva que @seen_id. Si seen_id es NULL o no es
-- de este pedido, cuenta cualquier pendiente.
WITH seen AS (
  SELECT created_at, id FROM payment_proofs
  WHERE id = sqlc.narg(seen_id)::uuid AND order_id = @order_id
)
SELECT EXISTS (
  SELECT 1 FROM payment_proofs p
  WHERE p.order_id = @order_id AND p.status = 'pending'
    AND NOT EXISTS (SELECT 1 FROM seen s WHERE (p.created_at, p.id) <= (s.created_at, s.id))
)::bool;

-- name: MarkPaymentClaimed :exec
-- "Ya pagué": queda sin revisar y se limpia el último "No llegó".
UPDATE orders
SET payment_claimed_at = now(), payment_rejected_at = NULL, payment_rejected_reason = ''
WHERE id = @id;

-- name: MarkPaymentRejected :exec
-- "No llegó": vuelve a esperar el pago. Si aún espera pago, le da al menos
-- 10 minutos más antes de vencer.
UPDATE orders
SET payment_claimed_at = NULL,
    payment_rejected_at = now(),
    payment_rejected_reason = @reason,
    expires_at = CASE WHEN status = 'awaiting_payment'
                      THEN greatest(expires_at, now() + interval '10 minutes')
                      ELSE expires_at END
WHERE id = @id;

-- name: AcceptPendingProofs :exec
UPDATE payment_proofs
SET status = 'accepted', reviewed_at = now()
WHERE order_id = @order_id AND status = 'pending';

-- name: RejectPendingProofs :exec
UPDATE payment_proofs
SET status = 'rejected', reject_reason = @reason, reviewed_at = now()
WHERE order_id = @order_id AND status = 'pending';

-- name: ListBoardProofs :many
-- Comprobantes de los pedidos del tablero, más nuevo primero, con el
-- duplicado calculado al subirlos (FindProofDuplicate).
SELECT p.id, p.order_id, p.status, p.created_at, p.duplicate_of_number, p.duplicate_kind
FROM payment_proofs p
WHERE p.order_id = ANY(@order_ids::uuid[])
ORDER BY p.order_id, p.created_at DESC, p.id;

-- name: GetProofKey :one
SELECT image_key FROM payment_proofs WHERE id = @id AND order_id = @order_id;

-- name: StoresWithOldProofs :many
-- Cruza locales (SECURITY DEFINER): solo devuelve IDs.
SELECT stores_with_old_proofs()::uuid AS store_id;

-- name: ListOldProofs :many
-- Comprobantes de más de @max_age_days días (retención), por lotes.
SELECT id, image_key
FROM payment_proofs
WHERE created_at < now() - make_interval(days => @max_age_days::int)
ORDER BY created_at
LIMIT @batch_size::int
FOR UPDATE SKIP LOCKED;

-- name: DeleteProofRow :exec
DELETE FROM payment_proofs WHERE id = @id;
