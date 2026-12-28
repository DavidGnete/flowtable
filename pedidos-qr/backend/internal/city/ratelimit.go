package city

import (
	"net/http"
	"time"

	"pedidos-qr/backend/internal/platform/httpx"
)

// Límite por IP de cada ruta pública de la plataforma (contracts.md N1.3).
const (
	publicRateLimit  = 120
	publicRateWindow = time.Minute
)

// rateLimiter es el limitador compartido de httpx (ventana deslizante en
// memoria, por instancia de la API).
type rateLimiter struct {
	*httpx.RateLimiter
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{httpx.NewRateLimiter(limit, window)}
}

// middleware limita cada ruta por IP. La llave es el patrón de la ruta y la
// IP de la conexión (r.RemoteAddr, que httpx.RealIP ya ajusta detrás de un
// proxy de confianza). Nunca se leen cabeceras aquí.
func (l *rateLimiter) middleware(next http.Handler) http.Handler {
	return l.PerRouteAndIP("Hiciste muchas consultas seguidas. Espera un minuto e intenta de nuevo.")(next)
}
