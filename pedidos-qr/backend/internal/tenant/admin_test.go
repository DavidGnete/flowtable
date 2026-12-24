package tenant_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/catalog"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/tenant"
	"pedidos-qr/backend/internal/tenant/theme"
)

const baseURL = "https://pedidos.example"

type env struct {
	t      *testing.T
	app    *pgxpool.Pool
	admin  *pgxpool.Pool
	router http.Handler
}

func newEnv(t *testing.T) *env {
	t.Helper()
	app, admin := dbtest.AppPool(t), dbtest.AdminPool(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	tenant.StoreRoutes(r, app, log)
	tenant.PanelRoutes(r, app, log, baseURL+"/")
	return &env{t: t, app: app, admin: admin, router: r}
}

// do llama al router. storeID uuid.Nil = sin identidad (rutas de /stores).
func (e *env) do(storeID uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, rd)
	if storeID != uuid.Nil {
		req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{StoreID: storeID, Role: auth.RoleOwner}))
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func decodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("json: %v; body %s", err, rec.Body.String())
	}
	return v
}

type errBody struct {
	Error struct {
		Code    string         `json:"code"`
		Details map[string]any `json:"details"`
	} `json:"error"`
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) errBody {
	t.Helper()
	e := decodeAs[errBody](t, rec, status)
	if e.Error.Code != code {
		t.Fatalf("code = %q, want %q", e.Error.Code, code)
	}
	return e
}

// createStore crea un local por la API con nombre "Test <uuid>" (slug
// test-<uuid>) y lo borra al final, junto con los que compartan el prefijo.
func (e *env) createStore(businessType string) (uuid.UUID, string) {
	e.t.Helper()
	name := "Test " + uuid.NewString()
	return e.createNamed(name, businessType)
}

func (e *env) createNamed(name, businessType string) (uuid.UUID, string) {
	e.t.Helper()
	got := decodeAs[struct{ Slug string }](e.t, e.do(uuid.Nil, http.MethodPost, "/stores",
		map[string]string{"name": name, "businessType": businessType}), http.StatusCreated)
	e.t.Cleanup(func() {
		if _, err := e.admin.Exec(context.Background(), "DELETE FROM stores WHERE slug = $1", got.Slug); err != nil {
			e.t.Errorf("limpiar local: %v", err)
		}
	})
	id, err := tenant.ResolveSlug(e.t.Context(), e.app, got.Slug)
	if err != nil {
		e.t.Fatal(err)
	}
	return id, got.Slug
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Café Ñandú & Cía.":   "cafe-nandu-y-cia",
		"  La Pizzería 24/7 ": "la-pizzeria-24-7",
		"¡¡¡":                 "local",
		"ÁRBOL--Grande":       "arbol-grande",
	} {
		if got := tenant.Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
	if got := tenant.Slugify(strings.Repeat("a", 200)); len(got) > 50 {
		t.Errorf("slug demasiado largo: %d", len(got))
	}
}

