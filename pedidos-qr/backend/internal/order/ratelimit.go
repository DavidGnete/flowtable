package order

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// maxLimiterKeys acota la memoria del limitador (hallazgo M5). Si el mapa se
// llena con llaves vigentes, las llaves nuevas se rechazan hasta que venzan:
// se prefiere negar el servicio a unos pocos que quedarse sin memoria.
const maxLimiterKeys = 50_000

// rateLimiter es una ventana deslizante en memoria (por instancia de la API).
// Basta para el MVP: con varias instancias el límite real se multiplica.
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

// sweep borra las llaves sin intentos dentro de la ventana. Con l.mu tomado.
func (l *rateLimiter) sweep(now time.Time) {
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
func (l *rateLimiter) Allow(keys ...string) bool {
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

// clientIP es la IP de la conexión (r.RemoteAddr, que el middleware
// httpx.RealIP ya ajusta cuando la petición viene de un proxy de confianza).
// Nunca se leen cabeceras aquí: las puede escribir cualquiera.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
