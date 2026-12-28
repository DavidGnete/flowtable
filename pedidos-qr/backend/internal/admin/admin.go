// Package admin es la administración de la plataforma (/admin): ocultar,
// reactivar o eliminar lugares y eventos, y activar el menú digital.
// Contrato: .claude/skills/plataforma/contracts.md, N2.5.
//
// Se publica sin aprobación; un administrador modera después. Cada acción se
// guarda en admin_actions en la misma transacción que el cambio. Los lugares
// viven en stores (sin RLS): solo se tocan los de la plataforma (con ciudad).
// Los eventos se leen y cambian con db.WithPerson(..., isAdmin=true).
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/admin/admindb"
	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/platform/text"
)

// Tipos de objetivo y acciones, como en admin_actions.
const (
	KindPlace = "place"
	KindEvent = "event"

	ActionHide    = "hide"
	ActionUnhide  = "unhide"
	ActionDelete  = "delete"
	ActionMenuOn  = "menu_on"
	ActionMenuOff = "menu_off"
)

const (
	maxReason      = 300 // admin_actions.reason y moderation_note
	maxQuery       = 100
	listDefault    = 50
	listMax        = 100
	maxOffset      = 100_000
	actionsDefault = 50
	actionsMax     = 200
	maxJSONBody    = 16 << 10
)

// CityRef es la ciudad del lugar o evento.
type CityRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Photo es la primera foto (llave de imagen y texto alternativo).
type Photo struct {
	Key string `json:"key"`
	Alt string `json:"alt"`
}

// Item es una fila de /admin/items. supportsMenu solo va en lugares, y
// menuEnabled solo si el tipo del lugar admite menú (place_types.supports_menu).
type Item struct {
	Kind           string     `json:"kind"`
	ID             uuid.UUID  `json:"id"`
	Slug           string     `json:"slug"`
	Name           string     `json:"name"`
	City           CityRef    `json:"city"`
	Status         string     `json:"status"`
	Deleted        bool       `json:"deleted"`
	ModerationNote string     `json:"moderationNote"`
	OwnerName      string     `json:"ownerName"`
	SupportsMenu   *bool      `json:"supportsMenu,omitempty"`
	MenuEnabled    *bool      `json:"menuEnabled,omitempty"`
	Photo          *Photo     `json:"photo"`
	PublicPath     string     `json:"publicPath"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	PublishedAt    *time.Time `json:"publishedAt"`
}

// Action es una fila del registro (/admin/actions).
type Action struct {
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind"`
	TargetID   uuid.UUID `json:"targetId"`
	TargetName string    `json:"targetName"`
	PublicPath string    `json:"publicPath"`
	Action     string    `json:"action"`
	Reason     string    `json:"reason"`
	AdminName  string    `json:"adminName"`
	CreatedAt  time.Time `json:"createdAt"`
}

var (
	errNotFound  = errors.New("admin: target not found")
	errNotHidden = errors.New("admin: target is not hidden")
	errNoMenu    = errors.New("admin: place type has no digital menu")
)

type handler struct {
	pool  *pgxpool.Pool
	log   *slog.Logger
	media *media.Store // para borrar los archivos de las fotos de lo eliminado; puede ser nil
}

// Routes registra las rutas de /admin. Quien llega aquí ya pasó por
// auth.Person y auth.Admin.
//
//	GET  /items?kind=place|event&status=&q=&deleted=false&limit=&offset=
//	GET  /actions?limit=
//	POST /places/{id}/hide|unhide|delete|menu
//	POST /events/{id}/hide|unhide|delete
//
// store guarda las fotos: al eliminar un lugar o evento, después del commit,
// se borran los archivos de sus fotos (contracts.md N2.8).
func Routes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger, store *media.Store) {
	h := &handler{pool: pool, log: log, media: store}
	r.Get("/items", h.items)
	r.Get("/actions", h.actions)
	for _, a := range []string{ActionHide, ActionUnhide, ActionDelete} {
		r.Post("/places/{id}/"+a, h.act(KindPlace, a))
		r.Post("/events/{id}/"+a, h.act(KindEvent, a))
	}
	r.Post("/places/{id}/menu", h.act(KindPlace, "menu"))
}

// ---- Listado ----

