// Package media guarda y sirve las fotos que sube el dueño. Dueño: owner-backend.
package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // registra el decodificador PNG en image.Decode
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registra el decodificador WebP en image.Decode

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/platform/httpx"
)

// Límites de las imágenes.
const (
	// MaxUploadBytes es el tamaño máximo del archivo subido.
	MaxUploadBytes = 5 << 20
	// MaxSide es el lado mayor, en píxeles, de la imagen guardada.
	MaxSide = 1200
	// maxPixels evita "bombas" de descompresión: una imagen pequeña en bytes
	// que ocupa gigas al decodificarla (hallazgo M2). 24 MP alcanza para las
	// fotos de cualquier celular.
	maxPixels = 24_000_000
	// maxDecodeBytes es la memoria máxima de la imagen decodificada, según
	// su modelo de color (una de 16 bits por canal ocupa el doble).
	maxDecodeBytes = maxPixels * 4
	jpegQuality    = 82
)

const uuidRe = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

// storeKey es la única forma de llave que este paquete sirve y guarda:
// stores/<storeID>/<uuid>.jpg. Cumple también la regla de frontend/lib/images.ts.
var storeKey = regexp.MustCompile(`^stores/(` + uuidRe + `)/` + uuidRe + `\.jpg$`)

// demoKey son las imágenes de la demo, servidas por el frontend (public/images).
var demoKey = regexp.MustCompile(`^demo/[a-z0-9][a-z0-9_-]*\.(svg|jpg|jpeg|png|webp)$`)

// ValidStoreKey dice si key tiene la forma stores/<uuid>/<uuid>.jpg.
func ValidStoreKey(key string) bool { return storeKey.MatchString(key) }

// KeyAllowedFor dice si un producto del local storeID puede usar key: una
// imagen subida por ese mismo local o una imagen de la demo.
func KeyAllowedFor(key string, storeID uuid.UUID) bool {
	if demoKey.MatchString(key) {
		return true
	}
	m := storeKey.FindStringSubmatch(key)
	return m != nil && m[1] == storeID.String()
}

// Store guarda las imágenes en una carpeta local (volumen de Docker).
// En AWS se reemplazará por S3 sin cambiar las rutas.
type Store struct {
	dir string
	// uploads limita las subidas por local y por minuto (M2).
	uploads *uploadLimiter
	// proofUploads limita las capturas de pago por local y por minuto
	// (SaveProof, contracts.md §6.4).
	proofUploads *uploadLimiter
	// personUploads limita las fotos de lugares y eventos por persona y
	// por minuto en /api/me (AllowPersonUpload).
	personUploads *uploadLimiter
	// decodeWait es cuánto espera una subida por un cupo de decodificación
	// antes de responder 503 BUSY.
	decodeWait time.Duration
}

// NewStore crea la carpeta si no existe.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("media dir: %w", err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("media dir: %w", err)
	}
	return &Store{
		dir:           abs,
		uploads:       newUploadLimiter(maxUploadsPerMinute, time.Minute),
		proofUploads:  newUploadLimiter(maxProofUploadsPerMinute, time.Minute),
		personUploads: newPersonUploadLimiter(),
		decodeWait:    defaultDecodeWait,
	}, nil
}

// imageCacheControl es el Cache-Control de las fotos stores/… y events/….
const imageCacheControl = "public, max-age=3600"

// ErrInvalidImage indica que los bytes no son una imagen JPEG, PNG o WebP
// que se pueda decodificar.
var ErrInvalidImage = errors.New("media: invalid image")

// Save valida, recodifica y guarda una imagen del local. Devuelve su llave.
func (s *Store) Save(storeID uuid.UUID, data []byte) (string, error) {
	out, err := Reencode(data)
	if err != nil {
		return "", err
	}
	key := "stores/" + storeID.String() + "/" + uuid.NewString() + ".jpg"
	if err := s.writeFile(key, out); err != nil {
		return "", err
	}
	return key, nil
}

// writeFile guarda data en la llave (armada por este paquete). Se escribe en
// un temporal y se renombra: nunca se sirve ni se lee un archivo a medias.
func (s *Store) writeFile(key string, data []byte) error {
	path := s.path(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("media mkdir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".upload-*")
	if err != nil {
		return fmt.Errorf("media temp: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("media write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("media close: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("media rename: %w", err)
	}
	return nil
}

// path arma la ruta de una llave ya validada (ValidStoreKey).
func (s *Store) path(key string) string {
	return filepath.Join(s.dir, filepath.FromSlash(key))
}

// Reencode comprueba el tipo real por los bytes (no por la extensión),
// decodifica, reduce a MaxSide y recodifica como JPEG. Al recodificar se
// pierden metadatos y cualquier contenido escondido.
func Reencode(data []byte) ([]byte, error) {
	img, err := decodeScaled(data, MaxSide)
	if err != nil {
		return nil, err
	}
	return encodeJPEG(img)
}

// decodeScaled valida el tipo real y el tamaño, decodifica, reduce a
// maxSide sobre fondo blanco y aplica el giro EXIF.
func decodeScaled(data []byte, maxSide int) (image.Image, error) {
	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return nil, ErrInvalidImage
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrInvalidImage
	}
	if !fitsMemory(cfg) {
		return nil, ErrImageTooBig
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInvalidImage
	}

	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxSide || h > maxSide {
		if w >= h {
			h = max(1, h*maxSide/w)
			w = maxSide
		} else {
			w = max(1, w*maxSide/h)
			h = maxSide
		}
	}
	// Fondo blanco: JPEG no tiene transparencia (un PNG transparente no queda negro).
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)

	// Las fotos de celular traen el giro en EXIF: se aplica (sobre la imagen
	// ya reducida, que es más rápido) porque los metadatos no se conservan.
	return orient(dst, jpegOrientation(data)), nil
}

// encodeJPEG codifica como JPEG, sin metadatos.
func encodeJPEG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("media encode: %w", err)
	}
	return buf.Bytes(), nil
}

