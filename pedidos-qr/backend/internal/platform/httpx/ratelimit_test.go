package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestRateLimiterAllow(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l := NewRateLimiter(3, time.Minute)
	l.SetClock(func() time.Time { return now })
	for i := range 3 {
		if !l.Allow("ip:a", "qr:x") {
			t.Fatalf("intento %d rechazado", i+1)
		}
	}
	if l.Allow("ip:a", "qr:y") {
		t.Error("la llave ip:a superó el límite y pasó")
	}
	if l.Allow("ip:b", "qr:x") {
		t.Error("la llave qr:x superó el límite y pasó")
	}
	if !l.Allow("ip:b", "qr:y") {
		t.Error("llaves nuevas deben pasar")
	}
	now = now.Add(time.Minute + time.Second)
	if !l.Allow("ip:a", "qr:x") {
		t.Error("tras la ventana debe volver a pasar")
	}
}

func TestRateLimiterKeyCap(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := NewRateLimiter(10, time.Minute)
	l.SetClock(func() time.Time { return now })
	l.SetMaxKeys(4)
	if !l.Allow("a", "b") || !l.Allow("c", "d") {
		t.Fatal("con espacio debería admitir")
	}
	if l.Allow("e") {
		t.Fatal("con el mapa lleno no debe admitir llaves nuevas")
	}
	if !l.Allow("a", "b") {
		t.Fatal("las llaves existentes siguen funcionando")
	}
	if l.Len() != 4 {
		t.Fatalf("llaves = %d", l.Len())
	}
	now = now.Add(2 * time.Minute)
	if !l.Allow("e") {
		t.Fatal("tras la ventana, la limpieza libera espacio")
	}
}

func TestRateLimiterPerRouteAndIP(t *testing.T) {
	l := NewRateLimiter(2, time.Minute)
	mw := l.PerRouteAndIP("Espera un minuto.")
	r := chi.NewRouter()
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	r.With(mw).Get("/a/{id}", ok)
	r.With(mw).Get("/b", ok)
	call := func(path, ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	// La llave es el patrón de la ruta: /a/1 y /a/2 comparten cupo.
	if call("/a/1", "192.0.2.1").Code != http.StatusOK || call("/a/2", "192.0.2.1").Code != http.StatusOK {
		t.Fatal("los dos primeros intentos pasan")
	}
	rec := call("/a/3", "192.0.2.1")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("el tercero se frena: %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if c := call("/b", "192.0.2.1").Code; c != http.StatusOK {
		t.Fatalf("otra ruta tiene su propio cupo: %d", c)
	}
	if c := call("/a/1", "192.0.2.2").Code; c != http.StatusOK {
		t.Fatalf("otra IP tiene su propio cupo: %d", c)
	}
}

func TestConnIP(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.RemoteAddr = "192.0.2.7:5555"
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := ConnIP(r); got != "192.0.2.7" {
		t.Errorf("ConnIP = %q: nunca lee cabeceras", got)
	}
	r.RemoteAddr = "sin-puerto"
	if got := ConnIP(r); got != "sin-puerto" {
		t.Errorf("ConnIP sin puerto = %q", got)
	}
}