func TestCreateStore(t *testing.T) {
	e := newEnv(t)

	t.Run("unique slug with suffix", func(t *testing.T) {
		name := "Test " + uuid.NewString()
		_, first := e.createNamed(name, "restaurant")
		_, second := e.createNamed(name, "restaurant")
		want := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
		if first != want || second != want+"-2" {
			t.Errorf("slugs = %q, %q; want %q y %q-2", first, second, want, want)
		}
	})

	t.Run("initial values by type, closed, with Local point", func(t *testing.T) {
		cases := []struct {
			typ, preset, layout string
			tax                 int32
			tips, prep          bool
		}{
			{"restaurant", "horno", "fotos", 800, true, true},
			{"bar", "barra", "carta", 800, true, true},
			{"cafe", "grano", "lista", 800, true, true},
			{"bakery", "miga", "lista", 800, false, true},
			{"store", "vitrina", "fotos", 1900, false, false},
			{"other", "vitrina", "lista", 0, false, false},
		}
		for _, c := range cases {
			id, slug := e.createStore(c.typ)
			s := decodeAs[tenant.PanelStore](t, e.do(id, http.MethodGet, "/store", nil), http.StatusOK)
			if s.Slug != slug || s.BusinessType != c.typ || s.IsOpen || !s.AcceptsCounter ||
				s.DefaultTaxBps != c.tax || s.AcceptsTips != c.tips || s.HasPreparation != c.prep {
				t.Errorf("%s: store = %+v", c.typ, s)
			}
			th := decodeAs[theme.Theme](t, e.do(id, http.MethodGet, "/theme", nil), http.StatusOK)
			if th.Preset != c.preset || th.Layout != c.layout {
				t.Errorf("%s: theme = %s/%s, want %s/%s", c.typ, th.Preset, th.Layout, c.preset, c.layout)
			}
			pts := decodeAs[struct{ Points []tenant.AdminPoint }](t, e.do(id, http.MethodGet, "/service-points", nil), http.StatusOK)
			if len(pts.Points) != 1 || pts.Points[0].Label != "Local" || pts.Points[0].Kind != "storefront" ||
				pts.Points[0].Fulfillment != "pickup" || !pts.Points[0].IsActive {
				t.Errorf("%s: points = %+v", c.typ, pts.Points)
			}
		}
	})

	t.Run("validation", func(t *testing.T) {
		wantError(t, e.do(uuid.Nil, http.MethodPost, "/stores", map[string]string{"name": "  ", "businessType": "bar"}),
			http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		wantError(t, e.do(uuid.Nil, http.MethodPost, "/stores", map[string]string{"name": "Test x", "businessType": "spa"}),
			http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	})

	t.Run("list includes the new store", func(t *testing.T) {
		_, slug := e.createStore("cafe")
		got := decodeAs[struct {
			Stores []struct{ Slug, Name, BusinessType string }
		}](t, e.do(uuid.Nil, http.MethodGet, "/stores", nil), http.StatusOK)
		found := false
		for _, s := range got.Stores {
			found = found || (s.Slug == slug && s.BusinessType == "cafe")
		}
		if !found {
			t.Errorf("GET /stores no incluye %s", slug)
		}
	})
}

func TestPatchStore(t *testing.T) {
	e := newEnv(t)
	a, _ := e.createStore("restaurant")
	b, _ := e.createStore("restaurant")

	got := decodeAs[tenant.PanelStore](t, e.do(a, http.MethodPatch, "/store",
		map[string]any{"name": " Nuevo nombre ", "isOpen": true, "defaultTaxBps": 1900, "slug": "ignorado"}), http.StatusOK)
	if got.Name != "Nuevo nombre" || !got.IsOpen || got.DefaultTaxBps != 1900 || !got.AcceptsTips {
		t.Errorf("patch = %+v", got)
	}
	wantError(t, e.do(a, http.MethodPatch, "/store", map[string]any{"defaultTaxBps": 10001}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	wantError(t, e.do(a, http.MethodPatch, "/store", map[string]any{"defaultTaxBps": -1}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	// B no cambió.
	other := decodeAs[tenant.PanelStore](t, e.do(b, http.MethodGet, "/store", nil), http.StatusOK)
	if other.IsOpen || other.DefaultTaxBps != 800 {
		t.Errorf("el PATCH de A cambió a B: %+v", other)
	}
}

func TestTheme(t *testing.T) {
	e := newEnv(t)
	a, _ := e.createStore("restaurant")

	got := decodeAs[theme.Theme](t, e.do(a, http.MethodPut, "/theme",
		map[string]string{"preset": "grano", "brand": "#1F4E8C", "layout": "carta"}), http.StatusOK)
	if got.Preset != "grano" || got.Brand != "#1f4e8c" || got.Layout != "carta" || got.OnBrand != "#ffffff" {
		t.Errorf("put theme = %+v", got)
	}
	again := decodeAs[theme.Theme](t, e.do(a, http.MethodGet, "/theme", nil), http.StatusOK)
	if again != got {
		t.Errorf("get theme = %+v, want %+v", again, got)
	}

	t.Run("bad contrast is rejected and not saved", func(t *testing.T) {
		res := wantError(t, e.do(a, http.MethodPut, "/theme", map[string]string{"preset": "horno", "brand": "#777777"}),
			http.StatusUnprocessableEntity, "THEME_CONTRAST")
		pairs, _ := res.Error.Details["pairs"].([]any)
		if len(pairs) != 1 {
			t.Fatalf("pairs = %v", res.Error.Details)
		}
		p, _ := pairs[0].(map[string]any)
		if p["foreground"] != "onBrand" || p["background"] != "brand" {
			t.Errorf("pair = %v", p)
		}
		s, _ := res.Error.Details["suggestedBrand"].(string)
		if theme.Contrast(theme.OnBrand(s), s) < theme.MinContrast {
			t.Errorf("suggestedBrand %q no cumple", s)
		}
		now := decodeAs[theme.Theme](t, e.do(a, http.MethodGet, "/theme", nil), http.StatusOK)
		if now != got {
			t.Errorf("el tema cambió tras un 422: %+v", now)
		}
	})

	t.Run("closed schema", func(t *testing.T) {
		for _, body := range []map[string]string{
			{"preset": "neon"},
			{"preset": "horno", "brand": "red"},
			{"preset": "horno", "layout": "grid"},
			{"preset": "horno", "font": "comic"},
			{"preset": "horno", "radius": "x"},
		} {
			wantError(t, e.do(a, http.MethodPut, "/theme", body), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		}
	})
}

func TestThemeImages(t *testing.T) {
	e := newEnv(t)
	a, _ := e.createStore("restaurant")
	b, _ := e.createStore("restaurant")
	logo := "stores/" + a.String() + "/" + uuid.NewString() + ".jpg"
	cover := "stores/" + a.String() + "/" + uuid.NewString() + ".jpg"

	got := decodeAs[theme.Theme](t, e.do(a, http.MethodPut, "/theme",
		map[string]any{"preset": "horno", "logoKey": logo, "coverKey": cover}), http.StatusOK)
	if string(got.LogoKey) != logo || string(got.CoverKey) != cover {
		t.Fatalf("put = %+v", got)
	}

	t.Run("the public catalog returns them", func(t *testing.T) {
		type points struct{ Points []tenant.AdminPoint }
		p := decodeAs[points](t, e.do(a, http.MethodPost, "/service-points",
			map[string]any{"label": "Mesa 1", "kind": "table", "fulfillment": "serve"}), http.StatusCreated)
		pub, err := catalog.Public(t.Context(), e.app, p.Points[0].QRToken)
		if err != nil {
			t.Fatal(err)
		}
		if string(pub.Theme.LogoKey) != logo || string(pub.Theme.CoverKey) != cover {
			t.Errorf("public theme = %+v", pub.Theme)
		}
	})

	t.Run("omitted keys are kept", func(t *testing.T) {
		now := decodeAs[theme.Theme](t, e.do(a, http.MethodPut, "/theme",
			map[string]any{"preset": "barra", "layout": "lista"}), http.StatusOK)
		if string(now.LogoKey) != logo || string(now.CoverKey) != cover || now.Preset != "barra" {
			t.Errorf("tras guardar sin imágenes = %+v", now)
		}
	})

	t.Run("another store's key and bad keys are rejected", func(t *testing.T) {
		other := "stores/" + b.String() + "/" + uuid.NewString() + ".jpg"
		for _, body := range []map[string]any{
			{"preset": "horno", "logoKey": other},
			{"preset": "horno", "coverKey": other},
			{"preset": "horno", "coverKey": "../../etc/passwd"},
			{"preset": "horno", "logoKey": "https://otro.example/logo.jpg"},
			{"preset": "horno", "logoKey": 42},
		} {
			wantError(t, e.do(a, http.MethodPut, "/theme", body), http.StatusUnprocessableEntity, "INVALID_IMAGE_KEY")
		}
		now := decodeAs[theme.Theme](t, e.do(a, http.MethodGet, "/theme", nil), http.StatusOK)
		if string(now.LogoKey) != logo || string(now.CoverKey) != cover {
			t.Errorf("el tema cambió tras un 422: %+v", now)
		}
	})

	t.Run("demo keys are allowed and null removes", func(t *testing.T) {
		now := decodeAs[theme.Theme](t, e.do(a, http.MethodPut, "/theme",
			map[string]any{"preset": "horno", "logoKey": nil, "coverKey": "demo/portada.jpg"}), http.StatusOK)
		if now.LogoKey != "" || now.CoverKey != "demo/portada.jpg" {
			t.Errorf("put = %+v", now)
		}
		rec := e.do(a, http.MethodGet, "/theme", nil)
		if !strings.Contains(rec.Body.String(), `"logoKey":null`) {
			t.Errorf("logoKey debe ser null: %s", rec.Body.String())
		}
		now = decodeAs[theme.Theme](t, e.do(a, http.MethodPut, "/theme",
			map[string]any{"preset": "horno", "coverKey": ""}), http.StatusOK)
		if now.LogoKey != "" || now.CoverKey != "" {
			t.Errorf("put = %+v", now)
		}
	})
}

func TestServicePoints(t *testing.T) {
	e := newEnv(t)
	a, _ := e.createStore("restaurant")
	b, _ := e.createStore("restaurant")

	type points struct{ Points []tenant.AdminPoint }
	created := decodeAs[points](t, e.do(a, http.MethodPost, "/service-points",
		map[string]any{"prefix": "Mesa", "from": 1, "to": 4, "kind": "table", "fulfillment": "serve"}), http.StatusCreated)
	if len(created.Points) != 4 || created.Points[3].Label != "Mesa 4" || created.Points[0].Kind != "table" {
		t.Fatalf("created = %+v", created.Points)
	}
	p := created.Points[0]
	if p.URL != baseURL+"/m/"+p.QRToken || !tenant.ValidToken(p.QRToken) {
		t.Errorf("url = %q", p.URL)
	}

	t.Run("single and LABEL_TAKEN", func(t *testing.T) {
		one := decodeAs[points](t, e.do(a, http.MethodPost, "/service-points",
			map[string]any{"label": "Barra", "kind": "bar", "fulfillment": "pickup"}), http.StatusCreated)
		if len(one.Points) != 1 || one.Points[0].Label != "Barra" {
			t.Errorf("one = %+v", one)
		}
		res := wantError(t, e.do(a, http.MethodPost, "/service-points",
			map[string]any{"prefix": "Mesa", "from": 3, "to": 6, "kind": "table", "fulfillment": "serve"}),
			http.StatusConflict, "LABEL_TAKEN")
		if labels, _ := res.Error.Details["labels"].([]any); len(labels) != 2 {
			t.Errorf("labels = %v", res.Error.Details)
		}
		wantError(t, e.do(a, http.MethodPatch, "/service-points/"+p.ID.String(), map[string]any{"label": "Barra"}),
			http.StatusConflict, "LABEL_TAKEN")
		// B puede usar las mismas etiquetas.
		decodeAs[points](t, e.do(b, http.MethodPost, "/service-points",
			map[string]any{"label": "Mesa 1", "kind": "table", "fulfillment": "serve"}), http.StatusCreated)
	})

	t.Run("validation", func(t *testing.T) {
		for _, body := range []map[string]any{
			{"prefix": "Mesa", "from": 1, "to": 101, "kind": "table", "fulfillment": "serve"},
			{"prefix": "Mesa", "from": 5, "to": 4, "kind": "table", "fulfillment": "serve"},
			{"label": "X", "kind": "kitchen", "fulfillment": "serve"},
			{"label": "X", "kind": "table", "fulfillment": "drone"},
			{"label": "", "kind": "table", "fulfillment": "serve"},
		} {
			wantError(t, e.do(a, http.MethodPost, "/service-points", body), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		}
	})

	t.Run("regenerate invalidates the old QR", func(t *testing.T) {
		if _, err := tenant.ResolveQR(t.Context(), e.app, p.QRToken); err != nil {
			t.Fatalf("token viejo antes de regenerar: %v", err)
		}
		np := decodeAs[tenant.AdminPoint](t, e.do(a, http.MethodPost, "/service-points/"+p.ID.String()+"/regenerate", nil), http.StatusOK)
		if np.QRToken == p.QRToken || np.ID != p.ID || np.URL != baseURL+"/m/"+np.QRToken {
			t.Fatalf("regenerate = %+v", np)
		}
		if _, err := tenant.ResolveQR(t.Context(), e.app, p.QRToken); !errors.Is(err, tenant.ErrNotFound) {
			t.Errorf("token viejo: err = %v, want ErrNotFound", err)
		}
		got, err := tenant.ResolveQR(t.Context(), e.app, np.QRToken)
		if err != nil || got.ServicePointID != p.ID || got.StoreID != a {
			t.Errorf("token nuevo: %+v, %v", got, err)
		}
		p = np
	})

	t.Run("deactivate and rename", func(t *testing.T) {
		got := decodeAs[tenant.AdminPoint](t, e.do(a, http.MethodPatch, "/service-points/"+p.ID.String(),
			map[string]any{"label": "Mesa uno", "isActive": false}), http.StatusOK)
		if got.Label != "Mesa uno" || got.IsActive {
			t.Errorf("patch = %+v", got)
		}
		if _, err := tenant.ResolveQR(t.Context(), e.app, p.QRToken); !errors.Is(err, tenant.ErrNotFound) {
			t.Errorf("punto inactivo resuelve: %v", err)
		}
		all := decodeAs[points](t, e.do(a, http.MethodGet, "/service-points", nil), http.StatusOK)
		found := false
		for _, x := range all.Points {
			found = found || (x.ID == p.ID && !x.IsActive)
		}
		if !found {
			t.Errorf("la lista no incluye el punto inactivo")
		}
	})

	t.Run("qr.png", func(t *testing.T) {
		rec := e.do(a, http.MethodGet, "/service-points/"+p.ID.String()+"/qr.png", nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("qr.png: %d %s", rec.Code, rec.Header().Get("Content-Type"))
		}
		img, err := png.Decode(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 512 {
			t.Errorf("tamaño = %v", b)
		}
	})

	t.Run("isolation: B cannot read or change A's points", func(t *testing.T) {
		target := created.Points[1]
		id := target.ID.String()
		wantError(t, e.do(b, http.MethodPatch, "/service-points/"+id, map[string]any{"label": "Robado", "isActive": false}),
			http.StatusNotFound, "POINT_NOT_FOUND")
		wantError(t, e.do(b, http.MethodPost, "/service-points/"+id+"/regenerate", nil), http.StatusNotFound, "POINT_NOT_FOUND")
		wantError(t, e.do(b, http.MethodGet, "/service-points/"+id+"/qr.png", nil), http.StatusNotFound, "POINT_NOT_FOUND")
		wantError(t, e.do(b, http.MethodGet, "/service-points/no-es-uuid/qr.png", nil), http.StatusNotFound, "POINT_NOT_FOUND")

		list := decodeAs[points](t, e.do(b, http.MethodGet, "/service-points", nil), http.StatusOK)
		for _, x := range list.Points {
			if x.ID == target.ID {
				t.Errorf("B ve el punto de A")
			}
		}
		// El punto de A sigue igual y su QR sigue sirviendo.
		got, err := tenant.ResolveQR(t.Context(), e.app, target.QRToken)
		if err != nil || got.StoreID != a {
			t.Errorf("el punto de A cambió: %+v, %v", got, err)
		}
	})

	t.Run("no identity", func(t *testing.T) {
		wantError(t, e.do(uuid.Nil, http.MethodGet, "/service-points", nil), http.StatusUnauthorized, "NO_STORE")
		wantError(t, e.do(uuid.Nil, http.MethodGet, "/store", nil), http.StatusUnauthorized, "NO_STORE")
	})
}
