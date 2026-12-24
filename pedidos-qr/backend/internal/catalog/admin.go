package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"pedidos-qr/backend/internal/catalog/catalogdb"
	"pedidos-qr/backend/internal/media"
)

// AdminCategory es una categoría del panel, con todos sus productos sin archivar.
type AdminCategory struct {
	ID       uuid.UUID      `json:"id"`
	Name     string         `json:"name"`
	IsActive bool           `json:"isActive"`
	Position int32          `json:"position"`
	Products []AdminProduct `json:"products"`
}

// AdminProduct es un producto del panel (contracts.md, AdminProduct).
type AdminProduct struct {
	ID              uuid.UUID            `json:"id"`
	CategoryID      uuid.UUID            `json:"categoryId"`
	Name            string               `json:"name"`
	Description     string               `json:"description"`
	PriceCents      int64                `json:"priceCents"`
	ImageKey        *string              `json:"imageKey"`
	Sku             *string              `json:"sku"`
	TaxRateBps      *int32               `json:"taxRateBps"`
	IsAgeRestricted bool                 `json:"isAgeRestricted"`
	IsAvailable     bool                 `json:"isAvailable"`
	Position        int32                `json:"position"`
	ModifierGroups  []AdminModifierGroup `json:"modifierGroups"`
}

// AdminModifierGroup es un grupo de opciones en el panel.
type AdminModifierGroup struct {
	ID        uuid.UUID       `json:"id"`
	Name      string          `json:"name"`
	MinSelect int32           `json:"minSelect"`
	MaxSelect int32           `json:"maxSelect"`
	Modifiers []AdminModifier `json:"modifiers"`
}

// AdminModifier es una opción en el panel.
type AdminModifier struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	PriceCents  int64     `json:"priceCents"`
	IsAvailable bool      `json:"isAvailable"`
}

// Límites del catálogo.
const (
	maxCategoryName  = 60
	maxProductName   = 80
	maxDescription   = 500
	maxSku           = 40
	maxGroupName     = 60
	maxModifierName  = 60
	maxGroups        = 20
	maxModifiers     = 50
	maxPriceCents    = 100_000_000_000 // mil millones de pesos
	maxTaxRateBps    = 10000
	skuConstraint    = "products_store_id_sku_key"
	maxReorderLength = 1000
)

// apiError es un error con respuesta HTTP propia. Los handlers lo devuelven
// desde dentro de WithTenant para revertir la transacción.
type apiError struct {
	status  int
	code    string
	message string
	details map[string]any
}

func (e *apiError) Error() string { return e.code }

func newAPIError(status int, code, message string) *apiError {
	return &apiError{status: status, code: code, message: message}
}

func invalidField(field, message string) *apiError {
	return &apiError{status: http.StatusUnprocessableEntity, code: "VALIDATION_ERROR", message: message, details: map[string]any{"field": field}}
}

var (
	errCategoryNotFound = newAPIError(http.StatusNotFound, "CATEGORY_NOT_FOUND", "No encontramos esa categoría.")
	errProductNotFound  = newAPIError(http.StatusNotFound, "PRODUCT_NOT_FOUND", "No encontramos ese producto.")
	errInvalidCategory  = &apiError{status: http.StatusUnprocessableEntity, code: "INVALID_CATEGORY", message: "Elige una categoría de tu catálogo.", details: map[string]any{"field": "categoryId"}}
)

// ---------- Lectura ----------

// AdminCatalog lee el catálogo completo del local de la transacción: incluye
// categorías inactivas y productos agotados; no incluye archivados.
func AdminCatalog(ctx context.Context, tx pgx.Tx) ([]AdminCategory, error) {
	q := catalogdb.New(tx)
	cats, err := q.AdminListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	prods, err := loadProducts(ctx, q, nil)
	if err != nil {
		return nil, err
	}
	byCat := make(map[uuid.UUID][]AdminProduct)
	for _, p := range prods {
		byCat[p.CategoryID] = append(byCat[p.CategoryID], p)
	}
	out := make([]AdminCategory, 0, len(cats))
	for _, c := range cats {
		out = append(out, AdminCategory{
			ID: c.ID, Name: c.Name, IsActive: c.IsActive, Position: c.Position,
			Products: nonNil(byCat[c.ID]),
		})
	}
	return out, nil
}

