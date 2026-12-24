package order

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"pedidos-qr/backend/internal/tenant"
)

// Pruebas de los hallazgos M4, M5 y B3 (docs/SEGURIDAD-HALLAZGOS.md).

func TestMalformedQRDoesNotTouchLimiter(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	for _, bad := range []string{"", "corto", strings.Repeat("x", 60_000), tenant.NewToken() + "x"} {
		body := f.basicOrder()
		body.QRToken = bad
		wantError(t, e.post(t, uuid.NewString(), body), http.StatusNotFound, "QR_NOT_FOUND")
	}
	e.svc.limiter.mu.Lock()
	n := len(e.svc.limiter.hits)
	e.svc.limiter.mu.Unlock()
	if n != 0 {
		t.Fatalf("el limitador guardó %d llaves con tokens mal formados", n)
	}
}

func TestRateLimiterKeyCap(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := newRateLimiter(10, time.Minute)
	l.now = func() time.Time { return now }
	l.maxKeys = 4
	if !l.Allow("a", "b") || !l.Allow("c", "d") {
		t.Fatal("con espacio debería admitir")
	}
	if l.Allow("e") {
		t.Fatal("con el mapa lleno no debe admitir llaves nuevas")
	}
	if !l.Allow("a", "b") {
		t.Fatal("las llaves existentes siguen funcionando")
	}
	if len(l.hits) != 4 {
		t.Fatalf("llaves = %d", len(l.hits))
	}
	// Pasada la ventana, la limpieza libera espacio.
	now = now.Add(2 * time.Minute)
	if !l.Allow("e") {
		t.Fatal("tras la ventana debería admitir")
	}
	if len(l.hits) != 1 {
		t.Fatalf("llaves tras limpiar = %d", len(l.hits))
	}
}

// secondPoint agrega otro punto QR al local de prueba.
func (e *env) secondPoint(t *testing.T, f fixture) string {
	t.Helper()
	token := tenant.NewToken()
	if _, err := e.admin.Exec(t.Context(),
		`INSERT INTO service_points (store_id, label, kind, fulfillment, qr_token) VALUES ($1, 'Barra', 'bar', 'pickup', $2)`,
		f.id, token); err != nil {
		t.Fatal(err)
	}
	return token
}

func TestPendingCaps(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	other := e.secondPoint(t, f)
	e.svc.maxPendingPerPoint, e.svc.maxPendingPerStore = 2, 3

	at := func(token string) CreateRequest {
		b := f.basicOrder()
		b.QRToken = token
		return b
	}
	_, first := e.create(t, at(f.qrToken))
	e.create(t, at(f.qrToken))

	// Tope por punto.
	key := uuid.NewString()
	rec := e.post(t, key, at(f.qrToken))
	wantError(t, rec, http.StatusTooManyRequests, "TOO_MANY_PENDING")
	if !strings.Contains(rec.Body.String(), "Pide ayuda en la caja") {
		t.Errorf("mensaje = %s", rec.Body.String())
	}

	// Otro punto entra hasta el tope del local (2 + 1 = 3).
	e.create(t, at(other))
	wantError(t, e.post(t, uuid.NewString(), at(other)), http.StatusTooManyRequests, "TOO_MANY_PENDING")
	if n := e.countOrders(t, f.id); n != 3 {
		t.Fatalf("pedidos = %d, want 3", n)
	}

	// Pagar uno libera cupo en su punto y en el local.
	if rec := e.confirm(t, f.id, first); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if rec := e.post(t, key, at(f.qrToken)); rec.Code != http.StatusCreated {
		t.Fatalf("tras pagar uno: %d %s", rec.Code, rec.Body.String())
	}
	// Repetir la misma llave devuelve el pedido existente aunque esté lleno.
	if rec := e.post(t, key, at(f.qrToken)); rec.Code != http.StatusOK {
		t.Fatalf("reintento idempotente: %d %s", rec.Code, rec.Body.String())
	}

	// Un pedido vencido (aunque la tarea no haya corrido) tampoco cuenta.
	if _, err := e.admin.Exec(t.Context(),
		"UPDATE orders SET expires_at = now() - interval '1 minute' WHERE store_id = $1 AND status = 'awaiting_payment'", f.id); err != nil {
		t.Fatal(err)
	}
	e.create(t, at(other))
}

func TestPendingCapUnderConcurrency(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	e.svc.maxPendingPerPoint = 3

	var wg sync.WaitGroup
	codes := make(chan int, 10)
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, _ := json.Marshal(f.basicOrder())
			codes <- e.postRaw(uuid.NewString(), raw).Code
		}()
	}
	wg.Wait()
	close(codes)
	created, limited := 0, 0
	for c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusTooManyRequests:
			limited++
		default:
			t.Errorf("status inesperado %d", c)
		}
	}
	if created != 3 || limited != 7 || e.countOrders(t, f.id) != 3 {
		t.Fatalf("creados = %d, limitados = %d, en la base = %d", created, limited, e.countOrders(t, f.id))
	}
}

