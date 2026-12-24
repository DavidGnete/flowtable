package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/catalog/catalogdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
)

// PanelRoutes registra, dentro de /api/panel (ya pasan por auth.Panel), el
// catálogo del dueño (contracts.md, "Catálogo"). Dueño: owner-backend.
//
//	GET    /catalog
//	POST   /categories            PATCH/DELETE /categories/{id}   POST /categories/reorder
//	POST   /products              PATCH/DELETE /products/{id}     POST /products/reorder
//	PATCH  /products/{id}/availability
//	PUT    /products/{id}/modifier-groups
func PanelRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger) {
	h := &adminHandler{pool: pool, log: log}
	r.Get("/catalog", h.handle(h.getCatalog))
	r.Post("/categories", h.handle(h.createCategory))
	r.Post("/categories/reorder", h.handle(h.reorderCategories))
	r.Patch("/categories/{id}", h.handle(h.patchCategory))
	r.Delete("/categories/{id}", h.handle(h.deleteCategory))
	r.Post("/products", h.handle(h.createProduct))
	r.Post("/products/reorder", h.handle(h.reorderProducts))
	r.Patch("/products/{id}", h.handle(h.patchProduct))
	r.Delete("/products/{id}", h.handle(h.archiveProduct))
	r.Patch("/products/{id}/availability", h.handle(h.setAvailability))
	r.Put("/products/{id}/modifier-groups", h.handle(h.putModifierGroups))
}

type adminHandler struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

// result es lo que responde un handler: status y cuerpo (nil = sin cuerpo).
type result struct {
	status int
	body   any
}

// call es el contexto de una petición del panel: el local sale SOLO de
// auth.FromContext.
type call struct {
	r       *http.Request
	storeID uuid.UUID
}

// handle resuelve el local, corre fn y escribe la respuesta o el error.
func (h *adminHandler) handle(fn func(c call) (result, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := auth.FromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
			return
		}
		res, err := fn(call{r: r, storeID: id.StoreID})
		var apiErr *apiError
		switch {
		case errors.As(err, &apiErr):
			details := apiErr.details
			if details == nil {
				details = map[string]any{}
			}
			httpx.WriteJSON(w, apiErr.status, httpx.ErrorBody{Error: httpx.ErrorDetail{
				Code: apiErr.code, Message: apiErr.message, Details: details,
			}})
		case err != nil:
			h.log.ErrorContext(r.Context(), "panel catalog", "route", chi.RouteContext(r.Context()).RoutePattern(), "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
		case res.body == nil:
			w.WriteHeader(res.status)
		default:
			httpx.WriteJSON(w, res.status, res.body)
		}
	}
}

// tx corre fn dentro de WithTenant con el local de la petición.
func (h *adminHandler) tx(c call, fn func(ctx context.Context, q *catalogdb.Queries) error) error {
	ctx := c.r.Context()
	return db.WithTenant(ctx, h.pool, c.storeID, func(tx pgx.Tx) error {
		return fn(ctx, catalogdb.New(tx))
	})
}

var errBadRequest = newAPIError(http.StatusBadRequest, "INVALID_REQUEST", "La petición no es válida.")

const maxJSONBody = 256 << 10

func decode(c call, dst any) error {
	dec := json.NewDecoder(io.LimitReader(c.r.Body, maxJSONBody))
	if err := dec.Decode(dst); err != nil {
		return errBadRequest
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errBadRequest
	}
	return nil
}

func pathID(c call, notFound *apiError) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(c.r, "id"))
	if err != nil {
		return uuid.Nil, notFound
	}
	return id, nil
}

// ---------- Catálogo ----------

func (h *adminHandler) getCatalog(c call) (result, error) {
	var cats []AdminCategory
	err := db.WithTenant(c.r.Context(), h.pool, c.storeID, func(tx pgx.Tx) error {
		var err error
		cats, err = AdminCatalog(c.r.Context(), tx)
		return err
	})
	return result{http.StatusOK, map[string]any{"categories": cats}}, err
}

// ---------- Categorías ----------

func categoryOut(id uuid.UUID, name string, position int32, active bool, products []AdminProduct) AdminCategory {
	return AdminCategory{ID: id, Name: name, Position: position, IsActive: active, Products: nonNil(products)}
}

func (h *adminHandler) createCategory(c call) (result, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	name, ok := cleanText(in.Name, maxCategoryName)
	if !ok {
		return result{}, invalidField("name", "Escribe el nombre de la categoría (máximo 60 caracteres).")
	}
	var out AdminCategory
	err := h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		row, err := q.AdminCreateCategory(ctx, name)
		out = categoryOut(row.ID, row.Name, row.Position, row.IsActive, nil)
		return err
	})
	return result{http.StatusCreated, out}, err
}

