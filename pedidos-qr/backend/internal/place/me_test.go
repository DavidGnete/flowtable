package place_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"math/big"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/place"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/platform/limits"
	"pedidos-qr/backend/internal/tenant"
)

// Pruebas de N2.7 (contracts.md) para /me/places: fotos, guardar a medias,
// aislamiento entre personas, rutas estables y que lo eliminado no salga en
// público. Cada prueba crea sus propias personas, ciudades y lugares
// (rutas test-<uuid>) y los borra al terminar: la base es compartida.

type meFixture struct {
	t      *testing.T
	app    *pgxpool.Pool
	admin  *pgxpool.Pool
	router http.Handler
	city   testCity
	// mediaDir es la carpeta de las fotos de esta prueba.
	mediaDir string
}

type testCity struct {
	id   uuid.UUID
	slug string
}

func newMeFixture(t *testing.T) *meFixture {
	t.Helper()
	app := dbtest.AppPool(t)
	f := &meFixture{t: t, app: app, admin: dbtest.AdminPool(t)}
	f.mediaDir = t.TempDir()
	f.router = meRouter(t, app, f.mediaDir, true)
	f.city = f.newCity(true)
	return f
}

func meRouter(t *testing.T, app *pgxpool.Pool, mediaDir string, devMode bool) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := media.NewStore(mediaDir)
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(ctx context.Context, id uuid.UUID) (auth.PersonIdentity, error) {
		return tenant.ResolveDevPerson(ctx, app, id)
	}
	r := chi.NewRouter()
	r.Route("/me", func(r chi.Router) {
		r.Use(auth.Person(resolve, devMode, log))
		place.MeRoutes(r, app, log, store)
	})
	return r
}

func (f *meFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.admin.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%s: %v", strings.Fields(sql)[0], err)
	}
}

func randomLetters(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		b[i] = letters[k.Int64()]
	}
	return string(b)
}

