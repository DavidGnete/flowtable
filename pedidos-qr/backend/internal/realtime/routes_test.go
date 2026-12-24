package realtime

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/platform/db/dbtest"
	"pedidos-qr/backend/internal/tenant"
)

// sseClient lee un stream SSE bloque a bloque.
type sseClient struct {
	t      *testing.T
	resp   *http.Response
	blocks chan string
	cancel context.CancelFunc
}

func openStream(t *testing.T, url string, header http.Header) *sseClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := http.DefaultClient.Do(req) //nolint:bodyclose // se cierra en t.Cleanup
	if err != nil {
		cancel()
		t.Fatalf("GET stream: %v", err)
	}
	c := &sseClient{t: t, resp: resp, blocks: make(chan string, 64), cancel: cancel}
	go func() {
		defer close(c.blocks)
		sc := bufio.NewScanner(resp.Body)
		var b strings.Builder
		for sc.Scan() {
			line := sc.Text()
			if line == "" {
				c.blocks <- b.String()
				b.Reset()
				continue
			}
			b.WriteString(line + "\n")
		}
	}()
	t.Cleanup(func() {
		cancel()
		_ = resp.Body.Close()
	})
	return c
}

func (c *sseClient) next() string {
	c.t.Helper()
	select {
	case b, ok := <-c.blocks:
		if !ok {
			c.t.Fatal("el stream se cerró")
		}
		return b
	case <-time.After(5 * time.Second):
		c.t.Fatal("no llegó nada por el stream")
	}
	return ""
}

// nextEvent salta los ping.
func (c *sseClient) nextEvent() string {
	c.t.Helper()
	for {
		b := c.next()
		if b != ": ping\n" {
			return b
		}
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("no se cumplió: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (h *Hub) totalSubs() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.total
}

func orderPayload(storeID, orderID uuid.UUID) string {
	return fmt.Sprintf(`{"store_id":"%s","order_id":"%s"}`, storeID, orderID)
}

const resyncBlock = "event: resync\ndata: {}\n"

func orderBlock(id uuid.UUID) string {
	return fmt.Sprintf("event: order\ndata: {\"orderId\":\"%s\"}\n", id)
}

// panelServer monta el stream del panel como el router real, con la
// identidad que pondría auth.Panel, y con ReadTimeout corto para comprobar
// que no corta el stream.
func panelServer(t *testing.T, h *Hub, storeID uuid.UUID, ping time.Duration) *httptest.Server {
	t.Helper()
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := auth.WithIdentity(req.Context(), auth.Identity{StoreID: storeID, Role: auth.RoleOwner})
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})
	r.Get("/orders/stream", panelStream(h, quietLog(), ping))
	srv := httptest.NewUnstartedServer(r)
	srv.Config.ReadTimeout = 200 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func TestPanelStream(t *testing.T) {
	h := NewHub("", quietLog())
	storeID, otherStore := uuid.New(), uuid.New()
	srv := panelServer(t, h, storeID, 100*time.Millisecond)

	c := openStream(t, srv.URL+"/orders/stream", nil)
	if c.resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", c.resp.StatusCode)
	}
	for k, want := range map[string]string{
		"Content-Type":      "text/event-stream",
		"Cache-Control":     "no-cache, no-transform",
		"X-Accel-Buffering": "no",
	} {
		if got := c.resp.Header.Get(k); got != want {
			t.Errorf("%s = %q, quería %q", k, got, want)
		}
	}
	if got := c.next(); got != resyncBlock {
		t.Fatalf("primer bloque = %q, quería resync", got)
	}
	waitFor(t, "suscrito", func() bool { return h.totalSubs() == 1 })

	// Los eventos de otro local no llegan; los del suyo sí.
	h.dispatch(orderPayload(otherStore, uuid.New()))
	orderID := uuid.New()
	h.dispatch(orderPayload(storeID, orderID))
	if got := c.nextEvent(); got != orderBlock(orderID) {
		t.Fatalf("bloque = %q, quería %q", got, orderBlock(orderID))
	}
	// El JSON del evento es válido.
	var body struct{ OrderID string }
	data := strings.TrimSuffix(strings.SplitN(orderBlock(orderID), "data: ", 2)[1], "\n")
	if err := json.Unmarshal([]byte(data), &body); err != nil || body.OrderID != orderID.String() {
		t.Fatalf("data = %q", data)
	}

	h.broadcastResync()
	if got := c.nextEvent(); got != resyncBlock {
		t.Fatalf("bloque = %q, quería resync", got)
	}

	// Pasa el ReadTimeout del servidor (200 ms) y siguen llegando pings.
	time.Sleep(300 * time.Millisecond)
	if got := c.next(); got != ": ping\n" {
		t.Fatalf("bloque = %q, quería ping", got)
	}

	// Al cancelar el cliente, el handler termina y suelta la suscripción.
	c.cancel()
	waitFor(t, "suscripción liberada", func() bool { return h.totalSubs() == 0 })
}

