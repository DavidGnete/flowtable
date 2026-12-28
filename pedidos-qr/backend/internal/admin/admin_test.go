package admin_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/admin"
	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/city"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
)

// Pruebas de N2.5 y de la parte de moderación de N2.7. Cada prueba crea sus
// propias personas, ciudad, lugares y eventos (rutas test-<uuid>) y los
// borra al terminar: la base de pruebas es compartida.

type env struct {
	t      *testing.T
	app    *pgxpool.Pool // como app_api, el rol de la API
	owner  *pgxpool.Pool
	router http.Handler
	media  *media.Store // fotos en una carpeta temporal
	admin  uuid.UUID    // persona de prueba administradora
	person uuid.UUID    // persona de prueba sin permisos de admin
	city   region
}

type region struct {
	id   uuid.UUID
	slug string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvMode(t, true)
}

// newEnvMode arma /api/admin como en cmd/api/routes.go (SameOrigin, Person y
// Admin) y /api/public con las rutas públicas reales de N1.
func newEnvMode(t *testing.T, devMode bool) *env {
	t.Helper()
	app := dbtest.AppPool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := media.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	resolver := func(ctx context.Context, id uuid.UUID) (auth.PersonIdentity, error) {
		return tenant.ResolveDevPerson(ctx, app, id)
	}
	router := httpx.NewRouter(log, app, func(r chi.Router) {
		r.Route("/public", func(r chi.Router) {
			city.NewAPI(app, log).Routes(r)
			media.PublicRoutes(r, store, log)
		})
		r.Route("/admin", func(r chi.Router) {
			r.Use(httpx.SameOrigin)
			r.Use(auth.Person(resolver, devMode, log))
			r.Use(auth.Admin)
			admin.Routes(r, app, log, store)
		})
	})
	e := &env{t: t, app: app, owner: dbtest.AdminPool(t), router: router, media: store}
	e.admin = e.user("Admin "+code(5), true)
	e.person = e.user("Persona "+code(5), false)
	e.city = e.newCity()
	return e
}

// ---- Datos ----

func testSlug() string { return "test-" + uuid.NewString() }

// code genera letras al azar (los códigos DANE de prueba usan letras: nunca
// chocan con los reales).
func code(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		b[i] = letters[k.Int64()]
	}
	return string(b)
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.owner.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", strings.Fields(sql)[0], err)
	}
}

func (e *env) cleanup(sql string, args ...any) {
	t := e.t
	t.Cleanup(func() {
		if _, err := e.owner.Exec(context.Background(), sql, args...); err != nil {
			t.Errorf("limpiar: %v", err)
		}
	})
}

func (e *env) user(name string, isAdmin bool) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	err := e.owner.QueryRow(context.Background(), `
		INSERT INTO users (email, name, password_hash, is_dev, is_platform_admin)
		VALUES ($1, $2, '!dev-no-login', true, $3) RETURNING id`,
		testSlug()+"@example.invalid", name, isAdmin).Scan(&id)
	if err != nil {
		e.t.Fatalf("insertar persona: %v", err)
	}
	// El registro (admin_actions) apunta a la persona: se borra primero.
	e.cleanup("DELETE FROM users WHERE id = $1", id)
	e.cleanup("DELETE FROM admin_actions WHERE admin_user_id = $1", id)
	return id
}

func (e *env) insertWithCode(n int, sql string, args ...any) uuid.UUID {
	e.t.Helper()
	for range 50 {
		var id uuid.UUID
		err := e.owner.QueryRow(context.Background(), sql, append([]any{code(n)}, args...)...).Scan(&id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "dane_code") {
			continue
		}
		if err != nil {
			e.t.Fatalf("insertar: %v", err)
		}
		return id
	}
	e.t.Fatal("no hubo código DANE libre")
	return uuid.Nil
}

func (e *env) newCity() region {
	e.t.Helper()
	dept := e.insertWithCode(2, `
		INSERT INTO departments (dane_code, name, slug, is_published)
		VALUES ($1, $2, $3, true) RETURNING id`, "Depto "+code(4), testSlug())
	e.cleanup("DELETE FROM departments WHERE id = $1", dept)
	c := region{slug: testSlug()}
	c.id = e.insertWithCode(5, `
		INSERT INTO cities (dane_code, department_id, name, slug, is_published)
		VALUES ($1, $2, $3, $4, true) RETURNING id`, dept, "Ciudad "+code(4), c.slug)
	e.cleanup("DELETE FROM cities WHERE id = $1", c.id)
	return c
}

