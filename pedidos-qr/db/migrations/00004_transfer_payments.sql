-- +goose Up
-- Pago por transferencia directa al local (Bancolombia, Nequi, Nu) con
-- comprobante opcional. La plataforma nunca recibe el dinero (regla 5) y el
-- comprobante no confirma nada: confirma una persona del local (regla 3).

-- Agregar un valor a un enum funciona dentro de la transacción (PG 12+),
-- siempre que no se use en esta misma migración.
ALTER TYPE payment_method ADD VALUE IF NOT EXISTS 'transfer';

ALTER TABLE stores
  ADD COLUMN accepts_transfer boolean NOT NULL DEFAULT false,
  -- true: la caja puede mandar a preparar un pedido sin pago y cobrarlo después.
  ADD COLUMN prepare_before_payment boolean NOT NULL DEFAULT false;

ALTER TABLE orders
  -- El cliente dijo "Ya pagué" (con o sin comprobante). Mientras esté marcado
  -- y sin revisar, el pedido no vence.
  ADD COLUMN payment_claimed_at timestamptz,
  -- La caja dijo "No llegó": motivo que ve el cliente.
  ADD COLUMN payment_rejected_at timestamptz,
  ADD COLUMN payment_rejected_reason text NOT NULL DEFAULT '';

-- A dónde le pagan al local. Datos públicos a propósito: los ve el cliente.
CREATE TABLE store_payment_methods (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id       uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  provider       text NOT NULL CHECK (provider IN ('bancolombia', 'nequi', 'nu')),
  account_type   text NOT NULL CHECK (account_type IN ('savings', 'checking', 'phone', 'key')),
  account_number text NOT NULL CHECK (char_length(account_number) BETWEEN 3 AND 60),
  holder_name    text NOT NULL CHECK (char_length(holder_name) BETWEEN 1 AND 80),
  qr_image_key   text,
  note           text NOT NULL DEFAULT '' CHECK (char_length(note) <= 140),
  position       integer NOT NULL DEFAULT 0,
  is_active      boolean NOT NULL DEFAULT true,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (store_id, id)
);
CREATE INDEX store_payment_methods_store_idx ON store_payment_methods (store_id, position);

CREATE TYPE proof_status AS ENUM ('pending', 'accepted', 'rejected');

-- Comprobantes (capturas). Tienen datos personales: imagen privada, solo la ve
-- el local, se borran a los 30 días.
CREATE TABLE payment_proofs (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id      uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  order_id      uuid NOT NULL,
  image_key     text NOT NULL UNIQUE,   -- private/proofs/<store>/<uuid>.jpg
  sha256        bytea NOT NULL,         -- del archivo subido: copia exacta
  dhash         bigint NOT NULL,        -- huella visual: captura casi igual
  status        proof_status NOT NULL DEFAULT 'pending',
  reject_reason text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now(),
  reviewed_at   timestamptz,
  UNIQUE (store_id, id),
  FOREIGN KEY (store_id, order_id) REFERENCES orders (store_id, id) ON DELETE CASCADE
);
CREATE INDEX payment_proofs_order_idx ON payment_proofs (store_id, order_id, created_at);
CREATE INDEX payment_proofs_sha_idx   ON payment_proofs (store_id, sha256);
CREATE INDEX payment_proofs_age_idx   ON payment_proofs (created_at);

-- Pruebas de carga: el tablero de caja busca, por cada pedido entregado, su
-- evento de entrega; sin índice recorría toda la tabla.
CREATE INDEX order_events_order_idx ON order_events (store_id, order_id, to_status, created_at);

GRANT SELECT, INSERT, UPDATE, DELETE ON store_payment_methods, payment_proofs TO app_api;

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['store_payment_methods', 'payment_proofs'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format(
      'CREATE POLICY tenant_isolation ON %I
         USING (store_id = nullif(current_setting(''app.store_id'', true), '''')::uuid)
         WITH CHECK (store_id = nullif(current_setting(''app.store_id'', true), '''')::uuid)', t);
  END LOOP;
END $$;
-- +goose StatementEnd

-- Un pedido con "Ya pagué" pendiente de revisar no vence.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION stores_with_expired_orders()
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT DISTINCT o.store_id FROM orders o
  WHERE o.status = 'awaiting_payment' AND o.expires_at < now()
    AND o.payment_claimed_at IS NULL
$$;
-- +goose StatementEnd

-- Para la tarea de retención: locales con comprobantes de más de 30 días.
-- +goose StatementBegin
CREATE FUNCTION stores_with_old_proofs()
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT DISTINCT p.store_id FROM payment_proofs p
  WHERE p.created_at < now() - interval '30 days'
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION stores_with_old_proofs() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION stores_with_old_proofs() TO app_api;

-- +goose Down
DROP FUNCTION stores_with_old_proofs();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION stores_with_expired_orders()
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT DISTINCT o.store_id FROM orders o
  WHERE o.status = 'awaiting_payment' AND o.expires_at < now()
$$;
-- +goose StatementEnd
DROP INDEX order_events_order_idx;
DROP TABLE payment_proofs;
DROP TYPE proof_status;
DROP TABLE store_payment_methods;
ALTER TABLE orders
  DROP COLUMN payment_rejected_reason,
  DROP COLUMN payment_rejected_at,
  DROP COLUMN payment_claimed_at;
ALTER TABLE stores
  DROP COLUMN prepare_before_payment,
  DROP COLUMN accepts_transfer;
-- PostgreSQL no permite quitar un valor de un enum: 'transfer' se queda en
-- payment_method. Antes de bajar, no debe haber pedidos con ese método.
