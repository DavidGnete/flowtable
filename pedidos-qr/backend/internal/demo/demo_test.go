package demo_test

import (
	"context"
	"testing"

	"pedidos-qr/backend/internal/catalog"
	"pedidos-qr/backend/internal/demo"
	"pedidos-qr/backend/internal/platform/db/dbtest"
)

func TestSeedIsIdempotentAndUsable(t *testing.T) {
	ctx := t.Context()
	app := dbtest.AppPool(t)
	admin := dbtest.AdminPool(t)

	cleanup := func() {
		slugs := append(demo.Slugs(), "demo-vacio")
		if _, err := admin.Exec(context.Background(), "DELETE FROM stores WHERE slug = ANY($1)", slugs); err != nil {
			t.Errorf("limpiar: %v", err)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	first, err := demo.Seed(ctx, app)
	if err != nil {
		t.Fatalf("primer seed: %v", err)
	}
	second, err := demo.Seed(ctx, app)
	if err != nil {
		t.Fatalf("segundo seed: %v", err)
	}

	for i, s := range second {
		if !first[i].Created || s.Created {
			t.Errorf("%s: Created = %v y luego %v; want true y false", s.Slug, first[i].Created, s.Created)
		}
		if len(s.Points) != len(first[i].Points) {
			t.Errorf("%s: el segundo seed cambió los puntos", s.Slug)
		}
	}

	var stores int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM stores WHERE slug = ANY($1)", demo.Slugs()).Scan(&stores); err != nil {
		t.Fatal(err)
	}
	if stores != 3 {
		t.Fatalf("hay %d locales de demo, want 3", stores)
	}

	byName := map[string]catalog.PublicCatalog{}
	for _, s := range second {
		c, err := catalog.Public(ctx, app, s.Points[0].Token)
		if err != nil {
			t.Fatalf("%s: catálogo: %v", s.Slug, err)
		}
		byName[s.Slug] = c
	}

	pizza, bar, shop := byName["demo-pizzeria"], byName["demo-bar"], byName["demo-papeleria"]
	if pizza.Theme.Preset != "horno" || bar.Theme.Preset != "barra" || shop.Theme.Preset != "vitrina" {
		t.Errorf("presets = %s, %s, %s", pizza.Theme.Preset, bar.Theme.Preset, shop.Theme.Preset)
	}
	if bar.Theme.Layout != "carta" {
		t.Errorf("el bar debe usar el layout carta, usa %s", bar.Theme.Layout)
	}
	// La papelería: un solo QR del local, sin propina ni preparación.
	if len(second[2].Points) != 1 || shop.Point.ShowLabel || shop.Store.AcceptsTips || shop.Store.HasPreparation {
		t.Errorf("papelería mal configurada: puntos=%d point=%+v store=%+v", len(second[2].Points), shop.Point, shop.Store)
	}
	if !pizza.Store.AcceptsTips || !pizza.Store.HasPreparation || len(second[0].Points) != 6 {
		t.Errorf("pizzería mal configurada: %+v", pizza.Store)
	}

	// Los locales con layout de fotos tienen foto en todos sus productos.
	for _, c := range []catalog.PublicCatalog{pizza, shop} {
		for _, cat := range c.Categories {
			for _, p := range cat.Products {
				if p.ImageKey == nil {
					t.Errorf("%s: %s no tiene foto", c.Store.Name, p.Name)
				}
			}
		}
	}

	if err := demo.SetOpen(ctx, app, "demo-bar", false); err != nil {
		t.Fatal(err)
	}
	closed, err := catalog.Public(ctx, app, second[1].Points[0].Token)
	if err != nil || closed.Store.IsOpen {
		t.Fatalf("después de cerrar: isOpen=%v err=%v", closed.Store.IsOpen, err)
	}
	if err := demo.SetOpen(ctx, app, "demo-no-existe", true); err == nil {
		t.Error("SetOpen con un slug inexistente debe fallar")
	}

	empty, err := demo.SeedEmpty(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := catalog.Public(ctx, app, empty.Points[0].Token)
	if err != nil || len(ec.Categories) != 0 {
		t.Fatalf("local vacío: categorías=%d err=%v", len(ec.Categories), err)
	}
}
