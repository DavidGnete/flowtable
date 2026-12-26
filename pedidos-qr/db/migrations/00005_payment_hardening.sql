-- +goose Up
-- Endurecimiento del pago por transferencia (revisión de seguridad).

-- Duplicados calculados una vez, al subir la captura, en vez de en cada carga
-- del tablero. exact = mismo archivo (sha256); similar = se ve casi igual
-- (dHash): solo un aviso, porque los recibos del mismo banco se parecen.
ALTER TABLE payment_proofs
  ADD COLUMN duplicate_of_number integer,
  ADD COLUMN duplicate_kind text CHECK (duplicate_kind IN ('exact', 'similar')),
  ADD CONSTRAINT payment_proofs_duplicate_pair
    CHECK ((duplicate_of_number IS NULL) = (duplicate_kind IS NULL));

-- Un "Ya pagué" sin revisar protege al pedido de vencer solo 2 horas
-- (order.ClaimReviewWindow). Sin este tope, pedidos falsos con "Ya pagué"
-- llenaban para siempre el cupo de pendientes del punto y del local.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION stores_with_expired_orders()
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT DISTINCT o.store_id FROM orders o
  WHERE o.status = 'awaiting_payment' AND o.expires_at < now()
    AND (o.payment_claimed_at IS NULL OR o.payment_claimed_at < now() - interval '2 hours')
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION stores_with_expired_orders()
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT DISTINCT o.store_id FROM orders o
  WHERE o.status = 'awaiting_payment' AND o.expires_at < now()
    AND o.payment_claimed_at IS NULL
$$;
-- +goose StatementEnd
ALTER TABLE payment_proofs
  DROP CONSTRAINT payment_proofs_duplicate_pair,
  DROP COLUMN duplicate_kind,
  DROP COLUMN duplicate_of_number;
