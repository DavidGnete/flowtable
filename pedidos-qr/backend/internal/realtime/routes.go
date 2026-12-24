package realtime

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// Límites de conexiones abiertas, para que nadie agote la memoria ni los
// descriptores de la API. No hay límite por IP: detrás del proxy de Next (y
// luego del balanceador) RemoteAddr es el proxy, y X-Forwarded-For se puede
// falsificar mientras no haya un proxy de confianza configurado.
const (
	maxPanelStreamsPerStore  = 20   // pantallas de caja de un local
	maxPublicStreamsPerOrder = 10   // pestañas siguiendo un mismo pedido
	maxPublicStreamsPerStore = 500  // clientes siguiendo pedidos de un local
	maxStreamsTotal          = 5000 // toda la instancia
)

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
		ch, cancel, ok := h.subscribe(id.StoreID, nil, func(store map[*subscriber]struct{}, total int) bool {
			return total < maxStreamsTotal && countSubs(store, nil) < maxPanelStreamsPerStore
		})
		if !ok {
			tooMany(w, "Hay demasiadas pantallas de caja abiertas para este local. Cierra alguna e intenta de nuevo.")
			return
		}
		defer cancel()
		serveSSE(w, r, ch, ping)
	}
}

func publicStream(h *Hub, pool tenantDB, log *slog.Logger, ping time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		target, err := tenant.ResolveTracking(r.Context(), pool, chi.URLParam(r, "trackingToken"))
		if errors.Is(err, tenant.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "No encontramos ese pedido.")
			return
		}
		if err != nil {
			log.ErrorContext(r.Context(), "realtime: resolver seguimiento", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
			return
		}
		orderID := target.OrderID
		ch, cancel, ok := h.subscribe(target.StoreID, &orderID, func(store map[*subscriber]struct{}, total int) bool {
			return total < maxStreamsTotal &&
				countPublic(store) < maxPublicStreamsPerStore &&
				countSubs(store, &orderID) < maxPublicStreamsPerOrder
		})
		if !ok {
			tooMany(w, "Tienes demasiadas pestañas abiertas siguiendo este pedido. Cierra alguna e intenta de nuevo.")
			return
		}
		defer cancel()
		serveSSE(w, r, ch, ping)
	}
}

// tenantDB es lo que necesita tenant.ResolveTracking (*pgxpool.Pool lo cumple).
type tenantDB = tenantdb.DBTX

func tooMany(w http.ResponseWriter, msg string) {
	w.Header().Set("Retry-After", "30")
	httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", msg)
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

// serveSSE escribe el stream hasta que el cliente se va o la API se apaga
// (r.Context() termina en ambos casos).
func serveSSE(w http.ResponseWriter, r *http.Request, ch <-chan Event, ping time.Duration) {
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
	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !write(": ping\n\n") {
				return
			}
		case ev := <-ch:
			if !write(format(ev)) {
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

// Asegura en compilación que el pool sirve para tenant.ResolveTracking.
var _ tenantDB = (*pgxpool.Pool)(nil)
