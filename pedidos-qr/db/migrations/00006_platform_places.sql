-- +goose Up
-- N1 de la plataforma (docs/FASES-PLATAFORMA.md): departamentos, ciudades,
-- tipos de lugar, página pública del lugar (fotos y horarios) y eventos de
-- solo lectura. Un lugar es un `store`: los locales actuales siguen igual.
-- Ninguna ciudad tiene código propio (regla 15): todo esto es dato.

-- Estados de un lugar o evento (docs/PLATAFORMA.md, "Estados de un lugar").
CREATE TYPE place_status AS ENUM ('draft', 'in_review', 'published', 'suspended');

-- Nombres que no pueden usar una ciudad ni un departamento, porque son rutas
-- de la aplicación en la raíz del sitio.
-- +goose StatementBegin
CREATE FUNCTION is_reserved_root_slug(s text) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$
  SELECT lower(s) = ANY (ARRAY[
    'm', 'panel', 'admin', 'api', 'publicar', 'mensajes', 'descubrir', 'buscar',
    'eventos', 'lugares', 'ingresar', 'registro', 'cuenta', 'ayuda', 'terminos',
    'privacidad', 'diseno-sistema', 'images', 'static', '_next',
    'sitemap.xml', 'robots.txt', 'favicon.ico', 'manifest.webmanifest'
  ])
$$;
-- +goose StatementEnd

CREATE TABLE departments (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  dane_code    char(2) NOT NULL UNIQUE,
  name         text NOT NULL CHECK (char_length(name) BETWEEN 2 AND 80),
  slug         citext NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND NOT is_reserved_root_slug(slug)),
  summary      text NOT NULL DEFAULT '' CHECK (char_length(summary) <= 600),
  is_published boolean NOT NULL DEFAULT false,
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE cities (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  department_id uuid NOT NULL REFERENCES departments,
  dane_code     char(5) NOT NULL UNIQUE,
  name          text NOT NULL CHECK (char_length(name) BETWEEN 2 AND 80),
  -- /la-union-valle cuando dos municipios comparten nombre.
  slug          citext NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND NOT is_reserved_root_slug(slug)),
  summary       text NOT NULL DEFAULT '' CHECK (char_length(summary) <= 600),
  -- Portada ilustrada: llave de imagen (stores/… no aplica; demo/… o cities/…).
  cover_key     text,
  lat           numeric(9,6) CHECK (lat BETWEEN -90 AND 90),
  lng           numeric(9,6) CHECK (lng BETWEEN -180 AND 180),
  is_published  boolean NOT NULL DEFAULT false,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX cities_department_idx ON cities (department_id) WHERE is_published;

-- Una ciudad y un departamento comparten la raíz del sitio: /antioquia y
-- /medellin no pueden chocar.
-- +goose StatementBegin
CREATE FUNCTION check_root_slug_free() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_TABLE_NAME = 'cities' AND EXISTS (SELECT 1 FROM departments d WHERE d.slug = NEW.slug) THEN
    RAISE EXCEPTION 'la ruta % ya es de un departamento', NEW.slug USING ERRCODE = 'unique_violation';
  END IF;
  IF TG_TABLE_NAME = 'departments' AND EXISTS (SELECT 1 FROM cities c WHERE c.slug = NEW.slug) THEN
    RAISE EXCEPTION 'la ruta % ya es de una ciudad', NEW.slug USING ERRCODE = 'unique_violation';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER cities_root_slug BEFORE INSERT OR UPDATE OF slug ON cities
  FOR EACH ROW EXECUTE FUNCTION check_root_slug_free();
CREATE TRIGGER departments_root_slug BEFORE INSERT OR UPDATE OF slug ON departments
  FOR EACH ROW EXECUTE FUNCTION check_root_slug_free();

