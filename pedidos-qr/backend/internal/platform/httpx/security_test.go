package httpx

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestSameOrigin(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	// nextIP es el proxy de confianza (Next); attacker llega a la API directo.
	const nextIP, attacker = "172.30.240.10:41000", "172.30.240.1:52000"
	trusted := []netip.Prefix{netip.MustParsePrefix("172.30.240.10/32")}

	tests := []struct {
		name    string
		method  string
		remote  string
		headers map[string]string
		body    string
		status  int
	}{
		{"GET siempre pasa", http.MethodGet, nextIP, map[string]string{"Sec-Fetch-Site": "cross-site"}, "", http.StatusNoContent},
		{"mismo origen a través de Next", http.MethodPost, nextIP, map[string]string{
			"Origin": "http://192.168.1.20:3000", "X-Forwarded-Host": "192.168.1.20:3000",
			"Sec-Fetch-Site": "same-origin", "Content-Type": "application/json"}, "{}", http.StatusNoContent},
		{"otro sitio por Sec-Fetch-Site", http.MethodPost, nextIP, map[string]string{
			"Sec-Fetch-Site": "cross-site", "Content-Type": "application/json"}, "{}", http.StatusForbidden},
		{"Origin de otro host", http.MethodPatch, nextIP, map[string]string{
			"Origin": "https://evil.example", "X-Forwarded-Host": "localhost:3000",
			"Content-Type": "application/json"}, "{}", http.StatusForbidden},
		// B2: directo a la API (sin pasar por un proxy de confianza) no vale
		// poner X-Forwarded-Host igual al Origin falso.
		{"X-Forwarded-Host falso sin proxy de confianza", http.MethodPatch, attacker, map[string]string{
			"Origin": "https://evil.example", "X-Forwarded-Host": "evil.example",
			"Content-Type": "application/json"}, "{}", http.StatusForbidden},
		{"directo a la API con su propio Host", http.MethodPatch, attacker, map[string]string{
			"Origin": "http://example.com", "Content-Type": "application/json"}, "{}", http.StatusNoContent},
		{"formulario text/plain", http.MethodPost, nextIP, map[string]string{
			"Origin": "http://localhost:3000", "X-Forwarded-Host": "localhost:3000",
			"Content-Type": "text/plain"}, "{}", http.StatusUnsupportedMediaType},
		{"multipart para fotos", http.MethodPost, nextIP, map[string]string{
			"Content-Type": "multipart/form-data; boundary=x"}, "--x--", http.StatusNoContent},
		{"POST sin cuerpo (regenerar)", http.MethodPost, nextIP, nil, "", http.StatusNoContent},
		{"curl sin Origin con JSON", http.MethodDelete, attacker, map[string]string{"Content-Type": "application/json"}, "{}", http.StatusNoContent},
		{"Sec-Fetch-Site same-origin sin Origin (smoke)", http.MethodPost, attacker, map[string]string{
			"Sec-Fetch-Site": "same-origin", "Content-Type": "application/json"}, "{}", http.StatusNoContent},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// httptest usa Host example.com.
			req := httptest.NewRequestWithContext(t.Context(), tc.method, "/api/panel/store", strings.NewReader(tc.body))
			if tc.body == "" {
				req.ContentLength = 0
			}
			req.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			RealIP(trusted)(SameOrigin(ok)).ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, quería %d (%s)", rec.Code, tc.status, rec.Body.String())
			}
		})
	}
}

func TestSecurityHeaders(t *testing.T) {
	r := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), fakePinger{}, nil)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	for k, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Cache-Control":          "no-store",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, quería %q", k, got, want)
		}
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("falta frame-ancestors en la CSP")
	}
}
