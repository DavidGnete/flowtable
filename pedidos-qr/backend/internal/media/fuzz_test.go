package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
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
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Pruebas fuzz de media (qa-fuzz): decodificar y recodificar bytes
// arbitrarios sin pánico, sin bloqueos y con los topes de píxeles; leer la
// orientación EXIF; y validar llaves y rutas sin salir de la carpeta base.

// perInputLimit es el tiempo máximo de una entrada.
const perInputLimit = 20 * time.Second

func pngOf(w, h int, m color.Model) []byte {
	var img image.Image
	switch m {
	case color.Gray16Model:
		img = image.NewGray16(image.Rect(0, 0, w, h))
	case color.GrayModel:
		img = image.NewGray(image.Rect(0, 0, w, h))
	default:
		img = image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func jpegOf(w, h int) []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil)
	return b.Bytes()
}

// withExif inserta un APP1 Exif con la orientación o después del SOI.
func withExif(j []byte, o uint16, little bool) []byte {
	var bo binary.AppendByteOrder = binary.BigEndian
	tiff := []byte("MM\x00\x2a")
	if little {
		bo = binary.LittleEndian
		tiff = []byte("II\x2a\x00")
	}
	tiff = bo.AppendUint32(tiff, 8)
	tiff = bo.AppendUint16(tiff, 1)
	tiff = bo.AppendUint16(tiff, 0x0112)
	tiff = bo.AppendUint16(tiff, 3)
	tiff = bo.AppendUint32(tiff, 1)
	tiff = bo.AppendUint16(tiff, o)
	tiff = append(tiff, 0, 0)
	tiff = bo.AppendUint32(tiff, 0)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1}
	app1 = binary.BigEndian.AppendUint16(app1, uint16(len(seg)+2)) // #nosec G115 -- pequeño
	app1 = append(app1, seg...)
	out := append([]byte{}, j[:2]...)
	out = append(out, app1...)
	return append(out, j[2:]...)
}

// pngHeader es un PNG que solo declara su tamaño (bomba de descompresión).
func fuzzPNGHeader(w, h uint32, depth, colorType byte) []byte {
	chunk := func(typ string, data []byte) []byte {
		c := binary.BigEndian.AppendUint32(nil, uint32(len(data))) // #nosec G115 -- pequeño
		body := append([]byte(typ), data...)
		c = append(c, body...)
		return binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE(body))
	}
	ihdr := binary.BigEndian.AppendUint32(nil, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	ihdr = append(ihdr, depth, colorType, 0, 0, 0)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = append(out, chunk("IHDR", ihdr)...)
	out = append(out, chunk("IDAT", []byte{0x78, 0x9c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01})...)
	return append(out, chunk("IEND", nil)...)
}

func FuzzReencode(f *testing.F) {
	f.Add(pngOf(3, 2, color.NRGBAModel))
	f.Add(pngOf(1300, 1, color.GrayModel))
	f.Add(pngOf(2, 1500, color.Gray16Model))
	f.Add(jpegOf(4, 3))
	f.Add(withExif(jpegOf(5, 2), 6, false))
	f.Add(withExif(jpegOf(1210, 3), 8, true))
	f.Add(fuzzPNGHeader(4800, 5000, 8, 6))   // 24 MP RGBA: justo en el tope
	f.Add(fuzzPNGHeader(4899, 4899, 8, 6))   // 24,0002 MP: se pasa
	f.Add(fuzzPNGHeader(1<<30, 1<<30, 8, 2)) // absurdo
	f.Add(fuzzPNGHeader(6000, 4000, 16, 6))  // 16 bits por canal
	f.Add([]byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00"))
	f.Add([]byte("RIFF\xff\xff\xff\xffWEBPVP8 \xff\xff\xff\xff"))
	f.Add([]byte("GIF89a\x01\x00\x01\x00"))
	f.Add([]byte("<svg xmlns='http://www.w3.org/2000/svg'/>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		type result struct {
			out   []byte
			err   error
			proof image.Image
			perr  error
		}
		done := make(chan result, 1)
		go func() {
			var r result
			r.out, r.err = Reencode(data)
			if r.err == nil {
				r.proof, r.perr = decodeScaled(data, ProofMaxSide)
				if r.perr == nil {
					_ = dHash(r.proof)
				}
			}
			done <- r
		}()
		var r result
		select {
		case r = <-done:
		case <-time.After(perInputLimit):
			t.Fatalf("Reencode tardó más de %v con %d bytes", perInputLimit, len(data))
		}
		if r.err != nil {
			if !errors.Is(r.err, ErrInvalidImage) && !errors.Is(r.err, ErrImageTooBig) {
				t.Fatalf("Reencode devolvió un error inesperado: %v", r.err)
			}
			return
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(r.out))
		if err != nil || format != "jpeg" {
			t.Fatalf("la salida no es un JPEG: %v (%s)", err, format)
		}
		if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxSide || cfg.Height > MaxSide {
			t.Fatalf("salida de %dx%d", cfg.Width, cfg.Height)
		}
		if jpegOrientation(r.out) != 1 {
			t.Fatal("la salida conserva EXIF")
		}
		if r.perr != nil {
			t.Fatalf("decodeScaled falló con una imagen que Reencode aceptó: %v", r.perr)
		}
		if b := r.proof.Bounds(); b.Dx() > ProofMaxSide || b.Dy() > ProofMaxSide || b.Dx() < 1 || b.Dy() < 1 {
			t.Fatalf("comprobante de %dx%d", b.Dx(), b.Dy())
		}
	})
}