func TestPanelStreamEndsWhenServerContextEnds(t *testing.T) {
	h := NewHub("", quietLog())
	storeID := uuid.New()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/orders/stream", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{StoreID: storeID, Role: auth.RoleOwner}))
	rec := httptest.NewRecorder()
	go func() {
		panelStream(h, quietLog(), time.Hour)(rec, req)
		close(done)
	}()
	waitFor(t, "suscrito", func() bool { return h.totalSubs() == 1 })
	cancel() // como BaseContext al apagar la API
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("el handler no terminó al cancelar el contexto")
	}
	if h.totalSubs() != 0 {
		t.Fatal("la suscripción quedó abierta")
	}
	if !strings.HasPrefix(rec.Body.String(), resyncBlock) {
		t.Fatalf("cuerpo = %q", rec.Body.String())
	}
}

func TestPanelStreamWithoutIdentity(t *testing.T) {
	h := NewHub("", quietLog())
	rec := httptest.NewRecorder()
	panelStream(h, quietLog(), time.Hour)(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/orders/stream", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestPanelStreamLimitPerStore(t *testing.T) {
	h := NewHub("", quietLog())
	storeID := uuid.New()
	for range maxPanelStreamsPerStore {
		_, cancel, ok := h.subscribe(storeID, nil, func(map[*subscriber]struct{}, int) bool { return true })
		if !ok {
			t.Fatal("subscribe")
		}
		defer cancel()
	}
	// Los del seguimiento no cuentan para el límite del panel.
	order := uuid.New()
	_, cancelPub := h.Subscribe(storeID, &order)
	defer cancelPub()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/orders/stream", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{StoreID: storeID, Role: auth.RoleOwner}))
	rec := httptest.NewRecorder()
	panelStream(h, quietLog(), time.Hour)(rec, req)
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "RATE_LIMITED") {
		t.Fatalf("status = %d, cuerpo = %s", rec.Code, rec.Body.String())
	}
}

// createOrder crea un local, un punto y un pedido con el rol migrator, y los
// borra al final.
func createOrder(t *testing.T) (storeID, orderID uuid.UUID, trackingToken string) {
	t.Helper()
	admin := dbtest.AdminPool(t)
	ctx := context.Background()
	trackingToken = tenant.NewToken()
	err := admin.QueryRow(ctx,
		`INSERT INTO stores (slug, name) VALUES ($1, 'Prueba realtime') RETURNING id`,
		"test-"+uuid.NewString()).Scan(&storeID)
	if err != nil {
		t.Fatalf("crear local: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, `DELETE FROM orders WHERE store_id = $1`, storeID)
		_, _ = admin.Exec(ctx, `DELETE FROM stores WHERE id = $1`, storeID)
	})
	var pointID uuid.UUID
	err = admin.QueryRow(ctx,
		`INSERT INTO service_points (store_id, label, qr_token) VALUES ($1, 'Mesa 1', $2) RETURNING id`,
		storeID, tenant.NewToken()).Scan(&pointID)
	if err != nil {
		t.Fatalf("crear punto: %v", err)
	}
	err = admin.QueryRow(ctx, `
		INSERT INTO orders (store_id, service_point_id, point_label, fulfillment, business_date,
		  number, tracking_token, idempotency_key, payment_method, subtotal_cents, tax_cents,
		  total_cents, expires_at)
		VALUES ($1, $2, 'Mesa 1', 'serve', current_date, 1, $3, $4, 'counter', 1000000, 0,
		  1000000, now() + interval '20 minutes')
		RETURNING id`, storeID, pointID, trackingToken, uuid.New()).Scan(&orderID)
	if err != nil {
		t.Fatalf("crear pedido: %v", err)
	}
	return storeID, orderID, trackingToken
}

func TestPublicStream(t *testing.T) {
	pool := dbtest.AppPool(t)
	storeID, orderID, token := createOrder(t)
	h := NewHub("", quietLog())

	r := chi.NewRouter()
	r.Get("/orders/{trackingToken}/stream", publicStream(h, pool, quietLog(), time.Hour))
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	t.Run("token inexistente", func(t *testing.T) {
		for _, bad := range []string{tenant.NewToken(), "corto"} {
			resp, err := get(srv.URL + "/orders/" + bad + "/stream")
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatalf("%q: status = %d", bad, resp.StatusCode)
			}
		}
	})

	t.Run("solo su pedido", func(t *testing.T) {
		c := openStream(t, srv.URL+"/orders/"+token+"/stream", nil)
		if c.resp.StatusCode != http.StatusOK || c.resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("status = %d, tipo = %q", c.resp.StatusCode, c.resp.Header.Get("Content-Type"))
		}
		if got := c.next(); got != resyncBlock {
			t.Fatalf("primer bloque = %q", got)
		}
		waitFor(t, "suscrito", func() bool { return h.totalSubs() == 1 })
		h.dispatch(orderPayload(storeID, uuid.New())) // otro pedido del mismo local
		h.dispatch(orderPayload(uuid.New(), orderID)) // mismo id en otro local (no pasa, pero igual se filtra)
		h.dispatch(orderPayload(storeID, orderID))
		if got := c.nextEvent(); got != orderBlock(orderID) {
			t.Fatalf("bloque = %q, quería %q", got, orderBlock(orderID))
		}
		c.cancel()
		waitFor(t, "suscripción liberada", func() bool { return h.totalSubs() == 0 })
	})

	t.Run("límite por pedido", func(t *testing.T) {
		for range maxPublicStreamsPerOrder {
			_, cancel := h.Subscribe(storeID, &orderID)
			defer cancel()
		}
		resp, err := get(srv.URL + "/orders/" + token + "/stream")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("status = %d", resp.StatusCode)
		}
	})
}

func get(url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req)
}
