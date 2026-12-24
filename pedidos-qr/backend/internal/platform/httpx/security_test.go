package httpx

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSameOrigin(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	tests := []struct {
		name    string
		method  string
		headers map[string]string
		body    string
		status  int
	}{
		{"GET siempre pasa", http.MethodGet, map[string]string{"Sec-Fetch-Site": "cross-site"}, "", http.StatusNoContent},
		{"mismo origen a través de Next", http.MethodPost, map[string]string{
			"Origin": "http://192.168.1.20:3000", "X-Forwarded-Host": "192.168.1.20:3000",
			"Sec-Fetch-Site": "same-origin", "Content-Type": "application/json"}, "{}", http.StatusNoContent},
		{"otro sitio por Sec-Fetch-Site", http.MethodPost, map[string]string{
			"Sec-Fetch-Site": "cross-site", "Content-Type": "application/json"}, "{}", http.StatusForbidden},
		{"Origin de otro host", http.MethodPatch, map[string]string{
			"Origin": "https://evil.example", "X-Forwarded-Host": "localhost:3000",
			"Content-Type": "application/json"}, "{}", http.StatusForbidden},
		{"formulario text/plain", http.MethodPost, map[string]string{
			"Origin": "http://localhost:3000", "X-Forwarded-Host": "localhost:3000",
			"Content-Type": "text/plain"}, "{}", http.StatusUnsupportedMediaType},
		{"multipart para fotos", http.MethodPost, map[string]string{
			"Content-Type": "multipart/form-data; boundary=x"}, "--x--", http.StatusNoContent},
		{"POST sin cuerpo (regenerar)", http.MethodPost, nil, "", http.StatusNoContent},
		{"curl sin Origin con JSON", http.MethodDelete, map[string]string{"Content-Type": "application/json"}, "{}", http.StatusNoContent},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, "/api/panel/store", strings.NewReader(tc.body))
			if tc.body == "" {
				req.ContentLength = 0
			}
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			SameOrigin(ok).ServeHTTP(rec, req)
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
