package event_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"math/big"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/city"
	"pedidos-qr/backend/internal/event"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/platform/limits"
	"pedidos-qr/backend/internal/tenant"
)

// Pruebas de N2.7 para /api/me/events (contracts.md N2.4). Cada prueba crea
// sus personas, departamentos, ciudades y lugares con datos ficticios y
// rutas test-<uuid>, y los borra al terminar: la base de pruebas es
// compartida.

type fixture struct {
	t      *testing.T
	app    *pgxpool.Pool
	admin  *pgxpool.Pool
	router http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixtureMode(t, true)
}

func newFixtureMode(t *testing.T, devMode bool) *fixture {
	t.Helper()
	app := dbtest.AppPool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := media.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(ctx context.Context, id uuid.UUID) (auth.PersonIdentity, error) {
		return tenant.ResolveDevPerson(ctx, app, id)
	}
	router := httpx.NewRouter(log, app, func(r chi.Router) {
		r.Route("/public", func(r chi.Router) {
			media.PublicRoutes(r, store, log)
			city.NewAPI(app, log).Routes(r)
		})
		r.Route("/me", func(r chi.Router) {
			r.Use(httpx.SameOrigin)
			r.Use(auth.Person(resolve, devMode, log))
			event.MeRoutes(r, app, log, store)
		})
	})
	return &fixture{t: t, app: app, admin: dbtest.AdminPool(t), router: router}
}

// ---- Datos ----

func testSlug() string { return "test-" + uuid.NewString() }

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
}

// city crea un departamento y una ciudad de prueba.
func (f *fixture) city(published bool) region {
	f.t.Helper()
	dept := region{slug: testSlug()}
	dept.id = f.insertWithCode(2, `
		INSERT INTO departments (dane_code, name, slug, summary, is_published)
		VALUES ($1, $2, $3, 'Departamento de prueba.', true) RETURNING id`,
		"Depto "+randomCode(4), dept.slug)
	f.cleanup("DELETE FROM departments WHERE id = $1", dept.id)
	c := region{slug: testSlug()}
	c.id = f.insertWithCode(5, `
		INSERT INTO cities (dane_code, department_id, name, slug, summary, is_published)
		VALUES ($1, $2, $3, $4, 'Un pueblo de prueba.', $5) RETURNING id`,
		dept.id, "Ciudad "+randomCode(4), c.slug, published)
	// Las limpiezas corren en orden inverso: primero los eventos y lugares
	// de la ciudad, luego la ciudad.
	f.cleanup("DELETE FROM cities WHERE id = $1", c.id)
	f.cleanup("DELETE FROM stores WHERE city_id = $1", c.id)
	f.cleanup("DELETE FROM events WHERE city_id = $1", c.id)
	return c
}

// person crea una persona de prueba (users.is_dev) y devuelve su id.
func (f *fixture) person(name string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	err := f.admin.QueryRow(context.Background(), `
		INSERT INTO users (email, name, password_hash, is_dev)
		VALUES ($1, $2, '!dev-no-login', true) RETURNING id`,
		"test-"+uuid.NewString()+"@example.invalid", name).Scan(&id)
	if err != nil {
		f.t.Fatalf("insertar persona: %v", err)
	}
	f.cleanup("DELETE FROM users WHERE id = $1", id)
	f.cleanup("DELETE FROM events WHERE owner_user_id = $1", id)
	return id
}

// place crea un lugar publicado y visible (con una foto) en la ciudad.
func (f *fixture) place(c region) string {
	f.t.Helper()
	slug := testSlug()
	var id uuid.UUID
	err := f.admin.QueryRow(context.Background(), `
		INSERT INTO stores (slug, name, business_type, city_id, place_type, description,
		                    address, page_color, status, published_at, is_active)
		VALUES ($1, $2, 'other', $3, 'restaurant', 'Un lugar de prueba con una descripción.',
		        'Calle 10 # 40-20', 'wine', 'published', now(), true)
		RETURNING id`, slug, "Lugar "+randomCode(5), c.id).Scan(&id)
	if err != nil {
		f.t.Fatalf("insertar lugar: %v", err)
	}
	f.cleanup("DELETE FROM stores WHERE id = $1", id)
	f.exec(`INSERT INTO place_photos (store_id, image_key) VALUES ($1, 'demo/pl-foto.svg')`, id)
	return slug
}

// ---- HTTP ----

func (f *fixture) do(method, path string, who uuid.UUID, body any) *httptest.ResponseRecorder {
	f.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, "/api"+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return f.serve(req, who)
}

func (f *fixture) serve(req *http.Request, who uuid.UUID) *httptest.ResponseRecorder {
	if who != uuid.Nil {
		req.Header.Set(auth.DevPersonHeader, who.String())
	}
	req.RemoteAddr = "192.0.2.20:1234"
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) upload(who uuid.UUID, slug string, data []byte, alt string) *httptest.ResponseRecorder {
	f.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "foto.png")
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		f.t.Fatal(err)
	}
	if alt != "" {
		if err := mw.WriteField("alt", alt); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		f.t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/me/events/"+slug+"/photos", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return f.serve(req, who)
}

