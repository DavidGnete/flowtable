package city_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/city"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/platform/httpx"
)

// Pruebas obligatorias de N1.7 (backend). Cada prueba crea sus propios
// departamentos, ciudades, lugares y eventos con rutas test-<uuid>, y los
// borra al terminar: la base de pruebas es compartida.

type fixture struct {
	t      *testing.T
	admin  *pgxpool.Pool
	router http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixtureWithClock(t, nil)
}

func newFixtureWithClock(t *testing.T, now func() time.Time) *fixture {
	t.Helper()
	app := dbtest.AppPool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	api := city.NewAPI(app, log)
	if now != nil {
		api.WithClock(now)
	}
	router := httpx.NewRouter(log, app, func(r chi.Router) {
		r.Route("/public", api.Routes)
	})
	return &fixture{t: t, admin: dbtest.AdminPool(t), router: router}
}

// ---- Datos ----

func testSlug() string { return "test-" + uuid.NewString() }

// randomCode genera un código DANE de prueba con letras: los reales son
// dígitos, así nunca choca con los datos de ejemplo.
func randomCode(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		b[i] = letters[k.Int64()]
	}
	return string(b)
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.admin.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%s: %v", strings.Fields(sql)[0], err)
	}
}

func (f *fixture) cleanup(sql string, id uuid.UUID) {
	t := f.t
	t.Cleanup(func() {
		if _, err := f.admin.Exec(context.Background(), sql, id); err != nil {
			t.Errorf("limpiar: %v", err)
		}
	})
}

// insertWithCode reintenta con otro código DANE si el elegido ya existe.
func (f *fixture) insertWithCode(n int, sql string, args ...any) uuid.UUID {
	f.t.Helper()
	for range 50 {
		var id uuid.UUID
		err := f.admin.QueryRow(context.Background(), sql, append([]any{randomCode(n)}, args...)...).Scan(&id)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "dane_code") {
			continue
		}
		if err != nil {
			f.t.Fatalf("insertar: %v", err)
		}
		return id
	}
	f.t.Fatal("no hubo código DANE libre")
	return uuid.Nil
}

type region struct {
	id   uuid.UUID
	slug string
	name string
}

func (f *fixture) department(published bool) region {
	f.t.Helper()
	r := region{slug: testSlug(), name: "Depto " + randomCode(4)}
	r.id = f.insertWithCode(2, `
		INSERT INTO departments (dane_code, name, slug, summary, is_published)
		VALUES ($1, $2, $3, 'Departamento de prueba.', $4) RETURNING id`,
		r.name, r.slug, published)
	f.cleanup("DELETE FROM departments WHERE id = $1", r.id)
	return r
}

func (f *fixture) city(dept region, published bool) region {
	f.t.Helper()
	r := region{slug: testSlug(), name: "Ciudad " + randomCode(4)}
	r.id = f.insertWithCode(5, `
		INSERT INTO cities (dane_code, department_id, name, slug, summary, cover_key, lat, lng, is_published)
		VALUES ($1, $2, $3, $4, 'Un pueblo de prueba.', 'demo/pl-prueba.svg', 6.2442, -75.5812, $5) RETURNING id`,
		dept.id, r.name, r.slug, published)
	f.cleanup("DELETE FROM cities WHERE id = $1", r.id)
	return r
}

type placeOpts struct {
	typ      string // slug de place_types
	status   string
	inactive bool
	photos   int
	limits   string
	example  bool
}

type row struct {
	id   uuid.UUID
	slug string
	name string
}