func (h *handler) items(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind == "" {
		kind = KindPlace
	}
	if kind != KindPlace && kind != KindEvent {
		badRequest(w, "kind debe ser place o event.")
		return
	}
	var status *admindb.PlaceStatus
	if s := q.Get("status"); s != "" {
		st := admindb.PlaceStatus(s)
		if !validStatus(st) {
			badRequest(w, "status no es un estado válido.")
			return
		}
		status = &st
	}
	var deleted bool
	switch q.Get("deleted") {
	case "", "false":
	case "true":
		deleted = true
	default:
		badRequest(w, "deleted debe ser true o false.")
		return
	}
	search := strings.TrimSpace(q.Get("q"))
	// httpx.ValidText además rechaza el NUL, que es UTF-8 válido pero la
	// base no acepta (antes terminaba en 500).
	if utf8.RuneCountInString(search) > maxQuery || !httpx.ValidText(search) {
		badRequest(w, "La búsqueda es demasiado larga o tiene caracteres no válidos.")
		return
	}
	limit, okL := intParam(q.Get("limit"), listDefault, 1, listMax)
	offset, okO := intParam(q.Get("offset"), 0, 0, maxOffset)
	if !okL || !okO {
		badRequest(w, "limit debe estar entre 1 y "+strconv.Itoa(listMax)+" y offset entre 0 y "+strconv.Itoa(maxOffset)+".")
		return
	}
	pattern := likePattern(search)

	var (
		out   []Item
		total int32
		err   error
	)
	if kind == KindPlace {
		out, total, err = h.listPlaces(r.Context(), admindb.ListPlacesParams{
			Status: status, Deleted: deleted, Pattern: pattern, RowLimit: limit, RowOffset: offset,
		})
	} else {
		out, total, err = h.listEvents(r.Context(), admin, admindb.ListEventsParams{
			Status: status, Deleted: deleted, Pattern: pattern, RowLimit: limit, RowOffset: offset,
		})
	}
	if err != nil {
		h.internal(w, r, "admin list", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

func (h *handler) listPlaces(ctx context.Context, p admindb.ListPlacesParams) ([]Item, int32, error) {
	out := []Item{}
	var total int32
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := admindb.New(tx)
		rows, err := q.ListPlaces(ctx, p)
		if err != nil {
			return err
		}
		total, err = q.CountPlaces(ctx, admindb.CountPlacesParams{Status: p.Status, Deleted: p.Deleted, Pattern: p.Pattern})
		if err != nil {
			return err
		}
		for _, row := range rows {
			it := placeItem(admindb.GetPlaceRow(row))
			if !it.Deleted {
				if it.Photo, err = placePhoto(ctx, tx, row.ID); err != nil {
					return err
				}
			}
			out = append(out, it)
		}
		return nil
	})
	return out, total, err
}

func (h *handler) listEvents(ctx context.Context, admin auth.PersonIdentity, p admindb.ListEventsParams) ([]Item, int32, error) {
	out := []Item{}
	var total int32
	err := db.WithPerson(ctx, h.pool, admin.UserID, true, func(tx pgx.Tx) error {
		q := admindb.New(tx)
		rows, err := q.ListEvents(ctx, p)
		if err != nil {
			return err
		}
		total, err = q.CountEvents(ctx, admindb.CountEventsParams{Status: p.Status, Deleted: p.Deleted, Pattern: p.Pattern})
		if err != nil {
			return err
		}
		for _, row := range rows {
			out = append(out, eventItem(admindb.GetEventRow(row)))
		}
		return nil
	})
	return out, total, err
}

// ---- Registro ----

func (h *handler) actions(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(w, r)
	if !ok {
		return
	}
	limit, okL := intParam(r.URL.Query().Get("limit"), actionsDefault, 1, actionsMax)
	if !okL {
		badRequest(w, "limit debe estar entre 1 y "+strconv.Itoa(actionsMax)+".")
		return
	}
	out := []Action{}
	err := db.WithPerson(r.Context(), h.pool, admin.UserID, true, func(tx pgx.Tx) error {
		rows, err := admindb.New(tx).ListActions(r.Context(), limit)
		if err != nil {
			return err
		}
		for _, a := range rows {
			path := ""
			if a.TargetCitySlug != "" && a.TargetSlug != "" {
				path = publicPath(a.TargetCitySlug, a.TargetSlug)
			}
			out = append(out, Action{
				ID: a.ID, Kind: a.TargetKind, TargetID: a.TargetID, TargetName: a.TargetName,
				PublicPath: path, Action: a.Action, Reason: a.Reason, AdminName: a.AdminName,
				CreatedAt: a.CreatedAt,
			})
		}
		return nil
	})
	if err != nil {
		h.internal(w, r, "admin actions", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"actions": out})
}

// ---- Acciones ----

// actionBody es el cuerpo de hide, delete ({reason}) y menu ({enabled}).
type actionBody struct {
	Reason  string `json:"reason"`
	Enabled *bool  `json:"enabled"`
}

// act atiende una acción sobre un lugar o evento. op es hide, unhide,
// delete o menu (solo lugares). Responde el Item ya cambiado.
func (h *handler) act(kind, op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		admin, ok := adminFrom(w, r)
		if !ok {
			return
		}
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			notFound(w, kind)
			return
		}
		action, reason := op, ""
		switch op {
		case ActionHide, ActionDelete:
			var body actionBody
			if !decodeJSON(w, r, &body) {
				return
			}
			if strings.TrimSpace(body.Reason) == "" {
				writeErrorDetails(w, http.StatusUnprocessableEntity, "REASON_REQUIRED",
					"Escribe el motivo.", map[string]any{"field": "reason"})
				return
			}
			var valid bool
			if reason, valid = text.Line(body.Reason, 1, maxReason); !valid {
				writeErrorDetails(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR",
					"El motivo puede tener hasta "+strconv.Itoa(maxReason)+" caracteres, en una línea y sin caracteres especiales.",
					map[string]any{"field": "reason"})
				return
			}
		case "menu":
			var body actionBody
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Enabled == nil {
				writeErrorDetails(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR",
					"Indica si el menú digital queda activo.", map[string]any{"field": "enabled"})
				return
			}
			action = ActionMenuOff
			if *body.Enabled {
				action = ActionMenuOn
			}
		}

		var item Item
		if kind == KindPlace {
			item, err = h.actOnPlace(r.Context(), admin, id, action, reason)
		} else {
			item, err = h.actOnEvent(r.Context(), admin, id, action, reason)
		}
		switch {
		case errors.Is(err, errNotFound):
			notFound(w, kind)
		case errors.Is(err, errNotHidden):
			httpx.WriteError(w, http.StatusConflict, "NOT_HIDDEN", "No está oculto: no hay nada que reactivar.")
		case errors.Is(err, errNoMenu):
			httpx.WriteError(w, http.StatusConflict, "MENU_NOT_SUPPORTED", "Este tipo de lugar no tiene menú digital.")
		case err != nil:
			h.internal(w, r, "admin action", err)
		default:
			h.log.InfoContext(r.Context(), "admin action",
				"admin", admin.UserID, "kind", kind, "target", id, "action", action)
			httpx.WriteJSON(w, http.StatusOK, item)
		}
	}
}

