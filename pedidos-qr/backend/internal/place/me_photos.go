package place

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/place/placedb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/platform/text"
)

// Fotos del lugar (contracts.md N2.3): mínimo 1 para publicar y máximo
// limits.photos (nunca más de MaxPhotos), aplicado en el servidor. Los
// archivos los guarda y borra media (SavePlaceImage y RemovePlaceImage),
// con el cupo de decodificación compartido de toda la API.

func (h *meHandler) uploadPhoto(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	id, err := ownedPlaceID(ctx, h.pool, p.UserID, chi.URLParam(r, "slug"))
	if err != nil {
		h.fail(w, r, "upload photo", err)
		return
	}
	// Antes de leer y decodificar nada: si ya está lleno, 409.
	err = db.WithTenant(ctx, h.pool, id, func(tx pgx.Tx) error {
		return checkPhotoRoom(ctx, placedb.New(tx), id)
	})
	if err != nil {
		h.fail(w, r, "upload photo", err)
		return
	}
	if !h.media.AllowPersonUpload(p.UserID) {
		w.Header().Set("Retry-After", "60")
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Subiste muchas fotos seguidas. Espera un minuto e intenta de nuevo.")
		return
	}
	up, ok := media.ReadUpload(w, r) // ya responde 413, 400 o 422 (alt)
	if !ok {
		return
	}
	alt, ok := text.Line(up.Alt, 0, maxAltRunes)
	if !ok {
		h.fail(w, r, "", invalidField("alt", "El texto alternativo puede tener máximo 140 caracteres."))
		return
	}
	key, err := h.media.SavePlaceImage(ctx, id, up.Data)
	if err != nil {
		media.WriteSaveError(w, r, h.log, err)
		return
	}

	saved := h.mutate(w, r, http.StatusCreated, "insert place photo", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, _ placedb.LockOwnedPlaceRow) error {
		// Con la fila bloqueada: dos subidas a la vez no pasan del tope.
		if err := checkPhotoRoom(ctx, q, id); err != nil {
			return err
		}
		if _, err := q.InsertPlacePhoto(ctx, placedb.InsertPlacePhotoParams{StoreID: id, ImageKey: key, Alt: alt}); err != nil {
			return fmt.Errorf("insert photo: %w", err)
		}
		return nil
	})
	if !saved {
		// Rechazada (por ejemplo, otra subida llenó el tope): el archivo sobra.
		h.removeImage(r, id, key)
	}
}

// removeImage borra el archivo de una foto del lugar. Las llaves que no son
// stores/<id>/… (las ilustraciones demo/… del seed) no tienen archivo propio.
func (h *meHandler) removeImage(r *http.Request, storeID uuid.UUID, key string) {
	if !strings.HasPrefix(key, "stores/") {
		return
	}
	if err := h.media.RemovePlaceImage(storeID, key); err != nil {
		h.log.ErrorContext(r.Context(), "remove place image", "error", err)
	}
}

// checkPhotoRoom responde PHOTO_LIMIT si el lugar ya tiene todas sus fotos.
func checkPhotoRoom(ctx context.Context, q *placedb.Queries, id uuid.UUID) error {
	row, err := q.GetEditablePlace(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errPlaceNotFound
	}
	if err != nil {
		return fmt.Errorf("get place: %w", err)
	}
	n, err := q.CountPlacePhotos(ctx, id)
	if err != nil {
		return fmt.Errorf("count photos: %w", err)
	}
	if limit := PhotoLimit(row.Limits); int(n) >= limit {
		return errPhotoLimit(limit)
	}
	return nil
}

func (h *meHandler) patchPhoto(w http.ResponseWriter, r *http.Request) {
	photoID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, "", errPhotoMissing)
		return
	}
	var in struct {
		Alt *string `json:"alt"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Alt == nil {
		h.fail(w, r, "", invalidField("alt", "Escribe el texto alternativo de la foto."))
		return
	}
	alt, ok := text.Line(*in.Alt, 0, maxAltRunes)
	if !ok {
		h.fail(w, r, "", invalidField("alt", "El texto alternativo puede tener máximo 140 caracteres."))
		return
	}
	h.mutate(w, r, http.StatusOK, "update photo alt", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, _ placedb.LockOwnedPlaceRow) error {
		n, err := q.UpdatePlacePhotoAlt(ctx, placedb.UpdatePlacePhotoAltParams{ID: photoID, StoreID: id, Alt: alt})
		if err != nil {
			return fmt.Errorf("update alt: %w", err)
		}
		if n == 0 {
			return errPhotoMissing
		}
		return nil
	})
}

func (h *meHandler) orderPhotos(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	badIDs := invalidField("ids", "Envía todas las fotos del lugar, cada una una vez.")
	h.mutate(w, r, http.StatusOK, "order photos", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, _ placedb.LockOwnedPlaceRow) error {
		current, err := q.ListEditablePhotos(ctx, id)
		if err != nil {
			return fmt.Errorf("list photos: %w", err)
		}
		if len(in.IDs) != len(current) {
			return badIDs
		}
		have := make(map[uuid.UUID]bool, len(current))
		for _, p := range current {
			have[p.ID] = true
		}
		for i, pid := range in.IDs {
			if !have[pid] {
				return badIDs // no es del lugar o viene repetida
			}
			delete(have, pid)
			if _, err := q.SetPlacePhotoPosition(ctx, placedb.SetPlacePhotoPositionParams{
				ID: pid, StoreID: id, Position: int32(i + 1), // #nosec G115 -- a lo sumo len(current) fotos
			}); err != nil {
				return fmt.Errorf("set position: %w", err)
			}
		}
		return nil
	})
}

func (h *meHandler) deletePhoto(w http.ResponseWriter, r *http.Request) {
	photoID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, "", errPhotoMissing)
		return
	}
	var storeID uuid.UUID
	var key string
	deleted := h.mutate(w, r, http.StatusOK, "delete photo", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, locked placedb.LockOwnedPlaceRow) error {
		var err error
		key, err = q.DeletePlacePhoto(ctx, placedb.DeletePlacePhotoParams{ID: photoID, StoreID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errPhotoMissing
		}
		if err != nil {
			return fmt.Errorf("delete photo: %w", err)
		}
		if locked.Status == "published" {
			left, err := q.CountPlacePhotos(ctx, id)
			if err != nil {
				return fmt.Errorf("count photos: %w", err)
			}
			if left == 0 {
				return errLastPhoto // la transacción se deshace: la foto sigue ahí
			}
		}
		storeID = id
		return nil
	})
	if deleted {
		// Solo después de confirmar: si algo falla antes, la foto sigue entera.
		h.removeImage(r, storeID, key)
	}
}