func (f *fixture) place(c region, o placeOpts) row {
	f.t.Helper()
	if o.typ == "" {
		o.typ = "restaurant"
	}
	if o.status == "" {
		o.status = "published"
	}
	if o.limits == "" {
		o.limits = `{"photos": 3}`
	}
	p := row{slug: testSlug(), name: "Lugar " + randomCode(5)}
	err := f.admin.QueryRow(context.Background(), `
		INSERT INTO stores (slug, name, business_type, city_id, place_type, description,
		                    address, lat, lng, page_color, status, published_at, is_active,
		                    is_example, limits)
		VALUES ($1, $2, 'other', $3, $4, 'Un lugar de prueba con una descripción corta.',
		        'Calle 10 # 40-20', 6.2100, -75.5700, 'wine', $5::place_status,
		        CASE WHEN $5::place_status = 'published' THEN now() END, $6, $7, $8::jsonb)
		RETURNING id`,
		p.slug, p.name, c.id, o.typ, o.status, !o.inactive, o.example, o.limits).Scan(&p.id)
	if err != nil {
		f.t.Fatalf("insertar lugar: %v", err)
	}
	f.cleanup("DELETE FROM stores WHERE id = $1", p.id)
	// Posiciones al revés del orden de inserción, para probar el orden.
	for i := range o.photos {
		f.exec(`INSERT INTO place_photos (store_id, image_key, position, alt) VALUES ($1, $2, $3, $4)`,
			p.id, fmt.Sprintf("demo/pl-foto-%d.svg", i), o.photos-i, fmt.Sprintf("Foto %d", i))
	}
	return p
}

type eventOpts struct {
	starts, ends time.Time
	status       string
	photos       int
	storeID      *uuid.UUID
}

func (f *fixture) event(c region, o eventOpts) row {
	f.t.Helper()
	if o.status == "" {
		o.status = "published"
	}
	if o.starts.IsZero() {
		o.starts = time.Now().Add(72 * time.Hour)
	}
	if o.ends.IsZero() {
		o.ends = o.starts.Add(3 * time.Hour)
	}
	e := row{slug: testSlug(), name: "Evento " + randomCode(5)}
	err := f.admin.QueryRow(context.Background(), `
		INSERT INTO events (city_id, store_id, slug, title, description, host_name, starts_at, ends_at,
		                    venue_name, address, status, published_at)
		VALUES ($1, $2, $3, $4, 'Evento de prueba.', 'Colectivo Ficticio', $5, $6, 'Parque Central',
		        'Carrera 1 # 2-3', $7::place_status, now())
		RETURNING id`,
		c.id, o.storeID, e.slug, e.name, o.starts, o.ends, o.status).Scan(&e.id)
	if err != nil {
		f.t.Fatalf("insertar evento: %v", err)
	}
	f.cleanup("DELETE FROM events WHERE id = $1", e.id)
	for i := range o.photos {
		f.exec(`INSERT INTO event_photos (event_id, image_key, position) VALUES ($1, $2, $3)`,
			e.id, fmt.Sprintf("demo/pl-evento-%d.svg", i), i)
	}
	return e
}

// ---- HTTP ----

func (f *fixture) get(path string) *httptest.ResponseRecorder {
	f.t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/public"+path, nil)
	req.RemoteAddr = "192.0.2.10:1234"
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) getJSON(path string, out any) {
	f.t.Helper()
	rec := f.get(path)
	if rec.Code != http.StatusOK {
		f.t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=60" {
		f.t.Errorf("GET %s: Cache-Control = %q", path, cc)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		f.t.Fatalf("GET %s: %v", path, err)
	}
}

func (f *fixture) expect404(path, code string) {
	f.t.Helper()
	rec := f.get(path)
	var body httpx.ErrorBody
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusNotFound || body.Error.Code != code {
		f.t.Errorf("GET %s = %d %q, want 404 %s", path, rec.Code, body.Error.Code, code)
	}
}

// Formas de respuesta (solo lo que revisan las pruebas).
type photo struct{ Key, Alt string }

type card struct {
	Slug       string
	Name       string
	Title      string
	Photo      photo
	Type       struct{ Slug, PathSegment string }
	City       struct{ Slug string }
	OpenStatus struct {
		State    string
		ClosesAt *string
		OpensAt  *struct {
			Weekday int
			Time    string
		}
	}
}