type target struct {
	id   uuid.UUID
	slug string
	name string
}

// place crea un restaurante de la plataforma con photos fotos, creado por
// createdBy y con el menú digital encendido.
func (e *env) place(name, status string, photos int, createdBy *uuid.UUID) target {
	e.t.Helper()
	return e.placeOfType("restaurant", name, status, photos, createdBy)
}

// placeOfType es como place con otro tipo de place_types.
func (e *env) placeOfType(typ, name, status string, photos int, createdBy *uuid.UUID) target {
	e.t.Helper()
	p := target{slug: testSlug(), name: name}
	err := e.owner.QueryRow(context.Background(), `
		INSERT INTO stores (slug, name, city_id, place_type, description, address, status,
		                    published_at, created_by, menu_enabled)
		VALUES ($1, $2, $3, $6, 'Un lugar de prueba con descripción.', 'Calle 1 # 2-3',
		        $4::place_status, CASE WHEN $4::place_status = 'published' THEN now() END, $5, true)
		RETURNING id`,
		p.slug, p.name, e.city.id, status, createdBy, typ).Scan(&p.id)
	if err != nil {
		e.t.Fatalf("insertar lugar: %v", err)
	}
	e.cleanup("DELETE FROM stores WHERE id = $1", p.id)
	for i := range photos {
		e.exec(`INSERT INTO place_photos (store_id, image_key, position, alt) VALUES ($1, $2, $3, $4)`,
			p.id, "demo/pl-prueba.svg", i, "Foto de prueba")
	}
	return p
}

func (e *env) event(title, status string, photos int, owner *uuid.UUID) target {
	e.t.Helper()
	ev := target{slug: testSlug(), name: title}
	starts := time.Now().Add(72 * time.Hour)
	err := e.owner.QueryRow(context.Background(), `
		INSERT INTO events (city_id, owner_user_id, slug, title, description, starts_at, ends_at,
		                    address, status, published_at)
		VALUES ($1, $2, $3, $4, 'Evento de prueba con descripción.', $5, $6, 'Carrera 1 # 2-3',
		        $7::place_status, CASE WHEN $7::place_status = 'published' THEN now() END)
		RETURNING id`,
		e.city.id, owner, ev.slug, ev.name, starts, starts.Add(3*time.Hour), status).Scan(&ev.id)
	if err != nil {
		e.t.Fatalf("insertar evento: %v", err)
	}
	e.cleanup("DELETE FROM events WHERE id = $1", ev.id)
	for i := range photos {
		e.exec(`INSERT INTO event_photos (event_id, image_key, position, alt) VALUES ($1, $2, $3, $4)`,
			ev.id, "demo/pl-prueba.svg", i, "Foto del evento")
	}
	return ev
}

// ---- HTTP ----

func (e *env) do(method, path string, person uuid.UUID, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, "/api"+path, rd)
	req.RemoteAddr = "192.0.2.20:1234"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if person != uuid.Nil {
		req.Header.Set(auth.DevPersonHeader, person.String())
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("JSON: %v: %s", err, rec.Body.String())
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	body := decode[httpx.ErrorBody](t, rec)
	if rec.Code != status || body.Error.Code != code {
		t.Fatalf("= %d %q, want %d %s: %s", rec.Code, body.Error.Code, status, code, rec.Body.String())
	}
}

// act hace una acción como administradora y devuelve el item.
func (e *env) act(path string, body any) admin.Item {
	e.t.Helper()
	rec := e.do(http.MethodPost, "/admin"+path, e.admin, body)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("POST %s = %d: %s", path, rec.Code, rec.Body.String())
	}
	return decode[admin.Item](e.t, rec)
}

type itemsResp struct {
	Items []admin.Item
	Total int
}

func (e *env) items(query string) itemsResp {
	e.t.Helper()
	rec := e.do(http.MethodGet, "/admin/items?"+query, e.admin, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("GET items?%s = %d: %s", query, rec.Code, rec.Body.String())
	}
	return decode[itemsResp](e.t, rec)
}

