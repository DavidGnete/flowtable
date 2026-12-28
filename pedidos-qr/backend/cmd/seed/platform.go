package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/platform/db"
)

// errPlatformEnv: la parte de la plataforma usa el rol dueño de las tablas,
// así que solo corre en desarrollo.
var errPlatformEnv = errors.New("los datos de la plataforma solo se cargan con APP_ENV=development")

// platformSummary cuenta lo que dejó el seed de la plataforma.
type platformSummary struct {
	Departments, Cities, Places, Events, Persons int
}

// seedPlatform carga departamentos, ciudades, lugares y eventos de ejemplo
// (contracts.md N1.6). Se conecta con MIGRATIONS_DATABASE_URL porque app_api
// no puede escribir ciudades ni eventos. Todo va en una transacción y se
// puede correr varias veces: cada fila se busca por su llave natural (código
// DANE o slug) y se actualiza; fotos, horarios y días especiales de los
// lugares y eventos de ejemplo se reemplazan. Nunca toca un lugar o evento que
// no esté marcado como ejemplo.
//
// También crea las personas de prueba (N2): los lugares y eventos de ejemplo
// son de Laura (membership owner, created_by y owner_user_id).
func seedPlatform(ctx context.Context) (platformSummary, error) {
	var sum platformSummary
	if os.Getenv("APP_ENV") != "development" {
		return sum, errPlatformEnv
	}
	url := os.Getenv("MIGRATIONS_DATABASE_URL")
	if url == "" {
		return sum, errors.New("falta MIGRATIONS_DATABASE_URL")
	}
	pool, err := db.NewPool(ctx, url, 2)
	if err != nil {
		return sum, err
	}
	defer pool.Close()

	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		persons := map[string]uuid.UUID{}
		for _, p := range seedPersons {
			id, err := upsertPerson(ctx, tx, p)
			if err != nil {
				return fmt.Errorf("persona %s: %w", p.Name, err)
			}
			persons[p.Email] = id
		}
		ownerID, ok := persons[seedOwnerEmail]
		if !ok {
			return fmt.Errorf("falta la persona %s en los datos", seedOwnerEmail)
		}

		depts := map[string]uuid.UUID{}
		for _, d := range seedDepartments {
			id, err := upsertDepartment(ctx, tx, d)
			if err != nil {
				return fmt.Errorf("departamento %s: %w", d.Slug, err)
			}
			depts[d.DaneCode] = id
		}

		cities := map[string]uuid.UUID{}
		for _, c := range seedCities {
			deptID, ok := depts[c.Department]
			if !ok {
				return fmt.Errorf("ciudad %s: no existe el departamento %s en los datos", c.Slug, c.Department)
			}
			id, err := upsertCity(ctx, tx, deptID, c)
			if err != nil {
				return fmt.Errorf("ciudad %s: %w", c.Slug, err)
			}
			cities[c.DaneCode] = id
		}
		cityID, ok := cities[seedCityDane]
		if !ok {
			return fmt.Errorf("falta la ciudad %s en los datos", seedCityDane)
		}

		places := map[string]uuid.UUID{}
		for _, p := range seedPlaces {
			id, err := upsertPlace(ctx, tx, cityID, ownerID, p)
			if err != nil {
				return fmt.Errorf("lugar %s: %w", p.Slug, err)
			}
			places[p.Slug] = id
		}

		for _, e := range seedEvents {
			var storeID *uuid.UUID
			if e.Place != "" {
				id, ok := places[e.Place]
				if !ok {
					return fmt.Errorf("evento %s: no existe el lugar %s en los datos", e.Slug, e.Place)
				}
				storeID = &id
			}
			if err := upsertEvent(ctx, tx, cityID, storeID, ownerID, e); err != nil {
				return fmt.Errorf("evento %s: %w", e.Slug, err)
			}
		}

		sum = platformSummary{
			Departments: len(depts), Cities: len(cities),
			Places: len(places), Events: len(seedEvents), Persons: len(persons),
		}
		return nil
	})
	return sum, err
}

func upsertDepartment(ctx context.Context, tx pgx.Tx, d departmentSpec) (uuid.UUID, error) {
	// La ruta (slug) no se actualiza: cambiarla rompería enlaces.
	const q = `
INSERT INTO departments (dane_code, name, slug, summary, is_published)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (dane_code) DO UPDATE
   SET name = EXCLUDED.name, summary = EXCLUDED.summary, is_published = EXCLUDED.is_published
RETURNING id`
	var id uuid.UUID
	err := tx.QueryRow(ctx, q, d.DaneCode, d.Name, d.Slug, d.Summary, d.Published).Scan(&id)
	return id, err
}

