-- +goose Up
-- Requisito: existe el rol app_api (LOGIN, sin SUPERUSER, sin BYPASSRLS).
-- Las migraciones corren con otro rol, dueño de las tablas.

CREATE EXTENSION IF NOT EXISTS citext;

CREATE TYPE member_role     AS ENUM ('owner', 'cashier');
CREATE TYPE point_kind      AS ENUM ('table', 'bar', 'counter', 'storefront');
CREATE TYPE fulfillment     AS ENUM ('serve', 'pickup');
CREATE TYPE order_status    AS ENUM ('awaiting_payment', 'received', 'preparing', 'ready', 'delivered', 'cancelled', 'expired');
CREATE TYPE payment_method  AS ENUM ('online', 'counter');
CREATE TYPE payment_status  AS ENUM ('pending', 'approved', 'declined', 'voided', 'error');

-- ---------- Plataforma ----------

CREATE TABLE stores (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  slug            citext NOT NULL UNIQUE,
  name            text NOT NULL,
  business_type   text NOT NULL DEFAULT 'other', -- solo define valores iniciales y textos
  currency        char(3) NOT NULL DEFAULT 'COP',
  timezone        text NOT NULL DEFAULT 'America/Bogota',
  tax_label       text NOT NULL DEFAULT 'Impuestos',
  default_tax_bps integer NOT NULL DEFAULT 0 CHECK (default_tax_bps BETWEEN 0 AND 10000), -- 800 = 8 %
  has_preparation boolean NOT NULL DEFAULT true,  -- false: de recibido pasa directo a entregado
  accepts_tips    boolean NOT NULL DEFAULT false,
  accepts_online  boolean NOT NULL DEFAULT false,
  accepts_counter boolean NOT NULL DEFAULT true,
  is_open         boolean NOT NULL DEFAULT false,
  is_active       boolean NOT NULL DEFAULT true,
  theme           jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email         citext NOT NULL UNIQUE,
  name          text NOT NULL,
  password_hash text NOT NULL, -- argon2id
  created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
  token_hash bytea PRIMARY KEY, -- sha256 del token de la cookie
  user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE memberships (
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  user_id       uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  role          member_role NOT NULL,
  PRIMARY KEY (store_id, user_id)
);

-- ---------- Negocio (todas con RLS) ----------
-- UNIQUE (store_id, id) permite llaves foráneas compuestas:
-- una fila nunca puede apuntar a otra de un local distinto.

CREATE TABLE service_points (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  label         text NOT NULL,
  kind          point_kind NOT NULL DEFAULT 'table',
  fulfillment   fulfillment NOT NULL DEFAULT 'serve',
  qr_token      text NOT NULL UNIQUE, -- 128 bits aleatorios en base64url
  is_active     boolean NOT NULL DEFAULT true,
  UNIQUE (store_id, id),
  UNIQUE (store_id, label)
);

CREATE TABLE categories (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  name          text NOT NULL,
  position      integer NOT NULL DEFAULT 0,
  is_active     boolean NOT NULL DEFAULT true,
  UNIQUE (store_id, id)
);

CREATE TABLE products (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  category_id   uuid NOT NULL,
  name          text NOT NULL,
  description   text NOT NULL DEFAULT '',
  price_cents   bigint NOT NULL CHECK (price_cents >= 0),
  image_key     text,
  sku           text,
  tax_rate_bps  integer CHECK (tax_rate_bps BETWEEN 0 AND 10000), -- NULL = el del local
  is_age_restricted boolean NOT NULL DEFAULT false, -- p. ej. licor
  is_available  boolean NOT NULL DEFAULT true,
  is_archived   boolean NOT NULL DEFAULT false,
  position      integer NOT NULL DEFAULT 0,
  UNIQUE (store_id, id),
  UNIQUE (store_id, sku),
  FOREIGN KEY (store_id, category_id) REFERENCES categories (store_id, id)
);

CREATE TABLE modifier_groups (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  product_id    uuid NOT NULL,
  name          text NOT NULL,
  min_select    integer NOT NULL DEFAULT 0 CHECK (min_select >= 0),
  max_select    integer NOT NULL DEFAULT 1,
  position      integer NOT NULL DEFAULT 0,
  CHECK (max_select >= 1 AND max_select >= min_select),
  UNIQUE (store_id, id),
  FOREIGN KEY (store_id, product_id) REFERENCES products (store_id, id) ON DELETE CASCADE
);

CREATE TABLE modifiers (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  group_id      uuid NOT NULL,
  name          text NOT NULL,
  price_cents   bigint NOT NULL DEFAULT 0 CHECK (price_cents >= 0),
  is_available  boolean NOT NULL DEFAULT true,
  position      integer NOT NULL DEFAULT 0,
  FOREIGN KEY (store_id, group_id) REFERENCES modifier_groups (store_id, id) ON DELETE CASCADE
);

-- Consecutivo visible del pedido, por local y día.
CREATE TABLE order_counters (
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  business_date date NOT NULL,
  last_number   integer NOT NULL DEFAULT 0,
  PRIMARY KEY (store_id, business_date)
);

CREATE TABLE orders (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id    uuid NOT NULL REFERENCES stores,
  service_point_id uuid NOT NULL,
  point_label      text NOT NULL,          -- copia: "Mesa 7"
  fulfillment      fulfillment NOT NULL,   -- copia
  business_date    date NOT NULL,
  number           integer NOT NULL,
  tracking_token   text NOT NULL UNIQUE,   -- 128 bits aleatorios
  idempotency_key  uuid NOT NULL,
  customer_name    text NOT NULL DEFAULT '',
  notes            text NOT NULL DEFAULT '',
  status           order_status NOT NULL DEFAULT 'awaiting_payment',
  payment_method   payment_method NOT NULL,
  subtotal_cents   bigint NOT NULL CHECK (subtotal_cents >= 0), -- impuesto incluido
  tax_cents        bigint NOT NULL CHECK (tax_cents >= 0),      -- informativo, contenido en subtotal
  tip_cents        bigint NOT NULL DEFAULT 0 CHECK (tip_cents >= 0),
  total_cents      bigint NOT NULL,
  late_payment     boolean NOT NULL DEFAULT false,
  expires_at       timestamptz NOT NULL,
  paid_at          timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  CHECK (total_cents = subtotal_cents + tip_cents),
  UNIQUE (store_id, id),
  UNIQUE (store_id, idempotency_key),
  UNIQUE (store_id, business_date, number),
  FOREIGN KEY (store_id, service_point_id) REFERENCES service_points (store_id, id)
);
CREATE INDEX orders_board_idx  ON orders (store_id, status, created_at);
CREATE INDEX orders_expiry_idx ON orders (expires_at) WHERE status = 'awaiting_payment';

CREATE TABLE order_items (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id    uuid NOT NULL REFERENCES stores,
  order_id         uuid NOT NULL,
  product_id       uuid NOT NULL,
  product_name     text NOT NULL,
  unit_price_cents bigint NOT NULL CHECK (unit_price_cents >= 0), -- con opciones incluidas
  tax_rate_bps     integer NOT NULL CHECK (tax_rate_bps BETWEEN 0 AND 10000), -- copia
  quantity         integer NOT NULL CHECK (quantity BETWEEN 1 AND 50),
  modifiers        jsonb NOT NULL DEFAULT '[]'::jsonb, -- [{name, price_cents}]
  notes            text NOT NULL DEFAULT '',
  FOREIGN KEY (store_id, order_id)   REFERENCES orders (store_id, id) ON DELETE CASCADE,
  FOREIGN KEY (store_id, product_id) REFERENCES products (store_id, id)
);
CREATE INDEX order_items_order_idx ON order_items (store_id, order_id);

CREATE TABLE order_events (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  store_id uuid NOT NULL REFERENCES stores,
  order_id      uuid NOT NULL,
  from_status   order_status,
  to_status     order_status NOT NULL,
  actor_user_id uuid REFERENCES users, -- NULL = sistema o cliente
  reason        text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (store_id, order_id) REFERENCES orders (store_id, id) ON DELETE CASCADE
);

CREATE TABLE payment_accounts (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id  uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  provider       text NOT NULL,          -- 'wompi', 'mercadopago'
  environment    text NOT NULL CHECK (environment IN ('sandbox', 'production')),
  public_key     text NOT NULL,
  secrets_cipher bytea NOT NULL,         -- cifrado en la aplicación (KMS en producción)
  is_active      boolean NOT NULL DEFAULT false,
  created_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (store_id, id)
);
CREATE UNIQUE INDEX one_active_account ON payment_accounts (store_id) WHERE is_active;

CREATE TABLE payments (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id      uuid NOT NULL REFERENCES stores,
  order_id           uuid NOT NULL,
  account_id         uuid,               -- NULL si se pagó en caja
  reference          text NOT NULL UNIQUE,
  provider_txn_id    text,
  status             payment_status NOT NULL DEFAULT 'pending',
  amount_cents       bigint NOT NULL CHECK (amount_cents > 0),
  confirmed_by       uuid REFERENCES users, -- cajero, si fue en caja
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (store_id, order_id)   REFERENCES orders (store_id, id),
  FOREIGN KEY (store_id, account_id) REFERENCES payment_accounts (store_id, id)
);
CREATE INDEX payments_order_idx ON payments (store_id, order_id);
CREATE UNIQUE INDEX payments_txn_idx ON payments (account_id, provider_txn_id) WHERE provider_txn_id IS NOT NULL;

-- Registro de webhooks ya verificados. La llave única da la idempotencia.
CREATE TABLE payment_events (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  store_id uuid NOT NULL REFERENCES stores,
  account_id    uuid NOT NULL,
  dedupe_key    text NOT NULL,           -- p. ej. checksum del evento
  payload       jsonb NOT NULL,          -- sin datos personales innecesarios
  received_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (account_id, dedupe_key),
  FOREIGN KEY (store_id, account_id) REFERENCES payment_accounts (store_id, id)
);

-- ---------- Permisos y aislamiento ----------

GRANT USAGE ON SCHEMA public TO app_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO app_api;
GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO app_api;
REVOKE ALL ON goose_db_version FROM app_api;

-- Sin local en la sesión, la comparación da NULL y no se ve ninguna fila.
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY[
    'service_points', 'categories', 'products', 'modifier_groups', 'modifiers',
    'order_counters', 'orders', 'order_items', 'order_events',
    'payment_accounts', 'payments', 'payment_events'
  ] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format(
      'CREATE POLICY tenant_isolation ON %I
         USING (store_id = nullif(current_setting(''app.store_id'', true), '''')::uuid)
         WITH CHECK (store_id = nullif(current_setting(''app.store_id'', true), '''')::uuid)', t);
  END LOOP;
END $$;
-- +goose StatementEnd

-- Entradas públicas: a partir de un token o cuenta se averigua el local.
-- Son las únicas consultas que cruzan locales y devuelven solo identificadores.
CREATE FUNCTION resolve_qr(p_token text)
RETURNS TABLE (store_id uuid, service_point_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT s.store_id, s.id
  FROM service_points s JOIN stores r ON r.id = s.store_id
  WHERE s.qr_token = p_token AND s.is_active AND r.is_active
$$;

CREATE FUNCTION resolve_tracking(p_token text)
RETURNS TABLE (store_id uuid, order_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT o.store_id, o.id FROM orders o WHERE o.tracking_token = p_token
$$;

CREATE FUNCTION resolve_payment_account(p_account uuid)
RETURNS uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT a.store_id FROM payment_accounts a WHERE a.id = p_account
$$;

-- Para la tarea que vence pedidos: qué locales tienen trabajo pendiente.
CREATE FUNCTION stores_with_expired_orders()
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT DISTINCT o.store_id FROM orders o
  WHERE o.status = 'awaiting_payment' AND o.expires_at < now()
$$;

REVOKE ALL ON FUNCTION resolve_qr(text), resolve_tracking(text),
  resolve_payment_account(uuid), stores_with_expired_orders() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION resolve_qr(text), resolve_tracking(text),
  resolve_payment_account(uuid), stores_with_expired_orders() TO app_api;

-- +goose Down
DROP FUNCTION stores_with_expired_orders(), resolve_payment_account(uuid), resolve_tracking(text), resolve_qr(text);
DROP TABLE payment_events, payments, payment_accounts, order_events, order_items, orders,
  order_counters, modifiers, modifier_groups, products, categories, service_points,
  memberships, sessions, users, stores;
DROP TYPE payment_status, payment_method, order_status, fulfillment, point_kind, member_role;
