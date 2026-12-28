package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Personas de prueba del modo plataforma. Todo lo que la limpieza borra sale
// de estas tres condiciones a la vez: persona de prueba (is_dev), nombre
// "Carga N2 …" y correo carga-n2-…@example.invalid (un dominio que no existe).
const (
	platPersonPrefix = "Carga N2 persona"
	platAdminName    = "Carga N2 admin"
	platNamePrefix   = "Carga N2" // nombres de lugares y eventos (la búsqueda del admin)
	// devNoLogin es el password_hash de las personas de prueba: no es un
	// hash válido, así que nadie puede entrar con contraseña.
	devNoLogin = "!dev-no-login"

	sqlTestPersons = `SELECT id FROM users
 WHERE is_dev AND name LIKE 'Carga N2 %' AND email LIKE 'carga-n2-%@example.invalid'`
	// Lugares de las personas de prueba: los creó una de ellas, no son de
	// ejemplo y ninguna persona ajena a la prueba es miembro.
	sqlTestStores = `SELECT s.id FROM stores s
 WHERE s.created_by IN (` + sqlTestPersons + `) AND NOT s.is_example
   AND NOT EXISTS (SELECT 1 FROM memberships m WHERE m.store_id = s.id
                   AND m.user_id NOT IN (` + sqlTestPersons + `))`
	sqlTestEvents = `SELECT id FROM events WHERE owner_user_id IN (` + sqlTestPersons + `)`
)

// openPlatDB se conecta con MIGRATIONS_DATABASE_URL (app_api no puede crear
// personas). Solo en desarrollo y contra una base de este equipo. Nunca
// escribe la URL: lleva la contraseña.
func openPlatDB(ctx context.Context) (*pgxpool.Pool, error) {
	if os.Getenv("APP_ENV") != "development" {
		return nil, errors.New("el modo plataforma solo corre con APP_ENV=development (usa make load-plataforma, que lee .env)")
	}
	url := os.Getenv("MIGRATIONS_DATABASE_URL")
	if url == "" {
		return nil, errors.New("falta MIGRATIONS_DATABASE_URL (usa make load-plataforma, que lee .env)")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("MIGRATIONS_DATABASE_URL no es una URL de Postgres válida")
	}
	if h := cfg.ConnConfig.Host; h != "localhost" && h != "127.0.0.1" && h != "::1" {
		return nil, fmt.Errorf("MIGRATIONS_DATABASE_URL apunta a %q: el modo plataforma solo toca una base de este equipo", h)
	}
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("no se pudo abrir la conexión a la base")
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, errors.New("la base no responde (¿está corriendo make dev?)")
	}
	return pool, nil
}

// createPersons crea n dueños y un admin, todos personas de prueba.
func createPersons(ctx context.Context, pool *pgxpool.Pool, run string, n int) ([]*persona, *persona, error) {
	var owners []*persona
	var admin *persona
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		const q = `INSERT INTO users (email, name, password_hash, is_dev, is_platform_admin)
VALUES ($1, $2, $3, true, $4) RETURNING id`
		for i := 1; i <= n; i++ {
			p := &persona{idx: i, name: fmt.Sprintf("%s %03d", platPersonPrefix, i)}
			email := fmt.Sprintf("carga-n2-%s-%03d@example.invalid", run, i)
			if err := tx.QueryRow(ctx, q, email, p.name, devNoLogin, false).Scan(&p.id); err != nil {
				return fmt.Errorf("crear %s: %w", p.name, err)
			}
			owners = append(owners, p)
		}
		admin = &persona{idx: 0, name: platAdminName}
		email := fmt.Sprintf("carga-n2-%s-admin@example.invalid", run)
		if err := tx.QueryRow(ctx, q, email, admin.name, devNoLogin, true).Scan(&admin.id); err != nil {
			return fmt.Errorf("crear %s: %w", admin.name, err)
		}
		return nil
	})
	return owners, admin, err
}

// leftovers cuenta lo que hay de personas de prueba "Carga N2…".
type leftovers struct {
	persons, stores, events, actions int
}

func (l leftovers) empty() bool { return l.persons+l.stores+l.events+l.actions == 0 }

func (l leftovers) String() string {
	return fmt.Sprintf("%d personas, %d lugares, %d eventos, %d acciones de admin", l.persons, l.stores, l.events, l.actions)
}

func countLeftovers(ctx context.Context, pool *pgxpool.Pool) (leftovers, error) {
	var l leftovers
	err := pool.QueryRow(ctx, `SELECT
  (SELECT count(*) FROM (`+sqlTestPersons+`) p),
  (SELECT count(*) FROM (`+sqlTestStores+`) s),
  (SELECT count(*) FROM (`+sqlTestEvents+`) e),
  (SELECT count(*) FROM admin_actions WHERE admin_user_id IN (`+sqlTestPersons+`))`).
		Scan(&l.persons, &l.stores, &l.events, &l.actions)
	return l, err
}

