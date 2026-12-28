package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// Fotos de lugares (contracts.md N2.3). Las sube la persona dueña del lugar
// desde /api/me/places. Son llaves stores/<storeID>/<uuid>.jpg, como las del
// panel del menú (mismas reglas al servirlas), pero se guardan pasando por
// el cupo de decodificación compartido y se pueden borrar al quitar la foto.

// SavePlaceImage valida, recodifica y guarda una foto del lugar storeID con
// la misma validación que Save. Espera un cupo de decodificación (ErrBusy si
// no llega a tiempo). Errores: ErrInvalidImage, ErrImageTooBig, ErrBusy.
func (s *Store) SavePlaceImage(ctx context.Context, storeID uuid.UUID, data []byte) (string, error) {
	if storeID == uuid.Nil {
		return "", errors.New("media: store id is required")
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
	key := "stores/" + storeID.String() + "/" + uuid.NewString() + ".jpg"
	if err := s.writeFile(key, out); err != nil {
		return "", err
	}
	return key, nil
}

// RemovePlaceImage borra el archivo de una foto del lugar. Si no existe no
// es error. Solo acepta llaves stores/<storeID>/<uuid>.jpg de ese lugar.
func (s *Store) RemovePlaceImage(storeID uuid.UUID, key string) error {
	m := storeKey.FindStringSubmatch(key)
	if m == nil || m[1] != storeID.String() {
		return fmt.Errorf("media: not an image of this place")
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
