package city

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestRateLimiterPerRouteAndIP(t *testing.T) {
	l := newRateLimiter(3, time.Minute)
	now := time.Date(2027, 1, 6, 12, 0, 0, 0, time.UTC)
	l.SetClock(func() time.Time { return now })

	r := chi.NewRouter()
	r.With(l.middleware).Get("/a", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.With(l.middleware).Get("/b", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	call := func(path, ip string) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	for i := range 3 {
		if c := call("/a", "192.0.2.1"); c != http.StatusOK {
			t.Fatalf("intento %d: %d", i, c)
		}
	}
	if c := call("/a", "192.0.2.1"); c != http.StatusTooManyRequests {
		t.Fatalf("el cuarto intento debe frenarse: %d", c)
	}
	if c := call("/b", "192.0.2.1"); c != http.StatusOK {
		t.Fatalf("otra ruta tiene su propio cupo: %d", c)
	}
	if c := call("/a", "192.0.2.2"); c != http.StatusOK {
		t.Fatalf("otra IP tiene su propio cupo: %d", c)
	}
	now = now.Add(time.Minute + time.Second)
	if c := call("/a", "192.0.2.1"); c != http.StatusOK {
		t.Fatalf("pasada la ventana vuelve a dejar: %d", c)
	}
}

func TestRateLimiterBoundsMemory(t *testing.T) {
	l := newRateLimiter(5, time.Minute)
	l.SetMaxKeys(2)
	if !l.Allow("a") || !l.Allow("b") {
		t.Fatal("las dos primeras llaves caben")
	}
	if l.Allow("c") {
		t.Fatal("con el mapa lleno, una llave nueva se rechaza")
	}
	if !l.Allow("a") {
		t.Fatal("una llave existente sigue pasando")
	}
}