// cleanupPlatform borra todo lo que crearon las personas "Carga N2…":
//  1. por la API de admin elimina cada lugar y evento que siga vivo, para
//     que la API borre los archivos de sus fotos (no están en este equipo
//     sino en el volumen de la API);
//  2. en la base borra sus eventos, lugares (con fotos, horarios y
//     membresías en cascada), las acciones de admin de la prueba y las
//     personas.
//
// Nunca toca un lugar con un miembro que no sea de la prueba ni uno de ejemplo.
func cleanupPlatform(ctx context.Context, c *client, pool *pgxpool.Pool, admin *persona) error {
	before, err := countLeftovers(ctx, pool)
	if err != nil {
		return fmt.Errorf("contar lo que quedó: %w", err)
	}
	if before.empty() {
		fmt.Println("  Limpieza: no hay nada de \"Carga N2…\" en la base.")
		return nil
	}
	fmt.Printf("  Limpieza: hay %s.\n", before)

	// 1. Por la API, para que se borren los archivos de las fotos.
	if before.stores+before.events > 0 {
		tmpAdmin := admin == nil
		if tmpAdmin {
			admin = &persona{name: platAdminName + " limpieza"}
			err := pool.QueryRow(ctx, `INSERT INTO users (email, name, password_hash, is_dev, is_platform_admin)
VALUES ($1, $2, $3, true, true) RETURNING id`,
				fmt.Sprintf("carga-n2-limpieza-%s@example.invalid", uuid.NewString()[:8]), admin.name, devNoLogin).Scan(&admin.id)
			if err != nil {
				return fmt.Errorf("crear el admin de limpieza: %w", err)
			}
		}
		deleted, skipped := deleteViaAdmin(ctx, c, pool, admin)
		fmt.Printf("  Limpieza: %d eliminados por la API de admin (con sus fotos)", deleted)
		if skipped != "" {
			fmt.Printf("; %s", skipped)
		}
		fmt.Println(".")
	}

	// 2. En la base, en una transacción.
	var gone leftovers
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		steps := []struct {
			n   *int
			sql string
		}{
			{&gone.actions, `DELETE FROM admin_actions WHERE admin_user_id IN (` + sqlTestPersons + `)`},
			{&gone.events, `DELETE FROM events WHERE id IN (` + sqlTestEvents + `)`},
			{&gone.stores, `DELETE FROM stores WHERE id IN (` + sqlTestStores + `)`},
			{&gone.persons, `DELETE FROM users WHERE id IN (` + sqlTestPersons + `)
  AND NOT EXISTS (SELECT 1 FROM admin_actions a WHERE a.admin_user_id = users.id)
  AND NOT EXISTS (SELECT 1 FROM stores s WHERE s.created_by = users.id)`},
		}
		for _, s := range steps {
			tag, err := tx.Exec(ctx, s.sql)
			if err != nil {
				return err
			}
			*s.n = int(tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("borrar en la base: %w", err)
	}
	after, err := countLeftovers(ctx, pool)
	if err != nil {
		return fmt.Errorf("contar después de limpiar: %w", err)
	}
	fmt.Printf("  Limpieza: borrados %s.\n", gone)
	if !after.empty() {
		return fmt.Errorf("quedó %s sin borrar (¿un lugar con un miembro ajeno a la prueba?)", after)
	}
	fmt.Println("  ✓ La base quedó sin nada de \"Carga N2…\".")
	return nil
}

// deleteViaAdmin elimina por la API cada lugar y evento vivo de la prueba.
// Si la API no deja (sin PANEL_DEV_MODE), sigue sin ella y lo avisa: los
// archivos de esas fotos quedan en el volumen.
func deleteViaAdmin(ctx context.Context, c *client, pool *pgxpool.Pool, admin *persona) (int, string) {
	type target struct{ kind, id string }
	var targets []target
	rows, err := pool.Query(ctx, `SELECT 'places', id::text FROM stores WHERE id IN (`+sqlTestStores+`) AND deleted_at IS NULL
UNION ALL SELECT 'events', id::text FROM events WHERE id IN (`+sqlTestEvents+`) AND deleted_at IS NULL`)
	if err != nil {
		return 0, "no se pudo listar qué eliminar: " + err.Error()
	}
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.kind, &t.id); err == nil {
			targets = append(targets, t)
		}
	}
	rows.Close()
	if len(targets) == 0 {
		return 0, ""
	}
	w := who{ip: "10.254.0.1", headers: map[string]string{"X-Dev-Person": admin.id.String()}}
	probe := c.do(ctx, http.MethodGet, "/api/admin/items?limit=1", nil, w)
	if probe.Status != http.StatusOK {
		return 0, fmt.Sprintf("la API de admin no respondió (%s): los archivos de %d fotos de lugares/eventos pueden quedar en el volumen media", probe.summary(), len(targets))
	}
	var (
		mu      sync.Mutex
		deleted int
		failed  []string
		wg      sync.WaitGroup
	)
	jobs := make(chan target)
	for range 8 {
		wg.Go(func() {
			for t := range jobs {
				var r resp
				for try := 0; try < 4; try++ {
					r = c.do(ctx, http.MethodPost, "/api/admin/"+t.kind+"/"+t.id+"/delete",
						map[string]any{"reason": "Limpieza de la prueba de carga"}, w)
					if r.Status != http.StatusTooManyRequests && r.Err == nil {
						break
					}
					time.Sleep(time.Second)
				}
				mu.Lock()
				switch r.Status {
				case http.StatusOK, http.StatusNotFound:
					deleted++
				default:
					failed = append(failed, r.summary())
				}
				mu.Unlock()
			}
		})
	}
	for _, t := range targets {
		jobs <- t
	}
	close(jobs)
	wg.Wait()
	if len(failed) > 0 {
		return deleted, fmt.Sprintf("%d no se pudieron eliminar por la API (ej.: %s); se borran igual en la base", len(failed), failed[0])
	}
	return deleted, ""
}

