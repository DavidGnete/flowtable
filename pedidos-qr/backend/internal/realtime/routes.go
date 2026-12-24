package realtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/order"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// Límites de conexiones abiertas, para que nadie agote la memoria ni los
// descriptores de la API (hallazgo M1). El panel y los clientes tienen cupos
// separados: los streams públicos nunca impiden que entre una caja.
const (
	maxPanelStreamsPerStore  = 20   // pantallas de caja de un local
	maxPanelStreamsTotal     = 2000 // pantallas de caja de toda la instancia
	maxPublicStreamsPerOrder = 10   // pestañas siguiendo un mismo pedido
	maxPublicStreamsPerStore = 500  // clientes siguiendo pedidos de un local
	maxPublicStreamsTotal    = 5000 // clientes de toda la instancia
	// maxPublicStreamsPerIP: holgado porque los clientes de un local suelen
	// salir a Internet por la misma IP (el wifi del local).
	maxPublicStreamsPerIP = 50
)

// maxStreamLifetime corta cada conexión pasado este tiempo; el cliente
// reconecta solo (y la reconexión vuelve a revisar si el pedido se puede
// seguir). Variable para las pruebas.
var maxStreamLifetime = 2 * time.Hour

// pingInterval es la señal de vida del SSE (docs/ARQUITECTURA.md).
const pingInterval = 20 * time.Second

// PanelRoutes registra, dentro de /api/panel (ya pasan por auth.Panel):
//
//	GET /orders/stream
func PanelRoutes(r chi.Router, h *Hub, log *slog.Logger) {
	r.Get("/orders/stream", panelStream(h, log, pingInterval))
}

// PublicRoutes registra, dentro de /api/public (pool para tenant.ResolveTracking):
//
//	GET /orders/{trackingToken}/stream
func PublicRoutes(r chi.Router, h *Hub, pool *pgxpool.Pool, log *slog.Logger) {
	r.Get("/orders/{trackingToken}/stream", publicStream(h, pool, log, pingInterval))
}

func panelStream(h *Hub, log *slog.Logger, ping time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := auth.FromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
			return
		}
		ch, cancel, ok := h.subscribe(id.StoreID, nil, "", func(u usage) bool {
			return u.panelTotal < maxPanelStreamsTotal && countSubs(u.store, nil) < maxPanelStreamsPerStore
		})
		if !ok {
			tooMany(w, "Hay demasiadas pantallas de caja abiertas para este local. Cierra alguna e intenta de nuevo.")
			return
		}
		defer cancel()
		serveSSE(w, r, ch, ping, nil)
	}
}

func publicStream(h *Hub, pool publicDB, log *slog.Logger, ping time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		target, err := tenant.ResolveTracking(r.Context(), pool, chi.URLParam(r, "trackingToken"))
		if errors.Is(err, tenant.ErrNotFound) {
			orderNotFound(w)
			return
		}
		if err != nil {
			internal(w, r, log, "realtime: resolver seguimiento", err)
			return
		}
		orderID := target.OrderID
		ch, cancel, ok := h.subscribe(target.StoreID, &orderID, clientIP(r), func(u usage) bool {
			return u.publicTotal < maxPublicStreamsTotal &&
				u.ipCount < maxPublicStreamsPerIP &&
				countPublic(u.store) < maxPublicStreamsPerStore &&
				countSubs(u.store, &orderID) < maxPublicStreamsPerOrder
		})
		if !ok {
			tooMany(w, "Tienes demasiadas pestañas abiertas siguiendo pedidos. Cierra alguna e intenta de nuevo.")
			return
		}
		defer cancel()

		// Solo pedidos recientes y sin terminar (M1, B3). Se revisa después de
		// suscribirse: un cambio de estado entre la revisión y la suscripción
		// igual llega como evento y se vuelve a revisar.
		allowed := func(ctx context.Context) (bool, error) {
			return order.PublicStreamAllowed(ctx, pool, target.StoreID, orderID)
		}
		ok, err = allowed(r.Context())
		if err != nil {
			internal(w, r, log, "realtime: estado del pedido", err)
			return
		}
		if !ok {
			orderNotFound(w)
			return
		}
		serveSSE(w, r, ch, ping, func(ctx context.Context) bool {
			ok, err := allowed(ctx)
			if err != nil {
				// Un error pasajero no corta el stream; se revisa con el próximo evento.
				log.WarnContext(ctx, "realtime: estado del pedido", "error", err)
				return true
			}
			return ok
		})
	}
}