type listResp struct {
	Places []card
	Events []card
	Total  int
}

type pageResp struct {
	Kind  string
	Place *struct {
		card
		Photos      []photo
		Hours       []struct{ Weekday int }
		SpecialDays []struct{ Day string }
		Timezone    string
	}
	Event *struct {
		card
		Photos []photo
		Ended  bool
		Place  *struct{ Slug, Name string }
	}
}

func slugs(cards []card) []string {
	out := make([]string, len(cards))
	for i, c := range cards {
		out[i] = c.Slug
	}
	return out
}

// ---- Pruebas ----

func TestUnpublishedRegionsAre404(t *testing.T) {
	f := newFixture(t)

	pub := f.department(true)
	hidden := f.city(pub, false)
	f.place(hidden, placeOpts{photos: 1})
	f.expect404("/regions/"+hidden.slug, "REGION_NOT_FOUND")
	f.expect404("/cities/"+hidden.slug+"/places", "REGION_NOT_FOUND")
	f.expect404("/cities/"+hidden.slug+"/events", "REGION_NOT_FOUND")

	// Un departamento publicado cuya única ciudad no está publicada.
	f.expect404("/regions/"+pub.slug, "REGION_NOT_FOUND")
	// Un departamento sin publicar, aunque tenga ciudades publicadas.
	unpubDept := f.department(false)
	f.city(unpubDept, true)
	f.expect404("/regions/"+unpubDept.slug, "REGION_NOT_FOUND")

	f.expect404("/regions/no-existe-"+randomCode(6), "REGION_NOT_FOUND")
	f.expect404("/regions/no%20es%20ruta", "REGION_NOT_FOUND")

	var regions struct {
		Cities      []struct{ Slug string }
		Departments []struct{ Slug string }
	}
	f.getJSON("/regions", &regions)
	for _, c := range regions.Cities {
		if c.Slug == hidden.slug {
			t.Error("/regions lista una ciudad sin publicar")
		}
	}
	for _, d := range regions.Departments {
		if d.Slug == pub.slug || d.Slug == unpubDept.slug {
			t.Errorf("/regions lista el departamento no visible %s", d.Slug)
		}
	}
}

func TestNewTownIsPublishedWithDataOnly(t *testing.T) {
	f := newFixture(t)
	dept := f.department(true)
	town := f.city(dept, true)
	hotel := f.place(town, placeOpts{typ: "hotel", photos: 2})

	var region struct {
		Kind string
		City struct {
			Slug       string
			CoverKey   *string
			Department struct{ Slug, Name string }
			Lat, Lng   *float64
		}
		PlaceTypes []struct {
			Slug  string
			Count int
		}
		EventCount int
	}
	f.getJSON("/regions/"+town.slug, &region)
	if region.Kind != "city" || region.City.Slug != town.slug || region.City.Department.Slug != dept.slug {
		t.Fatalf("region = %+v", region)
	}
	if region.City.Lat == nil || *region.City.Lat != 6.2442 || region.City.CoverKey == nil {
		t.Errorf("ciudad = %+v", region.City)
	}
	if len(region.PlaceTypes) < 3 {
		t.Fatalf("placeTypes trae todos los tipos: %+v", region.PlaceTypes)
	}
	for _, pt := range region.PlaceTypes {
		want := 0
		if pt.Slug == "hotel" {
			want = 1
		}
		if pt.Count != want {
			t.Errorf("tipo %s: count = %d, want %d", pt.Slug, pt.Count, want)
		}
	}

	var list listResp
	f.getJSON("/cities/"+town.slug+"/places", &list)
	if list.Total != 1 || !slices.Equal(slugs(list.Places), []string{hotel.slug}) {
		t.Fatalf("places = %+v", list)
	}
	f.getJSON("/cities/"+town.slug+"/places?type=hoteles", &list)
	if list.Total != 1 || list.Places[0].Type.PathSegment != "hoteles" || list.Places[0].City.Slug != town.slug {
		t.Fatalf("places?type=hoteles = %+v", list)
	}
	f.getJSON("/cities/"+town.slug+"/places?type=restaurantes", &list)
	if list.Total != 0 || len(list.Places) != 0 {
		t.Fatalf("places?type=restaurantes = %+v", list)
	}
	f.expect404("/cities/"+town.slug+"/places?type=naves-espaciales", "REGION_NOT_FOUND")

	var page pageResp
	f.getJSON("/cities/"+town.slug+"/pages/"+hotel.slug, &page)
	if page.Kind != "place" || page.Place == nil || page.Place.Name != hotel.name {
		t.Fatalf("page = %+v", page)
	}

	// El departamento ya es visible y lista su ciudad.
	var deptResp struct {
		Kind   string
		Cities []struct{ Slug string }
	}
	f.getJSON("/regions/"+dept.slug, &deptResp)
	if deptResp.Kind != "department" || len(deptResp.Cities) != 1 || deptResp.Cities[0].Slug != town.slug {
		t.Fatalf("departamento = %+v", deptResp)
	}
}

