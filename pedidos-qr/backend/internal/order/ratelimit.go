package order

import (
	"net/http"
	"time"

	"pedidos-qr/backend/internal/platform/httpx"
)

// rateLimiter es el limitador compartido de httpx: ventana deslizante en
// memoria (por instancia de la API), con tope de llaves (hallazgo M5). Allow
// registra un intento para todas las llaves solo si ninguna superó el límite.
type rateLimiter = httpx.RateLimiter

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return httpx.NewRateLimiter(limit, window)
}

// clientIP es la IP de la conexión (r.RemoteAddr, que el middleware
// httpx.RealIP ya ajusta cuando la petición viene de un proxy de confianza).
// Nunca se leen cabeceras aquí: las puede escribir cualquiera.
func clientIP(r *http.Request) string {
	return httpx.ConnIP(r)
}
