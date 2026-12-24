package order

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/order/orderdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
	"pedidos-qr/backend/internal/tenant/theme"
)

// Item es una línea del pedido tal como se guardó (copia, regla 7).
type Item struct {
	Name           string   `json:"name"`
	Quantity       int32    `json:"quantity"`
	UnitPriceCents int64    `json:"unitPriceCents"`
	TotalCents     int64    `json:"totalCents"`
	Modifiers      []string `json:"modifiers"`
	Notes          string   `json:"notes"`
}

// TrackingStore son los datos del local en el seguimiento.
type TrackingStore struct {
	Name           string `json:"name"`
	HasPreparation bool   `json:"hasPreparation"`
}

// Tracking es la respuesta de GET /public/orders/{trackingToken}.
type Tracking struct {
	Store         TrackingStore `json:"store"`
	Theme         theme.Theme   `json:"theme"`
	QRToken       *string       `json:"qrToken"`
	Number        int32         `json:"number"`
	Status        Status        `json:"status"`
	PaymentMethod string        `json:"paymentMethod"`
	LatePayment   bool          `json:"latePayment"`
	Point         tenant.Point  `json:"point"`
	CustomerName  string        `json:"customerName"`
	Items         []Item        `json:"items"`
	SubtotalCents int64         `json:"subtotalCents"`
	TaxCents      int64         `json:"taxCents"`
	TipCents      int64         `json:"tipCents"`
	TotalCents    int64         `json:"totalCents"`
	CreatedAt     time.Time     `json:"createdAt"`
	ExpiresAt     time.Time     `json:"expiresAt"`
}

