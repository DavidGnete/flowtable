package order

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/order/orderdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
)

// Límites del pedido (contracts.md).
const (
	MaxCustomerNameLen = 40
	MaxNotesLen        = 140
	MaxItems           = 50
	MaxQuantity        = 50
	maxBodyBytes       = 64 << 10
)

// IdempotencyKeyHeader es el encabezado obligatorio de POST /public/orders.
const IdempotencyKeyHeader = "Idempotency-Key"

// CreateRequest es el cuerpo de POST /public/orders.
type CreateRequest struct {
	QRToken       string        `json:"qrToken"`
	CustomerName  string        `json:"customerName"`
	PaymentMethod string        `json:"paymentMethod"`
	Tip           *TipRequest   `json:"tip"`
	Notes         string        `json:"notes"`
	Items         []ItemRequest `json:"items"`
}

// TipRequest es la propina pedida.
type TipRequest struct {
	Kind        string `json:"kind"`
	Percent     int64  `json:"percent"`
	AmountCents int64  `json:"amountCents"`
}

// ItemRequest es una línea pedida: solo IDs y cantidades (regla 2).
type ItemRequest struct {
	ProductID   uuid.UUID   `json:"productId"`
	ModifierIDs []uuid.UUID `json:"modifierIds"`
	Quantity    int64       `json:"quantity"`
	Notes       string      `json:"notes"`
}

// CreateResponse es la respuesta de POST /public/orders (201 o 200).
type CreateResponse struct {
	TrackingToken string `json:"trackingToken"`
	Number        int32  `json:"number"`
	Status        Status `json:"status"`
	TotalCents    int64  `json:"totalCents"`
}

// errDuplicateKey: otra petición con la misma llave ganó la carrera.
var errDuplicateKey = errors.New("order: duplicate idempotency key")

func (s *service) createOrder(w http.ResponseWriter, r *http.Request) {
	key, err := uuid.Parse(r.Header.Get(IdempotencyKeyHeader))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED",
			"Falta el encabezado Idempotency-Key con un UUID.")
		return
	}
	var req CreateRequest
	if err := decodeStrict(w, r, &req); err != nil {
		writeError(w, r, s.log, "create order", err)
		return
	}
	// El formato del token se valida antes del limitador (hallazgo M5): así
	// el mapa del limitador solo guarda llaves cortas y bien formadas.
	if !tenant.ValidToken(req.QRToken) {
		writeError(w, r, s.log, "create order", errQRNotFound())
		return
	}
	if !s.limiter.Allow("ip:"+clientIP(r), "qr:"+req.QRToken) {
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED",
			"Hiciste muchos pedidos seguidos. Espera un minuto e intenta de nuevo.")
		return
	}
	resp, created, err := s.create(r.Context(), key, req)
	if err != nil {
		writeError(w, r, s.log, "create order", err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, status, resp)
}

// decodeStrict lee un JSON sin campos desconocidos ni datos de más.
func decodeStrict(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	bad := newAPIError(http.StatusBadRequest, "INVALID_REQUEST", "La solicitud no tiene el formato esperado.")
	if err := dec.Decode(v); err != nil {
		return bad
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return bad
	}
	return nil
}

