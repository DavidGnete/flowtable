package media_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/media"
)

func newRouter(t *testing.T) (http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := media.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	r.Route("/panel", func(r chi.Router) { media.PanelRoutes(r, s, log) })
	r.Route("/public", func(r chi.Router) { media.PublicRoutes(r, s, log) })
	return r, dir
}

func upload(t *testing.T, h http.Handler, storeID uuid.UUID, field, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/panel/images", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req = req.WithContext(auth.WithIdentity(req.Context(), auth.Identity{StoreID: storeID, Role: auth.RoleOwner}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x % 256), G: uint8(y % 256), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var e struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	return e.Error.Code
}

func TestUploadAndServe(t *testing.T) {
	h, dir := newRouter(t)
	store := uuid.New()

	rec := upload(t, h, store, "file", "foto.png", pngBytes(t, 2400, 1000))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var got struct{ ImageKey string }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !media.ValidStoreKey(got.ImageKey) || !media.KeyAllowedFor(got.ImageKey, store) {
		t.Fatalf("llave = %q", got.ImageKey)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(got.ImageKey))); err != nil {
		t.Fatalf("no se guardó en MEDIA_DIR: %v", err)
	}

	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/public/images/"+got.ImageKey, nil))
	if res.Code != http.StatusOK {
		t.Fatalf("get: %d", res.Code)
	}
	if cc := res.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", cc)
	}
	if ct := res.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type = %q", ct)
	}
	img, err := jpeg.Decode(res.Body)
	if err != nil {
		t.Fatalf("no es JPEG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 1200 || b.Dy() != 500 {
		t.Errorf("tamaño = %dx%d, want 1200x500", b.Dx(), b.Dy())
	}
}

func TestUploadKeepsSmallImageSize(t *testing.T) {
	out, err := media.Reencode(pngBytes(t, 300, 640))
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || format != "jpeg" || cfg.Width != 300 || cfg.Height != 640 {
		t.Errorf("reencode = %s %dx%d, %v", format, cfg.Width, cfg.Height, err)
	}
	tall, err := media.Reencode(pngBytes(t, 600, 3000))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, _ = image.DecodeConfig(bytes.NewReader(tall))
	if cfg.Width != 240 || cfg.Height != 1200 {
		t.Errorf("alta = %dx%d, want 240x1200", cfg.Width, cfg.Height)
	}
}

func TestUploadRejects(t *testing.T) {
	h, dir := newRouter(t)
	store := uuid.New()

	t.Run("fake type: text renamed to .jpg", func(t *testing.T) {
		rec := upload(t, h, store, "file", "foto.jpg", []byte("esto no es una imagen, solo texto\n"))
		if rec.Code != http.StatusUnprocessableEntity || errCode(t, rec) != "INVALID_IMAGE" {
			t.Errorf("got %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("html disguised as png", func(t *testing.T) {
		rec := upload(t, h, store, "file", "x.png", []byte("<html><script>alert(1)</script></html>"))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("got %d", rec.Code)
		}
	})

	t.Run("truncated png", func(t *testing.T) {
		data := pngBytes(t, 50, 50)
		rec := upload(t, h, store, "file", "x.png", data[:len(data)/2])
		if rec.Code != http.StatusUnprocessableEntity || errCode(t, rec) != "INVALID_IMAGE" {
			t.Errorf("got %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("too large", func(t *testing.T) {
		big := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, media.MaxUploadBytes)...)
		rec := upload(t, h, store, "file", "big.png", big)
		if rec.Code != http.StatusRequestEntityTooLarge || errCode(t, rec) != "IMAGE_TOO_LARGE" {
			t.Errorf("got %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing file field", func(t *testing.T) {
		rec := upload(t, h, store, "otro", "x.png", pngBytes(t, 10, 10))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("got %d", rec.Code)
		}
	})

	t.Run("no identity", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/panel/images", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("got %d", rec.Code)
		}
	})

	// Nada de lo rechazado quedó guardado.
	entries, _ := os.ReadDir(filepath.Join(dir, "stores", store.String()))
	for _, e := range entries {
		t.Errorf("quedó un archivo: %s", e.Name())
	}
}

func TestServeRejectsBadKeys(t *testing.T) {
	h, dir := newRouter(t)
	secret := filepath.Join(filepath.Dir(dir), "secret.jpg")
	_ = os.WriteFile(secret, []byte("x"), 0o600)
	t.Cleanup(func() { _ = os.Remove(secret) })

	id := uuid.NewString()
	for _, key := range []string{
		"../secret.jpg",
		"stores/../../secret.jpg",
		"stores/" + id + "/../../../secret.jpg",
		"stores/" + id + "/" + id + ".png",
		"stores/" + id + "/" + id + ".JPG",
		"stores/NOT-A-UUID/" + id + ".jpg",
		"stores/" + id + "/" + id + ".jpg/extra",
		"demo/pizza.svg",
		"stores/" + id + "/" + id + ".jpg", // forma válida pero no existe
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/public/images/"+key, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%q: status %d", key, rec.Code)
		}
	}
}

func TestKeyAllowedFor(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	own := "stores/" + a.String() + "/" + uuid.NewString() + ".jpg"
	for _, c := range []struct {
		key  string
		want bool
	}{
		{own, true},
		{"demo/pizza-margarita.svg", true},
		{"stores/" + b.String() + "/" + uuid.NewString() + ".jpg", false},
		{"demo/../stores/x.jpg", false},
		{"https://evil.example/x.jpg", false},
		{"stores/" + a.String() + "/x.jpg", false},
	} {
		if got := media.KeyAllowedFor(c.key, a); got != c.want {
			t.Errorf("KeyAllowedFor(%q) = %v", c.key, got)
		}
	}
}

// Una foto de celular con EXIF Orientation = 6 (girar 90° a la derecha)
// queda derecha al recodificarla.
func TestReencodeAppliesExifOrientation(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for y := range 40 {
		for x := range 80 {
			c := color.RGBA{R: 220, A: 255} // mitad izquierda roja
			if x >= 40 {
				c = color.RGBA{B: 220, A: 255} // mitad derecha azul
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	// APP1 Exif, TIFF big-endian, IFD0 con una entrada: 0x0112 SHORT 1 = 6.
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := append([]byte{0xFF, 0xE1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}, payload...)
	raw := buf.Bytes()
	withExif := append(append(append([]byte{}, raw[:2]...), seg...), raw[2:]...)

	out, err := media.Reencode(withExif)
	if err != nil {
		t.Fatal(err)
	}
	got, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := got.Bounds(); b.Dx() != 40 || b.Dy() != 80 {
		t.Fatalf("tamaño = %dx%d, want 40x80", b.Dx(), b.Dy())
	}
	// La mitad izquierda (roja) queda arriba.
	r, _, bl, _ := got.At(20, 10).RGBA()
	if r < bl {
		t.Errorf("arriba no es rojo: r=%d b=%d", r>>8, bl>>8)
	}
}
