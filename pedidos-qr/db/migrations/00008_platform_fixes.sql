-- +goose Up
-- Ajustes de N2 encontrados al integrar.

-- 1. La revisión de rutas /<ciudad>/<slug> debe ver todos los eventos, también
--    los borradores de otras personas que la RLS le oculta a app_api. Si no, un
--    lugar nuevo podía tomar la ruta de un evento en borrador ajeno y chocar al
--    publicarse. SECURITY DEFINER corre como dueño de las tablas (sin FORCE RLS)
--    y con search_path fijo; solo responde si la ruta está libre.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION check_page_slug_free() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
  IF is_reserved_city_subpath(NEW.slug) THEN
    RAISE EXCEPTION 'la ruta % está reservada', NEW.slug USING ERRCODE = 'check_violation';
  END IF;
  IF TG_TABLE_NAME = 'events' AND EXISTS (SELECT 1 FROM stores s WHERE s.slug = NEW.slug) THEN
    RAISE EXCEPTION 'la ruta % ya es de un lugar', NEW.slug USING ERRCODE = 'unique_violation';
  END IF;
  IF TG_TABLE_NAME = 'stores' AND EXISTS (SELECT 1 FROM events e WHERE e.slug = NEW.slug) THEN
    RAISE EXCEPTION 'la ruta % ya es de un evento', NEW.slug USING ERRCODE = 'unique_violation';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd

-- 2. Qué tipos de lugar admiten el menú digital. Es un dato, no un
--    `if tipo == restaurante` en el código (regla 10).
ALTER TABLE place_types ADD COLUMN supports_menu boolean NOT NULL DEFAULT false;
UPDATE place_types SET supports_menu = true WHERE slug = 'restaurant';

-- 3. Un local eliminado por un administrador deja de atender por QR.
--    (Que el QR exija además menu_enabled llega con N3, el menú premium.)
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION resolve_qr(p_token text)
RETURNS TABLE (store_id uuid, service_point_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT s.store_id, s.id
  FROM service_points s JOIN stores r ON r.id = s.store_id
  WHERE s.qr_token = p_token AND s.is_active AND r.is_active AND r.deleted_at IS NULL
$$;
-- +goose StatementEnd

-- 4. Solo un administrador modera eventos, también en la base. La política
--    owner_all deja al dueño cambiar su fila; este trigger le impide tocar la
--    suspensión, el borrado y el motivo si no corre como admin
--    (db.WithPerson con isAdmin). Aplica solo a app_api: migraciones, seed y
--    pruebas de fixtures corren con otro rol.
-- +goose StatementBegin
CREATE FUNCTION protect_event_moderation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF current_user = 'app_api'
     AND coalesce(current_setting('app.is_admin', true), '') <> 'on'
     AND (NEW.deleted_at IS DISTINCT FROM OLD.deleted_at
          OR NEW.moderation_note IS DISTINCT FROM OLD.moderation_note
          OR (OLD.status = 'suspended') <> (NEW.status = 'suspended')) THEN
    RAISE EXCEPTION 'solo un administrador puede moderar un evento'
      USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER events_protect_moderation BEFORE UPDATE ON events
  FOR EACH ROW EXECUTE FUNCTION protect_event_moderation();

-- +goose Down
DROP TRIGGER IF EXISTS events_protect_moderation ON events;
DROP FUNCTION IF EXISTS protect_event_moderation();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION resolve_qr(p_token text)
RETURNS TABLE (store_id uuid, service_point_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
  SELECT s.store_id, s.id
  FROM service_points s JOIN stores r ON r.id = s.store_id
  WHERE s.qr_token = p_token AND s.is_active AND r.is_active
$$;
-- +goose StatementEnd

ALTER TABLE place_types DROP COLUMN supports_menu;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION check_page_slug_free() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF is_reserved_city_subpath(NEW.slug) THEN
    RAISE EXCEPTION 'la ruta % está reservada', NEW.slug USING ERRCODE = 'check_violation';
  END IF;
  IF TG_TABLE_NAME = 'events' AND EXISTS (SELECT 1 FROM stores s WHERE s.slug = NEW.slug) THEN
    RAISE EXCEPTION 'la ruta % ya es de un lugar', NEW.slug USING ERRCODE = 'unique_violation';
  END IF;
  IF TG_TABLE_NAME = 'stores' AND EXISTS (SELECT 1 FROM events e WHERE e.slug = NEW.slug) THEN
    RAISE EXCEPTION 'la ruta % ya es de un evento', NEW.slug USING ERRCODE = 'unique_violation';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
