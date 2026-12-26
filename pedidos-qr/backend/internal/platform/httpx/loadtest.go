package httpx

import (
	"net"
	"net/http"
	"net/netip"
)

// LoadTestIPHeader lo envía la prueba de carga (cmd/load) con la IP inventada
// de cada usuario virtual.
const LoadTestIPHeader = "X-Load-Test-IP"

// LoadTestIP reemplaza r.RemoteAddr por la IP de X-Load-Test-IP, para que los
// límites por IP traten a cada usuario virtual como una persona distinta. Así
// la prueba mide cuántas personas aguanta la app y no solo que una IP queda
// frenada. Responde X-Load-Test: on para que la prueba sepa que está activo.
//
// Permite falsear la IP: config.Load solo deja activarlo en desarrollo con
// PUBLIC_BASE_URL local (LOAD_TEST=true). Va después de RealIP.
func LoadTestIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Load-Test", "on")
		ip, err := netip.ParseAddr(r.Header.Get(LoadTestIPHeader))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		r2 := r.Clone(r.Context())
		r2.RemoteAddr = net.JoinHostPort(ip.Unmap().String(), "0")
		next.ServeHTTP(w, r2)
	})
}
