// Package catalog expone el catálogo de cada local.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/catalog/catalogdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
	"pedidos-qr/backend/internal/tenant/theme"
)

// PublicCatalog es la respuesta de GET /api/public/catalog/{qrToken}.
// No incluye store_id, SKU ni impuestos: solo lo que el cliente necesita ver
// y los IDs con los que pedirá en la fase 2.
type PublicCatalog struct {
	Store      tenant.PublicStore `json:"store"`
	Theme      theme.Theme        `json:"theme"`
	Point      tenant.Point       `json:"point"`
	Categories []Category         `json:"categories"`
}

// Category agrupa productos. Las categorías sin productos no se envían.
type Category struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Products []Product `json:"products"`
}

// Product es un producto visible. Los agotados llegan con IsAvailable false.
type Product struct {
	ID              uuid.UUID       `json:"id"`
	Name            string          `json:"name"`
	Description     string          `json:"description"`
	PriceCents      int64           `json:"priceCents"`
	ImageKey        *string         `json:"imageKey"`
	IsAvailable     bool            `json:"isAvailable"`
	IsAgeRestricted bool            `json:"isAgeRestricted"`
	ModifierGroups  []ModifierGroup `json:"modifierGroups"`
}

// ModifierGroup es un grupo de opciones con mínimo y máximo.
type ModifierGroup struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	MinSelect int32      `json:"minSelect"`
	MaxSelect int32      `json:"maxSelect"`
	Modifiers []Modifier `json:"modifiers"`
}

// Modifier es una opción de un grupo.
type Modifier struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	PriceCents  int64     `json:"priceCents"`
	IsAvailable bool      `json:"isAvailable"`
}

// Public lee el catálogo de un QR. Devuelve tenant.ErrNotFound si el QR, el
// punto o el local no existen o están inactivos.
func Public(ctx context.Context, pool *pgxpool.Pool, qrToken string) (PublicCatalog, error) {
	target, err := tenant.ResolveQR(ctx, pool, qrToken)
	if err != nil {
		return PublicCatalog{}, err
	}
	store, err := tenant.GetPublicStore(ctx, pool, target.StoreID)
	if err != nil {
		return PublicCatalog{}, err
	}

	out := PublicCatalog{Store: store, Theme: store.Theme}
	err = db.WithTenant(ctx, pool, target.StoreID, func(tx pgx.Tx) error {
		point, err := tenant.GetPoint(ctx, tx, target.ServicePointID)
		if err != nil {
			return err
		}
		cats, err := loadCategories(ctx, catalogdb.New(tx))
		if err != nil {
			return err
		}
		out.Point, out.Categories = point, cats
		return nil
	})
	if err != nil {
		return PublicCatalog{}, err
	}
	return out, nil
}

// loadCategories arma el árbol con cuatro consultas, sin importar el tamaño
// del catálogo.
func loadCategories(ctx context.Context, q *catalogdb.Queries) ([]Category, error) {
	cats, err := q.ListActiveCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	prods, err := q.ListSellableProducts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	groups, err := q.ListModifierGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("list modifier groups: %w", err)
	}
	mods, err := q.ListModifiers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list modifiers: %w", err)
	}

	modsByGroup := make(map[uuid.UUID][]Modifier)
	for _, m := range mods {
		modsByGroup[m.GroupID] = append(modsByGroup[m.GroupID], Modifier{
			ID: m.ID, Name: m.Name, PriceCents: m.PriceCents, IsAvailable: m.IsAvailable,
		})
	}
	groupsByProduct := make(map[uuid.UUID][]ModifierGroup)
	for _, g := range groups {
		groupsByProduct[g.ProductID] = append(groupsByProduct[g.ProductID], ModifierGroup{
			ID: g.ID, Name: g.Name, MinSelect: g.MinSelect, MaxSelect: g.MaxSelect,
			Modifiers: nonNil(modsByGroup[g.ID]),
		})
	}
	prodsByCategory := make(map[uuid.UUID][]Product)
	for _, p := range prods {
		prodsByCategory[p.CategoryID] = append(prodsByCategory[p.CategoryID], Product{
			ID: p.ID, Name: p.Name, Description: p.Description, PriceCents: p.PriceCents,
			ImageKey: p.ImageKey, IsAvailable: p.IsAvailable, IsAgeRestricted: p.IsAgeRestricted,
			ModifierGroups: nonNil(groupsByProduct[p.ID]),
		})
	}

	out := make([]Category, 0, len(cats))
	for _, c := range cats {
		if ps := prodsByCategory[c.ID]; len(ps) > 0 {
			out = append(out, Category{ID: c.ID, Name: c.Name, Products: ps})
		}
	}
	return out, nil
}

// PublicHandler atiende GET /api/public/catalog/{qrToken}.
func PublicHandler(pool *pgxpool.Pool, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cat, err := Public(r.Context(), pool, chi.URLParam(r, "qrToken"))
		switch {
		case errors.Is(err, tenant.ErrNotFound):
			httpx.WriteError(w, http.StatusNotFound, "QR_NOT_FOUND", "Este código QR no existe o ya no está activo.")
			return
		case err != nil:
			log.ErrorContext(r.Context(), "public catalog", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "No pudimos cargar el catálogo. Intenta de nuevo.")
			return
		}
		// Disponibilidad y "abierto" cambian al instante: no se cachea.
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, cat)
	}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
