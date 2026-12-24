package catalog_test

import (
	"bytes"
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

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/catalog"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/db/dbtest"
)

type panel struct {
	t      *testing.T
	router http.Handler
}

func newPanel(t *testing.T, app *pgxpool.Pool) *panel {
	r := chi.NewRouter()
	catalog.PanelRoutes(r, app, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return &panel{t: t, router: r}
}

func (p *panel) do(store uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	p.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			p.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequestWithContext(p.t.Context(), method, path, rd)
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{StoreID: store, Role: auth.RoleOwner}))
	rec := httptest.NewRecorder()
	p.router.ServeHTTP(rec, req)
	return rec
}

func as[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
	var v T
	if want != http.StatusNoContent {
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatalf("json: %v; body %s", err, rec.Body.String())
		}
	}
	return v
}

func wantErr(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var e struct {
		Error struct{ Code string } `json:"error"`
	}
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if e.Error.Code != code {
		t.Fatalf("code = %q, want %q", e.Error.Code, code)
	}
}

func (p *panel) catalog(store uuid.UUID) []catalog.AdminCategory {
	p.t.Helper()
	return as[struct{ Categories []catalog.AdminCategory }](p.t, p.do(store, http.MethodGet, "/catalog", nil), http.StatusOK).Categories
}

func (p *panel) newCategory(store uuid.UUID, name string) catalog.AdminCategory {
	p.t.Helper()
	return as[catalog.AdminCategory](p.t, p.do(store, http.MethodPost, "/categories", map[string]any{"name": name}), http.StatusCreated)
}

func (p *panel) newProduct(store uuid.UUID, body map[string]any) catalog.AdminProduct {
	p.t.Helper()
	return as[catalog.AdminProduct](p.t, p.do(store, http.MethodPost, "/products", body), http.StatusCreated)
}

var sizeGroups = map[string]any{"groups": []map[string]any{{
	"name": "Tamaño", "minSelect": 1, "maxSelect": 1,
	"modifiers": []map[string]any{{"name": "Normal", "priceCents": 0}, {"name": "Grande", "priceCents": 800_000, "isAvailable": false}},
}}}

