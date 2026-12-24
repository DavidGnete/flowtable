package catalog_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/catalog"
	"pedidos-qr/backend/internal/catalog/catalogdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// store es un local de prueba con sus tokens y los IDs de productos clave.
type store struct {
	id            uuid.UUID
	tableToken    string
	frontToken    string // QR del local completo (storefront)
	inactiveToken string
	soldOutID     uuid.UUID
	archivedID    uuid.UUID
	hiddenCatProd uuid.UUID
}

func TestPublicCatalog(t *testing.T) {
	app := dbtest.AppPool(t)
	admin := dbtest.AdminPool(t)
	router := newRouter(app)

	a := newStore(t, app, admin, "A", true)
	b := newStore(t, app, admin, "B", true)

	t.Run("returns the catalog of the QR's store only", func(t *testing.T) {
		got := getOK(t, router, a.tableToken)
		if got.Store.Name != "Local A" {
			t.Fatalf("store = %q, want Local A", got.Store.Name)
		}
		ids := productIDs(got)
		for id, name := range productIDs(getOK(t, router, b.tableToken)) {
			if _, leaked := ids[id]; leaked {
				t.Errorf("el QR de A devuelve %q, producto de B", name)
			}
		}
		for _, n := range ids {
			if n == "Producto B" {
				t.Errorf("el QR de A devuelve productos de B")
			}
		}
	})

	t.Run("shape, order and visibility", func(t *testing.T) {
		got := getOK(t, router, a.tableToken)

		if got.Point.Label != "Mesa 1" || !got.Point.ShowLabel || got.Point.Fulfillment != "serve" {
			t.Errorf("point = %+v", got.Point)
		}
		if got.Theme.Preset != "horno" || got.Theme.OnBrand != "#ffffff" {
			t.Errorf("theme = %+v", got.Theme)
		}
		// Categorías por posición; la inactiva y la vacía no salen.
		var names []string
		for _, c := range got.Categories {
			names = append(names, c.Name)
		}
		if len(names) != 2 || names[0] != "Primera" || names[1] != "Segunda" {
			t.Fatalf("categorías = %v, want [Primera Segunda]", names)
		}

		ids := productIDs(got)
		if _, ok := ids[a.archivedID]; ok {
			t.Error("salió un producto archivado")
		}
		if _, ok := ids[a.hiddenCatProd]; ok {
			t.Error("salió un producto de una categoría inactiva")
		}
		soldOut := findProduct(got, a.soldOutID)
		if soldOut == nil || soldOut.IsAvailable {
			t.Errorf("el producto agotado debe salir con isAvailable=false: %+v", soldOut)
		}

		pizza := got.Categories[0].Products[0]
		if pizza.Name != "Producto A" || pizza.PriceCents != 2_800_000 {
			t.Fatalf("primer producto = %+v", pizza)
		}
		if len(pizza.ModifierGroups) != 1 || len(pizza.ModifierGroups[0].Modifiers) != 2 {
			t.Fatalf("grupos = %+v", pizza.ModifierGroups)
		}
		g := pizza.ModifierGroups[0]
		if g.MinSelect != 1 || g.MaxSelect != 1 || g.Modifiers[1].Name != "Grande" || g.Modifiers[1].PriceCents != 800_000 {
			t.Errorf("grupo = %+v", g)
		}
	})

	t.Run("storefront QR hides the point label", func(t *testing.T) {
		got := getOK(t, router, a.frontToken)
		if got.Point.ShowLabel {
			t.Errorf("el QR del local completo no debe mostrar el punto: %+v", got.Point)
		}
	})

	t.Run("closed store still shows its catalog", func(t *testing.T) {
		closed := newStore(t, app, admin, "Cerrado", false)
		got := getOK(t, router, closed.tableToken)
		if got.Store.IsOpen {
			t.Error("isOpen = true, want false")
		}
		if len(got.Categories) == 0 {
			t.Error("un local cerrado debe mostrar su catálogo")
		}
	})

	t.Run("empty catalog", func(t *testing.T) {
		empty := newEmptyStore(t, app, admin)
		got := getOK(t, router, empty)
		if got.Categories == nil || len(got.Categories) != 0 {
			t.Errorf("categories = %#v, want []", got.Categories)
		}
	})

	t.Run("not found cases", func(t *testing.T) {
		inactiveStore := newStore(t, app, admin, "Inactivo", true)
		if _, err := admin.Exec(t.Context(), "UPDATE stores SET is_active = false WHERE id = $1", inactiveStore.id); err != nil {
			t.Fatal(err)
		}
		cases := map[string]string{
			"unknown token":  tenant.NewToken(),
			"bad format":     "not-a-token",
			"inactive point": a.inactiveToken,
			"inactive store": inactiveStore.tableToken,
		}
		for name, token := range cases {
			t.Run(name, func(t *testing.T) {
				rec := get(router, token)
				if rec.Code != http.StatusNotFound {
					t.Fatalf("status = %d, want 404", rec.Code)
				}
				var body httpx.ErrorBody
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || body.Error.Code != "QR_NOT_FOUND" {
					t.Fatalf("body = %+v, err = %v", body, err)
				}
			})
		}
	})

	t.Run("response is not cached and has no internal fields", func(t *testing.T) {
		rec := get(router, a.tableToken)
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("Cache-Control = %q", cc)
		}
		var raw struct {
			Store map[string]any `json:"store"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"id", "storeId", "store_id", "slug", "theme"} {
			if _, ok := raw.Store[k]; ok {
				t.Errorf("store expone %q", k)
			}
		}
	})
}

func newRouter(pool *pgxpool.Pool) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return httpx.NewRouter(log, pool, func(r chi.Router) {
		r.Get("/public/catalog/{qrToken}", catalog.PublicHandler(pool, log))
	})
}

func get(h http.Handler, token string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/public/catalog/"+token, nil)
	h.ServeHTTP(rec, req)
	return rec
}

func getOK(t *testing.T, h http.Handler, token string) catalog.PublicCatalog {
	t.Helper()
	rec := get(h, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var c catalog.PublicCatalog
	if err := json.NewDecoder(rec.Body).Decode(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func productIDs(c catalog.PublicCatalog) map[uuid.UUID]string {
	m := map[uuid.UUID]string{}
	for _, cat := range c.Categories {
		for _, p := range cat.Products {
			m[p.ID] = p.Name
		}
	}
	return m
}

func findProduct(c catalog.PublicCatalog, id uuid.UUID) *catalog.Product {
	for _, cat := range c.Categories {
		for i := range cat.Products {
			if cat.Products[i].ID == id {
				return &cat.Products[i]
			}
		}
	}
	return nil
}

// newStore crea un local con dos categorías visibles, una inactiva y una vacía,
// un producto agotado, uno archivado, un punto de mesa, uno de local completo
// y uno inactivo.
func newStore(t *testing.T, app, admin *pgxpool.Pool, suffix string, open bool) store {
	t.Helper()
	ctx := t.Context()
	s := store{id: insertStore(t, app, admin, suffix, open)}

	err := db.WithTenant(ctx, app, s.id, func(tx pgx.Tx) error {
		tq, cq := tenantdb.New(tx), catalogdb.New(tx)
		s.tableToken = point(t, tq, "Mesa 1", tenantdb.PointKindTable)
		s.frontToken = point(t, tq, "Local", tenantdb.PointKindStorefront)
		s.inactiveToken = point(t, tq, "Mesa 2", tenantdb.PointKindTable)
		if _, err := tx.Exec(ctx, "UPDATE service_points SET is_active = false WHERE qr_token = $1", s.inactiveToken); err != nil {
			return err
		}

		// Posiciones al revés del orden de creación, para probar el orden.
		second := category(t, cq, "Segunda", 2)
		first := category(t, cq, "Primera", 1)
		hidden := category(t, cq, "Oculta", 0)
		category(t, cq, "Vacía", 3)
		if _, err := cq.SetCategoryActive(ctx, catalogdb.SetCategoryActiveParams{ID: hidden, IsActive: false}); err != nil {
			return err
		}

		pid := product(t, cq, first, "Producto "+suffix, 2_800_000, true, 0)
		gid, err := cq.InsertModifierGroup(ctx, catalogdb.InsertModifierGroupParams{ProductID: pid, Name: "Tamaño", MinSelect: 1, MaxSelect: 1})
		if err != nil {
			return err
		}
		for i, m := range []struct {
			name  string
			price int64
		}{{"Normal", 0}, {"Grande", 800_000}} {
			if _, err := cq.InsertModifier(ctx, catalogdb.InsertModifierParams{GroupID: gid, Name: m.name, PriceCents: m.price, IsAvailable: true, Position: int32(i)}); err != nil {
				return err
			}
		}

		s.soldOutID = product(t, cq, first, "Agotado", 1_000_000, false, 1)
		s.archivedID = product(t, cq, second, "Archivado", 1_000_000, true, 0)
		if _, err := cq.SetProductArchived(ctx, catalogdb.SetProductArchivedParams{ID: s.archivedID, IsArchived: true}); err != nil {
			return err
		}
		product(t, cq, second, "Visible", 500_000, true, 1)
		s.hiddenCatProd = product(t, cq, hidden, "En categoría oculta", 500_000, true, 0)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newEmptyStore(t *testing.T, app, admin *pgxpool.Pool) string {
	t.Helper()
	id := insertStore(t, app, admin, "Vacío", true)
	var token string
	err := db.WithTenant(t.Context(), app, id, func(tx pgx.Tx) error {
		token = point(t, tenantdb.New(tx), "Local", tenantdb.PointKindStorefront)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func insertStore(t *testing.T, app, admin *pgxpool.Pool, suffix string, open bool) uuid.UUID {
	t.Helper()
	id, err := tenantdb.New(app).InsertStore(t.Context(), tenantdb.InsertStoreParams{
		Slug: "test-" + uuid.NewString(), Name: "Local " + suffix, BusinessType: "restaurant",
		DefaultTaxBps: 800, HasPreparation: true, AcceptsCounter: true, IsOpen: open,
		Theme: []byte(`{"preset":"horno"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM stores WHERE id = $1", id); err != nil {
			t.Errorf("limpiar local: %v", err)
		}
	})
	return id
}

func point(t *testing.T, q *tenantdb.Queries, label string, kind tenantdb.PointKind) string {
	t.Helper()
	f := tenantdb.FulfillmentServe
	if kind == tenantdb.PointKindStorefront {
		f = tenantdb.FulfillmentPickup
	}
	p, err := q.CreateServicePoint(t.Context(), tenantdb.CreateServicePointParams{
		Label: label, Kind: kind, Fulfillment: f, QrToken: tenant.NewToken(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.QrToken
}

func category(t *testing.T, q *catalogdb.Queries, name string, pos int32) uuid.UUID {
	t.Helper()
	c, err := q.CreateCategory(t.Context(), catalogdb.CreateCategoryParams{Name: name, Position: pos})
	if err != nil {
		t.Fatal(err)
	}
	return c.ID
}

func product(t *testing.T, q *catalogdb.Queries, cat uuid.UUID, name string, price int64, available bool, pos int32) uuid.UUID {
	t.Helper()
	id, err := q.InsertProduct(t.Context(), catalogdb.InsertProductParams{
		CategoryID: cat, Name: name, PriceCents: price, IsAvailable: available, Position: pos,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}