func (h *handler) actOnPlace(ctx context.Context, admin auth.PersonIdentity, id uuid.UUID, action, reason string) (Item, error) {
	var (
		item Item
		keys []string // fotos que se borran después del commit
	)
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := admindb.New(tx)
		cur, err := q.LockPlace(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && cur.Deleted) {
			return errNotFound
		}
		if err != nil {
			return fmt.Errorf("lock place: %w", err)
		}
		switch action {
		case ActionHide:
			err = q.SetPlaceModeration(ctx, admindb.SetPlaceModerationParams{ID: id, Status: admindb.PlaceStatusSuspended, Note: reason})
		case ActionUnhide:
			if cur.Status != admindb.PlaceStatusSuspended {
				return errNotHidden
			}
			err = q.SetPlaceModeration(ctx, admindb.SetPlaceModerationParams{ID: id, Status: admindb.PlaceStatusDraft, Note: ""})
		case ActionDelete:
			// También apaga el menú digital: sus QR dejan de atender.
			if err = q.DeletePlace(ctx, id); err == nil {
				keys, err = placePhotoKeys(ctx, tx, id)
			}
		case ActionMenuOn, ActionMenuOff:
			if !cur.SupportsMenu {
				return errNoMenu
			}
			err = q.SetPlaceMenu(ctx, admindb.SetPlaceMenuParams{ID: id, Enabled: action == ActionMenuOn})
		default:
			err = fmt.Errorf("acción desconocida %q", action)
		}
		if err != nil {
			return fmt.Errorf("place %s: %w", action, err)
		}
		if err := q.InsertAction(ctx, admindb.InsertActionParams{
			AdminUserID: admin.UserID, TargetKind: KindPlace, TargetID: id, Action: action, Reason: reason,
		}); err != nil {
			return fmt.Errorf("insert action: %w", err)
		}
		row, err := q.GetPlace(ctx, id)
		if err != nil {
			return fmt.Errorf("get place: %w", err)
		}
		item = placeItem(row)
		if !item.Deleted {
			item.Photo, err = placePhoto(ctx, tx, id)
		}
		return err
	})
	if err == nil {
		h.removeFiles(ctx, KindPlace, id, keys)
	}
	return item, err
}