// actions devuelve las acciones guardadas para el objetivo, en orden.
func (e *env) actions(id uuid.UUID) []string {
	e.t.Helper()
	rows, err := e.owner.Query(context.Background(), `
		SELECT target_kind || ':' || action || ':' || reason || ':' || (admin_user_id = $2)::text
		FROM admin_actions WHERE target_id = $1 ORDER BY created_at, id`, id, e.admin)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// public dice si slug se ve en público: su página, el listado de la ciudad
// y el sitemap. Las tres deben coincidir.
func (e *env) public(kind, slug string) bool {
	e.t.Helper()
	page := e.do(http.MethodGet, "/public/cities/"+e.city.slug+"/pages/"+slug, uuid.Nil, nil)
	if page.Code != http.StatusOK && page.Code != http.StatusNotFound {
		e.t.Fatalf("página %s = %d: %s", slug, page.Code, page.Body.String())
	}
	inPage := page.Code == http.StatusOK

	list := "/public/cities/" + e.city.slug + "/places?limit=48"
	if kind == admin.KindEvent {
		list = "/public/cities/" + e.city.slug + "/events?limit=48"
	}
	rec := e.do(http.MethodGet, list, uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("listado = %d: %s", rec.Code, rec.Body.String())
	}
	lists := decode[struct{ Places, Events []struct{ Slug string } }](e.t, rec)
	inList := slices.ContainsFunc(append(lists.Places, lists.Events...), func(c struct{ Slug string }) bool { return c.Slug == slug })

	rec = e.do(http.MethodGet, "/public/sitemap", uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("sitemap = %d", rec.Code)
	}
	sm := decode[struct{ Entries []struct{ Path string } }](e.t, rec)
	inSitemap := slices.ContainsFunc(sm.Entries, func(x struct{ Path string }) bool {
		return x.Path == "/"+e.city.slug+"/"+slug
	})

	if inPage != inList || inPage != inSitemap {
		e.t.Fatalf("%s: página %v, listado %v, sitemap %v: deben coincidir", slug, inPage, inList, inSitemap)
	}
	return inPage
}

// ---- Acceso ----

func TestAdminRequiresAdmin(t *testing.T) {
	e := newEnv(t)
	p := e.place("Lugar "+code(6), "published", 1, nil)

	wantError(t, e.do(http.MethodGet, "/admin/items", e.person, nil), http.StatusForbidden, "FORBIDDEN")
	wantError(t, e.do(http.MethodGet, "/admin/actions", e.person, nil), http.StatusForbidden, "FORBIDDEN")
	wantError(t, e.do(http.MethodPost, "/admin/places/"+p.id.String()+"/hide", e.person,
		map[string]string{"reason": "No"}), http.StatusForbidden, "FORBIDDEN")
	wantError(t, e.do(http.MethodGet, "/admin/items", uuid.Nil, nil), http.StatusUnauthorized, "NO_PERSON")
	wantError(t, e.do(http.MethodGet, "/admin/items", uuid.New(), nil), http.StatusUnauthorized, "NO_PERSON")

	if got := e.actions(p.id); len(got) != 0 {
		t.Fatalf("una persona sin permisos dejó acciones: %v", got)
	}
	if !e.public(admin.KindPlace, p.slug) {
		t.Fatal("el lugar debe seguir visible")
	}
}

func TestAdminWithoutDevModeIs401(t *testing.T) {
	e := newEnvMode(t, false)
	p := e.place("Lugar "+code(6), "published", 1, nil)
	wantError(t, e.do(http.MethodGet, "/admin/items", e.admin, nil), http.StatusUnauthorized, "UNAUTHENTICATED")
	wantError(t, e.do(http.MethodPost, "/admin/places/"+p.id.String()+"/delete", e.admin,
		map[string]string{"reason": "Prueba"}), http.StatusUnauthorized, "UNAUTHENTICATED")
	if got := e.actions(p.id); len(got) != 0 {
		t.Fatalf("sin modo dev no debe haber acciones: %v", got)
	}
}

// ---- Lugares ----

func TestHideAndUnhidePlace(t *testing.T) {
	e := newEnv(t)
	p := e.place("Lugar "+code(6), "published", 1, nil)
	if !e.public(admin.KindPlace, p.slug) {
		t.Fatal("antes de ocultarlo es público")
	}
	path := "/places/" + p.id.String()

	for _, reason := range []string{"", "   "} {
		wantError(t, e.do(http.MethodPost, "/admin"+path+"/hide", e.admin, map[string]string{"reason": reason}),
			http.StatusUnprocessableEntity, "REASON_REQUIRED")
	}
	wantError(t, e.do(http.MethodPost, "/admin"+path+"/hide", e.admin, map[string]string{"reason": strings.Repeat("a", 301)}),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if got := e.actions(p.id); len(got) != 0 {
		t.Fatalf("un intento inválido no deja acciones: %v", got)
	}

	it := e.act(path+"/hide", map[string]string{"reason": "  Fotos que no son del lugar  "})
	if it.Status != "suspended" || it.ModerationNote != "Fotos que no son del lugar" || it.Kind != admin.KindPlace {
		t.Fatalf("ocultar: %+v", it)
	}
	if e.public(admin.KindPlace, p.slug) {
		t.Fatal("un lugar oculto no se ve en público")
	}

	it = e.act(path+"/unhide", nil)
	if it.Status != "draft" || it.ModerationNote != "" {
		t.Fatalf("reactivar: %+v", it)
	}
	if e.public(admin.KindPlace, p.slug) {
		t.Fatal("reactivar lo deja en borrador: el dueño decide cuándo publicar")
	}
	wantError(t, e.do(http.MethodPost, "/admin"+path+"/unhide", e.admin, nil), http.StatusConflict, "NOT_HIDDEN")

	want := []string{"place:hide:Fotos que no son del lugar:true", "place:unhide::true"}
	if got := e.actions(p.id); !slices.Equal(got, want) {
		t.Fatalf("acciones = %v, want %v", got, want)
	}
}

func TestDeletePlace(t *testing.T) {
	e := newEnv(t)
	name := "Borrable " + code(8)
	p := e.place(name, "published", 2, nil)
	path := "/places/" + p.id.String()

	wantError(t, e.do(http.MethodPost, "/admin"+path+"/delete", e.admin, map[string]string{}),
		http.StatusUnprocessableEntity, "REASON_REQUIRED")
	it := e.act(path+"/delete", map[string]string{"reason": "Contenido falso"})
	if !it.Deleted || it.Status != "published" {
		t.Fatalf("eliminar: %+v", it)
	}
	if e.public(admin.KindPlace, p.slug) {
		t.Fatal("un lugar eliminado no se ve en público")
	}

	if got := e.items("kind=place&q=" + url.QueryEscape(name)); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("por defecto el listado no trae lo eliminado: %+v", got)
	}
	got := e.items("kind=place&deleted=true&q=" + url.QueryEscape(name))
	if got.Total != 1 || got.Items[0].ID != p.id || !got.Items[0].Deleted {
		t.Fatalf("deleted=true lo trae: %+v", got)
	}

	// Lo eliminado ya no se modera: 404.
	for _, op := range []string{"hide", "delete"} {
		wantError(t, e.do(http.MethodPost, "/admin"+path+"/"+op, e.admin, map[string]string{"reason": "Otra vez"}),
			http.StatusNotFound, "NOT_FOUND")
	}
	wantError(t, e.do(http.MethodPost, "/admin"+path+"/unhide", e.admin, nil), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodPost, "/admin"+path+"/menu", e.admin, map[string]bool{"enabled": true}),
		http.StatusNotFound, "NOT_FOUND")

	want := []string{"place:delete:Contenido falso:true"}
	if got := e.actions(p.id); !slices.Equal(got, want) {
		t.Fatalf("acciones = %v, want %v", got, want)
	}
}