// Forma de EventEditable (lo que revisan las pruebas).
type editable struct {
	ID           uuid.UUID
	Slug         string
	Title        string
	City         struct{ Slug, Name string }
	Color        string
	Description  string
	HostName     string
	StartsAt     time.Time
	EndsAt       time.Time
	Timezone     string
	LocationKind string
	VenueName    string
	Address      string
	JoinURL      *string `json:"joinUrl"`
	Place        *struct{ Slug, Name string }
	Status       string
	Moderation   string `json:"moderationNote"`
	Photos       []struct {
		ID       uuid.UUID
		Key      string
		Alt      string
		Position int
	}
	Limits     struct{ Photos int }
	PublicPath string
	Missing    []string
	Ended      bool
}

type errBody struct {
	Error struct {
		Code    string
		Details map[string]any
	}
}

// ok decodifica una respuesta exitosa con el estado esperado.
func (f *fixture) ok(rec *httptest.ResponseRecorder, status int, out any) {
	f.t.Helper()
	if rec.Code != status {
		f.t.Fatalf("estado = %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			f.t.Fatalf("respuesta: %v", err)
		}
	}
}

// fails comprueba un error: estado y código.
func (f *fixture) fails(rec *httptest.ResponseRecorder, status int, code string) errBody {
	f.t.Helper()
	var b errBody
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	if rec.Code != status || b.Error.Code != code {
		f.t.Fatalf("respuesta = %d %q, want %d %s: %s", rec.Code, b.Error.Code, status, code, rec.Body.String())
	}
	return b
}

func (f *fixture) create(who uuid.UUID, body map[string]any) editable {
	f.t.Helper()
	var e editable
	f.ok(f.do(http.MethodPost, "/me/events", who, body), http.StatusCreated, &e)
	return e
}

func (f *fixture) patch(who uuid.UUID, slug string, body map[string]any) editable {
	f.t.Helper()
	var e editable
	f.ok(f.do(http.MethodPatch, "/me/events/"+slug, who, body), http.StatusOK, &e)
	return e
}