// loadProducts arma los productos sin archivar (todos o solo productID).
func loadProducts(ctx context.Context, q *catalogdb.Queries, productID *uuid.UUID) ([]AdminProduct, error) {
	var rows []catalogdb.AdminListProductsRow
	if productID == nil {
		var err error
		if rows, err = q.AdminListProducts(ctx); err != nil {
			return nil, fmt.Errorf("list products: %w", err)
		}
	} else {
		p, err := q.AdminGetProduct(ctx, *productID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errProductNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("get product: %w", err)
		}
		rows = []catalogdb.AdminListProductsRow{catalogdb.AdminListProductsRow(p)}
	}
	groups, err := q.AdminListModifierGroups(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	mods, err := q.AdminListModifiers(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("list modifiers: %w", err)
	}

	modsByGroup := make(map[uuid.UUID][]AdminModifier)
	for _, m := range mods {
		modsByGroup[m.GroupID] = append(modsByGroup[m.GroupID], AdminModifier{
			ID: m.ID, Name: m.Name, PriceCents: m.PriceCents, IsAvailable: m.IsAvailable,
		})
	}
	groupsByProduct := make(map[uuid.UUID][]AdminModifierGroup)
	for _, g := range groups {
		groupsByProduct[g.ProductID] = append(groupsByProduct[g.ProductID], AdminModifierGroup{
			ID: g.ID, Name: g.Name, MinSelect: g.MinSelect, MaxSelect: g.MaxSelect,
			Modifiers: nonNil(modsByGroup[g.ID]),
		})
	}
	out := make([]AdminProduct, 0, len(rows))
	for _, p := range rows {
		out = append(out, AdminProduct{
			ID: p.ID, CategoryID: p.CategoryID, Name: p.Name, Description: p.Description,
			PriceCents: p.PriceCents, ImageKey: p.ImageKey, Sku: p.Sku, TaxRateBps: p.TaxRateBps,
			IsAgeRestricted: p.IsAgeRestricted, IsAvailable: p.IsAvailable, Position: p.Position,
			ModifierGroups: nonNil(groupsByProduct[p.ID]),
		})
	}
	return out, nil
}

func loadProduct(ctx context.Context, q *catalogdb.Queries, id uuid.UUID) (AdminProduct, error) {
	ps, err := loadProducts(ctx, q, &id)
	if err != nil {
		return AdminProduct{}, err
	}
	return ps[0], nil
}

// ---------- Entrada de productos ----------

// optional distingue un campo ausente de uno en null.
type optional[T any] struct {
	Set   bool
	Value *T
}

func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// productInput es ProductInput completo (POST) o parcial (PATCH).
type productInput struct {
	CategoryID      optional[uuid.UUID] `json:"categoryId"`
	Name            optional[string]    `json:"name"`
	Description     optional[string]    `json:"description"`
	PriceCents      optional[int64]     `json:"priceCents"`
	ImageKey        optional[string]    `json:"imageKey"`
	Sku             optional[string]    `json:"sku"`
	TaxRateBps      optional[int32]     `json:"taxRateBps"`
	IsAgeRestricted optional[bool]      `json:"isAgeRestricted"`
	IsAvailable     optional[bool]      `json:"isAvailable"`
}

// productFields son los valores finales de un producto antes de guardarlo.
type productFields struct {
	CategoryID      uuid.UUID
	Name            string
	Description     string
	PriceCents      int64
	ImageKey        *string
	Sku             *string
	TaxRateBps      *int32
	IsAgeRestricted bool
	IsAvailable     bool
}

// apply aplica in sobre f. En un POST, f llega con los valores por defecto.
func (in productInput) apply(f *productFields) *apiError {
	if in.CategoryID.Set {
		if in.CategoryID.Value == nil {
			return errInvalidCategory
		}
		f.CategoryID = *in.CategoryID.Value
	}
	if in.Name.Set {
		if in.Name.Value == nil {
			return invalidField("name", "Escribe el nombre del producto.")
		}
		f.Name = *in.Name.Value
	}
	if in.Description.Set {
		f.Description = ""
		if in.Description.Value != nil {
			f.Description = *in.Description.Value
		}
	}
	if in.PriceCents.Set {
		if in.PriceCents.Value == nil {
			return invalidField("priceCents", "Escribe el precio.")
		}
		f.PriceCents = *in.PriceCents.Value
	}
	if in.ImageKey.Set {
		f.ImageKey = in.ImageKey.Value
	}
	if in.Sku.Set {
		f.Sku = in.Sku.Value
	}
	if in.TaxRateBps.Set {
		f.TaxRateBps = in.TaxRateBps.Value
	}
	if in.IsAgeRestricted.Set && in.IsAgeRestricted.Value != nil {
		f.IsAgeRestricted = *in.IsAgeRestricted.Value
	}
	if in.IsAvailable.Set && in.IsAvailable.Value != nil {
		f.IsAvailable = *in.IsAvailable.Value
	}
	return nil
}

// validate normaliza y valida los campos. storeID es el local de la sesión:
// la foto debe ser suya (o de la demo).
func (f *productFields) validate(storeID uuid.UUID) *apiError {
	var ok bool
	if f.Name, ok = cleanText(f.Name, maxProductName); !ok {
		return invalidField("name", "Escribe el nombre del producto (máximo 80 caracteres).")
	}
	f.Description = strings.TrimSpace(f.Description)
	if utf8.RuneCountInString(f.Description) > maxDescription || !utf8.ValidString(f.Description) {
		return invalidField("description", "La descripción puede tener hasta 500 caracteres.")
	}
	if f.PriceCents < 0 || f.PriceCents > maxPriceCents {
		return invalidField("priceCents", "El precio no puede ser negativo.")
	}
	if f.ImageKey != nil {
		k := strings.TrimSpace(*f.ImageKey)
		switch {
		case k == "":
			f.ImageKey = nil
		case !media.KeyAllowedFor(k, storeID):
			return &apiError{status: http.StatusUnprocessableEntity, code: "INVALID_IMAGE_KEY", message: "Esa foto no es de tu local. Súbela de nuevo.", details: map[string]any{"field": "imageKey"}}
		default:
			f.ImageKey = &k
		}
	}
	if f.Sku != nil {
		s := strings.TrimSpace(*f.Sku)
		switch {
		case s == "":
			f.Sku = nil
		case utf8.RuneCountInString(s) > maxSku:
			return invalidField("sku", "El código puede tener hasta 40 caracteres.")
		default:
			f.Sku = &s
		}
	}
	if f.TaxRateBps != nil && (*f.TaxRateBps < 0 || *f.TaxRateBps > maxTaxRateBps) {
		return invalidField("taxRateBps", "La tarifa de impuesto debe estar entre 0 % y 100 %.")
	}
	return nil
}

// ---------- Grupos de opciones ----------

type groupInput struct {
	Name      string `json:"name"`
	MinSelect int32  `json:"minSelect"`
	MaxSelect int32  `json:"maxSelect"`
	Modifiers []struct {
		Name        string `json:"name"`
		PriceCents  int64  `json:"priceCents"`
		IsAvailable *bool  `json:"isAvailable"`
	} `json:"modifiers"`
}

func validateGroups(groups []groupInput) *apiError {
	if len(groups) > maxGroups {
		return invalidField("groups", "Un producto puede tener hasta 20 grupos de opciones.")
	}
	for i := range groups {
		g := &groups[i]
		var ok bool
		if g.Name, ok = cleanText(g.Name, maxGroupName); !ok {
			return invalidField(fmt.Sprintf("groups[%d].name", i), "Escribe el nombre del grupo de opciones (máximo 60 caracteres).")
		}
		n := int32(len(g.Modifiers)) // #nosec G115 -- acotado por maxModifiers abajo
		if len(g.Modifiers) == 0 || len(g.Modifiers) > maxModifiers {
			return invalidField(fmt.Sprintf("groups[%d].modifiers", i), "Cada grupo necesita entre 1 y 50 opciones.")
		}
		if g.MinSelect < 0 || g.MaxSelect < 1 || g.MinSelect > g.MaxSelect || g.MaxSelect > n {
			return invalidField(fmt.Sprintf("groups[%d].maxSelect", i),
				"Revisa el mínimo y el máximo: el mínimo va de 0 al máximo, y el máximo de 1 al número de opciones.")
		}
		for j := range g.Modifiers {
			m := &g.Modifiers[j]
			if m.Name, ok = cleanText(m.Name, maxModifierName); !ok {
				return invalidField(fmt.Sprintf("groups[%d].modifiers[%d].name", i, j), "Escribe el nombre de la opción (máximo 60 caracteres).")
			}
			if m.PriceCents < 0 || m.PriceCents > maxPriceCents {
				return invalidField(fmt.Sprintf("groups[%d].modifiers[%d].priceCents", i, j), "El precio de la opción no puede ser negativo.")
			}
		}
	}
	return nil
}

// replaceGroups borra los grupos del producto y crea los nuevos. Corre en la
// transacción del llamador. Los pedidos guardan copia de las opciones.
func replaceGroups(ctx context.Context, q *catalogdb.Queries, productID uuid.UUID, groups []groupInput) error {
	if err := q.AdminDeleteModifierGroups(ctx, productID); err != nil {
		return fmt.Errorf("delete groups: %w", err)
	}
	for i, g := range groups {
		gid, err := q.InsertModifierGroup(ctx, catalogdb.InsertModifierGroupParams{
			ProductID: productID, Name: g.Name, MinSelect: g.MinSelect, MaxSelect: g.MaxSelect,
			Position: int32(i), // #nosec G115 -- acotado por maxGroups
		})
		if err != nil {
			return fmt.Errorf("insert group: %w", err)
		}
		for j, m := range g.Modifiers {
			available := m.IsAvailable == nil || *m.IsAvailable
			if _, err := q.InsertModifier(ctx, catalogdb.InsertModifierParams{
				GroupID: gid, Name: m.Name, PriceCents: m.PriceCents, IsAvailable: available,
				Position: int32(j), // #nosec G115 -- acotado por maxModifiers
			}); err != nil {
				return fmt.Errorf("insert modifier: %w", err)
			}
		}
	}
	return nil
}

// ---------- Utilidades ----------

func cleanText(s string, maxLen int) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	return s, n >= 1 && n <= maxLen && utf8.ValidString(s)
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

// reorder arma el orden final: primero ids (en ese orden), luego los que no
// vinieron, en su orden actual. Falla si un id no está en current o se repite.
func reorder(current, ids []uuid.UUID) ([]uuid.UUID, *apiError) {
	if len(ids) > maxReorderLength {
		return nil, invalidField("ids", "Demasiados elementos.")
	}
	known := make(map[uuid.UUID]bool, len(current))
	for _, id := range current {
		known[id] = true
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	var bad []string
	for _, id := range ids {
		if !known[id] || seen[id] {
			bad = append(bad, id.String())
		}
		seen[id] = true
	}
	if len(bad) > 0 {
		return nil, &apiError{status: http.StatusUnprocessableEntity, code: "INVALID_IDS",
			message: "Algunos elementos no son de esta lista. Recarga la página e intenta de nuevo.",
			details: map[string]any{"ids": bad}}
	}
	out := append(make([]uuid.UUID, 0, len(current)), ids...)
	for _, id := range current {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out, nil
}
