package media_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"pedidos-qr/backend/internal/media"
)

// Las fotos de locales, lugares y eventos se guardan una hora en caché, no un
// año: al eliminar un lugar o evento sus archivos se borran (contracts.md N2.8).
func TestImageCacheControl(t *testing.T) {
	s, err := media.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	place, err := s.SavePlaceImage(context.Background(), id, pngBytes(t, 20, 20))
	if err != nil {
		t.Fatal(err)
	}
	event, err := s.SaveEventImage(context.Background(), id, pngBytes(t, 20, 20))
	if err != nil {
		t.Fatal(err)
	}
	h := newRouterAt(t, s)
	for _, key := range []string{place, event} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/public/images/"+key, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", key, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=3600" {
			t.Errorf("%s: Cache-Control = %q, want public, max-age=3600", key, cc)
		}
	}
}
