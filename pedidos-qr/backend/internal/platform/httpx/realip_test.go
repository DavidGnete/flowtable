package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestRealIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}
	// Lo que dicen compose.yaml y deploy/compose.prod.yaml.
	dev := []netip.Prefix{netip.MustParsePrefix("172.30.240.10/32")}
	prod := []netip.Prefix{netip.MustParsePrefix("172.30.10.10/32"), netip.MustParsePrefix("172.30.10.11/32")}

	tests := []struct {
		name    string
		trusted []netip.Prefix
		remote  string
		xff     []string
		want    string
	}{
		{"sin proxies de confianza no cambia", nil, "172.18.0.5:4000", []string{"9.9.9.9"}, "172.18.0.5:4000"},
		{"cliente directo no puede inventar su IP", trusted, "203.0.113.7:5000", []string{"9.9.9.9"}, "203.0.113.7:5000"},
		{"detrás del proxy toma la IP real", trusted, "172.18.0.5:4000", []string{"198.51.100.4"}, "198.51.100.4:0"},
		{"ignora lo que el cliente antepuso", trusted, "172.18.0.5:4000", []string{"9.9.9.9, 198.51.100.4"}, "198.51.100.4:0"},
		{"salta proxies encadenados", trusted, "172.18.0.5:4000", []string{"198.51.100.4", "172.20.0.2"}, "198.51.100.4:0"},
		{"basura en la cadena: no adivina", trusted, "172.18.0.5:4000", []string{"no-es-ip"}, "172.18.0.5:4000"},
		{"proxy sin cabecera: queda el proxy", trusted, "172.18.0.5:4000", nil, "172.18.0.5:4000"},
		// A1: solo el contenedor de Next es de confianza; el tráfico que entra por la
		// puerta de enlace de Docker (tu equipo, los celulares) no puede inventar su IP.
		{"puerta de enlace de Docker no es de confianza", []netip.Prefix{netip.MustParsePrefix("172.30.240.10/32")}, "172.30.240.1:5000", []string{"203.0.113.9"}, "172.30.240.1:5000"},
		// H1 (qa-ataque), desarrollo: Next es la entrada y frontend/proxy.ts
		// borra el X-Forwarded-For del cliente, así que el rewrite llega sin
		// él y la API usa la IP de Next. El cliente no elige su cupo.
		{"Next como entrada: sin XFF queda la IP de Next", dev, "172.30.240.10:41000", nil, "172.30.240.10:41000"},
		// Producción, dos saltos de confianza (Caddy y Next): Caddy reemplaza
		// el XFF con la IP del socket; lo que el cliente antepuso no cuenta.
		{"producción Caddy → API", prod, "172.30.10.10:40000", []string{"198.51.100.4"}, "198.51.100.4:0"},
		{"producción Caddy → Next → API (fetch del servidor)", prod, "172.30.10.11:40000", []string{"198.51.100.4"}, "198.51.100.4:0"},
		{"producción: XFF falso antepuesto se ignora", prod, "172.30.10.11:40000", []string{"203.0.113.66, 198.51.100.4"}, "198.51.100.4:0"},
		{"producción: XFF que nombra a un proxy no engaña", prod, "172.30.10.11:40000", []string{"198.51.100.4, 172.30.10.10"}, "198.51.100.4:0"},
		{"producción: cliente directo no elige IP", prod, "203.0.113.7:5000", []string{"9.9.9.9"}, "203.0.113.7:5000"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			h := RealIP(tc.trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = r.RemoteAddr
			}))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			for _, v := range tc.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.want {
				t.Fatalf("RemoteAddr = %q, quería %q", got, tc.want)
			}
		})
	}
}

func TestFromTrustedProxy(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.30.240.10/32")}
	for _, tc := range []struct {
		remote string
		want   bool
	}{
		{"172.30.240.10:41000", true}, // Next
		{"172.30.240.1:5000", false},  // puerta de enlace de Docker (directo a :8080)
		{"203.0.113.7:5000", false},
		{"no-es-ip", false},
	} {
		var got bool
		h := RealIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = FromTrustedProxy(r) }))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.RemoteAddr = tc.remote
		h.ServeHTTP(httptest.NewRecorder(), req)
		if got != tc.want {
			t.Errorf("FromTrustedProxy(%s) = %v, quería %v", tc.remote, got, tc.want)
		}
	}
	// Sin TRUSTED_PROXIES nunca hay proxy de confianza.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	if FromTrustedProxy(req) {
		t.Error("sin RealIP no debe haber proxy de confianza")
	}
}