func newEvent(c region, title string) map[string]any {
	starts := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
	return map[string]any{
		"title": title, "citySlug": c.slug,
		"startsAt": starts.Format(time.RFC3339), "endsAt": starts.Add(3 * time.Hour).Format(time.RFC3339),
		"locationKind": "in_person",
	}
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 24, 16))
	for y := range 16 {
		for x := range 24 {
			img.Set(x, y, color.NRGBA{R: uint8(x * 10), G: uint8(y * 10), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const longDescription = "Una tarde de música al aire libre con artistas del barrio."

// ---- Pruebas ----

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Festival de Cometas":           "festival-de-cometas",
		"  Café  Ñandú — Fiesta ¡ya! ":  "cafe-nandu-fiesta-ya",
		"🎉🎉":                            "evento",
		"Año 2027":                      "ano-2027",
		strings.Repeat("palabra ", 20):  strings.TrimRight(strings.Repeat("palabra-", 20)[:60], "-"),
		"Eventos":                       "eventos",
		"  --Mercado   de   pulgas--  ": "mercado-de-pulgas",
	} {
		if got := event.Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCreateEditInPartsAndComeBack(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	title := "Feria del libro " + randomCode(6)

	e := f.create(laura, newEvent(c, title))
	if e.Status != "draft" || e.Slug != event.Slugify(title) || e.Timezone != "America/Bogota" ||
		e.LocationKind != "in_person" || e.Color != "green" || e.JoinURL != nil || e.Limits.Photos != 3 {
		t.Fatalf("borrador recién creado: %+v", e)
	}
	if e.PublicPath != "/"+c.slug+"/"+e.Slug || e.City.Slug != c.slug {
		t.Fatalf("publicPath = %q, city = %+v", e.PublicPath, e.City)
	}
	if want := []string{"photos", "description", "address"}; !slices.Equal(e.Missing, want) {
		t.Fatalf("missing = %v, want %v", e.Missing, want)
	}

	// Se guarda a medias, en varias partes.
	f.patch(laura, e.Slug, map[string]any{"description": longDescription})
	f.patch(laura, e.Slug, map[string]any{"address": "Carrera 1 # 2-3", "hostName": "Colectivo Ficticio", "color": "wine"})
	renamed := f.patch(laura, e.Slug, map[string]any{"title": "Otro nombre " + randomCode(4), "venueName": "Parque Central"})
	if renamed.Slug != e.Slug {
		t.Fatalf("el slug cambió al renombrar: %q → %q", e.Slug, renamed.Slug)
	}

	// Al volver, todo sigue ahí.
	var got editable
	f.ok(f.do(http.MethodGet, "/me/events/"+e.Slug, laura, nil), http.StatusOK, &got)
	if got.Description != longDescription || got.Address != "Carrera 1 # 2-3" || got.HostName != "Colectivo Ficticio" ||
		got.Color != "wine" || got.VenueName != "Parque Central" || got.Title != renamed.Title {
		t.Fatalf("datos guardados: %+v", got)
	}
	if want := []string{"photos"}; !slices.Equal(got.Missing, want) {
		t.Fatalf("missing = %v, want %v", got.Missing, want)
	}

	var list struct {
		Events []struct {
			Slug, Status, PublicPath string
			Photo                    *struct{ Key string }
		}
	}
	f.ok(f.do(http.MethodGet, "/me/events", laura, nil), http.StatusOK, &list)
	if len(list.Events) != 1 || list.Events[0].Slug != e.Slug || list.Events[0].Photo != nil ||
		list.Events[0].PublicPath != e.PublicPath {
		t.Fatalf("lista = %+v", list.Events)
	}

	// Validación del cuerpo.
	f.fails(f.do(http.MethodPost, "/me/events", laura, map[string]any{"title": "x", "citySlug": c.slug}), 422, "VALIDATION_ERROR")
	bad := newEvent(c, "Sin color "+randomCode(4))
	bad["color"] = "purple"
	f.fails(f.do(http.MethodPost, "/me/events", laura, bad), 422, "VALIDATION_ERROR")
	f.fails(f.do(http.MethodPatch, "/me/events/"+e.Slug, laura, map[string]any{"description": strings.Repeat("a", 2001)}), 422, "VALIDATION_ERROR")
	f.fails(f.do(http.MethodPatch, "/me/events/"+e.Slug, laura, map[string]any{"title": nil}), 422, "VALIDATION_ERROR")

	// Ciudad sin publicar.
	hidden := f.city(false)
	f.fails(f.do(http.MethodPost, "/me/events", laura, newEvent(hidden, "En otra ciudad")), 422, "CITY_NOT_AVAILABLE")
}

func TestSlugsAreUniqueAndStable(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	andres := f.person("Andrés (prueba)")
	title := "Noche de Tango " + randomCode(6)
	base := event.Slugify(title)

	// El segundo lo crea otra persona: no ve el borrador de Laura, pero la
	// ruta igual está ocupada.
	a := f.create(laura, newEvent(c, title))
	b := f.create(andres, newEvent(c, title))
	d := f.create(laura, newEvent(c, title))
	if a.Slug != base || b.Slug != base+"-2" || d.Slug != base+"-3" {
		t.Fatalf("slugs = %q, %q, %q; want %q, -2, -3", a.Slug, b.Slug, d.Slug, base)
	}

	// Un nombre reservado no rompe: recibe sufijo.
	r := f.create(laura, newEvent(c, "Eventos"))
	if r.Slug == "eventos" || !strings.HasPrefix(r.Slug, "eventos-") {
		t.Fatalf("slug de «Eventos» = %q", r.Slug)
	}

	// La ruta de un lugar tampoco se puede usar.
	placeSlug := f.place(c)
	p := f.create(laura, newEvent(c, placeSlug))
	if p.Slug != placeSlug+"-2" {
		t.Fatalf("slug con la ruta de un lugar = %q, want %q", p.Slug, placeSlug+"-2")
	}
}

func TestEventTimes(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")

	body := newEvent(c, "Taller "+randomCode(5))
	body["endsAt"], body["startsAt"] = body["startsAt"], body["endsAt"]
	f.fails(f.do(http.MethodPost, "/me/events", laura, body), 422, "INVALID_TIME")

	e := f.create(laura, newEvent(c, "Taller "+randomCode(5)))
	path := "/me/events/" + e.Slug
	f.fails(f.do(http.MethodPatch, path, laura, map[string]any{"endsAt": e.StartsAt.Format(time.RFC3339)}), 422, "INVALID_TIME")
	f.fails(f.do(http.MethodPatch, path, laura, map[string]any{"endsAt": e.StartsAt.Add(31 * 24 * time.Hour).Format(time.RFC3339)}), 422, "INVALID_TIME")
	f.fails(f.do(http.MethodPatch, path, laura, map[string]any{"startsAt": "mañana"}), 422, "VALIDATION_ERROR")
	b := f.fails(f.do(http.MethodPatch, path, laura, map[string]any{"timezone": "Medellin/Centro"}), 422, "VALIDATION_ERROR")
	if b.Error.Details["field"] != "timezone" {
		t.Fatalf("details = %v", b.Error.Details)
	}

	// 30 días exactos sí se puede, y la zona se guarda.
	got := f.patch(laura, e.Slug, map[string]any{
		"endsAt": e.StartsAt.Add(30 * 24 * time.Hour).Format(time.RFC3339), "timezone": "Europe/Madrid",
	})
	if !got.EndsAt.Equal(e.StartsAt.Add(30*24*time.Hour)) || got.Timezone != "Europe/Madrid" {
		t.Fatalf("fechas guardadas: %+v", got)
	}
}

func TestVirtualEvents(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	e := f.create(laura, newEvent(c, "Charla en línea "+randomCode(5)))
	path := "/me/events/" + e.Slug
	link := "https://meet.example.com/abc-defg-hij"

	// El enlace no existe en un evento presencial.
	b := f.fails(f.do(http.MethodPatch, path, laura, map[string]any{"joinUrl": link}), 422, "VALIDATION_ERROR")
	if b.Error.Details["field"] != "joinUrl" {
		t.Fatalf("details = %v", b.Error.Details)
	}
	f.fails(f.do(http.MethodPatch, path, laura, map[string]any{"locationKind": "in_person", "joinUrl": link}), 422, "VALIDATION_ERROR")
	created := newEvent(c, "Con enlace "+randomCode(4))
	created["joinUrl"] = link
	f.fails(f.do(http.MethodPost, "/me/events", laura, created), 422, "VALIDATION_ERROR")

	// Enlaces que no son https:// válidos.
	for _, bad := range []string{
		"http://meet.example.com/x", "javascript:alert(1)", "https://meet.example.com/a b",
		"https://", "https://" + strings.Repeat("a", 500) + ".com", `https://ex.com/"><script>`,
	} {
		f.fails(f.do(http.MethodPatch, path, laura, map[string]any{"locationKind": "virtual", "joinUrl": bad}), 422, "INVALID_URL")
	}

	// Virtual sin enlace no se publica. Hoy la base no deja guardar un
	// evento virtual sin enlace (INVALID_URL); si algún día lo deja, debe
	// fallar al publicar (NOT_READY con joinUrl).
	f.ok(f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusCreated, nil)
	f.patch(laura, e.Slug, map[string]any{"description": longDescription, "address": "Carrera 1 # 2-3"})
	rec := f.do(http.MethodPatch, path, laura, map[string]any{"locationKind": "virtual"})
	if rec.Code == http.StatusOK {
		b := f.fails(f.do(http.MethodPost, path+"/publish", laura, nil), 422, "NOT_READY")
		if !strings.Contains(fmt.Sprint(b.Error.Details["missing"]), "joinUrl") {
			t.Fatalf("missing = %v", b.Error.Details["missing"])
		}
	} else {
		f.fails(rec, 422, "INVALID_URL")
	}

	// Pasar a virtual con enlace en el mismo cambio sí se puede.
	v := f.patch(laura, e.Slug, map[string]any{"locationKind": "virtual", "joinUrl": link})
	if v.LocationKind != "virtual" || v.JoinURL == nil || *v.JoinURL != link || len(v.Missing) != 0 {
		t.Fatalf("evento virtual: %+v", v)
	}
	other := "https://video.example.org/sala/1?pwd=abc"
	if v = f.patch(laura, e.Slug, map[string]any{"joinUrl": other}); v.JoinURL == nil || *v.JoinURL != other {
		t.Fatalf("joinUrl = %v", v.JoinURL)
	}
	f.ok(f.do(http.MethodPost, path+"/publish", laura, nil), http.StatusOK, nil)

	// En público: locationKind y joinUrl, sin dirección ni coordenadas.
	f.exec(`UPDATE events SET lat = 6.2, lng = -75.5 WHERE id = $1`, e.ID)
	type publicEvent struct {
		LocationKind string
		JoinURL      *string `json:"joinUrl"`
		Address      string
		Lat, Lng     *float64
	}
	var page struct{ Event publicEvent }
	f.ok(f.do(http.MethodGet, "/public/cities/"+c.slug+"/pages/"+e.Slug, uuid.Nil, nil), http.StatusOK, &page)
	if page.Event.LocationKind != "virtual" || page.Event.JoinURL == nil || *page.Event.JoinURL != other ||
		page.Event.Address != "" || page.Event.Lat != nil || page.Event.Lng != nil {
		t.Fatalf("página pública virtual: %+v", page.Event)
	}
	var list struct {
		Events []struct{ Slug, LocationKind string }
	}
	f.ok(f.do(http.MethodGet, "/public/cities/"+c.slug+"/events", uuid.Nil, nil), http.StatusOK, &list)
	if len(list.Events) != 1 || list.Events[0].LocationKind != "virtual" {
		t.Fatalf("tarjetas: %+v", list.Events)
	}

	// Pasar a presencial borra el enlace (también en la base y en público).
	p := f.patch(laura, e.Slug, map[string]any{"locationKind": "in_person"})
	if p.JoinURL != nil || p.LocationKind != "in_person" {
		t.Fatalf("presencial: %+v", p)
	}
	var stored *string
	if err := f.admin.QueryRow(context.Background(), `SELECT join_url FROM events WHERE id = $1`, e.ID).Scan(&stored); err != nil || stored != nil {
		t.Fatalf("join_url en la base = %v (%v), want NULL", stored, err)
	}
	page.Event = publicEvent{}
	f.ok(f.do(http.MethodGet, "/public/cities/"+c.slug+"/pages/"+e.Slug, uuid.Nil, nil), http.StatusOK, &page)
	if page.Event.LocationKind != "in_person" || page.Event.JoinURL != nil || page.Event.Address != "Carrera 1 # 2-3" || page.Event.Lat == nil {
		t.Fatalf("página pública presencial: %+v", page.Event)
	}
	if strings.Contains(f.do(http.MethodGet, "/public/cities/"+c.slug+"/pages/"+e.Slug, uuid.Nil, nil).Body.String(), "video.example.org") {
		t.Fatal("la API pública devuelve el enlace de un evento presencial")
	}
	// Y de nuevo, el enlace no entra en un presencial; null no hace daño.
	f.fails(f.do(http.MethodPatch, path, laura, map[string]any{"joinUrl": link}), 422, "VALIDATION_ERROR")
	f.patch(laura, e.Slug, map[string]any{"joinUrl": nil})
}

func TestPhotosAndPublish(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	e := f.create(laura, newEvent(c, "Mercado campesino "+randomCode(5)))
	path := "/me/events/" + e.Slug
	f.patch(laura, e.Slug, map[string]any{"description": longDescription, "address": "Calle 5 # 6-7"})

	// Publicar con 0 fotos.
	b := f.fails(f.do(http.MethodPost, path+"/publish", laura, nil), 422, "NOT_READY")
	if fmt.Sprint(b.Error.Details["missing"]) != "[photos]" {
		t.Fatalf("missing = %v", b.Error.Details["missing"])
	}

	// Lo que no es imagen → 422.
	f.fails(f.upload(laura, e.Slug, []byte("%PDF-1.4 esto no es una foto"), ""), 422, "INVALID_IMAGE")

	var got editable
	for i := range 3 {
		f.ok(f.upload(laura, e.Slug, pngBytes(t), fmt.Sprintf("Foto %d", i+1)), http.StatusCreated, &got)
	}
	if len(got.Photos) != 3 {
		t.Fatalf("fotos = %d", len(got.Photos))
	}
	for i, ph := range got.Photos {
		if !media.ValidEventKey(ph.Key) || !strings.HasPrefix(ph.Key, "events/"+e.ID.String()+"/") || ph.Position != i ||
			ph.Alt != fmt.Sprintf("Foto %d", i+1) {
			t.Fatalf("foto %d: %+v", i, ph)
		}
	}
	// La cuarta → PHOTO_LIMIT.
	f.fails(f.upload(laura, e.Slug, pngBytes(t), ""), 409, "PHOTO_LIMIT")

	// La imagen se sirve en la ruta pública.
	rec := f.do(http.MethodGet, "/public/images/"+got.Photos[0].Key, uuid.Nil, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("GET imagen = %d", rec.Code)
	}

	// Texto alternativo y orden.
	ids := []uuid.UUID{got.Photos[2].ID, got.Photos[0].ID, got.Photos[1].ID}
	f.ok(f.do(http.MethodPatch, path+"/photos/"+ids[0].String(), laura, map[string]any{"alt": "La plaza llena"}), http.StatusOK, nil)
	f.fails(f.do(http.MethodPatch, path+"/photos/"+ids[0].String(), laura, map[string]any{"alt": strings.Repeat("a", 141)}), 422, "VALIDATION_ERROR")
	f.fails(f.do(http.MethodPut, path+"/photos/order", laura, map[string]any{"ids": ids[:2]}), 422, "VALIDATION_ERROR")
	f.fails(f.do(http.MethodPut, path+"/photos/order", laura, map[string]any{"ids": []uuid.UUID{ids[0], ids[0], ids[1]}}), 422, "VALIDATION_ERROR")
	f.ok(f.do(http.MethodPut, path+"/photos/order", laura, map[string]any{"ids": ids}), http.StatusOK, &got)
	if got.Photos[0].ID != ids[0] || got.Photos[0].Alt != "La plaza llena" || got.Photos[2].ID != ids[2] {
		t.Fatalf("orden = %+v", got.Photos)
	}

	// Publicar.
	f.ok(f.do(http.MethodPost, path+"/publish", laura, nil), http.StatusOK, &got)
	if got.Status != "published" || len(got.Missing) != 0 {
		t.Fatalf("publicado: %+v", got)
	}
	var page struct {
		Event struct{ Photos []struct{ Key string } }
	}
	f.ok(f.do(http.MethodGet, "/public/cities/"+c.slug+"/pages/"+e.Slug, uuid.Nil, nil), http.StatusOK, &page)
	if len(page.Event.Photos) != 3 || page.Event.Photos[0].Key != got.Photos[0].Key {
		t.Fatalf("fotos públicas = %+v", page.Event.Photos)
	}

	// Borrar hasta la última de un publicado → LAST_PHOTO.
	f.ok(f.do(http.MethodDelete, path+"/photos/"+ids[0].String(), laura, nil), http.StatusOK, nil)
	f.ok(f.do(http.MethodDelete, path+"/photos/"+ids[1].String(), laura, nil), http.StatusOK, nil)
	f.fails(f.do(http.MethodDelete, path+"/photos/"+ids[2].String(), laura, nil), 409, "LAST_PHOTO")
	f.fails(f.do(http.MethodDelete, path+"/photos/"+uuid.NewString(), laura, nil), 404, "PHOTO_NOT_FOUND")
	if rec := f.do(http.MethodGet, "/public/images/"+got.Photos[0].Key, uuid.Nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("la foto borrada se sigue sirviendo: %d", rec.Code)
	}

	// Despublicar: vuelve a borrador y deja de verse; ya se puede borrar la última.
	f.ok(f.do(http.MethodPost, path+"/unpublish", laura, nil), http.StatusOK, &got)
	if got.Status != "draft" {
		t.Fatalf("status = %q", got.Status)
	}
	if rec := f.do(http.MethodGet, "/public/cities/"+c.slug+"/pages/"+e.Slug, uuid.Nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("borrador en público = %d", rec.Code)
	}
	f.ok(f.do(http.MethodDelete, path+"/photos/"+ids[2].String(), laura, nil), http.StatusOK, nil)
}

func TestPublishRules(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")

	ready := func(body map[string]any) editable {
		t.Helper()
		e := f.create(laura, body)
		f.ok(f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusCreated, nil)
		return f.patch(laura, e.Slug, map[string]any{"description": longDescription, "address": "Calle 1 # 1-1"})
	}

	// Terminado → EVENT_ENDED.
	past := newEvent(c, "Ya pasó "+randomCode(4))
	past["startsAt"] = time.Now().Add(-5 * time.Hour).UTC().Format(time.RFC3339)
	past["endsAt"] = time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	ended := ready(past)
	if !ended.Ended {
		t.Fatalf("ended = false: %+v", ended)
	}
	f.fails(f.do(http.MethodPost, "/me/events/"+ended.Slug+"/publish", laura, nil), 409, "EVENT_ENDED")

	// Presencial: basta con el lugar (visible y de la misma ciudad) en vez
	// de la dirección.
	e := f.create(laura, newEvent(c, "En el lugar "+randomCode(4)))
	f.ok(f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusCreated, nil)
	got := f.patch(laura, e.Slug, map[string]any{"description": longDescription})
	if !slices.Equal(got.Missing, []string{"address"}) {
		t.Fatalf("missing = %v", got.Missing)
	}
	venue := f.place(c)
	got = f.patch(laura, e.Slug, map[string]any{"placeSlug": venue})
	if got.Place == nil || got.Place.Slug != venue || len(got.Missing) != 0 {
		t.Fatalf("con lugar: %+v", got)
	}
	elsewhere := f.place(f.city(true))
	f.fails(f.do(http.MethodPatch, "/me/events/"+e.Slug, laura, map[string]any{"placeSlug": elsewhere}), 422, "VALIDATION_ERROR")
	if got = f.patch(laura, e.Slug, map[string]any{"placeSlug": nil}); got.Place != nil {
		t.Fatalf("placeSlug: null no quitó el lugar: %+v", got.Place)
	}

	// Suspendido por un administrador: se ve el motivo y no se publica.
	s := ready(newEvent(c, "Oculto "+randomCode(4)))
	f.exec(`UPDATE events SET status = 'suspended', moderation_note = 'Fotos que no son del evento.' WHERE id = $1`, s.ID)
	f.ok(f.do(http.MethodGet, "/me/events/"+s.Slug, laura, nil), http.StatusOK, &got)
	if got.Status != "suspended" || got.Moderation != "Fotos que no son del evento." {
		t.Fatalf("suspendido: %+v", got)
	}
	f.fails(f.do(http.MethodPost, "/me/events/"+s.Slug+"/publish", laura, nil), 409, "SUSPENDED")
	f.fails(f.do(http.MethodPost, "/me/events/"+s.Slug+"/unpublish", laura, nil), 409, "SUSPENDED")

	// Eliminado por un administrador: sale de /me y de todo lo público.
	d := ready(newEvent(c, "Eliminado "+randomCode(4)))
	f.ok(f.do(http.MethodPost, "/me/events/"+d.Slug+"/publish", laura, nil), http.StatusOK, nil)
	f.ok(f.do(http.MethodGet, "/public/cities/"+c.slug+"/pages/"+d.Slug, uuid.Nil, nil), http.StatusOK, nil)
	f.exec(`UPDATE events SET deleted_at = now() WHERE id = $1`, d.ID)
	f.fails(f.do(http.MethodGet, "/me/events/"+d.Slug, laura, nil), 404, "EVENT_NOT_FOUND")
	f.fails(f.do(http.MethodPost, "/me/events/"+d.Slug+"/unpublish", laura, nil), 404, "EVENT_NOT_FOUND")
	f.fails(f.do(http.MethodGet, "/public/cities/"+c.slug+"/pages/"+d.Slug, uuid.Nil, nil), 404, "PAGE_NOT_FOUND")
	var list struct{ Events []struct{ Slug string } }
	f.ok(f.do(http.MethodGet, "/me/events", laura, nil), http.StatusOK, &list)
	for _, it := range list.Events {
		if it.Slug == d.Slug {
			t.Fatal("el eliminado sigue en /me/events")
		}
	}
	f.ok(f.do(http.MethodGet, "/public/cities/"+c.slug+"/events", uuid.Nil, nil), http.StatusOK, &list)
	for _, it := range list.Events {
		if it.Slug == d.Slug {
			t.Fatal("el eliminado sigue en el listado público")
		}
	}
	var sitemap struct{ Entries []struct{ Path string } }
	f.ok(f.do(http.MethodGet, "/public/sitemap", uuid.Nil, nil), http.StatusOK, &sitemap)
	for _, it := range sitemap.Entries {
		if strings.HasSuffix(it.Path, "/"+d.Slug) {
			t.Fatal("el eliminado sigue en el sitemap")
		}
	}
}

func TestPersonsAreIsolated(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	andres := f.person("Andrés (prueba)")
	e := f.create(laura, newEvent(c, "Solo de Laura "+randomCode(5)))
	path := "/me/events/" + e.Slug
	f.ok(f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusCreated, nil)

	// Por la API: Andrés no ve ni edita el evento de Laura (404).
	f.fails(f.do(http.MethodGet, path, andres, nil), 404, "EVENT_NOT_FOUND")
	f.fails(f.do(http.MethodPatch, path, andres, map[string]any{"title": "Ya es mío"}), 404, "EVENT_NOT_FOUND")
	f.fails(f.upload(andres, e.Slug, pngBytes(t), ""), 404, "EVENT_NOT_FOUND")
	f.fails(f.do(http.MethodPost, path+"/publish", andres, nil), 404, "EVENT_NOT_FOUND")
	f.fails(f.do(http.MethodPost, path+"/unpublish", andres, nil), 404, "EVENT_NOT_FOUND")
	f.fails(f.do(http.MethodPut, path+"/photos/order", andres, map[string]any{"ids": []uuid.UUID{}}), 404, "EVENT_NOT_FOUND")
	var list struct{ Events []struct{ Slug string } }
	f.ok(f.do(http.MethodGet, "/me/events", andres, nil), http.StatusOK, &list)
	if len(list.Events) != 0 {
		t.Fatalf("Andrés ve eventos ajenos: %+v", list.Events)
	}

	// Directo en la base: con WithPerson de Andrés la RLS no deja leer ni
	// cambiar el borrador de Laura, ni sus fotos, ni crear a su nombre.
	ctx := context.Background()
	err := db.WithPerson(ctx, f.app, andres, false, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM events WHERE id = $1`, e.ID).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("Andrés lee el borrador de Laura")
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM event_photos WHERE event_id = $1`, e.ID).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("Andrés lee las fotos del borrador de Laura")
		}
		tag, err := tx.Exec(ctx, `UPDATE events SET title = 'Robado' WHERE id = $1`, e.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Errorf("Andrés actualizó el evento de Laura")
		}
		tag, err = tx.Exec(ctx, `DELETE FROM event_photos WHERE event_id = $1`, e.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Errorf("Andrés borró fotos de Laura")
		}
		if _, err := tx.Exec(ctx, `SAVEPOINT s1`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO events (city_id, owner_user_id, slug, title, starts_at, ends_at)
			VALUES ($1, $2, $3, 'Suplantado', now() + interval '1 day', now() + interval '2 days')`,
			c.id, laura, testSlug())
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("insertar a nombre de otra persona: err = %v, want 42501 (RLS)", err)
		}
		_, err = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s1`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	// Laura sí lo lee con su WithPerson; sin persona, nadie lee el borrador.
	var n int
	if err := db.WithPerson(ctx, f.app, laura, false, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM events WHERE id = $1`, e.ID).Scan(&n)
	}); err != nil || n != 1 {
		t.Fatalf("Laura lee su evento: n = %d, err = %v", n, err)
	}
	if err := f.app.QueryRow(ctx, `SELECT count(*) FROM events WHERE id = $1`, e.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("sin persona se lee el borrador: n = %d, err = %v", n, err)
	}

	// Ya publicado, Andrés lo lee como cualquiera, pero sigue sin poder
	// cambiarlo ni verlo en /me.
	f.patch(laura, e.Slug, map[string]any{"description": longDescription, "address": "Calle 9 # 9-9"})
	f.ok(f.do(http.MethodPost, path+"/publish", laura, nil), http.StatusOK, nil)
	err = db.WithPerson(ctx, f.app, andres, false, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE events SET title = 'Robado' WHERE id = $1`, e.ID)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("Andrés actualizó el evento publicado de Laura")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	f.fails(f.do(http.MethodGet, path, andres, nil), 404, "EVENT_NOT_FOUND")
	f.fails(f.do(http.MethodPatch, path, andres, map[string]any{"title": "Ya es mío"}), 404, "EVENT_NOT_FOUND")
	f.fails(f.do(http.MethodPost, path+"/unpublish", andres, nil), 404, "EVENT_NOT_FOUND")
	var title, status string
	if err := f.admin.QueryRow(ctx, `SELECT title, status::text FROM events WHERE id = $1`, e.ID).Scan(&title, &status); err != nil ||
		title != e.Title || status != "published" {
		t.Fatalf("evento de Laura = %q %q (%v)", title, status, err)
	}
}

func TestNeedsPerson(t *testing.T) {
	f := newFixture(t)
	f.fails(f.do(http.MethodGet, "/me/events", uuid.Nil, nil), 401, "NO_PERSON")
	f.fails(f.do(http.MethodGet, "/me/events", uuid.New(), nil), 401, "NO_PERSON")

	// Sin PANEL_DEV_MODE no hay forma de entrar.
	off := newFixtureMode(t, false)
	laura := off.person("Laura (prueba)")
	off.fails(off.do(http.MethodGet, "/me/events", laura, nil), 401, "UNAUTHENTICATED")
	off.fails(off.do(http.MethodPost, "/me/events", laura, map[string]any{"title": "Nada"}), 401, "UNAUTHENTICATED")
}

// ---- N2.8: topes por persona, textos y moderación en la base ----

func TestEventLimitReached(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	// Se siembran limits.PersonEvents - 1 eventos directo en la base; uno
	// eliminado no cuenta; el último se crea por la API.
	f.exec(`
		INSERT INTO events (city_id, owner_user_id, slug, title, starts_at, ends_at)
		SELECT $1, $2, 'test-' || gen_random_uuid(), 'Sembrado ' || g,
		       now() + interval '1 day', now() + interval '2 days'
		FROM generate_series(1, $3::int) g`, c.id, laura, limits.PersonEvents-1)
	deleted := f.create(laura, newEvent(c, "Eliminado "+randomCode(5)))
	f.exec(`UPDATE events SET deleted_at = now() WHERE id = $1`, deleted.ID)
	f.create(laura, newEvent(c, "Último "+randomCode(5)))

	b := f.fails(f.do(http.MethodPost, "/me/events", laura, newEvent(c, "Uno más "+randomCode(5))), 409, "LIMIT_REACHED")
	if b.Error.Details["limit"] != float64(limits.PersonEvents) {
		t.Fatalf("details = %v", b.Error.Details)
	}
	// Otra persona no se ve afectada.
	f.create(f.person("Andrés (prueba)"), newEvent(c, "De Andrés "+randomCode(5)))
}

func TestEventCreateRateLimit(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	for range limits.PersonCreatesPerMinute {
		f.create(laura, newEvent(c, "Rápido "+randomCode(6)))
	}
	f.fails(f.do(http.MethodPost, "/me/events", laura, newEvent(c, "Uno más "+randomCode(6))), 429, "RATE_LIMITED")
}

func TestEventTextsRejectControlAndBidi(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")

	b := f.fails(f.do(http.MethodPost, "/me/events", laura, newEvent(c, "Concierto \u202Eotreicnoc")), 422, "VALIDATION_ERROR")
	if b.Error.Details["field"] != "title" {
		t.Fatalf("details = %v", b.Error.Details)
	}
	e := f.create(laura, newEvent(c, "Concierto "+randomCode(5)))
	path := "/me/events/" + e.Slug
	for field, value := range map[string]string{
		"title":       "Concierto\u2066 oculto",
		"description": "Música en vivo\x00 toda la noche",
		"hostName":    "Colectivo \u200FFicticio",
		"venueName":   "Parque\x07 Central",
		"address":     "Calle 1\u202A # 2-3",
	} {
		b := f.fails(f.do(http.MethodPatch, path, laura, map[string]any{field: value}), 422, "VALIDATION_ERROR")
		if b.Error.Details["field"] != field {
			t.Errorf("%s: details = %v", field, b.Error.Details)
		}
	}
	b = f.fails(f.upload(laura, e.Slug, pngBytes(t), "Tarima \u202E"), 422, "VALIDATION_ERROR")
	if b.Error.Details["field"] != "alt" {
		t.Fatalf("alt al subir: details = %v", b.Error.Details)
	}
	var got editable
	f.ok(f.upload(laura, e.Slug, pngBytes(t), "Tarima"), http.StatusCreated, &got)
	b = f.fails(f.do(http.MethodPatch, path+"/photos/"+got.Photos[0].ID.String(), laura, map[string]any{"alt": "Tarima\x07"}), 422, "VALIDATION_ERROR")
	if b.Error.Details["field"] != "alt" {
		t.Fatalf("alt al editar: details = %v", b.Error.Details)
	}

	// Nada de lo rechazado quedó guardado; los saltos de línea sí se aceptan.
	got = f.patch(laura, e.Slug, map[string]any{"description": "Primera línea.\nSegunda línea."})
	if got.Title != e.Title || got.Description != "Primera línea.\nSegunda línea." || got.HostName != "" || got.Photos[0].Alt != "Tarima" {
		t.Fatalf("datos guardados: %+v", got)
	}
}

func TestOwnerCannotModerateInDatabase(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	e := f.create(laura, newEvent(c, "Moderado "+randomCode(5)))
	f.exec(`UPDATE events SET status = 'suspended', moderation_note = 'Contenido que no es un evento.' WHERE id = $1`, e.ID)

	ctx := context.Background()
	for name, sql := range map[string]string{
		"salir de suspended": `UPDATE events SET status = 'published' WHERE id = $1`,
		"pasar a borrador":   `UPDATE events SET status = 'draft' WHERE id = $1`,
		"cambiar deleted_at": `UPDATE events SET deleted_at = now() WHERE id = $1`,
		"cambiar el motivo":  `UPDATE events SET moderation_note = '' WHERE id = $1`,
	} {
		err := db.WithPerson(ctx, f.app, laura, false, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql, e.ID)
			return err
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s: err = %v, want SQLSTATE 42501", name, err)
		}
	}
	// Tampoco puede suspender ni eliminar un evento propio sin suspender.
	other := f.create(laura, newEvent(c, "Libre "+randomCode(5)))
	err := db.WithPerson(ctx, f.app, laura, false, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE events SET status = 'suspended' WHERE id = $1`, other.ID)
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("suspender el propio: err = %v, want 42501", err)
	}

	var status, note string
	var deleted *time.Time
	if err := f.admin.QueryRow(ctx, `SELECT status::text, moderation_note, deleted_at FROM events WHERE id = $1`, e.ID).
		Scan(&status, &note, &deleted); err != nil || status != "suspended" || note == "" || deleted != nil {
		t.Fatalf("evento = %q %q %v (%v)", status, note, deleted, err)
	}

	// Editar lo demás sigue permitido, y como administradora sí puede moderar.
	f.patch(laura, e.Slug, map[string]any{"description": longDescription})
	errRollback := errors.New("deshacer")
	err = db.WithPerson(ctx, f.app, laura, true, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE events SET status = 'draft', moderation_note = '' WHERE id = $1`, e.ID); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("como administradora: %v", err)
	}
}

// Hallazgo B1 (qa-ataque): un NUL o bytes que no son UTF-8 en la ruta, la
// ciudad o el lugar llegaban a PostgreSQL (SQLSTATE 22021) y respondían 500.
func TestRejectNULAndInvalidUTF8(t *testing.T) {
	f := newFixture(t)
	c := f.city(true)
	laura := f.person("Laura (prueba)")
	e := f.create(laura, newEvent(c, "Feria del libro"))
	for _, bad := range []string{"%00", "%F0%9F%92%A9%00", "%FF"} {
		base := "/me/events/" + bad
		f.fails(f.do(http.MethodGet, base, laura, nil), http.StatusNotFound, "EVENT_NOT_FOUND")
		f.fails(f.do(http.MethodPatch, base, laura, map[string]any{"title": "Otro título"}), http.StatusNotFound, "EVENT_NOT_FOUND")
		f.fails(f.do(http.MethodPost, base+"/publish", laura, nil), http.StatusNotFound, "EVENT_NOT_FOUND")
		f.fails(f.do(http.MethodDelete, base+"/photos/"+uuid.NewString(), laura, nil), http.StatusNotFound, "EVENT_NOT_FOUND")
	}
	body := newEvent(c, "Feria del libro")
	body["citySlug"] = c.slug + "\x00"
	f.fails(f.do(http.MethodPost, "/me/events", laura, body), http.StatusUnprocessableEntity, "CITY_NOT_AVAILABLE")
	b := f.fails(f.do(http.MethodPatch, "/me/events/"+e.Slug, laura, map[string]any{"placeSlug": "lugar\x00"}),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if b.Error.Details["field"] != "placeSlug" {
		t.Fatalf("details = %v", b.Error.Details)
	}
}
