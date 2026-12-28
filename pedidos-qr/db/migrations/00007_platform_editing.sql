-- +goose Up
-- N2 de la plataforma: crear y editar lugares y eventos, eventos virtuales,
-- publicar sin aprobación y /admin para ocultar o eliminar.

-- Personas. En desarrollo hay personas de prueba (is_dev) que se eligen sin
-- contraseña; la API se niega a aceptarlas fuera de desarrollo y N5 las quita.
ALTER TABLE users
  ADD COLUMN is_platform_admin boolean NOT NULL DEFAULT false,
  ADD COLUMN is_dev            boolean NOT NULL DEFAULT false;

-- Lugares: quién lo creó, cuándo cambió por última vez (sitemap y Google) y
-- borrado lógico por un administrador (la API no tiene DELETE sobre stores).
ALTER TABLE stores
  ADD COLUMN created_by uuid REFERENCES users ON DELETE SET NULL,
  ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now(),
  ADD COLUMN deleted_at timestamptz,
  -- Motivo que ve el dueño cuando un administrador lo oculta.
  ADD COLUMN moderation_note text NOT NULL DEFAULT '' CHECK (char_length(moderation_note) <= 300);
UPDATE stores SET updated_at = greatest(created_at, coalesce(published_at, created_at));

-- Eventos: presencial o virtual. Virtual exige el enlace (https) de la
-- plataforma que la persona elija; no nos conectamos con ninguna.
ALTER TABLE events
  ADD COLUMN location_kind   text NOT NULL DEFAULT 'in_person' CHECK (location_kind IN ('in_person', 'virtual')),
  ADD COLUMN join_url        text CHECK (join_url ~ '^https://[^\s<>"]+$' AND char_length(join_url) <= 500),
  ADD COLUMN deleted_at      timestamptz,
  ADD COLUMN moderation_note text NOT NULL DEFAULT '' CHECK (char_length(moderation_note) <= 300),
  ADD CONSTRAINT events_location_ready CHECK (
    (location_kind = 'virtual'   AND join_url IS NOT NULL) OR
    (location_kind = 'in_person' AND join_url IS NULL)
  );

-- updated_at al día en cada cambio.
-- +goose StatementBegin
CREATE FUNCTION touch_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER stores_touch BEFORE UPDATE ON stores FOR EACH ROW EXECUTE FUNCTION touch_updated_at();
CREATE TRIGGER events_touch BEFORE UPDATE ON events FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

-- Registro de lo que hace un administrador. Solo crece.
CREATE TABLE admin_actions (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  admin_user_id uuid NOT NULL REFERENCES users,
  target_kind   text NOT NULL CHECK (target_kind IN ('place', 'event')),
  target_id     uuid NOT NULL,
  action        text NOT NULL CHECK (action IN ('hide', 'unhide', 'delete', 'menu_on', 'menu_off')),
  reason        text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 300),
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_actions_target_idx ON admin_actions (target_kind, target_id, created_at);
GRANT SELECT, INSERT ON admin_actions TO app_api;

-- Eventos editables por su dueño. La identidad va en la transacción con
-- db.WithPerson: app.user_id (la persona) y app.is_admin ('on' para un
-- administrador). Las políticas son permisivas: se suman a la lectura pública.
GRANT INSERT, UPDATE ON events TO app_api;
GRANT INSERT, UPDATE, DELETE ON event_photos TO app_api;

CREATE POLICY owner_all ON events
  USING (owner_user_id = nullif(current_setting('app.user_id', true), '')::uuid)
  WITH CHECK (owner_user_id = nullif(current_setting('app.user_id', true), '')::uuid);
CREATE POLICY admin_all ON events
  USING (current_setting('app.is_admin', true) = 'on')
  WITH CHECK (current_setting('app.is_admin', true) = 'on');

CREATE POLICY owner_all ON event_photos
  USING (EXISTS (SELECT 1 FROM events e WHERE e.id = event_id
                 AND e.owner_user_id = nullif(current_setting('app.user_id', true), '')::uuid))
  WITH CHECK (EXISTS (SELECT 1 FROM events e WHERE e.id = event_id
                 AND e.owner_user_id = nullif(current_setting('app.user_id', true), '')::uuid));
CREATE POLICY admin_all ON event_photos
  USING (current_setting('app.is_admin', true) = 'on')
  WITH CHECK (current_setting('app.is_admin', true) = 'on');

-- Lo eliminado nunca se lee en público.
DROP POLICY public_read_published ON events;
CREATE POLICY public_read_published ON events FOR SELECT
  USING (status = 'published' AND deleted_at IS NULL);
DROP POLICY public_read_published ON event_photos;
CREATE POLICY public_read_published ON event_photos FOR SELECT
  USING (EXISTS (SELECT 1 FROM events e WHERE e.id = event_id
                 AND e.status = 'published' AND e.deleted_at IS NULL));
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['place_photos', 'place_hours', 'place_special_days'] LOOP
    EXECUTE format('DROP POLICY public_read_published ON %I', t);
    EXECUTE format(
      'CREATE POLICY public_read_published ON %I FOR SELECT
         USING (EXISTS (SELECT 1 FROM stores s WHERE s.id = store_id
                        AND s.status = ''published'' AND s.deleted_at IS NULL))', t);
  END LOOP;
END $$;
-- +goose StatementEnd

CREATE INDEX stores_created_by_idx ON stores (created_by);
CREATE INDEX events_owner_idx ON events (owner_user_id);
CREATE INDEX stores_admin_recent_idx ON stores (updated_at DESC) WHERE city_id IS NOT NULL;
CREATE INDEX events_admin_recent_idx ON events (updated_at DESC);

-- +goose Down
DROP INDEX events_admin_recent_idx;
DROP INDEX stores_admin_recent_idx;
DROP INDEX events_owner_idx;
DROP INDEX stores_created_by_idx;
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['place_photos', 'place_hours', 'place_special_days'] LOOP
    EXECUTE format('DROP POLICY public_read_published ON %I', t);
    EXECUTE format(
      'CREATE POLICY public_read_published ON %I FOR SELECT
         USING (EXISTS (SELECT 1 FROM stores s WHERE s.id = store_id AND s.status = ''published''))', t);
  END LOOP;
END $$;
-- +goose StatementEnd
DROP POLICY public_read_published ON event_photos;
CREATE POLICY public_read_published ON event_photos FOR SELECT
  USING (EXISTS (SELECT 1 FROM events e WHERE e.id = event_id AND e.status = 'published'));
DROP POLICY public_read_published ON events;
CREATE POLICY public_read_published ON events FOR SELECT USING (status = 'published');
DROP POLICY admin_all ON event_photos;
DROP POLICY owner_all ON event_photos;
DROP POLICY admin_all ON events;
DROP POLICY owner_all ON events;
REVOKE INSERT, UPDATE, DELETE ON event_photos FROM app_api;
REVOKE INSERT, UPDATE ON events FROM app_api;
DROP TABLE admin_actions;
DROP TRIGGER events_touch ON events;
DROP TRIGGER stores_touch ON stores;
DROP FUNCTION touch_updated_at();
ALTER TABLE events
  DROP CONSTRAINT events_location_ready,
  DROP COLUMN moderation_note,
  DROP COLUMN deleted_at,
  DROP COLUMN join_url,
  DROP COLUMN location_kind;
ALTER TABLE stores
  DROP COLUMN moderation_note,
  DROP COLUMN deleted_at,
  DROP COLUMN updated_at,
  DROP COLUMN created_by;
ALTER TABLE users
  DROP COLUMN is_dev,
  DROP COLUMN is_platform_admin;