// publicDB es lo que necesitan tenant.ResolveTracking y
// order.PublicStreamAllowed (*pgxpool.Pool lo cumple).
type publicDB interface {
	tenantdb.DBTX
	db.Beginner
}

func orderNotFound(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "No encontramos ese pedido.")
}

func internal(w http.ResponseWriter, r *http.Request, log *slog.Logger, msg string, err error) {
	log.ErrorContext(r.Context(), msg, "error", err)
	httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
}

func tooMany(w http.ResponseWriter, msg string) {
	w.Header().Set("Retry-After", "30")
	httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", msg)
}

// clientIP es la IP de la conexión (r.RemoteAddr, ya ajustada por el
// middleware httpx.RealIP si viene de un proxy de confianza). Nunca se leen
// cabeceras aquí.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// countSubs cuenta suscriptores con ese filtro (nil = el panel, todo el local).
func countSubs(store map[*subscriber]struct{}, orderID *uuid.UUID) int {
	n := 0
	for s := range store {
		switch {
		case orderID == nil && s.orderID == nil:
			n++
		case orderID != nil && s.orderID != nil && *s.orderID == *orderID:
			n++
		}
	}
	return n
}

func countPublic(store map[*subscriber]struct{}) int {
	n := 0
	for s := range store {
		if s.orderID != nil {
			n++
		}
	}
	return n
}

// serveSSE escribe el stream hasta que el cliente se va, la API se apaga
// (r.Context() termina en ambos casos) o pasa maxStreamLifetime. Si
// stillAllowed no es nil, se llama después de cada evento de pedido: si
// devuelve false (el pedido terminó), el stream se cierra tras enviar el evento.
func serveSSE(w http.ResponseWriter, r *http.Request, ch <-chan Event, ping time.Duration, stillAllowed func(context.Context) bool) {
	rc := http.NewResponseController(w)
	// Quita los plazos de lectura y escritura del servidor para esta conexión:
	// un stream dura horas. Hoy main.go no pone WriteTimeout, pero si alguien
	// lo agrega, cortaría el SSE sin esto. (Con HTTP/1.1, ReadTimeout no lo
	// corta: lo comprueba TestPanelStream.)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	hdr := w.Header()
	hdr.Set("Content-Type", "text/event-stream")
	// no-transform: sin esto el proxy de Next (y otros) comprime con gzip y
	// retiene los eventos en su buffer; el navegador no recibe nada a tiempo.
	hdr.Set("Cache-Control", "no-cache, no-transform")
	hdr.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	write := func(s string) bool {
		if _, err := fmt.Fprint(w, s); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	if !write("event: resync\ndata: {}\n\n") {
		return
	}

	ticker := time.NewTicker(ping)
	defer ticker.Stop()
	lifetime := time.NewTimer(maxStreamLifetime)
	defer lifetime.Stop()
	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-lifetime.C:
			return
		case <-ticker.C:
			if !write(": ping\n\n") {
				return
			}
		case ev := <-ch:
			if !write(format(ev)) {
				return
			}
			if stillAllowed != nil && ev.Kind == KindOrder && !stillAllowed(ctx) {
				return
			}
		}
	}
}

func format(ev Event) string {
	if ev.Kind == KindOrder {
		return fmt.Sprintf("event: order\ndata: {\"orderId\":%q}\n\n", ev.OrderID.String())
	}
	return "event: resync\ndata: {}\n\n"
}

// Asegura en compilación que el pool sirve para publicStream.
var _ publicDB = (*pgxpool.Pool)(nil)