func TestAdminCatalog(t *testing.T) {
	app, admin := dbtest.AppPool(t), dbtest.AdminPool(t)
	p := newPanel(t, app)
	a := insertStore(t, app, admin, "A", true)

	pizzas := p.newCategory(a, " Pizzas ")
	drinks := p.newCategory(a, "Bebidas")
	if pizzas.Name != "Pizzas" || drinks.Position != pizzas.Position+1 || !pizzas.IsActive || pizzas.Products == nil {
		t.Fatalf("categorías = %+v %+v", pizzas, drinks)
	}

	img := "stores/" + a.String() + "/" + uuid.NewString() + ".jpg"
	tax := 1900
	margarita := p.newProduct(a, map[string]any{
		"categoryId": pizzas.ID, "name": "Margarita", "description": "Tomate", "priceCents": 2_800_000,
		"imageKey": img, "sku": " PZ-1 ", "taxRateBps": tax, "isAgeRestricted": false,
	})
	if margarita.ImageKey == nil || *margarita.ImageKey != img || margarita.Sku == nil || *margarita.Sku != "PZ-1" ||
		margarita.TaxRateBps == nil || *margarita.TaxRateBps != 1900 || !margarita.IsAvailable || margarita.Position != 0 {
		t.Errorf("producto = %+v", margarita)
	}
	pepperoni := p.newProduct(a, map[string]any{"categoryId": pizzas.ID, "name": "Pepperoni", "priceCents": 3_200_000, "imageKey": "demo/pizza-pepperoni.svg"})
	if pepperoni.Position != 1 {
		t.Errorf("posición = %d", pepperoni.Position)
	}

	t.Run("modifier groups replace", func(t *testing.T) {
		got := as[catalog.AdminProduct](t, p.do(a, http.MethodPut, "/products/"+margarita.ID.String()+"/modifier-groups", sizeGroups), http.StatusOK)
		if len(got.ModifierGroups) != 1 || len(got.ModifierGroups[0].Modifiers) != 2 || got.ModifierGroups[0].Modifiers[1].IsAvailable {
			t.Fatalf("grupos = %+v", got.ModifierGroups)
		}
		// Reemplazar por nada deja el producto sin grupos.
		got = as[catalog.AdminProduct](t, p.do(a, http.MethodPut, "/products/"+margarita.ID.String()+"/modifier-groups",
			map[string]any{"groups": []any{}}), http.StatusOK)
		if len(got.ModifierGroups) != 0 {
			t.Fatalf("grupos tras vaciar = %+v", got.ModifierGroups)
		}
		as[catalog.AdminProduct](t, p.do(a, http.MethodPut, "/products/"+margarita.ID.String()+"/modifier-groups", sizeGroups), http.StatusOK)
	})

	t.Run("patch is partial; null clears", func(t *testing.T) {
		got := as[catalog.AdminProduct](t, p.do(a, http.MethodPatch, "/products/"+margarita.ID.String(),
			map[string]any{"priceCents": 2_900_000, "taxRateBps": nil, "categoryId": drinks.ID}), http.StatusOK)
		if got.PriceCents != 2_900_000 || got.TaxRateBps != nil || got.Name != "Margarita" ||
			got.ImageKey == nil || got.CategoryID != drinks.ID || len(got.ModifierGroups) != 1 {
			t.Errorf("patch = %+v", got)
		}
		got = as[catalog.AdminProduct](t, p.do(a, http.MethodPatch, "/products/"+margarita.ID.String(),
			map[string]any{"imageKey": nil, "categoryId": pizzas.ID}), http.StatusOK)
		if got.ImageKey != nil || got.Sku == nil {
			t.Errorf("patch null = %+v", got)
		}
	})

	t.Run("availability", func(t *testing.T) {
		got := as[catalog.AdminProduct](t, p.do(a, http.MethodPatch, "/products/"+pepperoni.ID.String()+"/availability",
			map[string]any{"isAvailable": false}), http.StatusOK)
		if got.IsAvailable {
			t.Errorf("sigue disponible")
		}
	})

	t.Run("reorder", func(t *testing.T) {
		as[struct{}](t, p.do(a, http.MethodPost, "/categories/reorder", map[string]any{"ids": []uuid.UUID{drinks.ID}}), http.StatusNoContent)
		as[struct{}](t, p.do(a, http.MethodPost, "/products/reorder",
			map[string]any{"categoryId": pizzas.ID, "ids": []uuid.UUID{pepperoni.ID, margarita.ID}}), http.StatusNoContent)
		cats := p.catalog(a)
		if len(cats) != 2 || cats[0].ID != drinks.ID || cats[1].ID != pizzas.ID {
			t.Fatalf("orden de categorías = %+v", cats)
		}
		ps := cats[1].Products
		if len(ps) != 2 || ps[0].ID != pepperoni.ID || ps[1].ID != margarita.ID {
			t.Errorf("orden de productos = %+v", ps)
		}
		wantErr(t, p.do(a, http.MethodPost, "/categories/reorder", map[string]any{"ids": []uuid.UUID{drinks.ID, drinks.ID}}),
			http.StatusUnprocessableEntity, "INVALID_IDS")
		wantErr(t, p.do(a, http.MethodPost, "/products/reorder",
			map[string]any{"categoryId": drinks.ID, "ids": []uuid.UUID{pepperoni.ID}}), http.StatusUnprocessableEntity, "INVALID_IDS")
	})

	t.Run("validation", func(t *testing.T) {
		bad := []map[string]any{
			{"categoryId": pizzas.ID, "name": "X", "priceCents": -1},
			{"categoryId": pizzas.ID, "name": "", "priceCents": 100},
			{"categoryId": pizzas.ID, "name": "X", "priceCents": 100, "taxRateBps": 10001},
			{"categoryId": pizzas.ID, "name": "X", "priceCents": 100, "taxRateBps": -5},
			{"categoryId": pizzas.ID, "name": "X"},
		}
		for _, body := range bad {
			wantErr(t, p.do(a, http.MethodPost, "/products", body), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		}
		wantErr(t, p.do(a, http.MethodPost, "/products", map[string]any{"name": "X", "priceCents": 1}),
			http.StatusUnprocessableEntity, "INVALID_CATEGORY")
		wantErr(t, p.do(a, http.MethodPatch, "/products/"+margarita.ID.String(), map[string]any{"priceCents": -100}),
			http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		wantErr(t, p.do(a, http.MethodPost, "/products", "no es un objeto"), http.StatusBadRequest, "INVALID_REQUEST")
		wantErr(t, p.do(a, http.MethodPost, "/categories", map[string]any{"name": "  "}), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

		group := func(minSel, maxSel, mods int, price int64) map[string]any {
			ms := make([]map[string]any, mods)
			for i := range ms {
				ms[i] = map[string]any{"name": "Opción", "priceCents": price}
			}
			return map[string]any{"groups": []map[string]any{{"name": "G", "minSelect": minSel, "maxSelect": maxSel, "modifiers": ms}}}
		}
		for _, body := range []map[string]any{
			group(2, 1, 3, 0),  // min > max
			group(0, 0, 3, 0),  // max < 1
			group(-1, 1, 3, 0), // min negativo
			group(0, 3, 2, 0),  // max > número de opciones
			group(0, 1, 0, 0),  // sin opciones
			group(0, 1, 2, -1), // precio de opción negativo
		} {
			wantErr(t, p.do(a, http.MethodPut, "/products/"+margarita.ID.String()+"/modifier-groups", body),
				http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		}
		// Las validaciones fallidas no tocaron los grupos.
		got := as[catalog.AdminProduct](t, p.do(a, http.MethodPatch, "/products/"+margarita.ID.String(), map[string]any{}), http.StatusOK)
		if len(got.ModifierGroups) != 1 {
			t.Errorf("grupos = %+v", got.ModifierGroups)
		}
	})

	t.Run("sku taken", func(t *testing.T) {
		wantErr(t, p.do(a, http.MethodPost, "/products", map[string]any{"categoryId": pizzas.ID, "name": "Otra", "priceCents": 1, "sku": "PZ-1"}),
			http.StatusConflict, "SKU_TAKEN")
	})

	t.Run("archive and delete category", func(t *testing.T) {
		wantErr(t, p.do(a, http.MethodDelete, "/categories/"+pizzas.ID.String(), nil), http.StatusConflict, "CATEGORY_NOT_EMPTY")
		as[struct{}](t, p.do(a, http.MethodDelete, "/products/"+pepperoni.ID.String(), nil), http.StatusNoContent)
		as[struct{}](t, p.do(a, http.MethodDelete, "/products/"+margarita.ID.String(), nil), http.StatusNoContent)
		wantErr(t, p.do(a, http.MethodDelete, "/products/"+margarita.ID.String(), nil), http.StatusNotFound, "PRODUCT_NOT_FOUND")
		wantErr(t, p.do(a, http.MethodPatch, "/products/"+margarita.ID.String(), map[string]any{"name": "X"}), http.StatusNotFound, "PRODUCT_NOT_FOUND")
		for _, c := range p.catalog(a) {
			if len(c.Products) != 0 {
				t.Errorf("archivados en el catálogo: %+v", c.Products)
			}
		}
		// El SKU del archivado queda libre.
		p.newProduct(a, map[string]any{"categoryId": drinks.ID, "name": "Agua", "priceCents": 300_000, "sku": "PZ-1"})
		as[struct{}](t, p.do(a, http.MethodDelete, "/categories/"+pizzas.ID.String(), nil), http.StatusNoContent)
		wantErr(t, p.do(a, http.MethodDelete, "/categories/"+pizzas.ID.String(), nil), http.StatusNotFound, "CATEGORY_NOT_FOUND")
	})

	t.Run("inactive category still listed", func(t *testing.T) {
		got := as[catalog.AdminCategory](t, p.do(a, http.MethodPatch, "/categories/"+drinks.ID.String(),
			map[string]any{"isActive": false, "name": "Bebidas frías"}), http.StatusOK)
		if got.IsActive || got.Name != "Bebidas frías" || len(got.Products) != 1 {
			t.Errorf("categoría = %+v", got)
		}
		cats := p.catalog(a)
		if len(cats) != 1 || cats[0].IsActive {
			t.Errorf("catálogo = %+v", cats)
		}
	})
}

// TestAdminCatalogIsolation: el panel de B no puede leer ni cambiar nada de A.
func TestAdminCatalogIsolation(t *testing.T) {
	app, admin := dbtest.AppPool(t), dbtest.AdminPool(t)
	p := newPanel(t, app)
	a := insertStore(t, app, admin, "A", true)
	b := insertStore(t, app, admin, "B", true)

	catA := p.newCategory(a, "De A")
	imgA := "stores/" + a.String() + "/" + uuid.NewString() + ".jpg"
	prodA := p.newProduct(a, map[string]any{"categoryId": catA.ID, "name": "Producto A", "priceCents": 1_000_000, "imageKey": imgA})
	prodA = as[catalog.AdminProduct](t, p.do(a, http.MethodPut, "/products/"+prodA.ID.String()+"/modifier-groups", sizeGroups), http.StatusOK)
	catB := p.newCategory(b, "De B")
	prodB := p.newProduct(b, map[string]any{"categoryId": catB.ID, "name": "Producto B", "priceCents": 1})

	cid, pid := catA.ID.String(), prodA.ID.String()

	// Leer.
	for _, c := range p.catalog(b) {
		if c.ID == catA.ID {
			t.Errorf("B ve la categoría de A")
		}
		for _, x := range c.Products {
			if x.ID == prodA.ID {
				t.Errorf("B ve el producto de A")
			}
		}
	}

	// Cambiar categorías de A.
	wantErr(t, p.do(b, http.MethodPatch, "/categories/"+cid, map[string]any{"name": "Robada", "isActive": false}), http.StatusNotFound, "CATEGORY_NOT_FOUND")
	wantErr(t, p.do(b, http.MethodDelete, "/categories/"+cid, nil), http.StatusNotFound, "CATEGORY_NOT_FOUND")
	wantErr(t, p.do(b, http.MethodPost, "/categories/reorder", map[string]any{"ids": []uuid.UUID{catA.ID, catB.ID}}), http.StatusUnprocessableEntity, "INVALID_IDS")

	// Cambiar productos de A.
	wantErr(t, p.do(b, http.MethodPatch, "/products/"+pid, map[string]any{"priceCents": 1}), http.StatusNotFound, "PRODUCT_NOT_FOUND")
	wantErr(t, p.do(b, http.MethodDelete, "/products/"+pid, nil), http.StatusNotFound, "PRODUCT_NOT_FOUND")
	wantErr(t, p.do(b, http.MethodPatch, "/products/"+pid+"/availability", map[string]any{"isAvailable": false}), http.StatusNotFound, "PRODUCT_NOT_FOUND")
	wantErr(t, p.do(b, http.MethodPut, "/products/"+pid+"/modifier-groups", map[string]any{"groups": []any{}}), http.StatusNotFound, "PRODUCT_NOT_FOUND")
	wantErr(t, p.do(b, http.MethodPost, "/products/reorder", map[string]any{"categoryId": catA.ID, "ids": []uuid.UUID{prodA.ID}}), http.StatusUnprocessableEntity, "INVALID_CATEGORY")
	wantErr(t, p.do(b, http.MethodPost, "/products/reorder", map[string]any{"categoryId": catB.ID, "ids": []uuid.UUID{prodA.ID}}), http.StatusUnprocessableEntity, "INVALID_IDS")

	// Usar cosas de A desde B.
	wantErr(t, p.do(b, http.MethodPost, "/products", map[string]any{"categoryId": catA.ID, "name": "X", "priceCents": 1}), http.StatusUnprocessableEntity, "INVALID_CATEGORY")
	wantErr(t, p.do(b, http.MethodPatch, "/products/"+prodB.ID.String(), map[string]any{"categoryId": catA.ID}), http.StatusUnprocessableEntity, "INVALID_CATEGORY")
	wantErr(t, p.do(b, http.MethodPost, "/products", map[string]any{"categoryId": catB.ID, "name": "X", "priceCents": 1, "imageKey": imgA}), http.StatusUnprocessableEntity, "INVALID_IMAGE_KEY")
	wantErr(t, p.do(b, http.MethodPatch, "/products/"+prodB.ID.String(), map[string]any{"imageKey": imgA}), http.StatusUnprocessableEntity, "INVALID_IMAGE_KEY")
	wantErr(t, p.do(b, http.MethodPatch, "/products/"+prodB.ID.String(), map[string]any{"imageKey": "../../etc/passwd"}), http.StatusUnprocessableEntity, "INVALID_IMAGE_KEY")

	// A sigue intacto.
	cats := p.catalog(a)
	if len(cats) != 1 || cats[0].Name != "De A" || !cats[0].IsActive || len(cats[0].Products) != 1 {
		t.Fatalf("catálogo de A = %+v", cats)
	}
	got := cats[0].Products[0]
	if got.PriceCents != 1_000_000 || !got.IsAvailable || len(got.ModifierGroups) != 1 || *got.ImageKey != imgA {
		t.Errorf("producto de A cambió: %+v", got)
	}
	// Y en la base, con el rol de la API, B no ve nada de A.
	err := db.WithTenant(t.Context(), app, b, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(context.Background(), "SELECT count(*) FROM products WHERE id = $1", prodA.ID).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("RLS: B ve el producto de A")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Un producto archivado que aparece en un pedido impide borrar su categoría.
func TestDeleteCategoryWithOrderedProduct(t *testing.T) {
	app, admin := dbtest.AppPool(t), dbtest.AdminPool(t)
	p := newPanel(t, app)
	a := insertStore(t, app, admin, "A", true)
	cat := p.newCategory(a, "Con pedidos")
	prod := p.newProduct(a, map[string]any{"categoryId": cat.ID, "name": "Vendido", "priceCents": 100_000})

	ctx := context.Background()
	var pointID, orderID uuid.UUID
	if err := admin.QueryRow(ctx, `INSERT INTO service_points (store_id, label, qr_token) VALUES ($1, 'Mesa', $2) RETURNING id`,
		a, uuid.NewString()).Scan(&pointID); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx, `INSERT INTO orders (store_id, service_point_id, point_label, fulfillment, business_date, number,
		tracking_token, idempotency_key, payment_method, subtotal_cents, tax_cents, total_cents, expires_at)
		VALUES ($1, $2, 'Mesa', 'serve', current_date, 1, $3, gen_random_uuid(), 'counter', 100000, 0, 100000, now())
		RETURNING id`, a, pointID, uuid.NewString()).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO order_items (store_id, order_id, product_id, product_name, unit_price_cents, tax_rate_bps, quantity)
		VALUES ($1, $2, $3, 'Vendido', 100000, 0, 1)`, a, orderID, prod.ID); err != nil {
		t.Fatal(err)
	}
	// Limpieza en orden: los pedidos no se borran en cascada con el local.
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, `DELETE FROM orders WHERE store_id = $1`, a); err != nil {
			t.Errorf("limpiar pedidos: %v", err)
		}
	})

	as[struct{}](t, p.do(a, http.MethodDelete, "/products/"+prod.ID.String(), nil), http.StatusNoContent)
	wantErr(t, p.do(a, http.MethodDelete, "/categories/"+cat.ID.String(), nil), http.StatusConflict, "CATEGORY_HAS_ORDERS")
	// Se puede ocultar.
	as[catalog.AdminCategory](t, p.do(a, http.MethodPatch, "/categories/"+cat.ID.String(), map[string]any{"isActive": false}), http.StatusOK)
}