func TestHiddenPlacesAreNotListedNorServed(t *testing.T) {
	f := newFixture(t)
	dept := f.department(true)
	c := f.city(dept, true)
	other := f.city(dept, true)
	hiddenCity := f.city(dept, false)

	visible := f.place(c, placeOpts{photos: 1})
	hidden := map[string]row{
		"draft":       f.place(c, placeOpts{status: "draft", photos: 1}),
		"in_review":   f.place(c, placeOpts{status: "in_review", photos: 1}),
		"suspended":   f.place(c, placeOpts{status: "suspended", photos: 1}),
		"inactive":    f.place(c, placeOpts{inactive: true, photos: 1}),
		"no photos":   f.place(c, placeOpts{photos: 0}),
		"hidden city": f.place(hiddenCity, placeOpts{photos: 1}),
		"other city":  f.place(other, placeOpts{photos: 1}),
	}

	var list listResp
	f.getJSON("/cities/"+c.slug+"/places?limit=48", &list)
	if list.Total != 1 || !slices.Equal(slugs(list.Places), []string{visible.slug}) {
		t.Fatalf("listado = %v (total %d), want solo %s", slugs(list.Places), list.Total, visible.slug)
	}

	var region struct {
		PlaceTypes []struct {
			Slug  string
			Count int
		}
	}
	f.getJSON("/regions/"+c.slug, &region)
	for _, pt := range region.PlaceTypes {
		if (pt.Slug == "restaurant" && pt.Count != 1) || (pt.Slug != "restaurant" && pt.Count != 0) {
			t.Errorf("count %s = %d", pt.Slug, pt.Count)
		}
	}

	var discover struct {
		PlaceGroups []struct{ Places []card }
	}
	f.getJSON("/discover?limit=24", &discover)
	var discovered []string
	for _, g := range discover.PlaceGroups {
		discovered = append(discovered, slugs(g.Places)...)
	}

	for name, p := range hidden {
		// Pedido en la ciudad c: la suya o, para "other city", la equivocada.
		f.expect404("/cities/"+c.slug+"/pages/"+p.slug, "PAGE_NOT_FOUND")
		if name != "other city" && slices.Contains(discovered, p.slug) {
			t.Errorf("/discover muestra %s", name)
		}
	}
	f.expect404("/cities/"+hiddenCity.slug+"/pages/"+hidden["hidden city"].slug, "REGION_NOT_FOUND")

	// El lugar de otra ciudad sí se ve en la suya, y el visible en la suya.
	var page pageResp
	f.getJSON("/cities/"+other.slug+"/pages/"+hidden["other city"].slug, &page)
	if page.Kind != "place" {
		t.Fatalf("page = %+v", page)
	}
	f.getJSON("/cities/"+c.slug+"/pages/"+visible.slug, &page)
	if page.Kind != "place" {
		t.Fatalf("page = %+v", page)
	}
}