func (h *adminHandler) patchCategory(c call) (result, error) {
	id, err := pathID(c, errCategoryNotFound)
	if err != nil {
		return result{}, err
	}
	var in struct {
		Name     *string `json:"name"`
		IsActive *bool   `json:"isActive"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	if in.Name != nil {
		name, ok := cleanText(*in.Name, maxCategoryName)
		if !ok {
			return result{}, invalidField("name", "Escribe el nombre de la categoría (máximo 60 caracteres).")
		}
		in.Name = &name
	}
	var out AdminCategory
	err = h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		row, err := q.AdminUpdateCategory(ctx, catalogdb.AdminUpdateCategoryParams{ID: id, Name: in.Name, IsActive: in.IsActive})
		if errors.Is(err, pgx.ErrNoRows) {
			return errCategoryNotFound
		}
		if err != nil {
			return err
		}
		all, err := loadProducts(ctx, q, nil)
		if err != nil {
			return err
		}
		var prods []AdminProduct
		for _, p := range all {
			if p.CategoryID == id {
				prods = append(prods, p)
			}
		}
		out = categoryOut(row.ID, row.Name, row.Position, row.IsActive, prods)
		return nil
	})
	return result{http.StatusOK, out}, err
}

func (h *adminHandler) deleteCategory(c call) (result, error) {
	id, err := pathID(c, errCategoryNotFound)
	if err != nil {
		return result{}, err
	}
	err = h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		if _, err := q.AdminGetCategory(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return errCategoryNotFound
		} else if err != nil {
			return err
		}
		live, err := q.AdminCountLiveProductsInCategory(ctx, id)
		if err != nil {
			return err
		}
		if live > 0 {
			return newAPIError(http.StatusConflict, "CATEGORY_NOT_EMPTY",
				"Esta categoría todavía tiene productos. Muévelos o elimínalos primero.")
		}
		// Los archivados que ningún pedido usa se pueden borrar de verdad.
		if _, err := q.AdminDeleteUnorderedArchivedProducts(ctx, id); err != nil {
			return err
		}
		left, err := q.AdminCountProductsInCategory(ctx, id)
		if err != nil {
			return err
		}
		if left > 0 {
			// Productos archivados con pedidos: los pedidos los referencian y
			// la categoría no se puede borrar (no hay categorías archivadas aún).
			return newAPIError(http.StatusConflict, "CATEGORY_HAS_ORDERS",
				"Esta categoría tuvo productos con pedidos y no se puede borrar. Desactívala para ocultarla.")
		}
		_, err = q.AdminDeleteCategory(ctx, id)
		return err
	})
	return result{status: http.StatusNoContent}, err
}

func (h *adminHandler) reorderCategories(c call) (result, error) {
	var in struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	err := h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		cats, err := q.AdminListCategories(ctx)
		if err != nil {
			return err
		}
		current := make([]uuid.UUID, len(cats))
		for i, cat := range cats {
			current[i] = cat.ID
		}
		order, apiErr := reorder(current, in.IDs)
		if apiErr != nil {
			return apiErr
		}
		for i, id := range order {
			if err := q.AdminSetCategoryPosition(ctx, catalogdb.AdminSetCategoryPositionParams{
				ID: id, Position: int32(i), // #nosec G115 -- acotado por maxReorderLength y el catálogo
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return result{status: http.StatusNoContent}, err
}

// ---------- Productos ----------

// checkCategory confirma que la categoría es del local (RLS: si no, no existe).
func checkCategory(ctx context.Context, q *catalogdb.Queries, id uuid.UUID) error {
	_, err := q.AdminGetCategory(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errInvalidCategory
	}
	return err
}

func skuOrErr(err error) error {
	if isUniqueViolation(err, skuConstraint) {
		return &apiError{status: http.StatusConflict, code: "SKU_TAKEN",
			message: "Ya tienes otro producto con ese código.", details: map[string]any{"field": "sku"}}
	}
	return err
}

func (h *adminHandler) createProduct(c call) (result, error) {
	var in productInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	if !in.CategoryID.Set || in.CategoryID.Value == nil {
		return result{}, errInvalidCategory
	}
	if !in.Name.Set {
		return result{}, invalidField("name", "Escribe el nombre del producto.")
	}
	if !in.PriceCents.Set {
		return result{}, invalidField("priceCents", "Escribe el precio.")
	}
	f := productFields{IsAvailable: true}
	if apiErr := in.apply(&f); apiErr != nil {
		return result{}, apiErr
	}
	if apiErr := f.validate(c.storeID); apiErr != nil {
		return result{}, apiErr
	}
	var out AdminProduct
	err := h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		if err := checkCategory(ctx, q, f.CategoryID); err != nil {
			return err
		}
		pos, err := q.AdminNextProductPosition(ctx, f.CategoryID)
		if err != nil {
			return err
		}
		id, err := q.AdminInsertProduct(ctx, catalogdb.AdminInsertProductParams{
			CategoryID: f.CategoryID, Name: f.Name, Description: f.Description,
			PriceCents: f.PriceCents, ImageKey: f.ImageKey, Sku: f.Sku, TaxRateBps: f.TaxRateBps,
			IsAgeRestricted: f.IsAgeRestricted, IsAvailable: f.IsAvailable, Position: pos,
		})
		if err != nil {
			return skuOrErr(err)
		}
		out, err = loadProduct(ctx, q, id)
		return err
	})
	return result{http.StatusCreated, out}, err
}

func (h *adminHandler) patchProduct(c call) (result, error) {
	id, err := pathID(c, errProductNotFound)
	if err != nil {
		return result{}, err
	}
	var in productInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	var out AdminProduct
	err = h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		cur, err := q.AdminGetProduct(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errProductNotFound
		}
		if err != nil {
			return err
		}
		f := productFields{
			CategoryID: cur.CategoryID, Name: cur.Name, Description: cur.Description,
			PriceCents: cur.PriceCents, ImageKey: cur.ImageKey, Sku: cur.Sku, TaxRateBps: cur.TaxRateBps,
			IsAgeRestricted: cur.IsAgeRestricted, IsAvailable: cur.IsAvailable,
		}
		if apiErr := in.apply(&f); apiErr != nil {
			return apiErr
		}
		// Una foto que ya tenía el producto no se vuelve a revisar si no cambia.
		if !in.ImageKey.Set {
			f.ImageKey = nil
		}
		if apiErr := f.validate(c.storeID); apiErr != nil {
			return apiErr
		}
		if !in.ImageKey.Set {
			f.ImageKey = cur.ImageKey
		}
		pos := cur.Position
		if f.CategoryID != cur.CategoryID {
			if err := checkCategory(ctx, q, f.CategoryID); err != nil {
				return err
			}
			if pos, err = q.AdminNextProductPosition(ctx, f.CategoryID); err != nil {
				return err
			}
		}
		if _, err := q.AdminUpdateProduct(ctx, catalogdb.AdminUpdateProductParams{
			ID: id, CategoryID: f.CategoryID, Name: f.Name, Description: f.Description,
			PriceCents: f.PriceCents, ImageKey: f.ImageKey, Sku: f.Sku, TaxRateBps: f.TaxRateBps,
			IsAgeRestricted: f.IsAgeRestricted, IsAvailable: f.IsAvailable, Position: pos,
		}); err != nil {
			return skuOrErr(err)
		}
		out, err = loadProduct(ctx, q, id)
		return err
	})
	return result{http.StatusOK, out}, err
}

func (h *adminHandler) archiveProduct(c call) (result, error) {
	id, err := pathID(c, errProductNotFound)
	if err != nil {
		return result{}, err
	}
	err = h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		n, err := q.AdminArchiveProduct(ctx, id)
		if err == nil && n == 0 {
			return errProductNotFound
		}
		return err
	})
	return result{status: http.StatusNoContent}, err
}

func (h *adminHandler) setAvailability(c call) (result, error) {
	id, err := pathID(c, errProductNotFound)
	if err != nil {
		return result{}, err
	}
	var in struct {
		IsAvailable *bool `json:"isAvailable"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	if in.IsAvailable == nil {
		return result{}, invalidField("isAvailable", "Indica si el producto está disponible.")
	}
	var out AdminProduct
	err = h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		n, err := q.AdminSetProductAvailable(ctx, catalogdb.AdminSetProductAvailableParams{ID: id, IsAvailable: *in.IsAvailable})
		if err != nil {
			return err
		}
		if n == 0 {
			return errProductNotFound
		}
		out, err = loadProduct(ctx, q, id)
		return err
	})
	return result{http.StatusOK, out}, err
}

