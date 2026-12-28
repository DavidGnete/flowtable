package httpx

import (
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

// DefaultMaxLimiterKeys acota la memoria de un limitador (hallazgo M5). Si el
// mapa se llena con llaves vigentes, las llaves nuevas se rechazan hasta que
// venzan: se prefiere negar el servicio a unos pocos que quedarse sin memoria.
const DefaultMaxLimiterKeys = 50_000

// RateLimiter es una ventana deslizante en memoria (por instancia de la API).
// Basta para el MVP: con varias instancias el límite real se multiplica
// (docs/SEGURIDAD-HALLAZGOS.md, P11). Es el único limitador de la API: cada
// módulo crea los suyos con NewRateLimiter.
type RateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	maxKeys   int
	hits      map[string][]time.Time
	now       func() time.Time
	lastSweep time.Time
}

// NewRateLimiter admite limit intentos por llave dentro de window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit: limit, window: window, maxKeys: DefaultMaxLimiterKeys,
		hits: map[string][]time.Time{}, now: time.Now,
	}
}

// SetClock cambia el reloj (pruebas).
func (l *RateLimiter) SetClock(now func() time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.now = now
}

// SetMaxKeys cambia el tope de llaves en memoria (pruebas).
func (l *RateLimiter) SetMaxKeys(n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.maxKeys = n
}

// Len es la cantidad de llaves guardadas (pruebas).
func (l *RateLimiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.hits)
}

// Keys son las llaves guardadas, ordenadas (pruebas).
func (l *RateLimiter) Keys() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	keys := make([]string, 0, len(l.hits))
	for k := range l.hits {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// sweep borra las llaves sin intentos dentro de la ventana. Con l.mu tomado.
func (l *RateLimiter) sweep(now time.Time) {
	cutoff := now.Add(-l.window)
	for k, ts := range l.hits {
		if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
			delete(l.hits, k)
		}
	}
	l.lastSweep = now
}

// Allow registra un intento para todas las llaves si ninguna superó el
// límite. Si alguna lo superó, o no hay espacio para una llave nueva, no
// registra nada y devuelve false.
func (l *RateLimiter) Allow(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cutoff := now.Add(-l.window)
	if now.Sub(l.lastSweep) > l.window {
		l.sweep(now)
	}
	newKeys := 0
	for _, k := range keys {
		ts, ok := l.hits[k]
		if !ok {
			newKeys++
			continue
		}
		i := 0
		for i < len(ts) && !ts[i].After(cutoff) {
			i++
		}
		ts = ts[i:]
		l.hits[k] = ts
		if len(ts) >= l.limit {
			return false
		}
	}
	if newKeys > 0 && len(l.hits)+newKeys > l.maxKeys {
		l.sweep(now)
		if len(l.hits)+newKeys > l.maxKeys {
			return false
		}
	}
	for _, k := range keys {
		l.hits[k] = append(l.hits[k], now)
	}
	return true
}

// PerRouteAndIP limita cada ruta por IP: la llave es el patrón de la ruta de
// chi y la IP de la conexión. Al pasarse responde 429 RATE_LIMITED con
// message.
func (l *RateLimiter) PerRouteAndIP(message string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route := ""
			if rc := chi.RouteContext(r.Context()); rc != nil {
				route = rc.RoutePattern()
			}
			if !l.Allow(route + "|" + ConnIP(r)) {
				w.Header().Set("Retry-After", "60")
				WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", message)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ConnIP es la IP de la conexión (r.RemoteAddr, que el middleware RealIP ya
// ajusta cuando la petición viene de un proxy de confianza). Nunca se leen
// cabeceras aquí: las puede escribir cualquiera.
func ConnIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
