package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"testing"
	"time"

	"github.com/google/uuid"
)

// pngHeader arma un PNG que solo trae la cabecera IHDR: DecodeConfig lo lee
// sin decodificar nada, como haría una "bomba" de descompresión.
func pngHeader(w, h uint32, bitDepth, colorType byte) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = bitDepth, colorType
	_ = binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

func TestReencodeRejectsDecompressionBombs(t *testing.T) {
	for name, data := range map[string][]byte{
		"25 MP de 8 bits":      pngHeader(5000, 5000, 8, 6),
		"16 MP de 16 bits":     pngHeader(4000, 4000, 16, 6),
		"7000x7000 de 16 bits": pngHeader(7000, 7000, 16, 6),
	} {
		if _, err := Reencode(data); !errors.Is(err, ErrImageTooBig) {
			t.Errorf("%s: err = %v, want ErrImageTooBig", name, err)
		}
	}
	// 20 MP de 8 bits pasa el tope (falla después, al decodificar: no hay datos).
	if _, err := Reencode(pngHeader(5000, 4000, 8, 6)); !errors.Is(err, ErrInvalidImage) {
		t.Errorf("20 MP: err = %v, want ErrInvalidImage", err)
	}
}

func TestUploadLimiter(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := newUploadLimiter(3, time.Minute)
	l.now = func() time.Time { return now }
	a, b := uuid.New(), uuid.New()
	for range 3 {
		if !l.Allow(a) {
			t.Fatal("bajo el límite")
		}
	}
	if l.Allow(a) {
		t.Fatal("sobre el límite")
	}
	if !l.Allow(b) {
		t.Fatal("otro local tiene su propio cupo")
	}
	now = now.Add(61 * time.Second)
	if !l.Allow(a) {
		t.Fatal("tras la ventana")
	}
}

func TestAcquireDecodeBusy(t *testing.T) {
	var releases []func()
	for range maxConcurrentDecodes {
		r, err := acquireDecode(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := acquireDecode(ctx); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	for _, r := range releases {
		r()
	}
	r, err := acquireDecode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r()
}