func TestPhotoCap(t *testing.T) {
	f := newFixture(t)
	dept := f.department(true)
	c := f.city(dept, true)

	cases := []struct {
		name   string
		stored int
		limits string
		want   int
	}{
		{"5 guardadas y límite 3", 5, `{"photos": 3}`, 3},
		{"5 guardadas y límite 10", 5, `{"photos": 10}`, 3},
		{"límite 1", 3, `{"photos": 1}`, 1},
		{"límite 2 con 1 foto", 1, `{"photos": 2}`, 1},
	}
	for _, tc := range cases {
		p := f.place(c, placeOpts{photos: tc.stored, limits: tc.limits})
		var page pageResp
		f.getJSON("/cities/"+c.slug+"/pages/"+p.slug, &page)
		if got := len(page.Place.Photos); got != tc.want {
			t.Errorf("%s: fotos = %d, want %d", tc.name, got, tc.want)
			continue
		}
		// Orden por position: la última insertada tiene la posición más baja.
		if first := fmt.Sprintf("demo/pl-foto-%d.svg", tc.stored-1); page.Place.Photos[0].Key != first || page.Place.Photo.Key != first {
			t.Errorf("%s: primera foto = %q / tarjeta %q, want %q", tc.name, page.Place.Photos[0].Key, page.Place.Photo.Key, first)
		}
	}

	// Los eventos tienen el mismo tope.
	e := f.event(c, eventOpts{photos: 5})
	f.exec(`UPDATE events SET limits = '{"photos": 10}' WHERE id = $1`, e.id)
	var page pageResp
	f.getJSON("/cities/"+c.slug+"/pages/"+e.slug, &page)
	if page.Kind != "event" || len(page.Event.Photos) != 3 {
		t.Fatalf("evento con límite 10: %+v", page.Event)
	}
	f.exec(`UPDATE events SET limits = '{"photos": 1}' WHERE id = $1`, e.id)
	f.getJSON("/cities/"+c.slug+"/pages/"+e.slug, &page)
	if len(page.Event.Photos) != 1 {
		t.Fatalf("evento con límite 1: %d fotos", len(page.Event.Photos))
	}
}

func TestReservedRoutesAreRejected(t *testing.T) {
	f := newFixture(t)
	dept := f.department(true)
	c := f.city(dept, true)
	ctx := context.Background()

	for _, slug := range []string{"panel", "descubrir"} {
		_, err := f.admin.Exec(ctx, `
			INSERT INTO cities (dane_code, department_id, name, slug) VALUES ($1, $2, 'Reservada', $3)`,
			randomCode(5), dept.id, slug)
		if err == nil {
			f.exec("DELETE FROM cities WHERE slug = $1 AND department_id = $2", slug, dept.id)
			t.Errorf("se aceptó una ciudad llamada %q", slug)
		}
	}
	// Una ciudad no puede usar la ruta de un departamento.
	if _, err := f.admin.Exec(ctx, `
		INSERT INTO cities (dane_code, department_id, name, slug) VALUES ($1, $2, 'Choque', $3)`,
		randomCode(5), dept.id, dept.slug); err == nil {
		f.exec("DELETE FROM cities WHERE slug = $1 AND department_id = $2", dept.slug, dept.id)
		t.Error("se aceptó una ciudad con la ruta de un departamento")
	}

	for _, slug := range []string{"eventos", "hoteles"} {
		_, err := f.admin.Exec(ctx, `
			INSERT INTO stores (slug, name, city_id, place_type) VALUES ($1, 'Reservado', $2, 'restaurant')`,
			slug, c.id)
		if err == nil {
			f.exec("DELETE FROM stores WHERE slug = $1 AND city_id = $2", slug, c.id)
			t.Errorf("se aceptó un lugar llamado %q", slug)
		}
	}

	p := f.place(c, placeOpts{photos: 1})
	if _, err := f.admin.Exec(ctx, `
		INSERT INTO events (city_id, slug, title, starts_at, ends_at)
		VALUES ($1, $2, 'Choque', now(), now() + interval '1 hour')`, c.id, p.slug); err == nil {
		f.exec("DELETE FROM events WHERE slug = $1 AND city_id = $2", p.slug, c.id)
		t.Error("se aceptó un evento con la ruta de un lugar")
	}
}

