package media

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Pruebas del endurecimiento de comprobantes (contracts.md §6.4).

func smallPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := range 24 {
		for x := range 32 {
			img.Set(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 10), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Punto 6: SaveProof pasa por el cupo de capturas del local.
func TestSaveProofRateLimit(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if s.proofUploads == nil || s.proofUploads.limit != maxProofUploadsPerMinute {
		t.Fatal("NewStore debe crear el cupo de capturas")
	}
	now := time.Unix(1_000_000, 0)
	s.proofUploads = newUploadLimiter(2, time.Minute)
	s.proofUploads.now = func() time.Time { return now }
	a, b := uuid.New(), uuid.New()
	data := smallPNG(t)
	for range 2 {
		if _, err := s.SaveProof(a, data); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SaveProof(a, data); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("3.ª captura: err = %v, want ErrRateLimited", err)
	}
	// Una captura ilegible también gasta cupo (se cuenta antes de decodificar).
	if _, err := s.SaveProof(b, []byte("no es imagen")); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("ilegible: %v", err)
	}
	if _, err := s.SaveProof(b, data); err != nil {
		t.Fatalf("otro local tiene su propio cupo: %v", err)
	}
	if _, err := s.SaveProof(b, data); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("B sobre el cupo: %v", err)
	}
	// El cupo de capturas no gasta el de fotos del panel.
	if !s.uploads.Allow(a) {
		t.Error("las capturas no deben gastar el cupo de fotos")
	}
	now = now.Add(61 * time.Second)
	if _, err := s.SaveProof(a, data); err != nil {
		t.Fatalf("tras la ventana: %v", err)
	}
}

// Punto 8: el barrido borra los archivos de más de 30 días y deja los nuevos.
func TestSweepOldProofs(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	const month = 30 * 24 * time.Hour
	// Nada que barrer todavía (ni siquiera existe private/proofs).
	if n, err := s.SweepOldProofs(month); err != nil || n != 0 {
		t.Fatalf("vacío: %d %v", n, err)
	}
	store := uuid.New()
	data := smallPNG(t)
	oldP, err := s.SaveProof(store, data)
	if err != nil {
		t.Fatal(err)
	}
	newP, err := s.SaveProof(store, data)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-31 * 24 * time.Hour)
	storeDir := filepath.Join(dir, "private", "proofs", store.String())
	// Un temporal de una subida que se cayó, viejo.
	orphan := filepath.Join(storeDir, ".upload-123")
	// Un archivo viejo fuera de una carpeta de local: no se toca.
	stray := filepath.Join(dir, "private", "proofs", "otra-cosa", "x.jpg")
	// Una foto del panel vieja: no es comprobante, no se toca.
	photo := filepath.Join(dir, "stores", store.String(), uuid.NewString()+".jpg")
	for _, p := range []string{orphan, stray, photo} {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{s.path(oldP.Key), orphan, stray, photo} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	n, err := s.SweepOldProofs(month)
	if err != nil || n != 2 {
		t.Fatalf("barrido = %d %v, want 2", n, err)
	}
	if _, err := s.OpenProof(store, oldP.Key); !errors.Is(err, ErrProofNotFound) {
		t.Errorf("captura vieja: err = %v, want ErrProofNotFound", err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temporal viejo: %v", err)
	}
	rc, err := s.OpenProof(store, newP.Key)
	if err != nil {
		t.Fatalf("la captura nueva no debe borrarse: %v", err)
	}
	_ = rc.Close()
	for _, p := range []string{stray, photo} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s no debe borrarse: %v", p, err)
		}
	}
}
