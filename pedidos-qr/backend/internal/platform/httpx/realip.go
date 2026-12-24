package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// RealIP reemplaza r.RemoteAddr por la IP del cliente cuando la petición llega
// desde un proxy de confianza (TRUSTED_PROXIES). X-Forwarded-For lo puede
// escribir cualquiera, así que solo se cree si quien conecta es un proxy
// nuestro, y se toma la entrada más a la derecha que no sea un proxy: esa la
// agregó nuestro último proxy, las de la izquierda vienen del cliente.
//
// Sin proxies de confianza no cambia nada. Los límites por IP (pedidos,
// conexiones) leen r.RemoteAddr y así funcionan igual detrás de un balanceador.
func RealIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if len(trusted) == 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ip, ok := clientIP(r, trusted); ok {
				r2 := r.Clone(r.Context())
				r2.RemoteAddr = net.JoinHostPort(ip.String(), "0")
				next.ServeHTTP(w, r2)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func clientIP(r *http.Request, trusted []netip.Prefix) (netip.Addr, bool) {
	peer, ok := parseHostIP(r.RemoteAddr)
	if !ok || !isTrusted(peer, trusted) {
		return netip.Addr{}, false
	}
	// Todas las cabeceras X-Forwarded-For, en orden, como una sola lista.
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return netip.Addr{}, false // cadena alterada: mejor no adivinar
		}
		ip = ip.Unmap()
		if !isTrusted(ip, trusted) {
			return ip, true
		}
	}
	return netip.Addr{}, false
}

func parseHostIP(hostport string) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return ip.Unmap(), true
}

func isTrusted(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
