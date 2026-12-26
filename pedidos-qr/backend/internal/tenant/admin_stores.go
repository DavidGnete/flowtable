package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// storeDefaults son los valores iniciales de un local nuevo según su tipo.
// Regla 10: el tipo de negocio SOLO decide esto, al crear. Esta tabla es el
// único lugar del backend que lo mira; después todo es configuración.
type storeDefaults struct {
	Preset         string
	Layout         string
	DefaultTaxBps  int32
	AcceptsTips    bool
	HasPreparation bool
}

var businessDefaults = map[string]storeDefaults{
	"restaurant": {Preset: "horno", Layout: "fotos", DefaultTaxBps: 800, AcceptsTips: true, HasPreparation: true},
	"bar":        {Preset: "barra", Layout: "carta", DefaultTaxBps: 800, AcceptsTips: true, HasPreparation: true},
	"cafe":       {Preset: "grano", Layout: "lista", DefaultTaxBps: 800, AcceptsTips: true, HasPreparation: true},
	"bakery":     {Preset: "miga", Layout: "lista", DefaultTaxBps: 800, AcceptsTips: false, HasPreparation: true},
	"store":      {Preset: "vitrina", Layout: "fotos", DefaultTaxBps: 1900, AcceptsTips: false, HasPreparation: false},
	"other":      {Preset: "vitrina", Layout: "lista", DefaultTaxBps: 0, AcceptsTips: false, HasPreparation: false},
}

// Límites de texto del local.
const (
	maxStoreName = 80
	maxSlugBase  = 50
)

// PanelStore es el local como lo ve y edita el dueño (contracts.md, Store).
type PanelStore struct {
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	BusinessType   string `json:"businessType"`
	IsOpen         bool   `json:"isOpen"`
	AcceptsTips    bool   `json:"acceptsTips"`
	HasPreparation bool   `json:"hasPreparation"`
	AcceptsCounter bool   `json:"acceptsCounter"`
	DefaultTaxBps  int32  `json:"defaultTaxBps"`
	// AcceptsTransfer: el cliente puede pagar por transferencia (§6.1).
	AcceptsTransfer bool `json:"acceptsTransfer"`
	// PrepareBeforePayment: la caja puede mandar a preparar sin pago.
	PrepareBeforePayment bool `json:"prepareBeforePayment"`
}

// ---------- Crear y listar (solo modo de desarrollo) ----------

type storeListItem struct {
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	BusinessType string `json:"businessType"`
}

func (h *adminHandler) listStores(w http.ResponseWriter, r *http.Request) {
	rows, err := tenantdb.New(h.pool).ListStoresForDev(r.Context())
	if err != nil {
		h.internal(w, r, "list stores", err)
		return
	}
	out := make([]storeListItem, 0, len(rows))
	for _, s := range rows {
		out = append(out, storeListItem{Slug: s.Slug, Name: s.Name, BusinessType: s.BusinessType})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"stores": out})
}