func FuzzJPEGOrientation(f *testing.F) {
	j := jpegOf(2, 2)
	for o := uint16(0); o <= 9; o++ {
		f.Add(withExif(j, o, o%2 == 0))
	}
	f.Add([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x01})
	f.Add([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF, 'E', 'x', 'i', 'f', 0, 0})
	f.Add(append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x16}, []byte("Exif\x00\x00II\x2a\x00\xff\xff\xff\x7f\x00\x00\x00\x00")...))
	f.Fuzz(func(t *testing.T, data []byte) {
		if o := jpegOrientation(data); o < 1 || o > 8 {
			t.Fatalf("jpegOrientation = %d", o)
		}
		if len(data) > 6 {
			if o := exifOrientation(data[6:]); o < 1 || o > 8 {
				t.Fatalf("exifOrientation = %d", o)
			}
		}
	})
}

// keyFixture es una carpeta de media con archivos públicos y privados, y un
// secreto fuera de la carpeta.
type keyFixture struct {
	store   *Store
	handler http.Handler
	public  map[string]bool // contenidos que sí se pueden servir
	private []string        // contenidos que nunca se sirven
	storeID uuid.UUID
}

func newKeyFixture(f *testing.F) *keyFixture {
	root := f.TempDir()
	s, err := NewStore(filepath.Join(root, "media"))
	if err != nil {
		f.Fatal(err)
	}
	a, b := "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	put := func(path, content string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			f.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			f.Fatal(err)
		}
	}
	put(s.path("stores/"+a+"/"+b+".jpg"), "PUBLIC-STORE")
	put(s.path("events/"+a+"/"+b+".jpg"), "PUBLIC-EVENT")
	put(s.path("private/proofs/"+a+"/"+b+".jpg"), "PRIVATE-PROOF")
	put(filepath.Join(root, "secret.jpg"), "PRIVATE-OUTSIDE")
	put(filepath.Join(root, "stores", a, b+".jpg"), "PRIVATE-OUTSIDE-STORE")
	r := chi.NewRouter()
	PublicRoutes(r, s, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return &keyFixture{
		store: s, handler: r, storeID: uuid.MustParse(a),
		public:  map[string]bool{"PUBLIC-STORE": true, "PUBLIC-EVENT": true},
		private: []string{"PRIVATE-PROOF", "PRIVATE-OUTSIDE", "PRIVATE-OUTSIDE-STORE"},
	}
}

func FuzzImageKeys(f *testing.F) {
	fx := newKeyFixture(f)
	a, b := "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	for _, k := range []string{
		"stores/" + a + "/" + b + ".jpg", "events/" + a + "/" + b + ".jpg",
		"private/proofs/" + a + "/" + b + ".jpg", "../secret.jpg", "stores/../../secret.jpg",
		"stores/" + a + "/../../private/proofs/" + a + "/" + b + ".jpg",
		"stores\\" + a + "\\" + b + ".jpg", "stores/" + a + "/" + b + ".jpg\n",
		"stores/" + strings.ToUpper(a) + "/" + b + ".jpg", "stores/" + a + "/" + b + ".JPG",
		"stores/" + a + "/" + b + ".jpg:stream", "stores/" + a + "//" + b + ".jpg",
		"demo/arepa.jpg", "demo/../x.png", "demo/a.svg\x00", "C:/Windows/win.ini", "//server/share/x.jpg",
		"stores/" + a + "/" + b + ".jpg/.", "%2e%2e/secret.jpg",
	} {
		f.Add(k)
	}
	f.Fuzz(func(t *testing.T, key string) {
		accepted := map[string]bool{
			"store": ValidStoreKey(key), "event": ValidEventKey(key),
			"demo": demoKey.MatchString(key), "proof": proofKey.MatchString(key),
			"public": validPublicKey(key), "allowed": KeyAllowedFor(key, fx.storeID),
		}
		anyOK := false
		for _, v := range accepted {
			anyOK = anyOK || v
		}
		if anyOK {
			if strings.Contains(key, "..") || strings.ContainsAny(key, "\\:\x00\n\r") || strings.HasPrefix(key, "/") {
				t.Fatalf("llave aceptada con forma peligrosa: %q %v", key, accepted)
			}
			p := fx.store.path(key)
			if rel, err := filepath.Rel(fx.store.dir, p); err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
				t.Fatalf("la llave %q sale de la carpeta base: %q", key, p)
			}
		}
		if accepted["allowed"] && !accepted["demo"] {
			m := storeKey.FindStringSubmatch(key)
			if m == nil || m[1] != fx.storeID.String() {
				t.Fatalf("KeyAllowedFor aceptó %q de otro local", key)
			}
		}
		if _, owner, err := fx.store.proofPath(key); err == nil {
			if !accepted["proof"] || !strings.Contains(key, owner) {
				t.Fatalf("proofPath aceptó %q", key)
			}
		}

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/images/x", nil)
		req.URL.Path = "/images/" + key
		req.URL.RawPath = ""
		rec := httptest.NewRecorder()
		fx.handler.ServeHTTP(rec, req)
		body := rec.Body.String()
		for _, secret := range fx.private {
			if strings.Contains(body, secret) {
				t.Fatalf("GET /images/%q sirvió %s", key, secret)
			}
		}
		if rec.Code == http.StatusOK {
			if !accepted["public"] || !fx.public[body] {
				t.Fatalf("GET /images/%q respondió 200 con %q", key, body)
			}
		}
	})
}
