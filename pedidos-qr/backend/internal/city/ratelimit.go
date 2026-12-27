package city

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"pedidos-qr/backend/internal/platform/httpx"
)

// Límite por IP de cada ruta pública de la plataforma (contracts.md N1.3).
const (
	publicRateLimit  = 120
	publicRateWindow = time.Minute
)

// maxLimiterKeys acota la memoria del limitador. Si el mapa se llena con
// llaves vigentes, las nuevas se rechazan hasta que venzan.
const maxLimiterKeys = 50_000

// rateLimiter es una ventana deslizante en memoria (por instancia de la API),
// igual a la de internal/order, que no la exporta.
type rateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	maxKeys   int
	hits      map[string][]time.Time
	now       func() time.Time
	lastSweep time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, maxKeys: maxLimiterKeys, hits: map[string][]time.Time{}, now: time.Now}
}

// allow registra un intento para key si no superó el límite.
func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cutoff := now.Add(-l.window)
	if now.Sub(l.lastSweep) > l.window {
		l.sweep(cutoff, now)
	}
	ts, ok := l.hits[key]
	if !ok && len(l.hits) >= l.maxKeys {
		l.sweep(cutoff, now)
		if len(l.hits) >= l.maxKeys {
			return false
		}
	}
	i := 0
	for i < len(ts) && !ts[i].After(cutoff) {
		i++
	}
	ts = ts[i:]
	if len(ts) >= l.limit {
		l.hits[key] = ts
		return false
	}
	l.hits[key] = append(ts, now)
	return true
}

// sweep borra las llaves sin intentos dentro de la ventana. Con l.mu tomado.
func (l *rateLimiter) sweep(cutoff, now time.Time) {
	for k, ts := range l.hits {
		if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
			delete(l.hits, k)
		}
	}
	l.lastSweep = now
}

// middleware limita cada ruta por IP. La llave es el patrón de la ruta y la
// IP de la conexión (r.RemoteAddr, que httpx.RealIP ya ajusta detrás de un
// proxy de confianza). Nunca se leen cabeceras aquí.
func (l *rateLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := chi.RouteContext(r.Context()).RoutePattern()
		if !l.allow(route + "|" + clientIP(r)) {
			w.Header().Set("Retry-After", "60")
			httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED",
				"Hiciste muchas consultas seguidas. Espera un minuto e intenta de nuevo.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
