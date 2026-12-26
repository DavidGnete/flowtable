package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoadTestIP(t *testing.T) {
	cases := []struct {
		name, header, want string
	}{
		{"con IP válida", "10.1.2.3", "10.1.2.3:0"},
		{"IPv6", "fd00::7", "[fd00::7]:0"},
		{"sin encabezado", "", "192.0.2.1:1234"},
		{"basura", "no-es-ip", "192.0.2.1:1234"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			h := LoadTestIP(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			req.RemoteAddr = "192.0.2.1:1234"
			if tc.header != "" {
				req.Header.Set(LoadTestIPHeader, tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got != tc.want {
				t.Fatalf("RemoteAddr = %q, want %q", got, tc.want)
			}
			if rec.Header().Get("X-Load-Test") != "on" {
				t.Fatal("falta X-Load-Test: on")
			}
		})
	}
}
