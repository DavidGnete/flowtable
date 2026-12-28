package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"pedidos-qr/backend/internal/platform/httpx"
)

// Fotos de eventos (contracts.md N2.4). Las sube la persona dueña del
// evento desde /api/me/events; se guardan con la misma validación que Save
// (tipo real por los bytes, tamaño, píxeles, recodificación a JPEG sin
// metadatos) en events/<eventID>/<uuid>.jpg y se sirven en
// GET /api/public/images/events/... igual que las de los locales.

// eventKey es la forma de llave de las fotos de eventos.
var eventKey = regexp.MustCompile(`^events/(` + uuidRe + `)/` + uuidRe + `\.jpg$`)

// ValidEventKey dice si key tiene la forma events/<uuid>/<uuid>.jpg.
func ValidEventKey(key string) bool { return eventKey.MatchString(key) }

// validPublicKey son las llaves que sirve GET /images/*: las de los locales
// y las de los eventos. Las capturas de pago (private/...) nunca.
func validPublicKey(key string) bool { return ValidStoreKey(key) || ValidEventKey(key) }

// maxPersonUploadsPerMinute: fotos por persona y por minuto en /me.
const maxPersonUploadsPerMinute = 30

// MaxAltRunes es el largo máximo del texto alternativo de una foto.
const MaxAltRunes = 140

// AllowPersonUpload registra una subida de la persona (lugares y eventos de
// /me) si no superó su cupo por minuto. Es un cupo aparte del de los
// locales del panel.
func (s *Store) AllowPersonUpload(personID uuid.UUID) bool {
	return s.personUploads.Allow(personID)
}

// SaveEventImage valida, recodifica y guarda una foto del evento eventID.
// Espera un cupo de decodificación (ErrBusy si no llega a tiempo). Errores:
// ErrInvalidImage, ErrImageTooBig, ErrBusy.
func (s *Store) SaveEventImage(ctx context.Context, eventID uuid.UUID, data []byte) (string, error) {
	if eventID == uuid.Nil {
		return "", errors.New("media: event id is required")
	}
	waitCtx, cancel := context.WithTimeout(ctx, s.decodeWait)
	release, err := acquireDecode(waitCtx)
	cancel()
	if err != nil {
		return "", err
	}
	out, err := Reencode(data)
	release()
	if err != nil {
		return "", err
	}
	key := "events/" + eventID.String() + "/" + uuid.NewString() + ".jpg"
	if err := s.writeFile(key, out); err != nil {
		return "", err
	}
	return key, nil
}

// RemoveEventImage borra el archivo de una foto de evento. Si no existe no
// es error. Solo acepta llaves events/<eventID>/<uuid>.jpg de ese evento.
func (s *Store) RemoveEventImage(eventID uuid.UUID, key string) error {
	m := eventKey.FindStringSubmatch(key)
	if m == nil || m[1] != eventID.String() {
		return fmt.Errorf("media: not an image of this event")
	}
	path := s.path(key)
	if rel, err := filepath.Rel(s.dir, path); err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("media: key outside media dir")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("media remove: %w", err)
	}
	return nil
}

// Upload es lo que llega en un multipart de foto: el archivo ("file") y su
// texto alternativo opcional ("alt").
type Upload struct {
	Data []byte
	Alt  string
}

// errAltTooLong: el texto alternativo pasa de MaxAltRunes.
var errAltTooLong = errors.New("media: alt too long")

// ReadUpload lee un multipart con "file" y "alt" (opcional) sin pasar por
// disco, con el mismo tope de tamaño que el panel. Si falla, ya respondió
// el error HTTP y devuelve false.
func ReadUpload(w http.ResponseWriter, r *http.Request) (Upload, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+64<<10)
	up, err := readUploadParts(r)
	var tooBig *http.MaxBytesError
	switch {
	case err == nil:
		return up, true
	case errors.Is(err, ErrTooLarge) || errors.As(err, &tooBig):
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "IMAGE_TOO_LARGE", "La foto pesa más de 5 MB. Elige una más liviana.")
	case errors.Is(err, errAltTooLong):
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, httpx.ErrorBody{Error: httpx.ErrorDetail{
			Code: "VALIDATION_ERROR", Message: "El texto de la foto puede tener hasta 140 caracteres.",
			Details: map[string]any{"field": "alt"},
		}})
	default:
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "Adjunta la foto en el campo «file».")
	}
	return Upload{}, false
}

func readUploadParts(r *http.Request) (Upload, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return Upload{}, errMultipart
	}
	var up Upload
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Upload{}, err
		}
		switch part.FormName() {
		case "file":
			if up.Data != nil {
				_ = part.Close()
				continue
			}
			data, err := io.ReadAll(io.LimitReader(part, MaxUploadBytes+1))
			_ = part.Close()
			if err != nil {
				return Upload{}, err
			}
			if len(data) > MaxUploadBytes {
				return Upload{}, ErrTooLarge
			}
			up.Data = data
		case "alt":
			// Un poco más del máximo en bytes (4 por carácter) para medirlo.
			raw, err := io.ReadAll(io.LimitReader(part, MaxAltRunes*4+1))
			_ = part.Close()
			if err != nil {
				return Upload{}, err
			}
			alt := strings.TrimSpace(string(raw))
			if len(raw) > MaxAltRunes*4 || !utf8.ValidString(alt) || utf8.RuneCountInString(alt) > MaxAltRunes {
				return Upload{}, errAltTooLong
			}
			up.Alt = alt
		default:
			_ = part.Close()
		}
	}
	if len(up.Data) == 0 {
		return Upload{}, errNoFile
	}
	return up, nil
}

// WriteSaveError responde el error de SaveEventImage (o Save) como en el
// panel: 422 INVALID_IMAGE, 422 IMAGE_TOO_MANY_PIXELS, 503 BUSY o 500.
func WriteSaveError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	switch {
	case errors.Is(err, ErrInvalidImage):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "INVALID_IMAGE", "No pudimos leer la foto. Usa una imagen JPG, PNG o WebP.")
	case errors.Is(err, ErrImageTooBig):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "IMAGE_TOO_MANY_PIXELS", "La foto es demasiado grande. Usa una de máximo 24 megapíxeles.")
	case errors.Is(err, ErrBusy):
		w.Header().Set("Retry-After", "5")
		httpx.WriteError(w, http.StatusServiceUnavailable, "BUSY", "Estamos procesando muchas fotos. Intenta de nuevo en unos segundos.")
	default:
		log.ErrorContext(r.Context(), "save image", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "No pudimos guardar la foto. Intenta de nuevo.")
	}
}

// newPersonUploadLimiter es el cupo de subidas por persona.
func newPersonUploadLimiter() *uploadLimiter {
	return newUploadLimiter(maxPersonUploadsPerMinute, time.Minute)
}
