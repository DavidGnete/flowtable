package media_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"pedidos-qr/backend/internal/media"
)

func TestSavePlaceImageAndRemove(t *testing.T) {
	dir := t.TempDir()
	s, err := media.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	storeID := uuid.New()
	key, err := s.SavePlaceImage(context.Background(), storeID, pngBytes(t, 40, 30))
	if err != nil {
		t.Fatalf("SavePlaceImage: %v", err)
	}
	if !media.ValidStoreKey(key) || !strings.HasPrefix(key, "stores/"+storeID.String()+"/") {
		t.Fatalf("llave = %q, want stores/<storeID>/<uuid>.jpg", key)
	}

	// Se sirve como cualquier foto de un local.
	rec := httptest.NewRecorder()
	newRouterAt(t, s).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/public/images/"+key, nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("GET %s = %d %q", key, rec.Code, rec.Header().Get("Content-Type"))
	}

	// Misma validación que Save.
	if _, err := s.SavePlaceImage(context.Background(), storeID, []byte("no soy una foto")); !errors.Is(err, media.ErrInvalidImage) {
		t.Fatalf("archivo que no es imagen: err = %v, want ErrInvalidImage", err)
	}
	if _, err := s.SavePlaceImage(context.Background(), uuid.Nil, pngBytes(t, 4, 4)); err == nil {
		t.Fatal("sin lugar debe fallar")
	}

	// Solo se borra con el id de su lugar y solo llaves stores/….
	if err := s.RemovePlaceImage(uuid.New(), key); err == nil {
		t.Fatal("RemovePlaceImage con otro lugar debe fallar")
	}
	for _, bad := range []string{
		"events/" + storeID.String() + "/" + uuid.NewString() + ".jpg",
		"private/proofs/" + storeID.String() + "/" + uuid.NewString() + ".jpg",
		"demo/pl-fonda.svg",
		"stores/" + storeID.String() + "/../../x.jpg",
	} {
		if err := s.RemovePlaceImage(storeID, bad); err == nil {
			t.Fatalf("RemovePlaceImage acepta %q", bad)
		}
	}
	path := filepath.Join(dir, filepath.FromSlash(key))
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("el archivo debería seguir: %v", err)
	}
	if err := s.RemovePlaceImage(storeID, key); err != nil {
		t.Fatalf("RemovePlaceImage: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("el archivo sigue: %v", err)
	}
	if err := s.RemovePlaceImage(storeID, key); err != nil {
		t.Fatalf("borrar dos veces no es error: %v", err)
	}
}