func (h *adminHandler) createStore(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name         string `json:"name"`
		BusinessType string `json:"businessType"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name, ok := cleanText(in.Name, maxStoreName)
	if !ok {
		invalid(w, "name", "Escribe el nombre del local (máximo 80 caracteres).")
		return
	}
	if _, ok := businessDefaults[in.BusinessType]; !ok {
		invalid(w, "businessType", "Elige un tipo de negocio de la lista.")
		return
	}
	created, err := CreateStore(r.Context(), h.pool, name, in.BusinessType)
	if err != nil {
		h.internal(w, r, "create store", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]string{"slug": created.Slug})
}

// CreatedStore es el resultado de CreateStore.
type CreatedStore struct {
	ID   uuid.UUID
	Slug string
}

// CreateStore crea un local con los valores iniciales de su tipo: cerrado,
// con el tema del preset y un punto QR "Local" (storefront, pickup). Todo en
// una transacción. El slug sale del nombre; si ya existe, lleva sufijo.
func CreateStore(ctx context.Context, pool db.Beginner, name, businessType string) (CreatedStore, error) {
	d, ok := businessDefaults[businessType]
	if !ok {
		return CreatedStore{}, fmt.Errorf("unknown business type %q", businessType)
	}
	themeJSON, err := json.Marshal(map[string]string{"preset": d.Preset, "layout": d.Layout})
	if err != nil {
		return CreatedStore{}, err
	}
	base := Slugify(name)

	var out CreatedStore
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := tenantdb.New(tx)
		for i := 1; ; i++ {
			slug := slugCandidate(base, i)
			id, err := q.InsertStoreIfSlugFree(ctx, tenantdb.InsertStoreIfSlugFreeParams{
				Slug: slug, Name: name, BusinessType: businessType,
				DefaultTaxBps: d.DefaultTaxBps, HasPreparation: d.HasPreparation,
				AcceptsTips: d.AcceptsTips, Theme: themeJSON,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				continue // slug ocupado: probar el siguiente sufijo
			}
			if err != nil {
				return fmt.Errorf("insert store: %w", err)
			}
			out = CreatedStore{ID: id, Slug: slug}
			break
		}
		// stores no tiene RLS; el punto sí: se fija el local en esta transacción.
		if err := db.SetTenant(ctx, tx, out.ID); err != nil {
			return err
		}
		_, err := q.AdminCreateServicePoint(ctx, tenantdb.AdminCreateServicePointParams{
			Label: "Local", Kind: tenantdb.PointKindStorefront,
			Fulfillment: tenantdb.FulfillmentPickup, QrToken: NewToken(),
		})
		if err != nil {
			return fmt.Errorf("create storefront point: %w", err)
		}
		return nil
	})
	if err != nil {
		return CreatedStore{}, err
	}
	return out, nil
}

// slugCandidate devuelve base, base-2, base-3… y, tras muchos intentos, un
// sufijo aleatorio para no recorrer la tabla.
func slugCandidate(base string, attempt int) string {
	switch {
	case attempt == 1:
		return base
	case attempt <= 20:
		return base + "-" + strconv.Itoa(attempt)
	default:
		return base + "-" + strings.ToLower(NewToken()[:6])
	}
}

var accentFold = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "å", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n", "ç", "c", "&", " y ",
)

// Slugify convierte un nombre en slug: minúsculas, sin tildes, solo a-z, 0-9
// y guiones. Si no queda nada, devuelve "local".
func Slugify(name string) string {
	s := accentFold.Replace(strings.ToLower(name))
	var b strings.Builder
	dash := false
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteRune(c)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > maxSlugBase {
		out = strings.Trim(out[:maxSlugBase], "-")
	}
	if out == "" {
		return "local"
	}
	return out
}

// ---------- Ver y editar el local ----------

func (h *adminHandler) getStore(w http.ResponseWriter, r *http.Request) {
	id, ok := storeID(w, r)
	if !ok {
		return
	}
	row, err := tenantdb.New(h.pool).GetPanelStore(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
		return
	}
	if err != nil {
		h.internal(w, r, "get store", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, PanelStore{
		Slug: row.Slug, Name: row.Name, BusinessType: row.BusinessType, IsOpen: row.IsOpen,
		AcceptsTips: row.AcceptsTips, HasPreparation: row.HasPreparation,
		AcceptsCounter: row.AcceptsCounter, DefaultTaxBps: row.DefaultTaxBps,
		AcceptsTransfer: row.AcceptsTransfer, PrepareBeforePayment: row.PrepareBeforePayment,
	})
}

var (
	errNoPaymentMethods = errors.New("transfer without active payment methods")
	errStoreNotFound    = errors.New("store not found")
)

func (h *adminHandler) patchStore(w http.ResponseWriter, r *http.Request) {
	id, ok := storeID(w, r)
	if !ok {
		return
	}
	// slug y businessType no se editan: si llegan, se ignoran.
	var in struct {
		Name                 *string `json:"name"`
		IsOpen               *bool   `json:"isOpen"`
		AcceptsTips          *bool   `json:"acceptsTips"`
		HasPreparation       *bool   `json:"hasPreparation"`
		AcceptsCounter       *bool   `json:"acceptsCounter"`
		DefaultTaxBps        *int32  `json:"defaultTaxBps"`
		AcceptsTransfer      *bool   `json:"acceptsTransfer"`
		PrepareBeforePayment *bool   `json:"prepareBeforePayment"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Name != nil {
		name, ok := cleanText(*in.Name, maxStoreName)
		if !ok {
			invalid(w, "name", "Escribe el nombre del local (máximo 80 caracteres).")
			return
		}
		in.Name = &name
	}
	if in.DefaultTaxBps != nil && (*in.DefaultTaxBps < 0 || *in.DefaultTaxBps > 10000) {
		invalid(w, "defaultTaxBps", "La tarifa de impuesto debe estar entre 0 % y 100 %.")
		return
	}
	var row tenantdb.UpdatePanelStoreRow
	// En una transacción con la fila del local bloqueada: las opciones de
	// pago se validan contra los medios activos sin carreras con el PUT.
	err := db.WithTenant(r.Context(), h.pool, id, func(tx pgx.Tx) error {
		ctx := r.Context()
		q := tenantdb.New(tx)
		opts, err := q.LockStorePaymentOptions(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStoreNotFound
		}
		if err != nil {
			return fmt.Errorf("lock store: %w", err)
		}
		counter, transfer := opts.AcceptsCounter, opts.AcceptsTransfer
		if in.AcceptsCounter != nil {
			counter = *in.AcceptsCounter
		}
		if in.AcceptsTransfer != nil {
			transfer = *in.AcceptsTransfer
		}
		if transfer {
			active, err := q.CountActivePaymentMethods(ctx)
			if err != nil {
				return fmt.Errorf("count payment methods: %w", err)
			}
			if active == 0 {
				return errNoPaymentMethods
			}
		}
		if !counter && !transfer {
			return errNoPaymentOption
		}
		row, err = q.UpdatePanelStore(ctx, tenantdb.UpdatePanelStoreParams{
			ID: id, Name: in.Name, IsOpen: in.IsOpen, AcceptsTips: in.AcceptsTips,
			HasPreparation: in.HasPreparation, AcceptsCounter: in.AcceptsCounter,
			DefaultTaxBps: in.DefaultTaxBps, AcceptsTransfer: in.AcceptsTransfer,
			PrepareBeforePayment: in.PrepareBeforePayment,
		})
		return err
	})
	switch {
	case errors.Is(err, errStoreNotFound) || errors.Is(err, pgx.ErrNoRows):
		httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
		return
	case errors.Is(err, errNoPaymentMethods):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "NO_PAYMENT_METHODS",
			"Para recibir transferencias, primero agrega una cuenta activa en «Medios de pago».")
		return
	case errors.Is(err, errNoPaymentOption):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "NO_PAYMENT_OPTION",
			"Tu local necesita al menos una forma de cobrar: en caja o por transferencia.")
		return
	case err != nil:
		h.internal(w, r, "update store", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, PanelStore{
		Slug: row.Slug, Name: row.Name, BusinessType: row.BusinessType, IsOpen: row.IsOpen,
		AcceptsTips: row.AcceptsTips, HasPreparation: row.HasPreparation,
		AcceptsCounter: row.AcceptsCounter, DefaultTaxBps: row.DefaultTaxBps,
		AcceptsTransfer: row.AcceptsTransfer, PrepareBeforePayment: row.PrepareBeforePayment,
	})
}