func TestTrackingExpiresAfterMaxAge(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	resp, id := e.create(t, f.basicOrder())
	if ok, err := PublicStreamAllowed(t.Context(), e.app, f.id, id); err != nil || !ok {
		t.Fatalf("pedido nuevo: allowed = %v, err = %v", ok, err)
	}

	if _, err := e.admin.Exec(t.Context(),
		"UPDATE orders SET created_at = now() - interval '8 days' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/orders/"+resp.TrackingToken, nil)
	rec := httptest.NewRecorder()
	e.public.ServeHTTP(rec, req)
	wantError(t, rec, http.StatusNotFound, "ORDER_NOT_FOUND")
	if ok, err := PublicStreamAllowed(t.Context(), e.app, f.id, id); err != nil || ok {
		t.Fatalf("pedido viejo: allowed = %v, err = %v", ok, err)
	}
}

func TestPublicStreamAllowedByStatus(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	allowed := func(id uuid.UUID) bool {
		t.Helper()
		ok, err := PublicStreamAllowed(t.Context(), e.app, f.id, id)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if allowed(uuid.New()) {
		t.Error("un pedido inexistente no se sigue")
	}
	// De otro local: RLS no lo deja ver.
	g := e.newStore(t, defaultOpts)
	_, foreign := e.create(t, g.basicOrder())
	if allowed(foreign) {
		t.Error("un pedido de otro local no se sigue")
	}

	_, delivered := e.create(t, f.basicOrder())
	if rec := e.confirm(t, f.id, delivered); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if allowed(delivered) != true {
		t.Error("un pedido pagado se sigue")
	}
	for _, to := range []string{"preparing", "ready", "delivered"} {
		if rec := e.move(t, f.id, delivered, to, ""); rec.Code != http.StatusOK {
			t.Fatal(rec.Body.String())
		}
	}
	if allowed(delivered) {
		t.Error("un pedido entregado no se sigue")
	}

	_, cancelled := e.create(t, f.basicOrder())
	if rec := e.move(t, f.id, cancelled, "cancelled", "prueba"); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	if allowed(cancelled) {
		t.Error("un pedido cancelado no se sigue")
	}

	// Vencido hace poco: aún puede pagarse tarde. Vencido hace horas: no.
	_, expired := e.create(t, f.basicOrder())
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET expires_at = now() - interval '1 minute' WHERE id = $1", expired); err != nil {
		t.Fatal(err)
	}
	if _, err := ExpireDue(t.Context(), e.app, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	if !allowed(expired) {
		t.Error("un pedido recién vencido se sigue (pago tardío)")
	}
	if _, err := e.admin.Exec(t.Context(), "UPDATE orders SET expires_at = now() - interval '3 hours' WHERE id = $1", expired); err != nil {
		t.Fatal(err)
	}
	if allowed(expired) {
		t.Error("un pedido vencido hace horas no se sigue")
	}
}

func TestScrubCustomerNames(t *testing.T) {
	e := newEnv(t)
	f := e.newStore(t, defaultOpts)
	_, old := e.create(t, f.basicOrder())
	_, recent := e.create(t, f.basicOrder())
	if _, err := e.admin.Exec(t.Context(),
		"UPDATE orders SET created_at = now() - interval '91 days' WHERE id = $1", old); err != nil {
		t.Fatal(err)
	}
	if _, err := ScrubCustomerNames(t.Context(), e.app, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	name := func(id uuid.UUID) string {
		var s string
		if err := e.admin.QueryRow(t.Context(), "SELECT customer_name FROM orders WHERE id = $1", id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := name(old); got != "" {
		t.Errorf("nombre viejo = %q, want vacío", got)
	}
	if got := name(recent); got != "Ana" {
		t.Errorf("nombre reciente = %q, want Ana", got)
	}
}

// Asegura que el cuerpo grande se rechace antes de tocar la base (sin 500).
func TestHugeQRTokenIsNotFound(t *testing.T) {
	e := newEnv(t)
	raw, _ := json.Marshal(map[string]any{"qrToken": strings.Repeat("a", 50_000)})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/orders", bytes.NewReader(raw))
	req.Header.Set(IdempotencyKeyHeader, uuid.NewString())
	rec := httptest.NewRecorder()
	e.public.ServeHTTP(rec, req)
	wantError(t, rec, http.StatusNotFound, "QR_NOT_FOUND")
}