func (h *handler) actOnEvent(ctx context.Context, admin auth.PersonIdentity, id uuid.UUID, action, reason string) (Item, error) {
	var (
		item Item
		keys []string // fotos que se borran después del commit
	)
	err := db.WithPerson(ctx, h.pool, admin.UserID, true, func(tx pgx.Tx) error {
		q := admindb.New(tx)
		cur, err := q.LockEvent(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && cur.Deleted) {
			return errNotFound
		}
		if err != nil {
			return fmt.Errorf("lock event: %w", err)
		}
		switch action {
		case ActionHide:
			err = q.SetEventModeration(ctx, admindb.SetEventModerationParams{ID: id, Status: admindb.PlaceStatusSuspended, Note: reason})
		case ActionUnhide:
			if cur.Status != admindb.PlaceStatusSuspended {
				return errNotHidden
			}
			err = q.SetEventModeration(ctx, admindb.SetEventModerationParams{ID: id, Status: admindb.PlaceStatusDraft, Note: ""})
		case ActionDelete:
			if err = q.DeleteEvent(ctx, id); err == nil {
				keys, err = q.EventPhotoKeys(ctx, id)
			}
		default:
			err = fmt.Errorf("acción desconocida %q", action)
		}
		if err != nil {
			return fmt.Errorf("event %s: %w", action, err)
		}
		if err := q.InsertAction(ctx, admindb.InsertActionParams{
			AdminUserID: admin.UserID, TargetKind: KindEvent, TargetID: id, Action: action, Reason: reason,
		}); err != nil {
			return fmt.Errorf("insert action: %w", err)
		}
		row, err := q.GetEvent(ctx, id)
		if err != nil {
			return fmt.Errorf("get event: %w", err)
		}
		item = eventItem(row)
		return nil
	})
	if err == nil {
		h.removeFiles(ctx, KindEvent, id, keys)
	}
	return item, err
}

// ---- Formas ----

func placeItem(row admindb.GetPlaceRow) Item {
	supports := row.SupportsMenu
	it := Item{
		Kind: KindPlace, ID: row.ID, Slug: row.Slug, Name: row.Name,
		City: CityRef{Slug: row.CitySlug, Name: row.CityName}, Status: string(row.Status),
		Deleted: row.Deleted, ModerationNote: row.ModerationNote, OwnerName: row.OwnerName,
		SupportsMenu: &supports, PublicPath: publicPath(row.CitySlug, row.Slug),
		UpdatedAt: row.UpdatedAt, PublishedAt: timePtr(row.PublishedAt),
	}
	if supports {
		menu := row.MenuEnabled
		it.MenuEnabled = &menu
	}
	return it
}

func eventItem(row admindb.GetEventRow) Item {
	it := Item{
		Kind: KindEvent, ID: row.ID, Slug: row.Slug, Name: row.Title,
		City: CityRef{Slug: row.CitySlug, Name: row.CityName}, Status: string(row.Status),
		Deleted: row.Deleted, ModerationNote: row.ModerationNote, OwnerName: row.OwnerName,
		PublicPath: publicPath(row.CitySlug, row.Slug),
		UpdatedAt:  row.UpdatedAt, PublishedAt: timePtr(row.PublishedAt),
	}
	// Lo eliminado ya no tiene archivos de fotos.
	if row.PhotoKey != "" && !row.Deleted {
		it.Photo = &Photo{Key: row.PhotoKey, Alt: row.PhotoAlt}
	}
	return it
}

