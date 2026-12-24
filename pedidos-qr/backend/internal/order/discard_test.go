package order

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/tenant"
)

// addPoint crea otro punto QR en el local y devuelve su ID y su token.
func (e *env) addPoint(t *testing.T, storeID uuid.UUID, label string) (uuid.UUID, string) {
	t.Helper()
	token := tenant.NewToken()
	var id uuid.UUID
	err := db.WithTenant(t.Context(), e.app, storeID, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(),
			"INSERT INTO service_points (store_id, label, kind, fulfillment, qr_token) VALUES (current_setting('app.store_id')::uuid, $1, 'table', 'serve', $2) RETURNING id",
			label, token).Scan(&id)
	})
	if err != nil {
		t.Fatal(err)
	}
	return id, token
}

func (e *env) discard(t *testing.T, storeID, pointID uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return e.panelReq(t, storeID, http.MethodPost, "/orders/discard-pending", DiscardPendingRequest{ServicePointID: pointID})
}

func (e *env) orderStatus(t *testing.T, orderID uuid.UUID) (Status, string) {
	t.Helper()
	var st Status
	var reason string
	err := e.admin.QueryRow(t.Context(),
		`SELECT o.status, coalesce((SELECT e.reason FROM order_events e WHERE e.order_id = o.id ORDER BY e.created_at DESC, e.id DESC LIMIT 1), '')
		 FROM orders o WHERE o.id = $1`, orderID).Scan(&st, &reason)
	if err != nil {
		t.Fatal(err)
	}
	return st, reason
}

func TestDiscardPending(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	other := e.newStore(t, defaultOpts)

	// Mesa 7 (el punto del fixture): tres sin pagar y uno pagado.
	_, p1 := e.create(t, f.basicOrder())
	_, p2 := e.create(t, f.basicOrder())
	_, p3 := e.create(t, f.basicOrder())
	_, paid := e.create(t, f.basicOrder())
	if rec := e.confirm(t, f.id, paid); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	// Otro punto del mismo local: no se toca.
	pointB, tokenB := e.addPoint(t, f.id, "Mesa 8")
	reqB := f.basicOrder()
	reqB.QRToken = tokenB
	_, atB := e.create(t, reqB)
	// Otro local: no se toca.
	_, foreign := e.create(t, other.basicOrder())

	board := e.board(t, f.id)
	var pointA uuid.UUID
	for _, o := range board.Orders {
		if o.ID == p1 {
			pointA = o.ServicePointID
		}
		if o.ID == atB && o.ServicePointID != pointB {
			t.Errorf("servicePointId de Mesa 8 = %s, want %s", o.ServicePointID, pointB)
		}
	}
	if pointA == uuid.Nil {
		t.Fatal("el tablero no trae servicePointId")
	}

	rec := e.discard(t, f.id, pointA)
	if rec.Code != http.StatusOK {
		t.Fatalf("descartar: %d %s", rec.Code, rec.Body.String())
	}
	var resp DiscardPendingResponse
	decode(t, rec, &resp)
	if resp.Cancelled != 3 {
		t.Errorf("cancelled = %d, want 3", resp.Cancelled)
	}
	for _, id := range []uuid.UUID{p1, p2, p3} {
		if st, reason := e.orderStatus(t, id); st != StatusCancelled || reason != DiscardReason {
			t.Errorf("pedido %s: %s %q", id, st, reason)
		}
	}
	if st, _ := e.orderStatus(t, paid); st != StatusReceived {
		t.Errorf("el pagado quedó en %s", st)
	}
	if st, _ := e.orderStatus(t, atB); st != StatusAwaitingPayment {
		t.Errorf("el de otro punto quedó en %s", st)
	}
	if st, _ := e.orderStatus(t, foreign); st != StatusAwaitingPayment {
		t.Errorf("el de otro local quedó en %s", st)
	}

	// Repetir no cancela nada más.
	rec = e.discard(t, f.id, pointA)
	decode(t, rec, &resp)
	if rec.Code != http.StatusOK || resp.Cancelled != 0 {
		t.Errorf("repetir: %d %+v", rec.Code, resp)
	}
}

func TestDiscardPendingIsolationAndErrors(t *testing.T) {
	e := newEnv(t)
	a := e.newStore(t, defaultOpts)
	b := e.newStore(t, defaultOpts)
	_, idB := e.create(t, b.basicOrder())
	pointB := e.board(t, b.id).Orders[0].ServicePointID

	// A no ve el punto de B.
	wantError(t, e.discard(t, a.id, pointB), http.StatusNotFound, "POINT_NOT_FOUND")
	if st, _ := e.orderStatus(t, idB); st != StatusAwaitingPayment {
		t.Errorf("A cambió el pedido de B: %s", st)
	}
	wantError(t, e.discard(t, a.id, uuid.New()), http.StatusNotFound, "POINT_NOT_FOUND")
	wantError(t, e.discard(t, a.id, uuid.Nil), http.StatusBadRequest, "INVALID_REQUEST")
	wantError(t, e.panelReq(t, a.id, http.MethodPost, "/orders/discard-pending", map[string]any{"servicePointId": "x"}),
		http.StatusBadRequest, "INVALID_REQUEST")
	wantError(t, e.panelReq(t, a.id, http.MethodPost, "/orders/discard-pending", map[string]any{"storeId": a.id}),
		http.StatusBadRequest, "INVALID_REQUEST")
}
