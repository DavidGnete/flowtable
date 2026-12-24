package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestRealIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}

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