func upsertCity(ctx context.Context, tx pgx.Tx, deptID uuid.UUID, c citySpec) (uuid.UUID, error) {
	const q = `
INSERT INTO cities (department_id, dane_code, name, slug, summary, cover_key, lat, lng, is_published)
VALUES ($1, $2, $3, $4, $5, nullif($6, ''), $7::float8, $8::float8, $9)
ON CONFLICT (dane_code) DO UPDATE
   SET department_id = EXCLUDED.department_id, name = EXCLUDED.name, summary = EXCLUDED.summary,
       cover_key = EXCLUDED.cover_key, lat = EXCLUDED.lat, lng = EXCLUDED.lng,
       is_published = EXCLUDED.is_published, updated_at = now()
RETURNING id`
	var id uuid.UUID
	err := tx.QueryRow(ctx, q, deptID, c.DaneCode, c.Name, c.Slug, c.Summary, c.CoverKey, c.Lat, c.Lng, c.Published).Scan(&id)
	return id, err
}

// upsertPerson crea o actualiza una persona de prueba, buscándola por correo.
// Si ya hay un usuario con ese correo que no es de prueba, falla sin tocarlo.
func upsertPerson(ctx context.Context, tx pgx.Tx, p personSpec) (uuid.UUID, error) {
	const q = `
INSERT INTO users (email, name, password_hash, is_dev, is_platform_admin)
VALUES ($1, $2, $3, true, $4)
ON CONFLICT (email) DO UPDATE
   SET name = EXCLUDED.name, password_hash = EXCLUDED.password_hash,
       is_platform_admin = EXCLUDED.is_platform_admin
 WHERE users.is_dev
RETURNING id`
	var id uuid.UUID
	err := tx.QueryRow(ctx, q, p.Email, p.Name, devPasswordHash, p.Admin).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("ya existe un usuario %q que no es de prueba; no se toca", p.Email)
	}
	return id, err
}