// dbChecks revisa en la base, ya sin carga, los topes y la unicidad de lo
// que creó la prueba. Devuelve un problema por línea.
func dbChecks(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	checks := []struct {
		what string
		sql  string
	}{
		{"lugares con más de 3 fotos", `SELECT s.slug || ': ' || count(*) FROM place_photos p JOIN stores s ON s.id = p.store_id
 WHERE s.id IN (` + sqlTestStores + `) GROUP BY s.slug HAVING count(*) > 3`},
		{"eventos con más de 3 fotos", `SELECT e.slug || ': ' || count(*) FROM event_photos p JOIN events e ON e.id = p.event_id
 WHERE e.id IN (` + sqlTestEvents + `) GROUP BY e.slug HAVING count(*) > 3`},
		{"personas con más de 20 lugares sin eliminar", `SELECT u.name || ': ' || count(*) FROM stores s JOIN users u ON u.id = s.created_by
 WHERE s.id IN (` + sqlTestStores + `) AND s.deleted_at IS NULL GROUP BY u.name HAVING count(*) > 20`},
		{"personas con más de 50 eventos sin eliminar", `SELECT u.name || ': ' || count(*) FROM events e JOIN users u ON u.id = e.owner_user_id
 WHERE e.id IN (` + sqlTestEvents + `) AND e.deleted_at IS NULL GROUP BY u.name HAVING count(*) > 50`},
		{"rutas repetidas entre lugares y eventos", `SELECT slug || ': ' || count(*) FROM (
   SELECT slug::text FROM stores UNION ALL SELECT slug::text FROM events) x
 WHERE slug IN (SELECT slug::text FROM stores WHERE id IN (` + sqlTestStores + `)
                UNION ALL SELECT slug::text FROM events WHERE id IN (` + sqlTestEvents + `))
 GROUP BY slug HAVING count(*) > 1`},
		{"lugares cuyo dueño no es quien lo creó", `SELECT s.slug FROM stores s WHERE s.id IN (` + sqlTestStores + `)
   AND (SELECT count(*) FROM memberships m WHERE m.store_id = s.id) <> 1
    OR s.id IN (` + sqlTestStores + `) AND NOT EXISTS (SELECT 1 FROM memberships m
       WHERE m.store_id = s.id AND m.user_id = s.created_by AND m.role = 'owner')`},
	}
	var out []string
	for _, ch := range checks {
		rows, err := pool.Query(ctx, ch.sql)
		if err != nil {
			return out, fmt.Errorf("%s: %w", ch.what, err)
		}
		var bad []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err == nil {
				bad = append(bad, s)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, fmt.Errorf("%s: %w", ch.what, err)
		}
		if len(bad) > 0 {
			ex := bad[0]
			out = append(out, fmt.Sprintf("%s: %d (ej.: %s)", ch.what, len(bad), ex))
		}
	}
	return out, nil
}

// testVisibility es, para cada ruta de la prueba, si debe verse en público
// según la base (N1.2: publicado, activo, no eliminado y con foto).
func testVisibility(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx, `
SELECT s.slug::text, s.status = 'published' AND s.is_active AND s.deleted_at IS NULL
       AND EXISTS (SELECT 1 FROM place_photos p WHERE p.store_id = s.id)
  FROM stores s WHERE s.id IN (`+sqlTestStores+`)
UNION ALL
SELECT e.slug::text, e.status = 'published' AND e.deleted_at IS NULL AND e.ends_at > now()
       AND EXISTS (SELECT 1 FROM event_photos p WHERE p.event_id = e.id)
  FROM events e WHERE e.id IN (`+sqlTestEvents+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var slug string
		var visible bool
		if err := rows.Scan(&slug, &visible); err != nil {
			return nil, err
		}
		out[slug] = visible
	}
	return out, rows.Err()
}