// insertWithCode reintenta con otro código DANE (letras: nunca choca con
// los reales) si el elegido ya existe.
func (f *meFixture) insertWithCode(n int, sql string, args ...any) uuid.UUID {
	f.t.Helper()
	for range 50 {
		var id uuid.UUID
		err := f.admin.QueryRow(context.Background(), sql, append([]any{randomLetters(n)}, args...)...).Scan(&id)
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

func (f *meFixture) newCity(published bool) testCity {
	f.t.Helper()
	deptID := f.insertWithCode(2, `
		INSERT INTO departments (dane_code, name, slug, is_published)
		VALUES ($1, 'Depto de prueba', $2, true) RETURNING id`, "test-"+uuid.NewString())
	f.t.Cleanup(func() {
		if _, err := f.admin.Exec(context.Background(), "DELETE FROM departments WHERE id = $1", deptID); err != nil {
			f.t.Errorf("limpiar departamento: %v", err)
		}
	})
	c := testCity{slug: "test-" + uuid.NewString()}
	c.id = f.insertWithCode(5, `
		INSERT INTO cities (dane_code, department_id, name, slug, is_published)
		VALUES ($1, $2, 'Ciudad de prueba', $3, $4) RETURNING id`, deptID, c.slug, published)
	f.t.Cleanup(func() {
		ctx := context.Background()
		// Primero lo que apunta a la ciudad (lugares y eventos de la prueba).
		_, _ = f.admin.Exec(ctx, "DELETE FROM events WHERE city_id = $1", c.id)
		_, _ = f.admin.Exec(ctx, "DELETE FROM stores WHERE city_id = $1", c.id)
		if _, err := f.admin.Exec(ctx, "DELETE FROM cities WHERE id = $1", c.id); err != nil {
			f.t.Errorf("limpiar ciudad: %v", err)
		}
	})
	return c
}

// newPerson crea una persona de prueba (users.is_dev), como las del seed.
func (f *meFixture) newPerson(name string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	err := f.admin.QueryRow(context.Background(), `
		INSERT INTO users (email, name, password_hash, is_dev)
		VALUES ($1, $2, '!dev-no-login', true) RETURNING id`,
		"test-"+uuid.NewString()+"@example.invalid", name).Scan(&id)
	if err != nil {
		f.t.Fatalf("insertar persona: %v", err)
	}
	f.t.Cleanup(func() {
		ctx := context.Background()
		_, _ = f.admin.Exec(ctx, "DELETE FROM stores WHERE created_by = $1", id)
		if _, err := f.admin.Exec(ctx, "DELETE FROM users WHERE id = $1", id); err != nil {
			f.t.Errorf("limpiar persona: %v", err)
		}
	})
	return id
}

// ---- Peticiones ----

func (f *meFixture) do(person uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	f.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if person != uuid.Nil {
		req.Header.Set(auth.DevPersonHeader, person.String())
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *meFixture) upload(person uuid.UUID, slug string, data []byte, alt string) *httptest.ResponseRecorder {
	f.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if alt != "" {
		_ = mw.WriteField("alt", alt)
	}
	fw, err := mw.CreateFormFile("file", "foto.png")
	if err != nil {
		f.t.Fatal(err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/me/places/"+slug+"/photos", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set(auth.DevPersonHeader, person.String())
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	for x := range 16 {
		for y := range 12 {
			img.Set(x, y, color.RGBA{R: uint8(x * 10), G: 120, B: uint8(y * 10), A: 255}) // #nosec G115 -- valores pequeños
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func editable(t *testing.T, rec *httptest.ResponseRecorder, want int) place.Editable {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, se esperaba %d: %s", rec.Code, want, rec.Body.String())
	}
	var e place.Editable
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("respuesta: %v", err)
	}
	return e
}

type apiErr struct {
	Error struct {
		Code    string         `json:"code"`
		Details map[string]any `json:"details"`
	} `json:"error"`
}

func expectError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) apiErr {
	t.Helper()
	var e apiErr
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if rec.Code != status || e.Error.Code != code {
		t.Fatalf("se esperaba %d %s, llegó %d: %s", status, code, rec.Code, rec.Body.String())
	}
	return e
}

func (f *meFixture) create(person uuid.UUID, name string) place.Editable {
	f.t.Helper()
	return editable(f.t, f.do(person, http.MethodPost, "/me/places", map[string]any{
		"name": name, "typeSlug": "restaurant", "citySlug": f.city.slug,
	}), http.StatusCreated)
}

// ready completa un lugar para publicarlo: descripción, dirección y una foto.
func (f *meFixture) ready(person uuid.UUID, slug string) {
	f.t.Helper()
	editable(f.t, f.do(person, http.MethodPatch, "/me/places/"+slug, map[string]any{
		"description": "Una fonda de prueba con comida casera y buena música.",
		"address":     "Calle 10 # 40-20",
	}), http.StatusOK)
	editable(f.t, f.upload(person, slug, pngBytes(f.t), "Fachada"), http.StatusCreated)
}

func uniqueName(prefix string) string { return prefix + " " + randomLetters(10) }

// fileExists dice si el archivo de una llave stores/… está guardado.
func (f *meFixture) fileExists(key string) bool {
	_, err := os.Stat(filepath.Join(f.mediaDir, filepath.FromSlash(key)))
	return err == nil
}

// ---- Pruebas ----

func TestMePlacesSaveInPartsAndComeBack(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")

	name := uniqueName("Fonda La Palma")
	e := f.create(laura, name)
	if e.Status != "draft" || e.Name != name || e.MenuEnabled || e.Type.Slug != "restaurant" || e.City.Slug != f.city.slug {
		t.Fatalf("borrador: %+v", e)
	}
	if e.PublicPath != "/"+f.city.slug+"/"+e.Slug || e.Limits.Photos != 3 || len(e.Hours) != 7 {
		t.Fatalf("ruta, límites u horario: %+v", e)
	}
	if !slices.Equal(e.Missing, []string{"photos"}) {
		t.Fatalf("missing: %v", e.Missing)
	}
	var createdBy *uuid.UUID
	var role string
	if err := f.admin.QueryRow(context.Background(), `
		SELECT s.created_by, m.role::text FROM stores s JOIN memberships m ON m.store_id = s.id
		WHERE s.id = $1`, e.ID).Scan(&createdBy, &role); err != nil || createdBy == nil || *createdBy != laura || role != "owner" {
		t.Fatalf("created_by y membership owner: %v %v %q", err, createdBy, role)
	}

	base := "/me/places/" + e.Slug
	editable(t, f.do(laura, http.MethodPatch, base, map[string]any{"description": "Comida casera.\nAbierto los domingos."}), http.StatusOK)
	editable(t, f.do(laura, http.MethodPatch, base, map[string]any{"color": "wine"}), http.StatusOK)
	editable(t, f.do(laura, http.MethodPut, base+"/hours", map[string]any{"hours": []map[string]any{
		{"weekday": 1, "ranges": []map[string]string{{"opens": "08:00", "closes": "12:00"}, {"opens": "14:00", "closes": "22:00"}}},
		{"weekday": 6, "ranges": []map[string]string{{"opens": "20:00", "closes": "02:00"}}},
		{"weekday": 2, "ranges": []map[string]string{{"opens": "00:00", "closes": "23:59"}}},
	}}), http.StatusOK)
	nextYear := time.Now().AddDate(1, 0, 0).Format(time.DateOnly)
	editable(t, f.do(laura, http.MethodPut, base+"/special-days", map[string]any{"specialDays": []map[string]any{
		{"day": nextYear, "closed": true, "note": "Vacaciones"},
	}}), http.StatusOK)
	editable(t, f.do(laura, http.MethodPatch, base, map[string]any{"address": "Carrera 70 # 44-10"}), http.StatusOK)

	// Volver más tarde: todo sigue ahí.
	got := editable(t, f.do(laura, http.MethodGet, base, nil), http.StatusOK)
	if got.Description != "Comida casera.\nAbierto los domingos." || got.Color != "wine" || got.Address != "Carrera 70 # 44-10" {
		t.Fatalf("datos: %+v", got)
	}
	if r := got.Hours[0].Ranges; len(r) != 2 || r[0].Opens != "08:00" || r[1].Closes != "22:00" {
		t.Fatalf("lunes: %+v", got.Hours[0])
	}
	if r := got.Hours[5].Ranges; len(r) != 1 || r[0].Opens != "20:00" || r[0].Closes != "02:00" {
		t.Fatalf("sábado: %+v", got.Hours[5])
	}
	if r := got.Hours[1].Ranges; len(r) != 1 || r[0].Opens != "00:00" || r[0].Closes != "23:59" {
		t.Fatalf("martes 24 horas: %+v", got.Hours[1])
	}
	if len(got.SpecialDays) != 1 || got.SpecialDays[0].Day != nextYear || !got.SpecialDays[0].Closed || got.SpecialDays[0].Note != "Vacaciones" {
		t.Fatalf("días especiales: %+v", got.SpecialDays)
	}
	if !slices.Equal(got.Missing, []string{"photos"}) {
		t.Fatalf("missing: %v", got.Missing)
	}

	// Reemplazar el horario borra el anterior.
	got = editable(t, f.do(laura, http.MethodPut, base+"/hours", map[string]any{"hours": []any{}}), http.StatusOK)
	for _, d := range got.Hours {
		if len(d.Ranges) != 0 {
			t.Fatalf("horario vacío: %+v", got.Hours)
		}
	}

	// El listado de la persona lo trae, sin foto todavía.
	rec := f.do(laura, http.MethodGet, "/me/places", nil)
	var list struct {
		Places []place.ListItem `json:"places"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil {
		t.Fatalf("listar: %d %s", rec.Code, rec.Body.String())
	}
	if len(list.Places) != 1 || list.Places[0].Slug != e.Slug || list.Places[0].Photo != nil || list.Places[0].Status != "draft" {
		t.Fatalf("listado: %+v", list.Places)
	}
}

func TestMePlacesPhotos(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	e := f.create(laura, uniqueName("Hotel Prueba"))
	base := "/me/places/" + e.Slug
	editable(t, f.do(laura, http.MethodPatch, base, map[string]any{
		"description": "Un hotel de prueba frente al parque principal.", "address": "Calle 1 # 2-3",
	}), http.StatusOK)

	// Publicar con 0 fotos: NOT_READY con lo que falta.
	ae := expectError(t, f.do(laura, http.MethodPost, base+"/publish", nil), http.StatusUnprocessableEntity, "NOT_READY")
	if m, _ := ae.Error.Details["missing"].([]any); len(m) != 1 || m[0] != "photos" {
		t.Fatalf("missing: %v", ae.Error.Details)
	}

	// Un archivo que no es imagen: 422.
	expectError(t, f.upload(laura, e.Slug, []byte("esto no es una foto, es texto"), ""), http.StatusUnprocessableEntity, "INVALID_IMAGE")
	// Texto alternativo largo: 422.
	expectError(t, f.upload(laura, e.Slug, pngBytes(t), strings.Repeat("a", 141)), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Tres fotos entran; la cuarta no (límite en el servidor).
	var last place.Editable
	for i := range 3 {
		last = editable(t, f.upload(laura, e.Slug, pngBytes(t), "Foto "+string(rune('A'+i))), http.StatusCreated)
	}
	if len(last.Photos) != 3 || !media.ValidStoreKey(last.Photos[0].Key) || !strings.Contains(last.Photos[0].Key, e.ID.String()) {
		t.Fatalf("fotos: %+v", last.Photos)
	}
	if last.Photos[0].Alt != "Foto A" || last.Photos[2].Alt != "Foto C" || len(last.Missing) != 0 {
		t.Fatalf("orden, alt o missing: %+v %v", last.Photos, last.Missing)
	}
	expectError(t, f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusConflict, "PHOTO_LIMIT")

	// Ordenar: deben ir exactamente las fotos del lugar.
	ids := []uuid.UUID{last.Photos[2].ID, last.Photos[0].ID, last.Photos[1].ID}
	got := editable(t, f.do(laura, http.MethodPut, base+"/photos/order", map[string]any{"ids": ids}), http.StatusOK)
	if got.Photos[0].ID != ids[0] || got.Photos[1].ID != ids[1] || got.Photos[2].ID != ids[2] {
		t.Fatalf("orden: %+v", got.Photos)
	}
	expectError(t, f.do(laura, http.MethodPut, base+"/photos/order", map[string]any{"ids": ids[:2]}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	expectError(t, f.do(laura, http.MethodPut, base+"/photos/order", map[string]any{"ids": []uuid.UUID{ids[0], ids[0], ids[1]}}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	expectError(t, f.do(laura, http.MethodPut, base+"/photos/order", map[string]any{"ids": []uuid.UUID{ids[0], ids[1], uuid.New()}}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Texto alternativo.
	got = editable(t, f.do(laura, http.MethodPatch, base+"/photos/"+ids[0].String(), map[string]any{"alt": "Habitación doble"}), http.StatusOK)
	if got.Photos[0].Alt != "Habitación doble" {
		t.Fatalf("alt: %+v", got.Photos[0])
	}
	expectError(t, f.do(laura, http.MethodPatch, base+"/photos/"+ids[0].String(), map[string]any{"alt": strings.Repeat("b", 141)}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	expectError(t, f.do(laura, http.MethodPatch, base+"/photos/"+uuid.NewString(), map[string]any{"alt": "x"}), http.StatusNotFound, "PHOTO_NOT_FOUND")

	// Publicar: ya está listo y se ve en público.
	pub := editable(t, f.do(laura, http.MethodPost, base+"/publish", nil), http.StatusOK)
	if pub.Status != "published" {
		t.Fatalf("estado: %s", pub.Status)
	}
	if _, err := place.Get(context.Background(), f.app, f.city.id, e.Slug, time.Now()); err != nil {
		t.Fatalf("público después de publicar: %v", err)
	}

	// Borrar fotos de un publicado: la última no. Borrar la foto borra su archivo.
	keyOf := map[uuid.UUID]string{}
	for _, p := range last.Photos {
		keyOf[p.ID] = p.Key
		if !f.fileExists(p.Key) {
			t.Fatalf("falta el archivo de %s", p.Key)
		}
	}
	editable(t, f.do(laura, http.MethodDelete, base+"/photos/"+ids[0].String(), nil), http.StatusOK)
	if f.fileExists(keyOf[ids[0]]) {
		t.Fatalf("el archivo de la foto borrada sigue: %s", keyOf[ids[0]])
	}
	editable(t, f.do(laura, http.MethodDelete, base+"/photos/"+ids[1].String(), nil), http.StatusOK)
	expectError(t, f.do(laura, http.MethodDelete, base+"/photos/"+ids[2].String(), nil), http.StatusConflict, "LAST_PHOTO")
	if !f.fileExists(keyOf[ids[2]]) {
		t.Fatal("LAST_PHOTO no debe borrar el archivo")
	}
	if got := editable(t, f.do(laura, http.MethodGet, base, nil), http.StatusOK); len(got.Photos) != 1 || got.Photos[0].ID != ids[2] {
		t.Fatalf("la última foto sigue: %+v", got.Photos)
	}

	// Despublicado sí se puede quedar sin fotos.
	if got := editable(t, f.do(laura, http.MethodPost, base+"/unpublish", nil), http.StatusOK); got.Status != "draft" {
		t.Fatalf("despublicar: %s", got.Status)
	}
	got = editable(t, f.do(laura, http.MethodDelete, base+"/photos/"+ids[2].String(), nil), http.StatusOK)
	if len(got.Photos) != 0 || !slices.Contains(got.Missing, "photos") {
		t.Fatalf("sin fotos: %+v", got)
	}
	if f.fileExists(keyOf[ids[2]]) {
		t.Fatal("el archivo de la última foto sigue")
	}
	expectError(t, f.do(laura, http.MethodDelete, base+"/photos/"+ids[2].String(), nil), http.StatusNotFound, "PHOTO_NOT_FOUND")
}

func TestMePlacesPhotoLimitFromPlaceLimits(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	e := f.create(laura, uniqueName("Mirador"))
	// limits sale del lugar (regla 12): con 1, la segunda foto no entra.
	f.exec(`UPDATE stores SET limits = '{"photos": 1}' WHERE id = $1`, e.ID)
	got := editable(t, f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusCreated)
	if got.Limits.Photos != 1 {
		t.Fatalf("limits: %+v", got.Limits)
	}
	expectError(t, f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusConflict, "PHOTO_LIMIT")
	// Y nunca más de 3, aunque limits diga más.
	f.exec(`UPDATE stores SET limits = '{"photos": 10}' WHERE id = $1`, e.ID)
	for range 2 {
		editable(t, f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusCreated)
	}
	expectError(t, f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusConflict, "PHOTO_LIMIT")
}

func TestMePlacesIsolationBetweenPersons(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	andres := f.newPerson("Andrés (prueba)")
	e := f.create(laura, uniqueName("Café de Laura"))
	f.ready(laura, e.Slug)
	photoID := editable(t, f.do(laura, http.MethodGet, "/me/places/"+e.Slug, nil), http.StatusOK).Photos[0].ID
	base := "/me/places/" + e.Slug

	// Andrés no ve ni edita el lugar de Laura: siempre 404, sin decir si existe.
	attempts := []*httptest.ResponseRecorder{
		f.do(andres, http.MethodGet, base, nil),
		f.do(andres, http.MethodPatch, base, map[string]any{"name": "Robado"}),
		f.do(andres, http.MethodPut, base+"/hours", map[string]any{"hours": []any{}}),
		f.do(andres, http.MethodPut, base+"/special-days", map[string]any{"specialDays": []any{}}),
		f.do(andres, http.MethodPatch, base+"/photos/"+photoID.String(), map[string]any{"alt": "x"}),
		f.do(andres, http.MethodPut, base+"/photos/order", map[string]any{"ids": []uuid.UUID{photoID}}),
		f.do(andres, http.MethodDelete, base+"/photos/"+photoID.String(), nil),
		f.do(andres, http.MethodPost, base+"/publish", nil),
		f.do(andres, http.MethodPost, base+"/unpublish", nil),
		f.upload(andres, e.Slug, pngBytes(t), ""),
	}
	for i, rec := range attempts {
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "PLACE_NOT_FOUND") {
			t.Errorf("intento %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	// Un slug que no existe responde igual.
	expectError(t, f.do(andres, http.MethodGet, "/me/places/test-"+uuid.NewString(), nil), http.StatusNotFound, "PLACE_NOT_FOUND")

	// El listado de Andrés está vacío y lo de Laura sigue igual.
	rec := f.do(andres, http.MethodGet, "/me/places", nil)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"places":[]}` {
		t.Fatalf("listado de Andrés: %s", rec.Body.String())
	}
	got := editable(t, f.do(laura, http.MethodGet, base, nil), http.StatusOK)
	if got.Name != e.Name || len(got.Photos) != 1 || got.Photos[0].Alt != "Fachada" || got.Status != "draft" {
		t.Fatalf("lo de Laura cambió: %+v", got)
	}
}

func TestMePlacesSlugs(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	sofia := f.newPerson("Sofía (prueba)")

	// Nombres repetidos (de cualquier persona): -2 y -3. Sin tildes ni mayúsculas.
	suffix := randomLetters(8)
	name := "Panadería Ñapa " + suffix
	want := "panaderia-napa-" + suffix
	a := f.create(laura, name)
	b := f.create(sofia, name)
	c := f.create(laura, name)
	if a.Slug != want || b.Slug != want+"-2" || c.Slug != want+"-3" {
		t.Fatalf("rutas: %s %s %s", a.Slug, b.Slug, c.Slug)
	}

	// Un nombre reservado ("Eventos" es /<ciudad>/eventos) recibe sufijo.
	ev := f.create(laura, "Eventos")
	if ev.Slug == "eventos" || !strings.HasPrefix(ev.Slug, "eventos-") {
		t.Fatalf("ruta reservada: %s", ev.Slug)
	}
	// Y el nombre de una categoría también ("Hoteles" es /<ciudad>/hoteles).
	if h := f.create(laura, "Hoteles"); h.Slug == "hoteles" {
		t.Fatalf("ruta de categoría: %s", h.Slug)
	}

	// Un evento con esa ruta también la ocupa.
	evSlug := "test-" + uuid.NewString()
	f.exec(`INSERT INTO events (city_id, slug, title, starts_at, ends_at, status)
	        VALUES ($1, $2, 'Evento de prueba', now() + interval '1 day', now() + interval '2 days', 'published')`,
		f.city.id, evSlug)
	if p := f.create(laura, evSlug); p.Slug != evSlug+"-2" {
		t.Fatalf("ruta de un evento: %s", p.Slug)
	}

	// El slug no cambia al renombrar.
	got := editable(t, f.do(laura, http.MethodPatch, "/me/places/"+a.Slug, map[string]any{"name": "Otro nombre muy distinto"}), http.StatusOK)
	if got.Slug != a.Slug || got.Name != "Otro nombre muy distinto" || got.PublicPath != "/"+f.city.slug+"/"+a.Slug {
		t.Fatalf("renombrar: %+v", got)
	}
}

func TestMePlacesValidation(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	hidden := f.newCity(false)

	cases := []struct {
		body  map[string]any
		code  string
		field string
	}{
		{map[string]any{"name": "A", "typeSlug": "restaurant", "citySlug": f.city.slug}, "VALIDATION_ERROR", "name"},
		{map[string]any{"name": strings.Repeat("n", 81), "typeSlug": "restaurant", "citySlug": f.city.slug}, "VALIDATION_ERROR", "name"},
		{map[string]any{"name": "Fonda", "typeSlug": "spaceship", "citySlug": f.city.slug}, "VALIDATION_ERROR", "typeSlug"},
		{map[string]any{"name": "Fonda", "typeSlug": "restaurant", "citySlug": f.city.slug, "color": "pink"}, "VALIDATION_ERROR", "color"},
		{map[string]any{"name": "Fonda", "typeSlug": "restaurant", "citySlug": hidden.slug}, "CITY_NOT_AVAILABLE", ""},
		{map[string]any{"name": "Fonda", "typeSlug": "restaurant", "citySlug": "test-" + uuid.NewString()}, "CITY_NOT_AVAILABLE", ""},
	}
	for i, tc := range cases {
		ae := expectError(t, f.do(laura, http.MethodPost, "/me/places", tc.body), http.StatusUnprocessableEntity, tc.code)
		if tc.field != "" && ae.Error.Details["field"] != tc.field {
			t.Errorf("caso %d: field %v", i, ae.Error.Details)
		}
	}

	e := f.create(laura, uniqueName("Museo"))
	base := "/me/places/" + e.Slug
	patches := []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"name": " x "}, "name"},
		{map[string]any{"description": strings.Repeat("d", 1001)}, "description"},
		{map[string]any{"address": strings.Repeat("a", 201)}, "address"},
		{map[string]any{"color": "black"}, "color"},
		{map[string]any{"typeSlug": "nope"}, "typeSlug"},
	}
	for i, tc := range patches {
		ae := expectError(t, f.do(laura, http.MethodPatch, base, tc.body), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		if ae.Error.Details["field"] != tc.field {
			t.Errorf("patch %d: field %v", i, ae.Error.Details)
		}
	}
	// Cambiar de tipo con un tipo real sí se puede.
	if got := editable(t, f.do(laura, http.MethodPatch, base, map[string]any{"typeSlug": "tourist-site"}), http.StatusOK); got.Type.PathSegment != "sitios-turisticos" {
		t.Fatalf("tipo: %+v", got.Type)
	}

	expectError(t, f.do(laura, http.MethodPut, base+"/hours", map[string]any{"hours": []map[string]any{
		{"weekday": 1, "ranges": []map[string]string{{"opens": "08:00", "closes": "12:00"}, {"opens": "11:00", "closes": "13:00"}}},
	}}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	past := time.Now().AddDate(0, 0, -2).Format(time.DateOnly)
	expectError(t, f.do(laura, http.MethodPut, base+"/special-days", map[string]any{"specialDays": []map[string]any{
		{"day": past, "closed": true},
	}}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// Nada de lo rechazado quedó guardado.
	got := editable(t, f.do(laura, http.MethodGet, base, nil), http.StatusOK)
	if got.Name != e.Name || got.Description != "" || got.Color != "green" || len(got.SpecialDays) != 0 {
		t.Fatalf("quedó algo rechazado: %+v", got)
	}
}

func TestMePlacesSuspendedCannotPublish(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	e := f.create(laura, uniqueName("Bar"))
	f.ready(laura, e.Slug)
	base := "/me/places/" + e.Slug
	editable(t, f.do(laura, http.MethodPost, base+"/publish", nil), http.StatusOK)

	// Un administrador lo oculta (lo hace el módulo admin; aquí, directo en la base).
	f.exec(`UPDATE stores SET status = 'suspended', moderation_note = 'Fotos de otro lugar' WHERE id = $1`, e.ID)
	got := editable(t, f.do(laura, http.MethodGet, base, nil), http.StatusOK)
	if got.Status != "suspended" || got.ModerationNote != "Fotos de otro lugar" {
		t.Fatalf("suspendido: %+v", got)
	}
	expectError(t, f.do(laura, http.MethodPost, base+"/publish", nil), http.StatusConflict, "SUSPENDED")
	expectError(t, f.do(laura, http.MethodPost, base+"/unpublish", nil), http.StatusConflict, "SUSPENDED")
	if _, err := place.Get(context.Background(), f.app, f.city.id, e.Slug, time.Now()); !errors.Is(err, place.ErrNotFound) {
		t.Fatalf("un suspendido no es público: %v", err)
	}
	// Puede seguir corrigiendo su página.
	editable(t, f.do(laura, http.MethodPatch, base, map[string]any{"description": "Descripción corregida con fotos propias."}), http.StatusOK)
}

func TestMePlacesDeletedIsNotPublic(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	e := f.create(laura, uniqueName("Sitio"))
	f.ready(laura, e.Slug)
	editable(t, f.do(laura, http.MethodPost, "/me/places/"+e.Slug+"/publish", nil), http.StatusOK)

	ctx := context.Background()
	cities := []uuid.UUID{f.city.id}
	visible := func() (get, byID, list, sitemap bool, count int) {
		_, err := place.Get(ctx, f.app, f.city.id, e.Slug, time.Now())
		if err != nil && !errors.Is(err, place.ErrNotFound) {
			t.Fatal(err)
		}
		get = err == nil
		_, err = place.GetByID(ctx, f.app, e.ID, cities)
		if err != nil && !errors.Is(err, place.ErrNotFound) {
			t.Fatal(err)
		}
		byID = err == nil
		ps, total, err := place.List(ctx, f.app, place.ListParams{CityIDs: cities, Limit: 48}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		list = len(ps) == 1 && total == 1
		sm, err := place.ListForSitemap(ctx, f.app, cities, 100)
		if err != nil {
			t.Fatal(err)
		}
		sitemap = len(sm) == 1
		counts, err := place.CountByType(ctx, f.app, cities)
		if err != nil {
			t.Fatal(err)
		}
		return get, byID, list, sitemap, counts["restaurant"]
	}
	if g, b, l, s, n := visible(); !g || !b || !l || !s || n != 1 {
		t.Fatalf("publicado debería verse: %v %v %v %v %d", g, b, l, s, n)
	}

	// Un administrador lo elimina (borrado lógico).
	f.exec(`UPDATE stores SET deleted_at = now() WHERE id = $1`, e.ID)
	if g, b, l, s, n := visible(); g || b || l || s || n != 0 {
		t.Fatalf("eliminado no debería verse: %v %v %v %v %d", g, b, l, s, n)
	}
	// Las fotos tampoco se leen en público.
	var photos int
	if err := f.app.QueryRow(ctx, `SELECT count(*) FROM place_photos WHERE store_id = $1`, e.ID).Scan(&photos); err != nil || photos != 0 {
		t.Fatalf("fotos públicas de un eliminado: %v %d", err, photos)
	}
	// Y sale de /me.
	expectError(t, f.do(laura, http.MethodGet, "/me/places/"+e.Slug, nil), http.StatusNotFound, "PLACE_NOT_FOUND")
	expectError(t, f.do(laura, http.MethodPost, "/me/places/"+e.Slug+"/publish", nil), http.StatusNotFound, "PLACE_NOT_FOUND")
	if rec := f.do(laura, http.MethodGet, "/me/places", nil); strings.Contains(rec.Body.String(), e.Slug) {
		t.Fatalf("listado con un eliminado: %s", rec.Body.String())
	}
}

func TestMePlacesNeedsPerson(t *testing.T) {
	f := newMeFixture(t)
	expectError(t, f.do(uuid.Nil, http.MethodGet, "/me/places", nil), http.StatusUnauthorized, "NO_PERSON")
	// Una persona que no es de prueba no entra.
	var real uuid.UUID
	if err := f.admin.QueryRow(context.Background(), `
		INSERT INTO users (email, name, password_hash) VALUES ($1, 'Persona real (prueba)', '!no-login') RETURNING id`,
		"test-"+uuid.NewString()+"@example.invalid").Scan(&real); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.admin.Exec(context.Background(), "DELETE FROM users WHERE id = $1", real) })
	expectError(t, f.do(real, http.MethodGet, "/me/places", nil), http.StatusUnauthorized, "NO_PERSON")

	// Sin PANEL_DEV_MODE: 401 siempre.
	laura := f.newPerson("Laura (prueba)")
	f.router = meRouter(t, f.app, f.mediaDir, false)
	expectError(t, f.do(laura, http.MethodGet, "/me/places", nil), http.StatusUnauthorized, "UNAUTHENTICATED")
	expectError(t, f.do(laura, http.MethodPost, "/me/places", map[string]any{"name": "Fonda", "typeSlug": "restaurant", "citySlug": f.city.slug}), http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestMePlacesPublishNeedsOnlyAPhoto(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	e := f.create(laura, uniqueName("Mirador sin datos"))
	base := "/me/places/" + e.Slug

	// Sin descripción, dirección ni horario: solo falta la foto.
	ae := expectError(t, f.do(laura, http.MethodPost, base+"/publish", nil), http.StatusUnprocessableEntity, "NOT_READY")
	if m, _ := ae.Error.Details["missing"].([]any); len(m) != 1 || m[0] != "photos" {
		t.Fatalf("missing: %v", ae.Error.Details)
	}
	got := editable(t, f.upload(laura, e.Slug, pngBytes(t), ""), http.StatusCreated)
	if len(got.Missing) != 0 || got.Description != "" || got.Address != "" {
		t.Fatalf("con una foto ya está listo: %+v", got)
	}
	if pub := editable(t, f.do(laura, http.MethodPost, base+"/publish", nil), http.StatusOK); pub.Status != "published" {
		t.Fatalf("estado: %s", pub.Status)
	}
	// La descripción corta o vacía se puede guardar también ya publicado.
	editable(t, f.do(laura, http.MethodPatch, base, map[string]any{"description": "Corta", "address": ""}), http.StatusOK)
	p, err := place.Get(context.Background(), f.app, f.city.id, e.Slug, time.Now())
	if err != nil || p.Description != "Corta" || p.Address != "" {
		t.Fatalf("público: %v %+v", err, p)
	}
}

func TestMePlacesSlugTakenByOthersDraftEvent(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	sofia := f.newPerson("Sofía (prueba)")

	// Sofía tiene un evento en borrador con la ruta X. La RLS se lo oculta a
	// la API, pero el trigger (SECURITY DEFINER) sí lo ve.
	x := "test-" + uuid.NewString()
	f.exec(`INSERT INTO events (city_id, owner_user_id, slug, title, starts_at, ends_at, status)
	        VALUES ($1, $2, $3, 'Borrador de Sofía', now() + interval '1 day', now() + interval '2 days', 'draft')`,
		f.city.id, sofia, x)
	var visible bool
	if err := f.app.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM events WHERE slug = $1)`, x).Scan(&visible); err != nil || visible {
		t.Fatalf("la prueba supone que la API no ve el borrador ajeno: %v %v", err, visible)
	}

	// Laura crea un lugar cuyo nombre da X: queda en X-2, sin error 500.
	if p := f.create(laura, x); p.Slug != x+"-2" {
		t.Fatalf("ruta: %s, want %s-2", p.Slug, x)
	}
}

// ---- N2.8: topes por persona y textos ----

func TestMePlacesLimitReached(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	// Se siembran limits.PersonPlaces - 1 lugares directo en la base (uno
	// eliminado no cuenta) y se crea el último por la API.
	f.exec(`
		WITH s AS (
			INSERT INTO stores (slug, name, business_type, city_id, place_type, created_by)
			SELECT 'test-' || gen_random_uuid(), 'Sembrado ' || g, 'other', $1, 'restaurant', $2
			FROM generate_series(1, $3::int) g
			RETURNING id
		)
		INSERT INTO memberships (store_id, user_id, role) SELECT id, $2, 'owner' FROM s`,
		f.city.id, laura, limits.PersonPlaces-1)
	deleted := f.create(laura, uniqueName("Eliminado"))
	f.exec(`UPDATE stores SET deleted_at = now() WHERE id = $1`, deleted.ID)
	f.create(laura, uniqueName("Último"))

	ae := expectError(t, f.do(laura, http.MethodPost, "/me/places", map[string]any{
		"name": uniqueName("Uno más"), "typeSlug": "restaurant", "citySlug": f.city.slug,
	}), http.StatusConflict, "LIMIT_REACHED")
	if ae.Error.Details["limit"] != float64(limits.PersonPlaces) {
		t.Fatalf("details = %v", ae.Error.Details)
	}
	// Otra persona no se ve afectada.
	f.create(f.newPerson("Andrés (prueba)"), uniqueName("De Andrés"))
}

func TestMePlacesCreateRateLimit(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	for range limits.PersonCreatesPerMinute {
		f.create(laura, uniqueName("Rápido"))
	}
	expectError(t, f.do(laura, http.MethodPost, "/me/places", map[string]any{
		"name": uniqueName("Uno más"), "typeSlug": "restaurant", "citySlug": f.city.slug,
	}), http.StatusTooManyRequests, "RATE_LIMITED")
}

func TestMePlacesRejectControlAndBidi(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	ae := expectError(t, f.do(laura, http.MethodPost, "/me/places", map[string]any{
		"name": "Fonda \u202Eazlap", "typeSlug": "restaurant", "citySlug": f.city.slug,
	}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if ae.Error.Details["field"] != "name" {
		t.Fatalf("details = %v", ae.Error.Details)
	}
	e := f.create(laura, uniqueName("Fonda"))
	base := "/me/places/" + e.Slug
	for field, value := range map[string]string{
		"name":        "Fonda\u2066 oculta",
		"description": "Comida casera\x00 y música",
		"address":     "Calle 10\u200F # 40-20",
	} {
		ae := expectError(t, f.do(laura, http.MethodPatch, base, map[string]any{field: value}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		if ae.Error.Details["field"] != field {
			t.Errorf("%s: details = %v", field, ae.Error.Details)
		}
	}
	expectError(t, f.upload(laura, e.Slug, pngBytes(t), "Fachada \u202E"), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	// Los saltos de línea en la descripción sí se aceptan.
	got := editable(t, f.do(laura, http.MethodPatch, base, map[string]any{"description": "Primera línea.\nSegunda línea."}), http.StatusOK)
	if got.Description != "Primera línea.\nSegunda línea." {
		t.Fatalf("descripción = %q", got.Description)
	}
}

// Hallazgo B1 (qa-ataque): un NUL o bytes que no son UTF-8 en la ruta o en el
// tipo y la ciudad llegaban a PostgreSQL (SQLSTATE 22021) y respondían 500.
// Ahora son 404 o 422 sin consultar la base.
func TestMePlacesRejectNULAndInvalidUTF8(t *testing.T) {
	f := newMeFixture(t)
	laura := f.newPerson("Laura (prueba)")
	e := f.create(laura, uniqueName("Fonda"))
	for _, bad := range []string{"%00", "%F0%9F%92%A9%00", "%FF", "Mayus"} {
		base := "/me/places/" + bad
		expectError(t, f.do(laura, http.MethodGet, base, nil), http.StatusNotFound, "PLACE_NOT_FOUND")
		expectError(t, f.do(laura, http.MethodPatch, base, map[string]any{"name": "Otro nombre"}), http.StatusNotFound, "PLACE_NOT_FOUND")
		expectError(t, f.do(laura, http.MethodPost, base+"/publish", nil), http.StatusNotFound, "PLACE_NOT_FOUND")
		expectError(t, f.upload(laura, bad, pngBytes(t), ""), http.StatusNotFound, "PLACE_NOT_FOUND")
	}
	ae := expectError(t, f.do(laura, http.MethodPost, "/me/places", map[string]any{
		"name": uniqueName("Fonda"), "typeSlug": "restaurant\x00", "citySlug": f.city.slug,
	}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if ae.Error.Details["field"] != "typeSlug" {
		t.Fatalf("details = %v", ae.Error.Details)
	}
	expectError(t, f.do(laura, http.MethodPost, "/me/places", map[string]any{
		"name": uniqueName("Fonda"), "typeSlug": "restaurant", "citySlug": f.city.slug + "\x00",
	}), http.StatusUnprocessableEntity, "CITY_NOT_AVAILABLE")
	expectError(t, f.do(laura, http.MethodPatch, "/me/places/"+e.Slug, map[string]any{"typeSlug": "\x00"}),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}
