package media_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"pedidos-qr/backend/internal/media"
)

// newRouterAt monta la ruta pública de imágenes sobre un Store ya creado.
func newRouterAt(t *testing.T, s *media.Store) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Route("/public", func(r chi.Router) {
		media.PublicRoutes(r, s, slog.New(slog.NewTextHandler(io.Discard, nil)))
	})
	return r
}

func TestSaveEventImageAndServe(t *testing.T) {
	dir := t.TempDir()
	s, err := media.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	eventID := uuid.New()
	key, err := s.SaveEventImage(context.Background(), eventID, pngBytes(t, 40, 30))
	if err != nil {
		t.Fatalf("SaveEventImage: %v", err)
	}
	if !media.ValidEventKey(key) || !strings.HasPrefix(key, "events/"+eventID.String()+"/") {
		t.Fatalf("llave = %q, want events/<eventID>/<uuid>.jpg", key)
	}
	if media.ValidStoreKey(key) || media.KeyAllowedFor(key, eventID) {
		t.Fatalf("una llave de evento no sirve como foto de producto: %q", key)
	}

	// Se sirve en la misma ruta pública que las de los locales.
	h := newRouterAt(t, s)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/public/images/"+key, nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("GET %s = %d %q", key, rec.Code, rec.Header().Get("Content-Type"))
	}

	// Misma validación que Save: lo que no es imagen no se guarda.
	if _, err := s.SaveEventImage(context.Background(), eventID, []byte("%PDF-1.4 no soy una foto")); !errors.Is(err, media.ErrInvalidImage) {
		t.Fatalf("archivo que no es imagen: err = %v, want ErrInvalidImage", err)
	}

	// Solo se borra con el id de su evento.
	if err := s.RemoveEventImage(uuid.New(), key); err == nil {
		t.Fatal("RemoveEventImage con otro evento debe fallar")
	}
	if err := s.RemoveEventImage(eventID, "stores/"+eventID.String()+"/"+uuid.NewString()+".jpg"); err == nil {
		t.Fatal("RemoveEventImage no borra fotos de locales")
	}
	if err := s.RemoveEventImage(eventID, key); err != nil {
		t.Fatalf("RemoveEventImage: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(key))); !os.IsNotExist(err) {
		t.Fatalf("el archivo sigue: %v", err)
	}
	if err := s.RemoveEventImage(eventID, key); err != nil {
		t.Fatalf("borrar dos veces no es error: %v", err)
	}
}

func TestServeRejectsBadEventKeys(t *testing.T) {
	s, err := media.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := newRouterAt(t, s)
	id := uuid.NewString()
	for _, key := range []string{
		"events/" + id + "/../../x.jpg",
		"events/" + id + "/" + id + ".png",
		"events/x/" + id + ".jpg",
		"private/proofs/" + id + "/" + id + ".jpg",
		"events/" + id + "/" + id + ".jpg/extra",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/public/images/"+key, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", key, rec.Code)
		}
	}
}

func TestAllowPersonUpload(t *testing.T) {
	s, err := media.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b := uuid.New(), uuid.New()
	allowed := 0
	for range 40 {
		if s.AllowPersonUpload(a) {
			allowed++
		}
	}
	if allowed != 30 {
		t.Fatalf("subidas permitidas por minuto = %d, want 30", allowed)
	}
	if !s.AllowPersonUpload(b) {
		t.Fatal("el cupo es por persona")
	}
}