// validate revisa la forma del pedido sin tocar la base. Normaliza textos.
func validate(req *CreateRequest) error {
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.Notes = strings.TrimSpace(req.Notes)
	if n := utf8.RuneCountInString(req.CustomerName); n < 1 || n > MaxCustomerNameLen {
		return invalidRequest("customerName", "Escribe tu nombre (máximo 40 caracteres).")
	}
	if utf8.RuneCountInString(req.Notes) > MaxNotesLen {
		return invalidRequest("notes", "Las notas pueden tener máximo 140 caracteres.")
	}
	switch req.PaymentMethod {
	case "counter", "transfer", "online":
	default:
		return invalidRequest("paymentMethod", "Elige cómo vas a pagar.")
	}
	if req.Tip == nil {
		req.Tip = &TipRequest{Kind: string(TipNone)}
	}
	switch TipKind(req.Tip.Kind) {
	case TipNone:
	case TipPercent:
		if !validPercent(req.Tip.Percent) {
			return invalidRequest("tip", "La propina puede ser de 5 %, 10 % o 15 %.")
		}
	case TipAmount:
		if req.Tip.AmountCents < 0 || req.Tip.AmountCents%100 != 0 {
			return invalidRequest("tip", "La propina debe ser un valor en pesos, sin centavos.")
		}
	default:
		return invalidRequest("tip", "Elige una propina válida.")
	}
	if len(req.Items) < 1 || len(req.Items) > MaxItems {
		return invalidRequest("items", "El pedido debe tener entre 1 y 50 productos.")
	}
	for i := range req.Items {
		it := &req.Items[i]
		it.Notes = strings.TrimSpace(it.Notes)
		if it.Quantity < 1 || it.Quantity > MaxQuantity {
			return invalidRequest("items", "La cantidad de cada producto va de 1 a 50.")
		}
		if utf8.RuneCountInString(it.Notes) > MaxNotesLen {
			return invalidRequest("items", "Las notas de un producto pueden tener máximo 140 caracteres.")
		}
	}
	return nil
}

