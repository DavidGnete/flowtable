package order

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// rateLimiter es una ventana deslizante en memoria (por instancia de la API).
// Basta para el MVP: con varias instancias el límite real se multiplica.
type rateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	hits      map[string][]time.Time
	now       func() time.Time
	lastSweep time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, hits: map[string][]time.Time{}, now: time.Now}
}

// Allow registra un intento para todas las llaves si ninguna superó el
// límite. Si alguna lo superó, no registra nada y devuelve false.
func (l *rateLimiter) Allow(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cutoff := now.Add(-l.window)
	if now.Sub(l.lastSweep) > l.window {
		for k, ts := range l.hits {
			if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
				delete(l.hits, k)
			}
		}
		l.lastSweep = now
	}
	for _, k := range keys {
		ts := l.hits[k]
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
	for _, k := range keys {
		l.hits[k] = append(l.hits[k], now)
	}
	return true
}

// clientIP es la IP de la conexión. No se confía en X-Forwarded-For: lo
// puede escribir cualquiera.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