// upsertPlace crea o actualiza un lugar de ejemplo publicado, de ownerID
// (created_by y membership owner), y reemplaza sus fotos, horarios y días
// especiales. Vuelve a dejarlo visible aunque un administrador lo haya
// ocultado o eliminado. Si ya hay un local con esa ruta que no es de
// ejemplo, falla sin tocarlo.
func upsertPlace(ctx context.Context, tx pgx.Tx, cityID, ownerID uuid.UUID, p placeSpec) (uuid.UUID, error) {
	const q = `
INSERT INTO stores (slug, name, city_id, place_type, description, address, lat, lng,
                    page_color, status, published_at, is_example, limits, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7::float8, $8::float8, $9, 'published', now(), true, '{"photos": 3}', $10)
ON CONFLICT (slug) DO UPDATE
   SET name = EXCLUDED.name, city_id = EXCLUDED.city_id, place_type = EXCLUDED.place_type,
       description = EXCLUDED.description, address = EXCLUDED.address,
       lat = EXCLUDED.lat, lng = EXCLUDED.lng, page_color = EXCLUDED.page_color,
       status = 'published', published_at = coalesce(stores.published_at, now()),
       is_active = true, limits = EXCLUDED.limits, created_by = EXCLUDED.created_by,
       deleted_at = NULL, moderation_note = ''
 WHERE stores.is_example
RETURNING id`
	var id uuid.UUID
	err := tx.QueryRow(ctx, q, p.Slug, p.Name, cityID, p.Type, p.Description, p.Address, p.Lat, p.Lng, p.Color, ownerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("ya existe un local %q que no es de ejemplo; no se toca", p.Slug)
	}
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO memberships (store_id, user_id, role) VALUES ($1, $2, 'owner')
ON CONFLICT (store_id, user_id) DO UPDATE SET role = 'owner'`, id, ownerID); err != nil {
		return uuid.Nil, fmt.Errorf("dueña: %w", err)
	}

	// El rol dueño de las tablas no pasa por RLS (no hay FORCE), pero se fija
	// el local igual, por si algún día se fuerza.
	if err := db.SetTenant(ctx, tx, id); err != nil {
		return uuid.Nil, err
	}
	for _, del := range []string{
		`DELETE FROM place_photos WHERE store_id = $1`,
		`DELETE FROM place_hours WHERE store_id = $1`,
		`DELETE FROM place_special_days WHERE store_id = $1`,
	} {
		if _, err := tx.Exec(ctx, del, id); err != nil {
			return uuid.Nil, fmt.Errorf("limpiar fotos y horarios: %w", err)
		}
	}
	for i, ph := range p.Photos {
		if _, err := tx.Exec(ctx,
			`INSERT INTO place_photos (store_id, image_key, position, alt) VALUES ($1, $2, $3, $4)`,
			id, ph.Key, i, ph.Alt); err != nil {
			return uuid.Nil, fmt.Errorf("foto %s: %w", ph.Key, err)
		}
	}
	for _, h := range p.Hours {
		for _, wd := range h.Weekdays {
			if _, err := tx.Exec(ctx,
				`INSERT INTO place_hours (store_id, weekday, opens, closes) VALUES ($1, $2, $3::time, $4::time)`,
				id, wd, h.Opens, h.Closes); err != nil {
				return uuid.Nil, fmt.Errorf("horario día %d: %w", wd, err)
			}
		}
	}
	for _, sd := range p.SpecialDays {
		if _, err := tx.Exec(ctx, `
INSERT INTO place_special_days (store_id, day, closed, opens, closes, note)
VALUES ($1, (now() AT TIME ZONE $2)::date + $3::int, $4, nullif($5, '')::time, nullif($6, '')::time, $7)`,
			id, seedTimezone, sd.InDays, sd.Closed, sd.Opens, sd.Closes, sd.Note); err != nil {
			return uuid.Nil, fmt.Errorf("día especial: %w", err)
		}
	}
	return id, nil
}

// upsertEvent crea o actualiza un evento de ejemplo publicado. Sus fechas se
// recalculan en cada corrida, relativas a hoy en la hora de Colombia, para
// que los próximos nunca se venzan. Es de ownerID (owner_user_id), presencial,
// y vuelve a quedar visible aunque un administrador lo haya ocultado o
// eliminado.
func upsertEvent(ctx context.Context, tx pgx.Tx, cityID uuid.UUID, storeID *uuid.UUID, ownerID uuid.UUID, e eventSpec) error {
	const q = `
INSERT INTO events (city_id, store_id, slug, title, description, host_name, venue_name, address,
                    lat, lng, page_color, starts_at, ends_at, timezone, status, published_at, is_example,
                    owner_user_id)
VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9::float8, $10::float8, $15,
        (((now() AT TIME ZONE $14)::date + $11::int) + $12::time) AT TIME ZONE $14,
        ((((now() AT TIME ZONE $14)::date + $11::int) + $12::time) AT TIME ZONE $14) + make_interval(mins => $13::int),
        $14, 'published', now(), true, $16::uuid)
ON CONFLICT (slug) DO UPDATE
   SET city_id = EXCLUDED.city_id, store_id = EXCLUDED.store_id, title = EXCLUDED.title,
       description = EXCLUDED.description, host_name = EXCLUDED.host_name,
       venue_name = EXCLUDED.venue_name, address = EXCLUDED.address,
       lat = EXCLUDED.lat, lng = EXCLUDED.lng, page_color = EXCLUDED.page_color,
       starts_at = EXCLUDED.starts_at, ends_at = EXCLUDED.ends_at, timezone = EXCLUDED.timezone,
       status = 'published', published_at = coalesce(events.published_at, now()), updated_at = now(),
       owner_user_id = EXCLUDED.owner_user_id, location_kind = 'in_person', join_url = NULL,
       deleted_at = NULL, moderation_note = ''
 WHERE events.is_example
RETURNING id`
	var id uuid.UUID
	err := tx.QueryRow(ctx, q, cityID, storeID, e.Slug, e.Title, e.Description, e.HostName,
		e.VenueName, e.Address, e.Lat, e.Lng, e.InDays, e.StartTime, e.Minutes, seedTimezone, e.Color, ownerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("ya existe un evento %q que no es de ejemplo; no se toca", e.Slug)
	}
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM event_photos WHERE event_id = $1`, id); err != nil {
		return fmt.Errorf("limpiar fotos: %w", err)
	}
	for i, ph := range e.Photos {
		if _, err := tx.Exec(ctx,
			`INSERT INTO event_photos (event_id, image_key, position, alt) VALUES ($1, $2, $3, $4)`,
			id, ph.Key, i, ph.Alt); err != nil {
			return fmt.Errorf("foto %s: %w", ph.Key, err)
		}
	}
	return nil
}