func TestEvents(t *testing.T) {
	f := newFixture(t)
	dept := f.department(true)
	c := f.city(dept, true)
	other := f.city(dept, true)
	venue := f.place(c, placeOpts{photos: 1})
	hiddenVenue := f.place(c, placeOpts{photos: 0})
	now := time.Now()

	later := f.event(c, eventOpts{starts: now.Add(20 * 24 * time.Hour), photos: 1})
	soon := f.event(c, eventOpts{starts: now.Add(5 * 24 * time.Hour), photos: 1, storeID: &venue.id})
	running := f.event(c, eventOpts{starts: now.Add(-time.Hour), ends: now.Add(time.Hour), photos: 1, storeID: &hiddenVenue.id})
	ended := f.event(c, eventOpts{starts: now.Add(-48 * time.Hour), ends: now.Add(-45 * time.Hour), photos: 1})
	draft := f.event(c, eventOpts{status: "draft", photos: 1})
	noPhoto := f.event(c, eventOpts{photos: 0})
	elsewhere := f.event(other, eventOpts{photos: 1})

	var list listResp
	f.getJSON("/cities/"+c.slug+"/events", &list)
	if want := []string{running.slug, soon.slug, later.slug}; !slices.Equal(slugs(list.Events), want) || list.Total != 3 {
		t.Fatalf("eventos = %v (total %d), want %v por fecha", slugs(list.Events), list.Total, want)
	}
	var region struct{ EventCount int }
	f.getJSON("/regions/"+c.slug, &region)
	if region.EventCount != 3 {
		t.Errorf("eventCount = %d, want 3", region.EventCount)
	}

	var page pageResp
	f.getJSON("/cities/"+c.slug+"/pages/"+ended.slug, &page)
	if page.Kind != "event" || page.Event == nil || !page.Event.Ended {
		t.Fatalf("el evento terminado responde con ended: true: %+v", page.Event)
	}
	f.getJSON("/cities/"+c.slug+"/pages/"+soon.slug, &page)
	if page.Event.Ended || page.Event.Place == nil || page.Event.Place.Slug != venue.slug {
		t.Fatalf("evento con lugar visible: %+v", page.Event)
	}
	f.getJSON("/cities/"+c.slug+"/pages/"+running.slug, &page)
	if page.Event.Ended || page.Event.Place != nil {
		t.Fatalf("el lugar sin fotos no se enlaza: %+v", page.Event)
	}

	for _, e := range []row{draft, noPhoto, elsewhere} {
		f.expect404("/cities/"+c.slug+"/pages/"+e.slug, "PAGE_NOT_FOUND")
	}
	f.getJSON("/cities/"+other.slug+"/pages/"+elsewhere.slug, &page)
	if page.Kind != "event" {
		t.Fatalf("el evento se ve en su ciudad: %+v", page)
	}
}

