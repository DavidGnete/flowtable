package realtime

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/platform/db/dbtest"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// newTestHub prepara un hub contra la base de pruebas (rol app_api, como la
// API), con un application_name propio para encontrar su conexión sin tocar
// la de otras pruebas. Suscríbete antes de runHub: el primer resync dice que
// el LISTEN ya está activo.
func newTestHub(t *testing.T) *Hub {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("falta TEST_DATABASE_URL: copia .env.example a .env y corre las pruebas con make test")
	}
	h := NewHub(url, quietLog())
	h.appName = "realtime-test-" + uuid.NewString()[:8]
	h.minBackoff = 50 * time.Millisecond
	h.maxBackoff = 200 * time.Millisecond
	return h
}

// runHub corre h.Run hasta el final de la prueba.
func runHub(t *testing.T, h *Hub) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		h.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("Run no terminó al cancelar el contexto")
		}
	})
}

func notify(t *testing.T, pool *pgxpool.Pool, storeID, orderID uuid.UUID) {
	t.Helper()
	payload := fmt.Sprintf(`{"store_id": "%s", "order_id": "%s"}`, storeID, orderID)
	if _, err := pool.Exec(context.Background(), "SELECT pg_notify('orders', $1)", payload); err != nil {
		t.Fatalf("pg_notify: %v", err)
	}
}

func expect(t *testing.T, ch <-chan Event, want Event) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("evento = %+v, quería %+v", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("no llegó el evento %+v", want)
	}
}

func expectNothing(t *testing.T, ch <-chan Event, wait time.Duration) {
	t.Helper()
	select {
	case got := <-ch:
		t.Fatalf("llegó un evento que no debía: %+v", got)
	case <-time.After(wait):
	}
}

var resync = Event{Kind: KindResync}

func TestHubFiltersByStoreAndOrder(t *testing.T) {
	h := newTestHub(t)
	pool := dbtest.AppPool(t)

	storeA, storeB := uuid.New(), uuid.New()
	order1, order2, order3 := uuid.New(), uuid.New(), uuid.New()

	panelA, cancelA := h.Subscribe(storeA, nil)
	defer cancelA()
	trackA1, cancelA1 := h.Subscribe(storeA, &order1)
	defer cancelA1()
	panelB, cancelB := h.Subscribe(storeB, nil)
	runHub(t, h)
	defer cancelB()
	// El resync del primer LISTEN dice que ya se está escuchando.
	expect(t, panelA, resync)
	expect(t, trackA1, resync)
	expect(t, panelB, resync)

	notify(t, pool, storeA, order1)
	notify(t, pool, storeA, order2)
	notify(t, pool, storeB, order3)

	expect(t, panelA, Event{Kind: KindOrder, OrderID: order1})
	expect(t, panelA, Event{Kind: KindOrder, OrderID: order2})
	expect(t, trackA1, Event{Kind: KindOrder, OrderID: order1})
	expect(t, panelB, Event{Kind: KindOrder, OrderID: order3})
	expectNothing(t, panelA, 200*time.Millisecond)
	expectNothing(t, trackA1, 0)
	expectNothing(t, panelB, 0)

	// Tras cancelar, ya no recibe nada.
	cancelA1()
	cancelA1() // dos veces no rompe nada
	notify(t, pool, storeA, order1)
	expect(t, panelA, Event{Kind: KindOrder, OrderID: order1})
	expectNothing(t, trackA1, 200*time.Millisecond)
}

func TestHubReconnectsAfterTerminate(t *testing.T) {
	h := newTestHub(t)
	// El hub entra como migrator: ese rol solo puede terminar sus propias
	// conexiones (no es superusuario ni tiene pg_signal_backend).
	h.databaseURL = os.Getenv("TEST_MIGRATIONS_DATABASE_URL")
	pool := dbtest.AppPool(t)
	admin := dbtest.AdminPool(t)
	storeID, orderID := uuid.New(), uuid.New()

	ch, cancel := h.Subscribe(storeID, nil)
	runHub(t, h)
	defer cancel()
	expect(t, ch, resync)
	notify(t, pool, storeID, orderID)
	expect(t, ch, Event{Kind: KindOrder, OrderID: orderID})

	var killed int
	err := admin.QueryRow(context.Background(),
		`SELECT count(*) FILTER (WHERE pg_terminate_backend(pid))
		   FROM pg_stat_activity WHERE application_name = $1`, h.appName).Scan(&killed)
	if err != nil {
		t.Fatalf("pg_terminate_backend: %v", err)
	}
	if killed != 1 {
		t.Fatalf("conexiones del hub terminadas = %d, quería 1", killed)
	}

	// Se reconecta y avisa resync a todos.
	expect(t, ch, resync)

	// Y sigue entregando.
	other := uuid.New()
	notify(t, pool, storeID, other)
	expect(t, ch, Event{Kind: KindOrder, OrderID: other})
}

func TestHubRetriesUntilDatabaseIsReachable(t *testing.T) {
	// Una URL inválida no tumba el hub: reintenta hasta que ctx termina.
	h := NewHub("postgres://nadie@127.0.0.1:1/nada?connect_timeout=1", quietLog())
	h.minBackoff = 10 * time.Millisecond
	h.maxBackoff = 20 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	ch, unsub := h.Subscribe(uuid.New(), nil)
	defer unsub()
	h.Run(ctx) // vuelve cuando ctx termina
	expectNothing(t, ch, 0)
}

func TestSlowSubscriberGetsResyncInsteadOfBlocking(t *testing.T) {
	h := NewHub("", quietLog())
	storeID := uuid.New()
	slow, cancelSlow := h.Subscribe(storeID, nil)
	defer cancelSlow()
	fast, cancelFast := h.Subscribe(storeID, nil)
	defer cancelFast()

	payload := fmt.Sprintf(`{"store_id":"%s","order_id":"%s"}`, storeID, uuid.New())
	for i := 0; i < subscriberBuffer+5; i++ {
		h.dispatch(payload) // nunca bloquea
		<-fast              // el rápido va al día
	}
	// El lento tiene el buffer lleno y lo último es un resync.
	if n := len(slow); n != subscriberBuffer {
		t.Fatalf("buffer del lento = %d, quería %d", n, subscriberBuffer)
	}
	var last Event
	for len(slow) > 0 {
		last = <-slow
	}
	if last != resync {
		t.Fatalf("último evento del lento = %+v, quería resync", last)
	}
}

func TestDispatchIgnoresBadPayload(t *testing.T) {
	h := NewHub("", quietLog())
	ch, cancel := h.Subscribe(uuid.New(), nil)
	defer cancel()
	h.dispatch("no es json")
	h.dispatch(`{"store_id":"00000000-0000-0000-0000-000000000000"}`)
	expectNothing(t, ch, 0)
}