func TestPlaceMenuSwitch(t *testing.T) {
	e := newEnv(t)
	p := e.place("Lugar "+code(6), "draft", 0, nil)
	path := "/places/" + p.id.String() + "/menu"

	wantError(t, e.do(http.MethodPost, "/admin"+path, e.admin, map[string]string{}),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if it := e.act(path, map[string]bool{"enabled": false}); it.MenuEnabled == nil || *it.MenuEnabled {
		t.Fatalf("apagar el menú: %+v", it)
	}
	if it := e.act(path, map[string]bool{"enabled": true}); it.MenuEnabled == nil || !*it.MenuEnabled {
		t.Fatalf("encender el menú: %+v", it)
	}
	want := []string{"place:menu_off::true", "place:menu_on::true"}
	if got := e.actions(p.id); !slices.Equal(got, want) {
		t.Fatalf("acciones = %v, want %v", got, want)
	}
}

func TestNotFound(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{
		"/places/" + uuid.NewString() + "/hide",
		"/events/" + uuid.NewString() + "/hide",
		"/places/no-es-un-id/hide",
	} {
		wantError(t, e.do(http.MethodPost, "/admin"+path, e.admin, map[string]string{"reason": "Prueba"}),
			http.StatusNotFound, "NOT_FOUND")
	}
	// Un local del menú digital sin ciudad no es un lugar de la plataforma.
	var id uuid.UUID
	if err := e.owner.QueryRow(context.Background(),
		`INSERT INTO stores (slug, name) VALUES ($1, 'Local sin ciudad') RETURNING id`, testSlug()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	e.cleanup("DELETE FROM stores WHERE id = $1", id)
	wantError(t, e.do(http.MethodPost, "/admin/places/"+id.String()+"/menu", e.admin, map[string]bool{"enabled": false}),
		http.StatusNotFound, "NOT_FOUND")
}

// ---- Eventos ----

func TestModerateEvent(t *testing.T) {
	e := newEnv(t)
	ev := e.event("Evento "+code(6), "published", 1, &e.person)
	if !e.public(admin.KindEvent, ev.slug) {
		t.Fatal("antes de ocultarlo es público")
	}
	path := "/events/" + ev.id.String()

	wantError(t, e.do(http.MethodPost, "/admin"+path+"/hide", e.admin, map[string]string{"reason": ""}),
		http.StatusUnprocessableEntity, "REASON_REQUIRED")
	it := e.act(path+"/hide", map[string]string{"reason": "Fecha engañosa"})
	if it.Status != "suspended" || it.ModerationNote != "Fecha engañosa" || it.Kind != admin.KindEvent || it.MenuEnabled != nil {
		t.Fatalf("ocultar: %+v", it)
	}
	if e.public(admin.KindEvent, ev.slug) {
		t.Fatal("un evento oculto no se ve en público")
	}
	it = e.act(path+"/unhide", nil)
	if it.Status != "draft" || it.ModerationNote != "" {
		t.Fatalf("reactivar: %+v", it)
	}

	// Publicado de nuevo (lo haría el dueño) y eliminado.
	e.exec(`UPDATE events SET status = 'published' WHERE id = $1`, ev.id)
	if !e.public(admin.KindEvent, ev.slug) {
		t.Fatal("publicado de nuevo es público")
	}
	it = e.act(path+"/delete", map[string]string{"reason": "Spam"})
	if !it.Deleted {
		t.Fatalf("eliminar: %+v", it)
	}
	if e.public(admin.KindEvent, ev.slug) {
		t.Fatal("un evento eliminado no se ve en público")
	}
	wantError(t, e.do(http.MethodPost, "/admin"+path+"/hide", e.admin, map[string]string{"reason": "x"}),
		http.StatusNotFound, "NOT_FOUND")
	// Los eventos no tienen menú digital.
	if rec := e.do(http.MethodPost, "/admin"+path+"/menu", e.admin, map[string]bool{"enabled": true}); rec.Code == http.StatusOK {
		t.Fatal("un evento no tiene interruptor de menú")
	}

	want := []string{"event:hide:Fecha engañosa:true", "event:unhide::true", "event:delete:Spam:true"}
	if got := e.actions(ev.id); !slices.Equal(got, want) {
		t.Fatalf("acciones = %v, want %v", got, want)
	}
}

// ---- Listado y registro ----

func TestItemsList(t *testing.T) {
	e := newEnv(t)
	tag := code(10)
	// updated_at lo pone la base (trigger): el segundo es el más reciente.
	old := e.place("Lista "+tag+" viejo", "draft", 1, &e.person)
	recent := e.place("Lista "+tag+" nuevo", "published", 0, nil)
	e.exec(`INSERT INTO memberships (store_id, user_id, role) VALUES ($1, $2, 'owner')`, recent.id, e.admin)

	got := e.items("kind=place&q=" + strings.ToUpper(tag))
	if got.Total != 2 || len(got.Items) != 2 {
		t.Fatalf("total = %d, items = %d", got.Total, len(got.Items))
	}
	first, second := got.Items[0], got.Items[1]
	if first.ID != recent.id || second.ID != old.id {
		t.Fatalf("lo más reciente primero: %s, %s", first.Name, second.Name)
	}
	if first.Photo != nil || first.PublishedAt == nil || first.MenuEnabled == nil {
		t.Fatalf("lugar reciente: %+v", first)
	}
	// La foto de un borrador también se ve (place_photos tiene RLS por lugar).
	if second.Photo == nil || second.Photo.Key != "demo/pl-prueba.svg" || second.PublishedAt != nil {
		t.Fatalf("lugar viejo: %+v", second)
	}
	if second.City.Slug != e.city.slug || second.PublicPath != "/"+e.city.slug+"/"+old.slug {
		t.Fatalf("ciudad y ruta: %+v", second)
	}
	// Dueño: quien lo creó; si no, el miembro owner.
	var personName, adminName string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT (SELECT name FROM users WHERE id = $1), (SELECT name FROM users WHERE id = $2)`,
		e.person, e.admin).Scan(&personName, &adminName); err != nil {
		t.Fatal(err)
	}
	if second.OwnerName != personName || first.OwnerName != adminName {
		t.Fatalf("dueños = %q y %q", second.OwnerName, first.OwnerName)
	}

	if got := e.items("kind=place&status=draft&q=" + tag); got.Total != 1 || got.Items[0].ID != old.id {
		t.Fatalf("filtro por estado: %+v", got)
	}
	if got := e.items("kind=place&limit=1&offset=1&q=" + tag); got.Total != 2 || len(got.Items) != 1 || got.Items[0].ID != old.id {
		t.Fatalf("paginación: %+v", got)
	}
	// Los comodines de la búsqueda son texto.
	if got := e.items("kind=place&q=" + tag + "%25"); got.Total != 0 {
		t.Fatalf("%% no es comodín: %+v", got)
	}

	// Eventos: un borrador de otra persona se ve (WithPerson de admin).
	ev := e.event("Lista "+tag+" evento", "draft", 1, &e.person)
	got = e.items("kind=event&q=" + tag)
	if got.Total != 1 || got.Items[0].ID != ev.id {
		t.Fatalf("eventos: %+v", got)
	}
	if it := got.Items[0]; it.Kind != admin.KindEvent || it.Photo == nil || it.OwnerName != personName || it.MenuEnabled != nil {
		t.Fatalf("evento: %+v", it)
	}

	for _, q := range []string{"kind=otro", "status=borrado", "deleted=si", "limit=0", "limit=101", "offset=-1",
		"q=" + strings.Repeat("a", 101)} {
		wantError(t, e.do(http.MethodGet, "/admin/items?"+q, e.admin, nil), http.StatusBadRequest, "INVALID_REQUEST")
	}
}

func TestActionsLog(t *testing.T) {
	e := newEnv(t)
	p := e.place("Registro "+code(6), "published", 1, nil)
	ev := e.event("Registro "+code(6), "published", 1, nil)
	e.act("/places/"+p.id.String()+"/hide", map[string]string{"reason": "Uno"})
	e.act("/events/"+ev.id.String()+"/hide", map[string]string{"reason": "Dos"})

	rec := e.do(http.MethodGet, "/admin/actions?limit=200", e.admin, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("actions = %d: %s", rec.Code, rec.Body.String())
	}
	got := decode[struct{ Actions []admin.Action }](t, rec)
	var mine []admin.Action
	for _, a := range got.Actions {
		if a.TargetID == p.id || a.TargetID == ev.id {
			mine = append(mine, a)
		}
	}
	if len(mine) != 2 {
		t.Fatalf("acciones propias = %d", len(mine))
	}
	// Lo más nuevo primero: el evento se ocultó después.
	if mine[0].TargetID != ev.id || mine[0].Kind != admin.KindEvent || mine[0].TargetName != ev.name ||
		mine[0].Reason != "Dos" || mine[0].Action != "hide" || mine[0].PublicPath != "/"+e.city.slug+"/"+ev.slug {
		t.Fatalf("acción del evento: %+v", mine[0])
	}
	if mine[1].TargetID != p.id || mine[1].TargetName != p.name || mine[1].AdminName == "" {
		t.Fatalf("acción del lugar: %+v", mine[1])
	}
	wantError(t, e.do(http.MethodGet, "/admin/actions?limit=0", e.admin, nil), http.StatusBadRequest, "INVALID_REQUEST")
}

// ---- Menú digital ----

// Decisión del usuario: eliminar un restaurante también elimina su menú QR.
func TestDeleteRestaurantStopsQR(t *testing.T) {
	e := newEnv(t)
	p := e.place("Restaurante "+code(6), "published", 1, nil)
	token := tenant.NewToken()
	e.exec(`INSERT INTO service_points (store_id, label, qr_token) VALUES ($1, 'Mesa 1', $2)`, p.id, token)

	got, err := tenant.ResolveQR(context.Background(), e.app, token)
	if err != nil || got.StoreID != p.id {
		t.Fatalf("antes de eliminarlo el QR atiende: %+v, %v", got, err)
	}

	it := e.act("/places/"+p.id.String()+"/delete", map[string]string{"reason": "Cerró"})
	if !it.Deleted || it.MenuEnabled == nil || *it.MenuEnabled {
		t.Fatalf("eliminar apaga el menú: %+v", it)
	}
	if _, err := tenant.ResolveQR(context.Background(), e.app, token); !errors.Is(err, tenant.ErrNotFound) {
		t.Fatalf("después de eliminarlo el QR no atiende: %v", err)
	}
	var menu bool
	if err := e.owner.QueryRow(context.Background(), `SELECT menu_enabled FROM stores WHERE id = $1`, p.id).Scan(&menu); err != nil || menu {
		t.Fatalf("menu_enabled = %v, %v; want false", menu, err)
	}
	// Una sola fila en el registro: la de eliminar.
	if got := e.actions(p.id); !slices.Equal(got, []string{"place:delete:Cerró:true"}) {
		t.Fatalf("acciones = %v", got)
	}
}

func TestMenuSupportFromPlaceType(t *testing.T) {
	e := newEnv(t)
	tag := code(10)
	rest := e.placeOfType("restaurant", "Menu "+tag+" restaurante", "draft", 0, nil)
	hotel := e.placeOfType("hotel", "Menu "+tag+" hotel", "draft", 0, nil)

	got := e.items("kind=place&q=" + tag)
	byID := map[uuid.UUID]admin.Item{}
	for _, it := range got.Items {
		byID[it.ID] = it
	}
	r, h := byID[rest.id], byID[hotel.id]
	if r.SupportsMenu == nil || !*r.SupportsMenu || r.MenuEnabled == nil || !*r.MenuEnabled {
		t.Fatalf("restaurante: supportsMenu y menuEnabled true: %+v", r)
	}
	if h.SupportsMenu == nil || *h.SupportsMenu || h.MenuEnabled != nil {
		t.Fatalf("hotel: supportsMenu false y sin menuEnabled: %+v", h)
	}
	// En JSON: el hotel no trae menuEnabled.
	rec := e.do(http.MethodGet, "/admin/items?kind=place&q="+tag, e.admin, nil)
	raw := decode[struct{ Items []map[string]any }](t, rec)
	for _, it := range raw.Items {
		_, hasMenu := it["menuEnabled"]
		if _, ok := it["supportsMenu"]; !ok || hasMenu != (it["id"] == rest.id.String()) {
			t.Errorf("campos de menú: %v", it)
		}
	}

	wantError(t, e.do(http.MethodPost, "/admin/places/"+hotel.id.String()+"/menu", e.admin, map[string]bool{"enabled": true}),
		http.StatusConflict, "MENU_NOT_SUPPORTED")
	if got := e.actions(hotel.id); len(got) != 0 {
		t.Fatalf("un intento rechazado no deja acciones: %v", got)
	}

	// Los eventos no traen ninguno de los dos.
	e.event("Menu "+tag+" evento", "draft", 0, nil)
	rec = e.do(http.MethodGet, "/admin/items?kind=event&q="+tag, e.admin, nil)
	raw = decode[struct{ Items []map[string]any }](t, rec)
	if len(raw.Items) != 1 {
		t.Fatalf("eventos = %d", len(raw.Items))
	}
	for _, k := range []string{"supportsMenu", "menuEnabled"} {
		if _, ok := raw.Items[0][k]; ok {
			t.Errorf("un evento no trae %s", k)
		}
	}
}

// ---- Archivos de fotos (N2.8) ----

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 24, 16))
	for i := range img.Pix {
		img.Pix[i] = uint8(i % 251)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// imageStatus pide la foto por su URL pública.
func (e *env) imageStatus(key string) int {
	e.t.Helper()
	return e.do(http.MethodGet, "/public/images/"+key, uuid.Nil, nil).Code
}

func TestDeleteRemovesPhotoFiles(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	// Lugar con dos fotos reales y una de demo; además, una foto de producto
	// del mismo local (misma carpeta stores/<id>/) que no se debe tocar.
	p := e.place("Fotos "+code(6), "published", 0, nil)
	var placeKeys []string
	for i := range 2 {
		key, err := e.media.SavePlaceImage(ctx, p.id, pngBytes(t))
		if err != nil {
			t.Fatal(err)
		}
		placeKeys = append(placeKeys, key)
		e.exec(`INSERT INTO place_photos (store_id, image_key, position) VALUES ($1, $2, $3)`, p.id, key, i)
	}
	e.exec(`INSERT INTO place_photos (store_id, image_key, position) VALUES ($1, 'demo/pl-prueba.svg', 5)`, p.id)
	product, err := e.media.Save(p.id, pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}

	ev := e.event("Fotos "+code(6), "published", 0, nil)
	eventKey, err := e.media.SaveEventImage(ctx, ev.id, pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO event_photos (event_id, image_key, position) VALUES ($1, $2, 0)`, ev.id, eventKey)

	for _, key := range append(placeKeys, eventKey, product) {
		if c := e.imageStatus(key); c != http.StatusOK {
			t.Fatalf("antes de eliminar, %s = %d", key, c)
		}
	}

	if it := e.act("/places/"+p.id.String()+"/delete", map[string]string{"reason": "Prueba"}); !it.Deleted || it.Photo != nil {
		t.Fatalf("lugar eliminado: %+v", it)
	}
	if it := e.act("/events/"+ev.id.String()+"/delete", map[string]string{"reason": "Prueba"}); !it.Deleted || it.Photo != nil {
		t.Fatalf("evento eliminado: %+v", it)
	}

	for _, key := range append(placeKeys, eventKey) {
		if c := e.imageStatus(key); c != http.StatusNotFound {
			t.Errorf("después de eliminar, %s = %d, want 404", key, c)
		}
	}
	if c := e.imageStatus(product); c != http.StatusOK {
		t.Errorf("la foto del producto no se toca: %d", c)
	}
}

func TestReasonRejectsBidi(t *testing.T) {
	e := newEnv(t)
	p := e.place("Bidi "+code(6), "published", 1, nil)
	ev := e.event("Bidi "+code(6), "published", 1, nil)
	for _, path := range []string{
		"/places/" + p.id.String() + "/hide",
		"/places/" + p.id.String() + "/delete",
		"/events/" + ev.id.String() + "/hide",
	} {
		for _, reason := range []string{"abc\u202Efdp", "dos\nlíneas", "nul\x00"} {
			wantError(t, e.do(http.MethodPost, "/admin"+path, e.admin, map[string]string{"reason": reason}),
				http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		}
	}
	if got := append(e.actions(p.id), e.actions(ev.id)...); len(got) != 0 {
		t.Fatalf("un motivo inválido no deja acciones: %v", got)
	}
}

// Hallazgo B1 (qa-ataque): un NUL en la búsqueda llegaba a PostgreSQL y
// respondía 500. El NUL es UTF-8 válido: ahora se rechaza con 400.
func TestItemsSearchRejectsNUL(t *testing.T) {
	e := newEnv(t)
	for _, q := range []string{"%00", "Lugar%00", "%FF"} {
		wantError(t, e.do(http.MethodGet, "/admin/items?q="+q, e.admin, nil), http.StatusBadRequest, "INVALID_REQUEST")
		wantError(t, e.do(http.MethodGet, "/admin/items?kind=event&q="+q, e.admin, nil), http.StatusBadRequest, "INVALID_REQUEST")
	}
	// Comodines y comillas siguen siendo búsquedas normales.
	e.items("q=" + "%25%27%20OR%201%3D1")
}