// placePhotoKeys lee las llaves de todas las fotos del lugar (place_photos,
// con RLS por lugar). Nunca incluye fotos de productos del menú.
func placePhotoKeys(ctx context.Context, tx pgx.Tx, storeID uuid.UUID) ([]string, error) {
	if err := db.SetTenant(ctx, tx, storeID); err != nil {
		return nil, err
	}
	keys, err := admindb.New(tx).PlacePhotoKeys(ctx, storeID)
	if err != nil {
		return nil, fmt.Errorf("place photo keys: %w", err)
	}
	return keys, nil
}

// removeFiles borra, ya hecho el commit, los archivos de las fotos de lo
// eliminado. Solo las llaves de ese lugar o evento: media rechaza las demás
// (por ejemplo demo/…, que sirve el frontend), y eso no es un error. Un
// fallo se registra y no cambia la respuesta.
func (h *handler) removeFiles(ctx context.Context, kind string, id uuid.UUID, keys []string) {
	if h.media == nil {
		return
	}
	for _, key := range keys {
		var err error
		switch {
		case kind == KindPlace && media.ValidStoreKey(key):
			err = h.media.RemovePlaceImage(id, key)
		case kind == KindEvent && media.ValidEventKey(key):
			err = h.media.RemoveEventImage(id, key)
		default:
			continue // demo/… u otra llave que no es un archivo de este lugar o evento
		}
		if err != nil {
			h.log.WarnContext(ctx, "admin delete photo file", "kind", kind, "target", id, "error", err)
		}
	}
}

// placePhoto lee la primera foto del lugar. place_photos tiene RLS por
// lugar: se fija el lugar en la transacción antes de leer.
func placePhoto(ctx context.Context, tx pgx.Tx, storeID uuid.UUID) (*Photo, error) {
	if err := db.SetTenant(ctx, tx, storeID); err != nil {
		return nil, err
	}
	ph, err := admindb.New(tx).FirstPlacePhoto(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("first place photo: %w", err)
	}
	return &Photo{Key: ph.ImageKey, Alt: ph.Alt}, nil
}

func publicPath(citySlug, slug string) string { return "/" + citySlug + "/" + slug }

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// likePattern arma el patrón de ILIKE para buscar s en cualquier parte,
// escapando los comodines. "" no filtra.
func likePattern(s string) string {
	if s == "" {
		return ""
	}
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

// ---- Utilidades HTTP ----

// adminFrom devuelve la administradora. auth.Admin ya lo comprobó; se
// revisa de nuevo para no depender del orden de los middlewares.
func adminFrom(w http.ResponseWriter, r *http.Request) (auth.PersonIdentity, bool) {
	p, ok := auth.PersonFromContext(r.Context())
	if !ok || !p.IsAdmin {
		httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Esta sección es solo para administradores.")
		return auth.PersonIdentity{}, false
	}
	return p, true
}

func notFound(w http.ResponseWriter, kind string) {
	msg := "No encontramos ese lugar."
	if kind == KindEvent {
		msg = "No encontramos ese evento."
	}
	httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", msg)
}

func badRequest(w http.ResponseWriter, msg string) {
	httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", msg)
}

func writeErrorDetails(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	httpx.WriteJSON(w, status, httpx.ErrorBody{Error: httpx.ErrorDetail{Code: code, Message: message, Details: details}})
}

func (h *handler) internal(w http.ResponseWriter, r *http.Request, what string, err error) {
	h.log.ErrorContext(r.Context(), what, "error", err)
	httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
}

// decodeJSON lee el cuerpo en dst. Responde 400 si no es JSON válido.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	if err := dec.Decode(dst); err != nil {
		badRequest(w, "La petición no es válida.")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		badRequest(w, "La petición no es válida.")
		return false
	}
	return true
}

func intParam(s string, def, lo, hi int) (int32, bool) {
	if s == "" {
		return int32(def), true // #nosec G115 -- constantes pequeñas
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, false
	}
	return int32(n), true // #nosec G109 G115 -- acotado arriba
}

func validStatus(s admindb.PlaceStatus) bool {
	switch s {
	case admindb.PlaceStatusDraft, admindb.PlaceStatusInReview,
		admindb.PlaceStatusPublished, admindb.PlaceStatusSuspended:
		return true
	}
	return false
}
