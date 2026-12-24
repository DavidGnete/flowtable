package db_test

// Pruebas de integración del aislamiento entre locales (regla 1 de CLAUDE.md).
// Corren contra pedidos_test con el rol app_api, el mismo de la API.

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/catalog/catalogdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

const (
	codeRLSViolation = "42501" // insufficient_privilege: falla la política WITH CHECK
	codeForeignKey   = "23503" // foreign_key_violation
)

// fixture es un local con una categoría y un producto.
type fixture struct {
	storeID    uuid.UUID
	categoryID uuid.UUID
	productID  uuid.UUID
}

func TestTenantIsolation(t *testing.T) {
	ctx := t.Context()
	app := dbtest.AppPool(t)
	admin := dbtest.AdminPool(t)

	a := newFixture(t, app, admin, "Local A", 1_000_00)
	b := newFixture(t, app, admin, "Local B", 2_000_00)

	t.Run("reads only its own rows", func(t *testing.T) {
		err := db.WithTenant(ctx, app, a.storeID, func(tx pgx.Tx) error {
			q := catalogdb.New(tx)

			cats, err := q.ListCategories(ctx)
			if err != nil {
				return err
			}
			for _, c := range cats {
				if c.StoreID != a.storeID {
					t.Errorf("A ve la categoría %s del local %s", c.ID, c.StoreID)
				}
			}
			if !containsCategory(cats, a.categoryID) {
				t.Error("A no ve su propia categoría")
			}

			prods, err := q.ListProducts(ctx)
			if err != nil {
				return err
			}
			for _, p := range prods {
				if p.StoreID != a.storeID {
					t.Errorf("A ve el producto %s del local %s", p.ID, p.StoreID)
				}
			}

			// Conocer el ID de una fila de B no sirve para leerla.
			if _, err := q.GetProduct(ctx, b.productID); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("GetProduct(producto de B) desde A: err = %v, want ErrNoRows", err)
			}
			if _, err := q.GetCategory(ctx, b.categoryID); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("GetCategory(categoría de B) desde A: err = %v, want ErrNoRows", err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("cannot insert rows for another store", func(t *testing.T) {
		err := db.WithTenant(ctx, app, a.storeID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx,
				"INSERT INTO categories (store_id, name) VALUES ($1, 'intrusa')", b.storeID)
			return err
		})
		wantPgCode(t, err, codeRLSViolation)
	})

	t.Run("cannot move own rows to another store", func(t *testing.T) {
		err := db.WithTenant(ctx, app, a.storeID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx,
				"UPDATE categories SET store_id = $1 WHERE id = $2", b.storeID, a.categoryID)
			return err
		})
		wantPgCode(t, err, codeRLSViolation)
	})

	t.Run("cannot update or delete rows of another store", func(t *testing.T) {
		err := db.WithTenant(ctx, app, a.storeID, func(tx pgx.Tx) error {
			q := catalogdb.New(tx)
			checks := []struct {
				name string
				run  func() (int64, error)
			}{
				{"RenameCategory", func() (int64, error) {
					return q.RenameCategory(ctx, catalogdb.RenameCategoryParams{ID: b.categoryID, Name: "hackeada"})
				}},
				{"SetProductPrice", func() (int64, error) {
					return q.SetProductPrice(ctx, catalogdb.SetProductPriceParams{ID: b.productID, PriceCents: 1})
				}},
				{"DeleteProduct", func() (int64, error) { return q.DeleteProduct(ctx, b.productID) }},
				{"DeleteCategory", func() (int64, error) { return q.DeleteCategory(ctx, b.categoryID) }},
			}
			for _, c := range checks {
				n, err := c.run()
				if err != nil {
					return err
				}
				if n != 0 {
					t.Errorf("%s sobre una fila de B afectó %d filas, want 0", c.name, n)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		// B conserva sus datos intactos.
		err = db.WithTenant(ctx, app, b.storeID, func(tx pgx.Tx) error {
			q := catalogdb.New(tx)
			cat, err := q.GetCategory(ctx, b.categoryID)
			if err != nil {
				return err
			}
			prod, err := q.GetProduct(ctx, b.productID)
			if err != nil {
				return err
			}
			if cat.Name != "Categoría de Local B" || prod.PriceCents != 2_000_00 {
				t.Errorf("los datos de B cambiaron: categoría %q, precio %d", cat.Name, prod.PriceCents)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("cannot reference rows of another store", func(t *testing.T) {
		// La llave foránea compuesta (store_id, category_id) lo impide aunque
		// se conozca el ID de la categoría de B.
		err := db.WithTenant(ctx, app, a.storeID, func(tx pgx.Tx) error {
			_, err := catalogdb.New(tx).CreateProduct(ctx, catalogdb.CreateProductParams{
				CategoryID: b.categoryID, Name: "cruzado", PriceCents: 100,
			})
			return err
		})
		wantPgCode(t, err, codeForeignKey)
	})

	t.Run("without tenant nothing is visible or writable", func(t *testing.T) {
		var n int
		err := app.QueryRow(ctx,
			"SELECT count(*) FROM categories WHERE id = ANY($1)",
			[]uuid.UUID{a.categoryID, b.categoryID}).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("sin local se ven %d categorías, want 0", n)
		}

		_, err = app.Exec(ctx, "INSERT INTO categories (store_id, name) VALUES ($1, 'sin local')", a.storeID)
		wantPgCode(t, err, codeRLSViolation)
	})

	t.Run("nil store id is rejected before touching the database", func(t *testing.T) {
		called := false
		err := db.WithTenant(ctx, app, uuid.Nil, func(pgx.Tx) error {
			called = true
			return nil
		})
		if !errors.Is(err, db.ErrNoTenant) || called {
			t.Fatalf("err = %v, called = %v; want ErrNoTenant sin llamar a fn", err, called)
		}
	})

	t.Run("rolls back when fn fails", func(t *testing.T) {
		errBoom := errors.New("boom")
		var created uuid.UUID
		err := db.WithTenant(ctx, app, a.storeID, func(tx pgx.Tx) error {
			c, err := catalogdb.New(tx).CreateCategory(ctx, catalogdb.CreateCategoryParams{Name: "temporal"})
			if err != nil {
				return err
			}
			created = c.ID
			return errBoom
		})
		if !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
		err = db.WithTenant(ctx, app, a.storeID, func(tx pgx.Tx) error {
			_, err := catalogdb.New(tx).GetCategory(ctx, created)
			return err
		})
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("la categoría quedó guardada tras el rollback: err = %v", err)
		}
	})
}

// TestTenantSettingDoesNotLeak usa un pool de una conexión: la petición
// siguiente recibe la misma conexión y no debe heredar el local anterior.
func TestTenantSettingDoesNotLeak(t *testing.T) {
	ctx := t.Context()
	pool := dbtest.AppPoolSingleConn(t)
	admin := dbtest.AdminPool(t)
	a := newFixture(t, pool, admin, "Local C", 500_00)

	var pidInside, pidAfter uint32
	err := db.WithTenant(ctx, pool, a.storeID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pidInside)
	})
	if err != nil {
		t.Fatal(err)
	}

	var setting string
	err = pool.QueryRow(ctx,
		"SELECT pg_backend_pid(), coalesce(current_setting('app.store_id', true), '')").
		Scan(&pidAfter, &setting)
	if err != nil {
		t.Fatal(err)
	}
	if pidInside != pidAfter {
		t.Fatalf("la prueba no reutilizó la conexión (pid %d vs %d)", pidInside, pidAfter)
	}
	if setting != "" {
		t.Fatalf("app.store_id quedó en la conexión: %q", setting)
	}
}

func TestAppRoleCannotBypassRLS(t *testing.T) {
	ctx := t.Context()
	app := dbtest.AppPool(t)

	if err := db.CheckAppRole(ctx, app); err != nil {
		t.Fatal(err)
	}

	// Tampoco puede crear objetos ni cambiar las políticas.
	_, err := app.Exec(ctx, "CREATE TABLE intrusa (id int)")
	wantPgCode(t, err, codeRLSViolation)
	_, err = app.Exec(ctx, "ALTER TABLE categories DISABLE ROW LEVEL SECURITY")
	wantPgCode(t, err, codeRLSViolation)
}

// TestCheckAppRoleRejectsTableOwner confirma que la API se negaría a arrancar
// conectada como migrator.
func TestCheckAppRoleRejectsTableOwner(t *testing.T) {
	admin := dbtest.AdminPool(t)
	if err := db.CheckAppRole(t.Context(), admin); err == nil {
		t.Fatal("CheckAppRole aceptó al dueño de las tablas")
	}
}

// TestEveryStoreScopedTableHasRLS protege las migraciones futuras: toda tabla
// con columna store_id debe tener RLS activo y al menos una política.
func TestEveryStoreScopedTableHasRLS(t *testing.T) {
	ctx := t.Context()
	admin := dbtest.AdminPool(t)

	rows, err := admin.Query(ctx, `
SELECT c.relname, c.relrowsecurity,
       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid)
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'store_id' AND NOT a.attisdropped
WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	type table struct {
		name           string
		rls, hasPolicy bool
	}
	tables, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (table, error) {
		var tb table
		err := r.Scan(&tb.name, &tb.rls, &tb.hasPolicy)
		return tb, err
	})
	if err != nil {
		t.Fatal(err)
	}

	// memberships lleva store_id pero no RLS a propósito: se consulta antes
	// de conocer el local (docs/ARQUITECTURA.md). Ninguna otra excepción.
	allowedWithoutRLS := map[string]bool{"memberships": true}

	checked := 0
	for _, tb := range tables {
		if allowedWithoutRLS[tb.name] {
			continue
		}
		checked++
		if !tb.rls || !tb.hasPolicy {
			t.Errorf("la tabla %s tiene store_id pero no RLS (rls=%v, política=%v)", tb.name, tb.rls, tb.hasPolicy)
		}
	}
	if checked < 12 {
		t.Fatalf("solo se revisaron %d tablas; ¿se aplicaron las migraciones?", checked)
	}
}

// newFixture crea un local (tabla sin RLS) y, dentro de WithTenant, una
// categoría y un producto. Al terminar la prueba, borra el local con el rol
// migrator; el borrado en cascada limpia el resto.
func newFixture(t *testing.T, app, admin *pgxpool.Pool, name string, priceCents int64) fixture {
	t.Helper()
	ctx := t.Context()

	store, err := tenantdb.New(app).CreateStore(ctx, tenantdb.CreateStoreParams{
		Slug: "test-" + uuid.NewString(), Name: name, BusinessType: "other",
	})
	if err != nil {
		t.Fatalf("crear local: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM stores WHERE id = $1", store.ID); err != nil {
			t.Errorf("limpiar local %s: %v", store.ID, err)
		}
	})

	f := fixture{storeID: store.ID}
	err = db.WithTenant(ctx, app, store.ID, func(tx pgx.Tx) error {
		q := catalogdb.New(tx)
		cat, err := q.CreateCategory(ctx, catalogdb.CreateCategoryParams{Name: "Categoría de " + name})
		if err != nil {
			return err
		}
		prod, err := q.CreateProduct(ctx, catalogdb.CreateProductParams{
			CategoryID: cat.ID, Name: "Producto de " + name, PriceCents: priceCents,
		})
		if err != nil {
			return err
		}
		if cat.StoreID != store.ID || prod.StoreID != store.ID {
			t.Errorf("las filas nuevas no tomaron el local de la sesión")
		}
		f.categoryID, f.productID = cat.ID, prod.ID
		return nil
	})
	if err != nil {
		t.Fatalf("crear catálogo: %v", err)
	}
	return f
}

func containsCategory(cats []catalogdb.Category, id uuid.UUID) bool {
	for _, c := range cats {
		if c.ID == id {
			return true
		}
	}
	return false
}

func wantPgCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("err = %v, want error de PostgreSQL %s", err, code)
	}
	if pgErr.Code != code {
		t.Fatalf("código = %s (%s), want %s", pgErr.Code, pgErr.Message, code)
	}
}