func (h *adminHandler) putModifierGroups(c call) (result, error) {
	id, err := pathID(c, errProductNotFound)
	if err != nil {
		return result{}, err
	}
	var in struct {
		Groups []groupInput `json:"groups"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	if apiErr := validateGroups(in.Groups); apiErr != nil {
		return result{}, apiErr
	}
	var out AdminProduct
	err = h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		if _, err := q.AdminGetProduct(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return errProductNotFound
		} else if err != nil {
			return err
		}
		if err := replaceGroups(ctx, q, id, in.Groups); err != nil {
			return err
		}
		var err error
		out, err = loadProduct(ctx, q, id)
		return err
	})
	return result{http.StatusOK, out}, err
}

func (h *adminHandler) reorderProducts(c call) (result, error) {
	var in struct {
		CategoryID uuid.UUID   `json:"categoryId"`
		IDs        []uuid.UUID `json:"ids"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	err := h.tx(c, func(ctx context.Context, q *catalogdb.Queries) error {
		if err := checkCategory(ctx, q, in.CategoryID); err != nil {
			return err
		}
		current, err := q.AdminListCategoryProductIDs(ctx, in.CategoryID)
		if err != nil {
			return fmt.Errorf("list category products: %w", err)
		}
		order, apiErr := reorder(current, in.IDs)
		if apiErr != nil {
			return apiErr
		}
		for i, id := range order {
			if err := q.AdminSetProductPosition(ctx, catalogdb.AdminSetProductPositionParams{
				ID: id, Position: int32(i), // #nosec G115 -- acotado por maxReorderLength y el catálogo
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return result{status: http.StatusNoContent}, err
}
