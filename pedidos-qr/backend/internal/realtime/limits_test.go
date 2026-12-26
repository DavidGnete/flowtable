package realtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/platform/db/dbtest"
)

// Pruebas del hallazgo M1 (docs/SEGURIDAD-HALLAZGOS.md).

func publicServer(t *testing.T, h *Hub) *httptest.Server {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/orders/{trackingToken}/stream", publicStream(h, dbtest.AppPool(t), quietLog(), time.Hour))
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

func statusOf(t *testing.T, url string) int {
	t.Helper()
	resp, err := get(url)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func (h *Hub) setCounts(fn func(h *Hub)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(h)
}

func TestPublicTotalDoesNotBlockPanel(t *testing.T) {
	h := NewHub("", quietLog())
	_, _, token := createOrder(t)
	srv := publicServer(t, h)

	h.setCounts(func(h *Hub) { h.publicTotal = maxPublicStreamsTotal })
	if c := statusOf(t, srv.URL+"/orders/"+token+"/stream"); c != http.StatusTooManyRequests {
		t.Fatalf("público con el cupo lleno: %d, want 429", c)
	}

	// La caja entra igual.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/orders/stream", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{StoreID: uuid.New(), Role: auth.RoleOwner}))
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		panelStream(h, quietLog(), time.Hour)(rec, req)
		close(done)
	}()
	waitFor(t, "caja suscrita", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.panelTotal == 1
	})
	cancel()
	<-done
	if rec.Code != http.StatusOK {
		t.Fatalf("caja: %d", rec.Code)
	}

	// Y el cupo del panel es propio.
	h.setCounts(func(h *Hub) { h.publicTotal, h.panelTotal = 0, maxPanelStreamsTotal })
	req = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/orders/stream", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{StoreID: uuid.New(), Role: auth.RoleOwner}))
	rec = httptest.NewRecorder()
	panelStream(h, quietLog(), time.Hour)(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("panel con su cupo lleno: %d, want 429", rec.Code)
	}
}

func TestPublicStreamLimitPerIP(t *testing.T) {
	h := NewHub("", quietLog())
	_, _, token := createOrder(t)
	srv := publicServer(t, h)

	h.setCounts(func(h *Hub) { h.publicByIP["127.0.0.1"] = maxPublicStreamsPerIP })
	if c := statusOf(t, srv.URL+"/orders/"+token+"/stream"); c != http.StatusTooManyRequests {
		t.Fatalf("IP en el tope: %d, want 429", c)
	}
	h.setCounts(func(h *Hub) { h.publicByIP["127.0.0.1"] = maxPublicStreamsPerIP - 1 })
	c := openStream(t, srv.URL+"/orders/"+token+"/stream", nil)
	if c.resp.StatusCode != http.StatusOK {
		t.Fatalf("IP bajo el tope: %d", c.resp.StatusCode)
	}
	waitFor(t, "cuenta por IP", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.publicByIP["127.0.0.1"] == maxPublicStreamsPerIP
	})
	c.cancel()
	waitFor(t, "IP liberada", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.publicByIP["127.0.0.1"] == maxPublicStreamsPerIP-1 && h.publicTotal == 0
	})
}

func TestPublicStreamRejectsFinishedOrOldOrders(t *testing.T) {
	admin := dbtest.AdminPool(t)
	h := NewHub("", quietLog())
	srv := publicServer(t, h)
	for name, sql := range map[string]string{
		"entregado y pagado": "UPDATE orders SET status = 'delivered', paid_at = now() WHERE id = $1",
		"cancelado":          "UPDATE orders SET status = 'cancelled' WHERE id = $1",
		"viejo":              "UPDATE orders SET created_at = now() - interval '8 days' WHERE id = $1",
		"vencido hace horas": "UPDATE orders SET status = 'expired', expires_at = now() - interval '3 hours' WHERE id = $1",
	} {
		t.Run(name, func(t *testing.T) {
			_, orderID, token := createOrder(t)
			if _, err := admin.Exec(t.Context(), sql, orderID); err != nil {
				t.Fatal(err)
			}
			if c := statusOf(t, srv.URL+"/orders/"+token+"/stream"); c != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", c)
			}
			if h.totalSubs() != 0 {
				t.Fatal("quedó una suscripción abierta")
			}
		})
	}
}

// Entregado sin pagar: aún falta cobrarlo, el cliente sigue viendo su pedido
// (contracts.md §6.2).
func TestPublicStreamAllowsDeliveredUnpaid(t *testing.T) {
	admin := dbtest.AdminPool(t)
	h := NewHub("", quietLog())
	srv := publicServer(t, h)
	_, orderID, token := createOrder(t)
	if _, err := admin.Exec(t.Context(), "UPDATE orders SET status = 'delivered' WHERE id = $1", orderID); err != nil {
		t.Fatal(err)
	}
	c := openStream(t, srv.URL+"/orders/"+token+"/stream", nil)
	if c.resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", c.resp.StatusCode)
	}
	c.cancel()
}

func TestPublicStreamClosesWhenOrderEnds(t *testing.T) {
	admin := dbtest.AdminPool(t)
	h := NewHub("", quietLog())
	storeID, orderID, token := createOrder(t)
	srv := publicServer(t, h)

	c := openStream(t, srv.URL+"/orders/"+token+"/stream", nil)
	if got := c.next(); got != resyncBlock {
		t.Fatalf("primer bloque = %q", got)
	}
	waitFor(t, "suscrito", func() bool { return h.totalSubs() == 1 })

	// Un cambio que no termina el pedido no cierra el stream.
	h.dispatch(orderPayload(storeID, orderID))
	if got := c.nextEvent(); got != orderBlock(orderID) {
		t.Fatalf("bloque = %q", got)
	}
	if _, err := admin.Exec(t.Context(), "UPDATE orders SET status = 'cancelled' WHERE id = $1", orderID); err != nil {
		t.Fatal(err)
	}
	h.dispatch(orderPayload(storeID, orderID))
	if got := c.nextEvent(); got != orderBlock(orderID) {
		t.Fatalf("el evento final debe llegar antes del cierre: %q", got)
	}
	select {
	case _, ok := <-c.blocks:
		if ok {
			t.Fatal("el stream siguió abierto")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("el stream no se cerró")
	}
	waitFor(t, "suscripción liberada", func() bool { return h.totalSubs() == 0 })
}

func TestStreamMaxLifetime(t *testing.T) {
	old := maxStreamLifetime
	maxStreamLifetime = 300 * time.Millisecond
	t.Cleanup(func() { maxStreamLifetime = old })

	h := NewHub("", quietLog())
	srv := panelServer(t, h, uuid.New(), time.Hour)
	c := openStream(t, srv.URL+"/orders/stream", nil)
	if got := c.next(); got != resyncBlock {
		t.Fatalf("primer bloque = %q", got)
	}
	select {
	case _, ok := <-c.blocks:
		if ok {
			t.Fatal("llegó algo inesperado")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("el stream no se cerró al cumplir su tiempo máximo")
	}
	waitFor(t, "suscripción liberada", func() bool { return h.totalSubs() == 0 })
}