// create crea el pedido o, si la llave ya existe en el local, devuelve el
// existente (created = false).
func (s *service) create(ctx context.Context, key uuid.UUID, req CreateRequest) (CreateResponse, bool, error) {
	if err := validate(&req); err != nil {
		return CreateResponse{}, false, err
	}
	target, err := tenant.ResolveQR(ctx, s.pool, req.QRToken)
	if errors.Is(err, tenant.ErrNotFound) {
		return CreateResponse{}, false, errQRNotFound()
	}
	if err != nil {
		return CreateResponse{}, false, err
	}
	store, err := tenant.GetPublicStore(ctx, s.pool, target.StoreID)
	if errors.Is(err, tenant.ErrNotFound) {
		return CreateResponse{}, false, errQRNotFound()
	}
	if err != nil {
		return CreateResponse{}, false, err
	}

	var (
		resp    CreateResponse
		created bool
	)
	err = db.WithTenant(ctx, s.pool, target.StoreID, func(tx pgx.Tx) error {
		q := orderdb.New(tx)
		existing, err := q.GetOrderByIdempotencyKey(ctx, key)
		if err == nil {
			resp = CreateResponse{existing.TrackingToken, existing.Number, existing.Status, existing.TotalCents}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("find by key: %w", err)
		}

		switch {
		case !store.IsOpen:
			return newAPIError(http.StatusConflict, "STORE_CLOSED", "El local está cerrado. No recibe pedidos en este momento.")
		case req.PaymentMethod == "online":
			return newAPIError(http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE", "El pago en línea aún no está disponible. Paga en la caja.")
		case req.PaymentMethod == "counter" && !store.AcceptsCounter:
			return newAPIError(http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE", "Este local no recibe pagos en la caja.")
		case req.PaymentMethod == "transfer" && !store.AcceptsTransfer:
			return newAPIError(http.StatusUnprocessableEntity, "PAYMENT_METHOD_UNAVAILABLE", "Este local no recibe pagos por transferencia.")
		case TipKind(req.Tip.Kind) != TipNone && !store.AcceptsTips:
			return newAPIError(http.StatusUnprocessableEntity, "TIPS_DISABLED", "Este local no recibe propina.")
		}

		point, err := q.GetServicePointForOrder(ctx, target.ServicePointID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errQRNotFound()
		}
		if err != nil {
			return fmt.Errorf("get point: %w", err)
		}
		settings, err := q.GetOrderStoreSettings(ctx, target.StoreID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errQRNotFound()
		}
		if err != nil {
			return fmt.Errorf("store settings: %w", err)
		}

		lines, err := buildLines(ctx, q, req.Items, settings.DefaultTaxBps)
		if err != nil {
			return err
		}
		priceLines := make([]PriceLine, len(lines))
		for i, l := range lines {
			priceLines[i] = l.price
		}
		totals, err := Compute(priceLines, Tip{
			Kind: TipKind(req.Tip.Kind), Percent: req.Tip.Percent, AmountCents: req.Tip.AmountCents,
		})
		switch {
		case errors.Is(err, ErrInvalidTip):
			return invalidRequest("tip", "La propina no puede ser mayor que el valor del pedido.")
		case errors.Is(err, ErrAmountTooLarge):
			return newAPIError(http.StatusUnprocessableEntity, "INVALID_ITEMS", "El valor del pedido es demasiado alto.").
				with("productIds", []string{})
		case err != nil:
			return err
		}

		number, err := q.NextOrderNumber(ctx, settings.BusinessDate)
		if err != nil {
			return fmt.Errorf("next number: %w", err)
		}
		// Tope de pendientes (M4). Va después de NextOrderNumber, que bloquea
		// el contador del local hasta el final de la transacción: las
		// creaciones del mismo local cuentan una tras otra.
		pending, err := q.CountPendingOrders(ctx, point.ID)
		if err != nil {
			return fmt.Errorf("count pending: %w", err)
		}
		if pending.AtPoint >= s.maxPendingPerPoint || pending.InStore >= s.maxPendingPerStore {
			return errTooManyPending()
		}
		row, err := q.InsertOrder(ctx, orderdb.InsertOrderParams{
			ServicePointID: point.ID,
			PointLabel:     point.Label,
			Fulfillment:    point.Fulfillment,
			BusinessDate:   settings.BusinessDate,
			Number:         number,
			TrackingToken:  tenant.NewToken(),
			IdempotencyKey: key,
			CustomerName:   req.CustomerName,
			Notes:          req.Notes,
			PaymentMethod:  orderdb.PaymentMethod(req.PaymentMethod), // counter o transfer: validado arriba
			SubtotalCents:  totals.SubtotalCents,
			TaxCents:       totals.TaxCents,
			TipCents:       totals.TipCents,
			TotalCents:     totals.TotalCents,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errDuplicateKey // se revierte: el número no se gasta
		}
		if err != nil {
			return fmt.Errorf("insert order: %w", err)
		}

		for i, l := range lines {
			id, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("item id: %w", err)
			}
			if err := q.InsertOrderItem(ctx, orderdb.InsertOrderItemParams{
				ID:              id,
				OrderID:         row.ID,
				ProductID:       l.productID,
				ProductName:     l.name,
				UnitPriceCents:  totals.Lines[i].UnitPriceCents,
				TaxRateBps:      int32(l.price.TaxRateBps), //nolint:gosec // 0..10000 por el CHECK de la base
				Quantity:        int32(l.price.Quantity),   //nolint:gosec // 1..50, validado
				Modifiers:       l.modifiers,
				Notes:           l.notes,
				IsAgeRestricted: l.ageRestricted,
			}); err != nil {
				return fmt.Errorf("insert item: %w", err)
			}
		}
		if err := recordEvent(ctx, q, row.ID, nil, row.Status, nil, ""); err != nil {
			return err
		}
		resp = CreateResponse{row.TrackingToken, row.Number, row.Status, row.TotalCents}
		created = true
		return nil
	})
	if errors.Is(err, errDuplicateKey) {
		err = db.WithTenant(ctx, s.pool, target.StoreID, func(tx pgx.Tx) error {
			existing, err := orderdb.New(tx).GetOrderByIdempotencyKey(ctx, key)
			if err != nil {
				return fmt.Errorf("find by key after conflict: %w", err)
			}
			resp = CreateResponse{existing.TrackingToken, existing.Number, existing.Status, existing.TotalCents}
			return nil
		})
		created = false
	}
	if err != nil {
		return CreateResponse{}, false, err
	}
	return resp, created, nil
}

// line es una línea ya validada, con la copia que se guarda en order_items.
type line struct {
	productID     uuid.UUID
	name          string
	notes         string
	ageRestricted bool
	modifiers     []byte // [{name, price_cents}]
	price         PriceLine
}

type modifierSnapshot struct {
	Name       string `json:"name"`
	PriceCents int64  `json:"price_cents"`
}

// buildLines lee los productos y opciones del local y valida el pedido:
// productos vendibles (PRODUCT_UNAVAILABLE) y opciones válidas (INVALID_ITEMS).
func buildLines(ctx context.Context, q *orderdb.Queries, items []ItemRequest, storeTaxBps int32) ([]line, error) {
	ids := make([]uuid.UUID, 0, len(items))
	seen := map[uuid.UUID]bool{}
	for _, it := range items {
		if !seen[it.ProductID] {
			seen[it.ProductID] = true
			ids = append(ids, it.ProductID)
		}
	}

	prods, err := q.ListProductsForOrder(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	byID := make(map[uuid.UUID]orderdb.ListProductsForOrderRow, len(prods))
	for _, p := range prods {
		byID[p.ID] = p
	}
	var unavailable []string
	for _, id := range ids {
		if p, ok := byID[id]; !ok || !p.Sellable {
			unavailable = append(unavailable, id.String())
		}
	}
	if len(unavailable) > 0 {
		return nil, newAPIError(http.StatusConflict, "PRODUCT_UNAVAILABLE",
			"Algunos productos ya no están disponibles. Quítalos de tu pedido.").with("productIds", unavailable)
	}

	groups, err := q.ListModifierGroupsForProducts(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	mods, err := q.ListModifiersForProducts(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list modifiers: %w", err)
	}
	groupByID := make(map[uuid.UUID]orderdb.ListModifierGroupsForProductsRow, len(groups))
	groupsByProduct := map[uuid.UUID][]orderdb.ListModifierGroupsForProductsRow{}
	for _, g := range groups {
		groupByID[g.ID] = g
		groupsByProduct[g.ProductID] = append(groupsByProduct[g.ProductID], g)
	}
	modByID := make(map[uuid.UUID]orderdb.ListModifiersForProductsRow, len(mods))
	for _, m := range mods {
		modByID[m.ID] = m
	}

	out := make([]line, 0, len(items))
	invalid := []string{}
	invalidSeen := map[uuid.UUID]bool{}
	markInvalid := func(id uuid.UUID) {
		if !invalidSeen[id] {
			invalidSeen[id] = true
			invalid = append(invalid, id.String())
		}
	}
	for _, it := range items {
		p := byID[it.ProductID]
		chosen := map[uuid.UUID]bool{}
		perGroup := map[uuid.UUID]int32{}
		ok := true
		for _, mid := range it.ModifierIDs {
			m, found := modByID[mid]
			if !found || chosen[mid] || !m.IsAvailable || groupByID[m.GroupID].ProductID != p.ID {
				ok = false
				break
			}
			chosen[mid] = true
			perGroup[m.GroupID]++
		}
		for _, g := range groupsByProduct[p.ID] {
			if n := perGroup[g.ID]; n < g.MinSelect || n > g.MaxSelect {
				ok = false
			}
		}
		if !ok {
			markInvalid(p.ID)
			continue
		}

		// Copia de las opciones en el orden del catálogo, no en el del cliente.
		snap := []modifierSnapshot{}
		prices := []int64{}
		for _, m := range mods {
			if chosen[m.ID] {
				snap = append(snap, modifierSnapshot{Name: m.Name, PriceCents: m.PriceCents})
				prices = append(prices, m.PriceCents)
			}
		}
		raw, err := json.Marshal(snap)
		if err != nil {
			return nil, fmt.Errorf("modifiers json: %w", err)
		}
		out = append(out, line{
			productID:     p.ID,
			name:          p.Name,
			notes:         it.Notes,
			ageRestricted: p.IsAgeRestricted,
			modifiers:     raw,
			price: PriceLine{
				BasePriceCents: p.PriceCents,
				ModifierCents:  prices,
				Quantity:       it.Quantity,
				TaxRateBps:     TaxRate(p.TaxRateBps, storeTaxBps),
			},
		})
	}
	if len(invalid) > 0 {
		return nil, newAPIError(http.StatusUnprocessableEntity, "INVALID_ITEMS",
			"Revisa las opciones de algunos productos.").with("productIds", invalid)
	}
	return out, nil
}