func TestOpenStatusFromAPI(t *testing.T) {
	bogota, err := time.LoadLocation("America/Bogota")
	if err != nil {
		t.Fatal(err)
	}
	// Miércoles 6 de enero de 2027, 13:00 en Bogotá.
	now := time.Date(2027, 1, 6, 13, 0, 0, 0, bogota)
	f := newFixtureWithClock(t, func() time.Time { return now })
	dept := f.department(true)
	c := f.city(dept, true)

	open := f.place(c, placeOpts{photos: 1})
	f.exec(`INSERT INTO place_hours (store_id, weekday, opens, closes) VALUES ($1, 3, '12:00', '15:00'), ($1, 3, '20:00', '02:00')`, open.id)
	holiday := f.place(c, placeOpts{photos: 1})
	f.exec(`INSERT INTO place_hours (store_id, weekday, opens, closes) VALUES ($1, 3, '12:00', '15:00'), ($1, 4, '12:00', '15:00')`, holiday.id)
	f.exec(`INSERT INTO place_special_days (store_id, day, closed, note) VALUES ($1, '2027-01-06', true, 'Cerrado por inventario')`, holiday.id)
	allDay := f.place(c, placeOpts{photos: 1})
	f.exec(`INSERT INTO place_hours (store_id, weekday, opens, closes) VALUES ($1, 3, '00:00', '23:59'), ($1, 4, '00:00', '23:59')`, allDay.id)
	noHours := f.place(c, placeOpts{photos: 1})

	var list listResp
	f.getJSON("/cities/"+c.slug+"/places", &list)
	got := map[string]card{}
	for _, p := range list.Places {
		got[p.Slug] = p
	}
	if s := got[open.slug].OpenStatus; s.State != "open" || s.ClosesAt == nil || *s.ClosesAt != "15:00" {
		t.Errorf("abierto: %+v", s)
	}
	if s := got[holiday.slug].OpenStatus; s.State != "closed" || s.OpensAt == nil || s.OpensAt.Weekday != 4 || s.OpensAt.Time != "12:00" {
		t.Errorf("día especial cerrado: %+v", s)
	}
	if s := got[allDay.slug].OpenStatus; s.State != "open" || s.ClosesAt == nil || *s.ClosesAt != "23:59" || s.OpensAt != nil {
		t.Errorf("24 horas: %+v", s)
	}
	if s := got[noHours.slug].OpenStatus; s.State != "unknown" || s.ClosesAt != nil || s.OpensAt != nil {
		t.Errorf("sin horario: %+v", s)
	}

	var page pageResp
	f.getJSON("/cities/"+c.slug+"/pages/"+holiday.slug, &page)
	if len(page.Place.Hours) != 7 || len(page.Place.SpecialDays) != 1 || page.Place.SpecialDays[0].Day != "2027-01-06" {
		t.Errorf("horario = %+v, días especiales = %+v", page.Place.Hours, page.Place.SpecialDays)
	}
	if page.Place.Timezone != "America/Bogota" || page.Place.OpenStatus.State != "closed" {
		t.Errorf("página = %+v", page.Place)
	}
}

func TestSitemapOnlyVisible(t *testing.T) {
	f := newFixture(t)
	dept := f.department(true)
	c := f.city(dept, true)
	empty := f.city(dept, true)
	hiddenDept := f.department(true) // sin ciudades publicadas
	hiddenCity := f.city(hiddenDept, false)

	hotel := f.place(c, placeOpts{typ: "hotel", photos: 1})
	draft := f.place(c, placeOpts{typ: "restaurant", status: "draft", photos: 1})
	noPhoto := f.place(c, placeOpts{typ: "tourist-site", photos: 0})
	inHidden := f.place(hiddenCity, placeOpts{photos: 1})
	upcoming := f.event(c, eventOpts{photos: 1})
	ended := f.event(c, eventOpts{starts: time.Now().Add(-5 * time.Hour), ends: time.Now().Add(-time.Hour), photos: 1})
	draftEvent := f.event(empty, eventOpts{status: "draft", photos: 1})

	var resp struct {
		Entries []struct {
			Path      string
			UpdatedAt time.Time
		}
	}
	f.getJSON("/sitemap", &resp)
	paths := map[string]bool{}
	for _, e := range resp.Entries {
		if e.UpdatedAt.IsZero() {
			t.Errorf("%s sin updatedAt", e.Path)
		}
		paths[e.Path] = true
	}

	for _, p := range []string{
		"/" + dept.slug, "/" + c.slug, "/" + empty.slug,
		"/" + c.slug + "/hoteles", "/" + c.slug + "/eventos",
		"/" + c.slug + "/" + hotel.slug, "/" + c.slug + "/" + upcoming.slug,
	} {
		if !paths[p] {
			t.Errorf("falta %s", p)
		}
	}
	for _, p := range []string{
		"/" + hiddenDept.slug, "/" + hiddenCity.slug,
		"/" + c.slug + "/restaurantes", "/" + c.slug + "/sitios-turisticos",
		"/" + empty.slug + "/eventos", "/" + empty.slug + "/hoteles",
		"/" + c.slug + "/" + draft.slug, "/" + c.slug + "/" + noPhoto.slug,
		"/" + hiddenCity.slug + "/" + inHidden.slug, "/" + c.slug + "/" + ended.slug,
		"/" + empty.slug + "/" + draftEvent.slug,
	} {
		if paths[p] {
			t.Errorf("el sitemap incluye %s, que no es visible", p)
		}
	}
}