// BoardOrder es un pedido en el tablero de caja.
type BoardOrder struct {
	ID             uuid.UUID `json:"id"`
	Number         int32     `json:"number"`
	Status         Status    `json:"status"`
	ServicePointID uuid.UUID `json:"servicePointId"`
	PointLabel     string    `json:"pointLabel"`
	PointKind      string    `json:"pointKind"`
	Fulfillment    string    `json:"fulfillment"`
	CustomerName   string    `json:"customerName"`
	PaymentMethod  string    `json:"paymentMethod"`
	Paid           bool      `json:"paid"`
	LatePayment    bool      `json:"latePayment"`
	VerifyAge      bool      `json:"verifyAge"`
	Items          []Item    `json:"items"`
	Notes          string    `json:"notes"`
	TotalCents     int64     `json:"totalCents"`
	CreatedAt      time.Time `json:"createdAt"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

// Board es la respuesta de GET /panel/orders.
type Board struct {
	Orders         []BoardOrder `json:"orders"`
	HasPreparation bool         `json:"hasPreparation"`
	ServerTime     time.Time    `json:"serverTime"`
}

func (s *service) tracking(w http.ResponseWriter, r *http.Request) {
	t, err := GetTracking(r.Context(), s.pool, chi.URLParam(r, "trackingToken"))
	if err != nil {
		writeError(w, r, s.log, "order tracking", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, t)
}

// GetTracking lee el seguimiento de un pedido por su token.
func GetTracking(ctx context.Context, pool *pgxpool.Pool, token string) (Tracking, error) {
	target, err := tenant.ResolveTracking(ctx, pool, token)
	if errors.Is(err, tenant.ErrNotFound) {
		return Tracking{}, errOrderNotFound()
	}
	if err != nil {
		return Tracking{}, err
	}
	store, err := tenant.GetPublicStore(ctx, pool, target.StoreID)
	if errors.Is(err, tenant.ErrNotFound) {
		return Tracking{}, errOrderNotFound()
	}
	if err != nil {
		return Tracking{}, err
	}

	out := Tracking{
		Store: TrackingStore{Name: store.Name, HasPreparation: store.HasPreparation},
		Theme: store.Theme,
	}
	err = db.WithTenant(ctx, pool, target.StoreID, func(tx pgx.Tx) error {
		q := orderdb.New(tx)
		o, err := q.GetTrackingOrder(ctx, orderdb.GetTrackingOrderParams{ID: target.OrderID, MaxAgeDays: TrackingMaxAgeDays})
		if errors.Is(err, pgx.ErrNoRows) {
			return errOrderNotFound()
		}
		if err != nil {
			return fmt.Errorf("get order: %w", err)
		}
		items, err := loadItems(ctx, q, []uuid.UUID{target.OrderID})
		if err != nil {
			return err
		}
		if o.PointActive {
			token := o.QrToken
			out.QRToken = &token
		}
		out.Number, out.Status = o.Number, o.Status
		out.PaymentMethod, out.LatePayment = string(o.PaymentMethod), o.LatePayment
		out.Point = tenant.Point{
			Label: o.PointLabel, Kind: string(o.PointKind), Fulfillment: string(o.Fulfillment),
			ShowLabel: o.PointKind != orderdb.PointKindStorefront,
		}
		out.CustomerName = o.CustomerName
		out.Items = nonNil(items[target.OrderID])
		out.SubtotalCents, out.TaxCents, out.TipCents, out.TotalCents = o.SubtotalCents, o.TaxCents, o.TipCents, o.TotalCents
		out.CreatedAt, out.ExpiresAt = o.CreatedAt, o.ExpiresAt
		return nil
	})
	if err != nil {
		return Tracking{}, err
	}
	return out, nil
}

// loadItems lee los ítems de varios pedidos, agrupados por pedido.
func loadItems(ctx context.Context, q *orderdb.Queries, orderIDs []uuid.UUID) (map[uuid.UUID][]Item, error) {
	rows, err := q.ListOrderItems(ctx, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	out := make(map[uuid.UUID][]Item, len(orderIDs))
	for _, it := range rows {
		var snap []modifierSnapshot
		if err := json.Unmarshal(it.Modifiers, &snap); err != nil {
			return nil, fmt.Errorf("item modifiers: %w", err)
		}
		names := make([]string, 0, len(snap))
		for _, m := range snap {
			names = append(names, m.Name)
		}
		out[it.OrderID] = append(out[it.OrderID], Item{
			Name:           it.ProductName,
			Quantity:       it.Quantity,
			UnitPriceCents: it.UnitPriceCents,
			TotalCents:     it.UnitPriceCents * int64(it.Quantity),
			Modifiers:      names,
			Notes:          it.Notes,
		})
	}
	return out, nil
}

// LoadBoard lee el tablero de caja de un local.
func LoadBoard(ctx context.Context, tx pgx.Tx, storeID uuid.UUID) (Board, error) {
	q := orderdb.New(tx)
	settings, err := q.GetOrderStoreSettings(ctx, storeID)
	if err != nil {
		return Board{}, fmt.Errorf("store settings: %w", err)
	}
	rows, err := q.ListBoardOrders(ctx)
	if err != nil {
		return Board{}, fmt.Errorf("list board: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, o := range rows {
		ids[i] = o.ID
	}
	items, err := loadItems(ctx, q, ids)
	if err != nil {
		return Board{}, err
	}
	out := Board{Orders: make([]BoardOrder, 0, len(rows)), HasPreparation: settings.HasPreparation, ServerTime: time.Now().UTC()}
	for _, o := range rows {
		out.Orders = append(out.Orders, toBoardOrder(o, items[o.ID]))
	}
	return out, nil
}

// loadBoardOrder lee un pedido con la forma del tablero (cualquier estado).
func loadBoardOrder(ctx context.Context, q *orderdb.Queries, id uuid.UUID) (BoardOrder, error) {
	o, err := q.GetBoardOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return BoardOrder{}, errOrderNotFound()
	}
	if err != nil {
		return BoardOrder{}, fmt.Errorf("get board order: %w", err)
	}
	items, err := loadItems(ctx, q, []uuid.UUID{id})
	if err != nil {
		return BoardOrder{}, err
	}
	return toBoardOrder(orderdb.ListBoardOrdersRow(o), items[id]), nil
}

func toBoardOrder(o orderdb.ListBoardOrdersRow, items []Item) BoardOrder {
	return BoardOrder{
		ID: o.ID, Number: o.Number, Status: o.Status, ServicePointID: o.ServicePointID,
		PointLabel: o.PointLabel, PointKind: string(o.PointKind), Fulfillment: string(o.Fulfillment),
		CustomerName: o.CustomerName, PaymentMethod: string(o.PaymentMethod),
		Paid: o.Paid, LatePayment: o.LatePayment, VerifyAge: o.VerifyAge,
		Items: nonNil(items), Notes: o.Notes, TotalCents: o.TotalCents,
		CreatedAt: o.CreatedAt, ExpiresAt: o.ExpiresAt,
	}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