// PanelRoutes registra, dentro de /api/panel (ya pasan por auth.Panel):
//
//	POST /images
func PanelRoutes(r chi.Router, s *Store, log *slog.Logger) {
	r.Post("/images", s.upload(log))
}

// PublicRoutes registra, dentro de /api/public:
//
//	GET /images/*   (llaves stores/<storeID>/<uuid>.jpg y events/<eventID>/<uuid>.jpg)
func PublicRoutes(r chi.Router, s *Store, log *slog.Logger) {
	r.Get("/images/*", s.serve(log))
}

func (s *Store) upload(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := auth.FromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
			return
		}
		if !s.uploads.Allow(id.StoreID) {
			w.Header().Set("Retry-After", "60")
			httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Subiste muchas fotos seguidas. Espera un minuto e intenta de nuevo.")
			return
		}
		// Margen para los encabezados del multipart; el archivo se mide aparte.
		r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+64<<10)
		data, err := readFilePart(r)
		var tooBig *http.MaxBytesError
		switch {
		case errors.Is(err, ErrTooLarge) || errors.As(err, &tooBig):
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "IMAGE_TOO_LARGE", "La foto pesa más de 5 MB. Elige una más liviana.")
			return
		case err != nil:
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Adjunta la foto en el campo «file».")
			return
		}
		// Semáforo global: pocas decodificaciones a la vez (M2).
		waitCtx, cancel := context.WithTimeout(r.Context(), s.decodeWait)
		release, err := acquireDecode(waitCtx)
		cancel()
		if err != nil {
			w.Header().Set("Retry-After", "5")
			httpx.WriteError(w, http.StatusServiceUnavailable, "BUSY", "Estamos procesando muchas fotos. Intenta de nuevo en unos segundos.")
			return
		}
		key, err := s.Save(id.StoreID, data)
		release()
		if errors.Is(err, ErrImageTooBig) {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "IMAGE_TOO_MANY_PIXELS", "La foto es demasiado grande. Usa una de máximo 24 megapíxeles.")
			return
		}
		if errors.Is(err, ErrInvalidImage) {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "INVALID_IMAGE", "No pudimos leer la foto. Usa una imagen JPG, PNG o WebP.")
			return
		}
		if err != nil {
			log.ErrorContext(r.Context(), "save image", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "No pudimos guardar la foto. Intenta de nuevo.")
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]string{"imageKey": key})
	}
}

var (
	errNoFile    = errors.New("media: missing file part")
	errMultipart = errors.New("media: not multipart")
)

// readFilePart lee el campo "file" del multipart sin pasar por disco.
func readFilePart(r *http.Request) ([]byte, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, errMultipart
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, errNoFile
		}
		if err != nil {
			return nil, err
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, MaxUploadBytes+1))
		_ = part.Close()
		if err != nil {
			return nil, err
		}
		if len(data) > MaxUploadBytes {
			return nil, ErrTooLarge
		}
		if len(data) == 0 {
			return nil, errNoFile
		}
		return data, nil
	}
}

func (s *Store) serve(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := chi.URLParam(r, "*")
		// Las regex solo admiten stores/<uuid>/<uuid>.jpg y
		// events/<uuid>/<uuid>.jpg: sin "..", sin barras extra ni caracteres
		// raros. La ruta nunca sale de s.dir.
		if !validPublicKey(key) {
			writeNotFound(w)
			return
		}
		path := s.path(key)
		if rel, err := filepath.Rel(s.dir, path); err != nil || strings.HasPrefix(rel, "..") {
			writeNotFound(w)
			return
		}
		f, err := os.Open(path) // #nosec G304 -- llave validada con regex estricta y dentro de s.dir
		if errors.Is(err, os.ErrNotExist) {
			writeNotFound(w)
			return
		}
		if err != nil {
			log.ErrorContext(r.Context(), "open image", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "No pudimos cargar la imagen.")
			return
		}
		defer func() { _ = f.Close() }()
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			writeNotFound(w)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Una hora, no "immutable": al eliminar un lugar o evento sus fotos se
		// borran y no deben quedar guardadas por un año (contracts.md N2.8).
		w.Header().Set("Cache-Control", imageCacheControl)
		w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, f)
		}
	}
}

func writeNotFound(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusNotFound, "IMAGE_NOT_FOUND", "La imagen no existe.")
}