-- Tipos de lugar: datos, no código (regla 10). path_segment arma
-- /medellin/restaurantes; schema_type es el tipo de schema.org para Google.
CREATE TABLE place_types (
  slug          text PRIMARY KEY CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  name          text NOT NULL,   -- "Restaurante"
  name_plural   text NOT NULL,   -- "Restaurantes"
  path_segment  text NOT NULL UNIQUE CHECK (path_segment ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  schema_type   text NOT NULL,   -- "Restaurant", "Hotel", "TouristAttraction"
  position      integer NOT NULL DEFAULT 0
);
INSERT INTO place_types (slug, name, name_plural, path_segment, schema_type, position) VALUES
  ('restaurant',      'Restaurante',     'Restaurantes',      'restaurantes',      'Restaurant',        1),
  ('hotel',           'Hotel',           'Hoteles',           'hoteles',           'Hotel',             2),
  ('tourist-site',    'Sitio turístico', 'Sitios turísticos', 'sitios-turisticos', 'TouristAttraction', 3);

-- Nombres que no puede usar un lugar ni un evento, porque son subrutas de una
-- ciudad: /medellin/eventos, /medellin/restaurantes…
-- +goose StatementBegin
CREATE FUNCTION is_reserved_city_subpath(s text) RETURNS boolean
LANGUAGE sql STABLE AS $$
  SELECT lower(s) IN ('eventos', 'mapa', 'buscar', 'lugares')
      OR EXISTS (SELECT 1 FROM place_types t WHERE lower(t.path_segment) = lower(s))
$$;
-- +goose StatementEnd


-- El lugar es el local de siempre, con lo que necesita su página pública.
ALTER TABLE stores
  ADD COLUMN city_id      uuid REFERENCES cities,
  ADD COLUMN place_type   text REFERENCES place_types (slug),
  ADD COLUMN description  text NOT NULL DEFAULT '' CHECK (char_length(description) <= 1000),
  ADD COLUMN address      text NOT NULL DEFAULT '' CHECK (char_length(address) <= 200),
  ADD COLUMN lat          numeric(9,6) CHECK (lat BETWEEN -90 AND 90),
  ADD COLUMN lng          numeric(9,6) CHECK (lng BETWEEN -180 AND 180),
  -- Color de la página, de la lista cerrada de docs/diseno/DISENO.md.
  ADD COLUMN page_color   text NOT NULL DEFAULT 'green' CHECK (page_color IN ('green', 'wine', 'blue', 'yellow', 'sky')),
  ADD COLUMN status       place_status NOT NULL DEFAULT 'draft',
  ADD COLUMN published_at timestamptz,
  -- Menú digital (carta, QR, pedidos, caja): lo activa un administrador (N3).
  ADD COLUMN menu_enabled boolean NOT NULL DEFAULT false,
  -- Datos ficticios de ejemplo: la página muestra la marca "Ejemplo".
  ADD COLUMN is_example   boolean NOT NULL DEFAULT false,
  -- Límites por lugar (regla 12). Los aplica el servidor.
  ADD COLUMN limits       jsonb NOT NULL DEFAULT '{"photos": 3}'::jsonb,
  ADD CONSTRAINT stores_place_ready CHECK (
    status IN ('draft', 'suspended') OR (city_id IS NOT NULL AND place_type IS NOT NULL)
  );
-- Los locales que ya existen conservan su menú digital y no salen en la
-- plataforma hasta que alguien los ubique en una ciudad y los publique.
UPDATE stores SET menu_enabled = true;
CREATE INDEX stores_city_listing_idx ON stores (city_id, place_type) WHERE status = 'published';

-- Fotos del lugar: mínimo 1 para publicar y máximo stores.limits->photos (3).
CREATE TABLE place_photos (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id   uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  image_key  text NOT NULL,
  position   integer NOT NULL DEFAULT 0,
  alt        text NOT NULL DEFAULT '' CHECK (char_length(alt) <= 140),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (store_id, id)
);
CREATE INDEX place_photos_store_idx ON place_photos (store_id, position);

-- Horario por día (1 = lunes … 7 = domingo, ISO), con varias franjas.
-- closes < opens significa que cierra después de medianoche.
CREATE TABLE place_hours (
  id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  weekday  smallint NOT NULL CHECK (weekday BETWEEN 1 AND 7),
  opens    time NOT NULL,
  closes   time NOT NULL CHECK (closes <> opens),
  UNIQUE (store_id, id)
);
CREATE INDEX place_hours_store_idx ON place_hours (store_id, weekday, opens);

-- Fechas especiales: festivos, cierres, horario distinto.
CREATE TABLE place_special_days (
  id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  store_id uuid NOT NULL REFERENCES stores ON DELETE CASCADE,
  day      date NOT NULL,
  closed   boolean NOT NULL DEFAULT false,
  opens    time,
  closes   time,
  note     text NOT NULL DEFAULT '' CHECK (char_length(note) <= 140),
  CHECK (closed OR (opens IS NOT NULL AND closes IS NOT NULL AND closes <> opens)),
  UNIQUE (store_id, id)
);
CREATE INDEX place_special_days_store_idx ON place_special_days (store_id, day);

-- Eventos. En N1 son de solo lectura (datos de ejemplo); crearlos llega en N4.
-- Cualquier persona podrá crear uno, tenga o no un lugar: por eso store_id es
-- opcional y el dueño es una persona (owner_user_id, se llena desde N4/N5).
CREATE TABLE events (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  city_id       uuid NOT NULL REFERENCES cities,
  store_id      uuid REFERENCES stores ON DELETE SET NULL,
  owner_user_id uuid REFERENCES users ON DELETE SET NULL,
  slug          citext NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  title         text NOT NULL CHECK (char_length(title) BETWEEN 2 AND 120),
  description   text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
  host_name     text NOT NULL DEFAULT '' CHECK (char_length(host_name) <= 80),
  starts_at     timestamptz NOT NULL,
  ends_at       timestamptz NOT NULL CHECK (ends_at > starts_at),
  timezone      text NOT NULL DEFAULT 'America/Bogota',
  venue_name    text NOT NULL DEFAULT '' CHECK (char_length(venue_name) <= 120),
  address       text NOT NULL DEFAULT '' CHECK (char_length(address) <= 200),
  lat           numeric(9,6) CHECK (lat BETWEEN -90 AND 90),
  lng           numeric(9,6) CHECK (lng BETWEEN -180 AND 180),
  page_color    text NOT NULL DEFAULT 'green' CHECK (page_color IN ('green', 'wine', 'blue', 'yellow', 'sky')),
  status        place_status NOT NULL DEFAULT 'draft',
  published_at  timestamptz,
  is_example    boolean NOT NULL DEFAULT false,
  limits        jsonb NOT NULL DEFAULT '{"photos": 3}'::jsonb,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
-- Dejan de listarse al terminar: el listado filtra por ends_at > now().
CREATE INDEX events_city_upcoming_idx ON events (city_id, starts_at) WHERE status = 'published';

CREATE TABLE event_photos (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id   uuid NOT NULL REFERENCES events ON DELETE CASCADE,
  image_key  text NOT NULL,
  position   integer NOT NULL DEFAULT 0,
  alt        text NOT NULL DEFAULT '' CHECK (char_length(alt) <= 140),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX event_photos_event_idx ON event_photos (event_id, position);

-- Un lugar y un evento comparten /<ciudad>/<slug>: sus rutas no pueden chocar
-- entre sí ni con las subrutas de la ciudad (/medellin/eventos…).
-- +goose StatementBegin
CREATE FUNCTION check_page_slug_free() RETURNS trigger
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
CREATE TRIGGER events_page_slug BEFORE INSERT OR UPDATE OF slug ON events
  FOR EACH ROW EXECUTE FUNCTION check_page_slug_free();
CREATE TRIGGER stores_page_slug BEFORE INSERT OR UPDATE OF slug ON stores
  FOR EACH ROW EXECUTE FUNCTION check_page_slug_free();

-- Permisos. Departamentos, ciudades y tipos los administra la plataforma:
-- la API solo los lee. Fotos y horarios los edita el lugar (N2).
GRANT SELECT ON departments, cities, place_types TO app_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON place_photos, place_hours, place_special_days TO app_api;
GRANT SELECT ON events, event_photos TO app_api;

-- RLS: cada lugar solo escribe lo suyo (como el resto de tablas de negocio) y
-- cualquiera puede LEER lo de un lugar publicado (la página pública).
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['place_photos', 'place_hours', 'place_special_days'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format(
      'CREATE POLICY tenant_isolation ON %I
         USING (store_id = nullif(current_setting(''app.store_id'', true), '''')::uuid)
         WITH CHECK (store_id = nullif(current_setting(''app.store_id'', true), '''')::uuid)', t);
    EXECUTE format(
      'CREATE POLICY public_read_published ON %I FOR SELECT
         USING (EXISTS (SELECT 1 FROM stores s WHERE s.id = store_id AND s.status = ''published''))', t);
  END LOOP;
END $$;
-- +goose StatementEnd

-- Eventos: en N1 la API solo lee los publicados. Las políticas de escritura
-- por dueño llegan con N4.
ALTER TABLE events ENABLE ROW LEVEL SECURITY;
CREATE POLICY public_read_published ON events FOR SELECT USING (status = 'published');
ALTER TABLE event_photos ENABLE ROW LEVEL SECURITY;
CREATE POLICY public_read_published ON event_photos FOR SELECT
  USING (EXISTS (SELECT 1 FROM events e WHERE e.id = event_id AND e.status = 'published'));

-- +goose Down
DROP POLICY public_read_published ON event_photos;
DROP POLICY public_read_published ON events;
DROP TRIGGER stores_page_slug ON stores;
DROP TRIGGER events_page_slug ON events;
DROP FUNCTION check_page_slug_free();
DROP TABLE event_photos;
DROP TABLE events;
DROP TABLE place_special_days;
DROP TABLE place_hours;
DROP TABLE place_photos;
DROP INDEX stores_city_listing_idx;
ALTER TABLE stores
  DROP CONSTRAINT stores_place_ready,
  DROP COLUMN limits,
  DROP COLUMN is_example,
  DROP COLUMN menu_enabled,
  DROP COLUMN published_at,
  DROP COLUMN status,
  DROP COLUMN page_color,
  DROP COLUMN lng,
  DROP COLUMN lat,
  DROP COLUMN address,
  DROP COLUMN description,
  DROP COLUMN place_type,
  DROP COLUMN city_id;
DROP FUNCTION is_reserved_city_subpath(text);
DROP TABLE place_types;
DROP TRIGGER departments_root_slug ON departments;
DROP TRIGGER cities_root_slug ON cities;
DROP FUNCTION check_root_slug_free();
DROP TABLE cities;
DROP TABLE departments;
DROP FUNCTION is_reserved_root_slug(text);
DROP TYPE place_status;