func TestDiscover(t *testing.T) {
	f := newFixture(t)
	dept := f.department(true)
	c := f.city(dept, true)
	site := f.place(c, placeOpts{typ: "tourist-site", photos: 1})
	ev := f.event(c, eventOpts{starts: time.Now().Add(time.Hour), photos: 1})

	var resp struct {
		Cities      []struct{ Slug string }
		Events      []card
		PlaceGroups []struct {
			Type   struct{ Slug string }
			Places []card
		}
	}
	f.getJSON("/discover?limit=24", &resp)
	if !slices.ContainsFunc(resp.Cities, func(x struct{ Slug string }) bool { return x.Slug == c.slug }) {
		t.Error("falta la ciudad")
	}
	if !slices.Contains(slugs(resp.Events), ev.slug) {
		t.Error("falta el evento")
	}
	found := false
	for _, g := range resp.PlaceGroups {
		if len(g.Places) == 0 {
			t.Errorf("grupo vacío: %s", g.Type.Slug)
		}
		if g.Type.Slug == "tourist-site" && slices.Contains(slugs(g.Places), site.slug) {
			found = true
		}
	}
	if !found {
		t.Error("falta el sitio en su grupo")
	}
}

func TestBadQueryAndShape(t *testing.T) {
	f := newFixture(t)
	dept := f.department(true)
	c := f.city(dept, true)
	p := f.place(c, placeOpts{photos: 1, example: true})

	for _, q := range []string{"limit=0", "limit=49", "limit=abc", "offset=-1", "offset=99999999"} {
		if rec := f.get("/cities/" + c.slug + "/places?" + q); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", q, rec.Code)
		}
	}
	if rec := f.get("/discover?limit=25"); rec.Code != http.StatusBadRequest {
		t.Errorf("discover limit=25: %d, want 400", rec.Code)
	}

	// La tarjeta trae exactamente los campos del contrato: ni IDs internos ni
	// columnas del menú digital.
	rec := f.get("/cities/" + c.slug + "/places")
	var raw struct {
		Places []map[string]any `json:"places"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil || len(raw.Places) != 1 {
		t.Fatalf("places: %v %s", err, rec.Body.String())
	}
	keys := make([]string, 0, len(raw.Places[0]))
	for k := range raw.Places[0] {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := []string{"address", "city", "color", "isExample", "lat", "lng", "name", "openStatus", "photo", "slug", "summary", "type"}
	if !slices.Equal(keys, want) {
		t.Errorf("PlaceCard = %v, want %v", keys, want)
	}
	if raw.Places[0]["isExample"] != true || raw.Places[0]["slug"] != p.slug || raw.Places[0]["color"] != "wine" {
		t.Errorf("tarjeta = %v", raw.Places[0])
	}
}
