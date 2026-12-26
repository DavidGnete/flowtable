package media_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"pedidos-qr/backend/internal/media"
)

func newMediaStore(t *testing.T) (*media.Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := media.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

// screenshot dibuja algo parecido a una captura: franjas y bloques.
func screenshot(w, h int, variant int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var v uint8
			switch variant {
			case 0: // degradado horizontal con bloques oscuros
				v = uint8(x * 255 / w)
				if (y/(h/4))%2 == 0 && (x/(w/6))%2 == 1 {
					v /= 4
				}
			default: // degradado al revés con franjas verticales
				v = uint8(255 - y*255/h)
				if (x/(w/9))%2 == 0 {
					v = 255 - v
				}
			}
			img.Set(x, y, color.RGBA{R: v, G: v / 2, B: 255 - v, A: 255})
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodeJPEG(t *testing.T, img image.Image, q int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

var proofKeyRe = regexp.MustCompile(`^private/proofs/[0-9a-f-]{36}/[0-9a-f-]{36}\.jpg$`)

func TestSaveProof(t *testing.T) {
	s, dir := newMediaStore(t)
	store := uuid.New()
	data := encodePNG(t, screenshot(2400, 1200, 0))

	p, err := s.SaveProof(store, data)
	if err != nil {
		t.Fatal(err)
	}
	if !proofKeyRe.MatchString(p.Key) || !strings.HasPrefix(p.Key, "private/proofs/"+store.String()+"/") {
		t.Fatalf("llave = %q", p.Key)
	}
	if p.SHA256 != sha256.Sum256(data) {
		t.Error("SHA256 no es el de los bytes subidos")
	}
	f, err := os.Open(filepath.Join(dir, filepath.FromSlash(p.Key)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || format != "jpeg" {
		t.Fatalf("formato %q, err %v", format, err)
	}
	if cfg.Width != media.ProofMaxSide || cfg.Height != 800 {
		t.Errorf("tamaño %dx%d, quiero %dx800", cfg.Width, cfg.Height, media.ProofMaxSide)
	}
}

func TestSaveProofRejects(t *testing.T) {
	s, dir := newMediaStore(t)
	store := uuid.New()

	// Tipo falso: texto con extensión de imagen no importa, se miran los bytes.
	if _, err := s.SaveProof(store, []byte("GIF89a esto no es una imagen <script>")); !errors.Is(err, media.ErrInvalidImage) {
		t.Errorf("tipo falso: err = %v", err)
	}
	// JPEG truncado: la cabecera dice JPEG pero no se puede decodificar.
	jpg := encodeJPEG(t, screenshot(100, 100, 0), 80)
	if _, err := s.SaveProof(store, jpg[:40]); !errors.Is(err, media.ErrInvalidImage) {
		t.Errorf("truncado: err = %v", err)
	}
	if _, err := s.SaveProof(store, nil); !errors.Is(err, media.ErrInvalidImage) {
		t.Errorf("vacío: err = %v", err)
	}
	// Gigante: más de 5 MB.
	big := make([]byte, media.MaxUploadBytes+1)
	copy(big, jpg)
	if _, err := s.SaveProof(store, big); !errors.Is(err, media.ErrTooLarge) {
		t.Errorf("gigante: err = %v", err)
	}
	// Nada quedó guardado.
	if entries, _ := os.ReadDir(filepath.Join(dir, "private", "proofs", store.String())); len(entries) > 0 {
		t.Errorf("quedaron %d archivos", len(entries))
	}
}

func TestOpenAndDeleteProof(t *testing.T) {
	s, _ := newMediaStore(t)
	a, b := uuid.New(), uuid.New()
	p, err := s.SaveProof(a, encodePNG(t, screenshot(300, 600, 1)))
	if err != nil {
		t.Fatal(err)
	}

	rc, err := s.OpenProof(a, p.Key)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if _, err := jpeg.Decode(bytes.NewReader(got)); err != nil {
		t.Errorf("no es JPEG: %v", err)
	}

	id := uuid.NewString()
	for _, key := range []string{
		"stores/" + a.String() + "/" + id + ".jpg",
		"private/proofs/" + a.String() + "/../../../secret.jpg",
		"private/proofs/" + a.String() + "/" + id + ".jpg", // no existe
		"../" + p.Key,
		p.Key + "/x",
		"",
	} {
		if _, err := s.OpenProof(a, key); !errors.Is(err, media.ErrProofNotFound) {
			t.Errorf("%q: err = %v", key, err)
		}
	}
	// Otro local no lo abre, aunque tenga la llave.
	if _, err := s.OpenProof(b, p.Key); !errors.Is(err, media.ErrProofNotFound) {
		t.Errorf("otro local: err = %v", err)
	}

	if err := s.DeleteProof(p.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenProof(a, p.Key); !errors.Is(err, media.ErrProofNotFound) {
		t.Errorf("después de borrar: err = %v", err)
	}
	if err := s.DeleteProof(p.Key); err != nil {
		t.Errorf("borrar dos veces: %v", err)
	}
	if err := s.DeleteProof("stores/" + a.String() + "/" + id + ".jpg"); err == nil {
		t.Error("DeleteProof aceptó una llave que no es de comprobante")
	}
}

func TestProofDHash(t *testing.T) {
	s, _ := newMediaStore(t)
	store := uuid.New()
	img := screenshot(900, 1600, 0)

	orig, err := s.SaveProof(store, encodePNG(t, img))
	if err != nil {
		t.Fatal(err)
	}
	// La misma captura reenviada por WhatsApp: recodificada en JPEG y reducida.
	small := image.NewRGBA(image.Rect(0, 0, 450, 800))
	for y := range 800 {
		for x := range 450 {
			small.Set(x, y, img.At(x*2, y*2))
		}
	}
	again, err := s.SaveProof(store, encodeJPEG(t, small, 60))
	if err != nil {
		t.Fatal(err)
	}
	if orig.SHA256 == again.SHA256 {
		t.Fatal("los bytes deberían ser distintos")
	}
	if d := media.HammingDistance(orig.DHash, again.DHash); d > 2 {
		t.Errorf("misma imagen recodificada: distancia %d", d)
	}
	same, err := s.SaveProof(store, encodePNG(t, img))
	if err != nil {
		t.Fatal(err)
	}
	if same.DHash != orig.DHash || same.SHA256 != orig.SHA256 {
		t.Error("los mismos bytes deben dar la misma huella y el mismo SHA256")
	}

	other, err := s.SaveProof(store, encodePNG(t, screenshot(900, 1600, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if d := media.HammingDistance(orig.DHash, other.DHash); d <= 6 {
		t.Errorf("imágenes distintas: distancia %d (debe ser > 6)", d)
	}
}

func TestHammingDistance(t *testing.T) {
	for _, c := range []struct {
		a, b uint64
		want int
	}{
		{0, 0, 0},
		{0, ^uint64(0), 64},
		{0b1011, 0b0001, 2},
		{1 << 63, 1, 2},
	} {
		if got := media.HammingDistance(c.a, c.b); got != c.want {
			t.Errorf("HammingDistance(%b, %b) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// El GET público de imágenes nunca sirve comprobantes (private/…), ni con
// la llave exacta ni con trucos de ruta.
func TestPublicServeNeverServesProofs(t *testing.T) {
	s, _ := newMediaStore(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	r.Route("/public", func(r chi.Router) { media.PublicRoutes(r, s, log) })

	store := uuid.New()
	p, err := s.SaveProof(store, encodePNG(t, screenshot(200, 200, 0)))
	if err != nil {
		t.Fatal(err)
	}
	name := strings.TrimPrefix(p.Key, "private/proofs/"+store.String()+"/")
	for _, key := range []string{
		p.Key,
		"stores/../" + p.Key,
		"stores/" + store.String() + "/../../" + p.Key,
		"stores/" + store.String() + "/" + name, // misma forma de nombre, otra carpeta
		"private/proofs/" + store.String() + "/" + name,
		"%2e%2e/" + p.Key,
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/public/images/"+key, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%q: status %d", key, rec.Code)
		}
	}
}
