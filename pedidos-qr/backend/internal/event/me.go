package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata" // la imagen de desarrollo (alpine) no trae zonas horarias
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/event/eventdb"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/place"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/platform/limits"
	"pedidos-qr/backend/internal/platform/text"
)

// Eventos de la persona: /api/me/events (contracts.md N2.4).
//
// Quién es la persona sale SOLO de auth.PersonFromContext. Todo corre dentro
// de db.WithPerson (sin permisos de administrador, aunque la persona lo sea):
// la RLS de events y event_photos deja ver y cambiar solo lo suyo. Las
// consultas además filtran por owner_user_id, porque la lectura pública deja
// ver los eventos publicados de otros, y por deleted_at.

// Tipos de ubicación de un evento.
const (
	LocationInPerson = "in_person"
	LocationVirtual  = "virtual"
)

// Límites de lo que escribe la persona. Los de largo repiten los CHECK de la
// tabla events para responder 422 con el campo en vez de un error de base.
const (
	DefaultTimezone   = "America/Bogota"
	MaxDuration       = 30 * 24 * time.Hour
	MinDescriptionLen = 20 // para publicar
	maxTitleLen       = 120
	minTitleLen       = 2
	maxDescriptionLen = 2000
	maxHostNameLen    = 80
	maxVenueNameLen   = 120
	maxAddressLen     = 200
	maxJoinURLLen     = 500
	maxMyEvents       = 200
	maxJSONBody       = 64 << 10
)

// colors es la lista cerrada de colores de página (docs/diseno/DISENO.md).
var colors = map[string]bool{"green": true, "wine": true, "blue": true, "yellow": true, "sky": true}

// ---- Formas JSON ----

// CityRef es la ciudad de un evento.
type CityRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// PlaceRef es el lugar (opcional) donde ocurre el evento.
type PlaceRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// EditablePhoto es una foto del evento con su id y posición.
type EditablePhoto struct {
	ID       uuid.UUID `json:"id"`
	Key      string    `json:"key"`
	Alt      string    `json:"alt"`
	Position int       `json:"position"`
}

// Limits son los topes efectivos del evento.
type Limits struct {
	Photos int `json:"photos"`
}

// Editable es EventEditable de contracts.md N2.4.
type Editable struct {
	ID             uuid.UUID       `json:"id"`
	Slug           string          `json:"slug"`
	Title          string          `json:"title"`
	City           CityRef         `json:"city"`
	Color          string          `json:"color"`
	Description    string          `json:"description"`
	HostName       string          `json:"hostName"`
	StartsAt       time.Time       `json:"startsAt"`
	EndsAt         time.Time       `json:"endsAt"`
	Timezone       string          `json:"timezone"`
	LocationKind   string          `json:"locationKind"`
	VenueName      string          `json:"venueName"`
	Address        string          `json:"address"`
	JoinURL        *string         `json:"joinUrl"`
	Place          *PlaceRef       `json:"place"`
	Status         string          `json:"status"`
	ModerationNote string          `json:"moderationNote"`
	Photos         []EditablePhoto `json:"photos"`
	Limits         Limits          `json:"limits"`
	PublicPath     string          `json:"publicPath"`
	Missing        []string        `json:"missing"`
	Ended          bool            `json:"ended"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

// ListItem es un evento en GET /me/events.
type ListItem struct {
	ID           uuid.UUID    `json:"id"`
	Slug         string       `json:"slug"`
	Title        string       `json:"title"`
	City         CityRef      `json:"city"`
	Color        string       `json:"color"`
	Status       string       `json:"status"`
	LocationKind string       `json:"locationKind"`
	StartsAt     time.Time    `json:"startsAt"`
	EndsAt       time.Time    `json:"endsAt"`
	Timezone     string       `json:"timezone"`
	Ended        bool         `json:"ended"`
	Photo        *place.Photo `json:"photo"`
	PublicPath   string       `json:"publicPath"`
	UpdatedAt    time.Time    `json:"updatedAt"`
}

// ---- Rutas ----

type meHandler struct {
	pool  *pgxpool.Pool
	log   *slog.Logger
	media *media.Store
	now   func() time.Time
	// creates limita los eventos creados por persona y por minuto, aparte
	// del cupo de lugares (contracts.md N2.8).
	creates *httpx.RateLimiter
}

// MeRoutes registra /me/events (crear y editar los eventos de la persona).
// Contrato: .claude/skills/plataforma/contracts.md, N2.4. Ya pasan por
// httpx.SameOrigin y auth.Person (cmd/api/routes.go).
func MeRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger, store *media.Store) {
	h := &meHandler{
		pool: pool, log: log, media: store, now: time.Now,
		creates: httpx.NewRateLimiter(limits.PersonCreatesPerMinute, time.Minute),
	}
	r.Get("/events", h.list)
	r.Post("/events", h.create)
	r.Get("/events/{slug}", h.get)
	r.Patch("/events/{slug}", h.patch)
	r.Post("/events/{slug}/photos", h.addPhoto)
	r.Put("/events/{slug}/photos/order", h.orderPhotos)
	r.Patch("/events/{slug}/photos/{id}", h.photoAlt)
	r.Delete("/events/{slug}/photos/{id}", h.deletePhoto)
	r.Post("/events/{slug}/publish", h.publish)
	r.Post("/events/{slug}/unpublish", h.unpublish)
}

// apiError es una respuesta de error que sale de dentro de la transacción.
type apiError struct {
	status  int
	code    string
	message string
	details map[string]any
}

func (e *apiError) Error() string { return e.code }

func newErr(status int, code, message string) *apiError {
	return &apiError{status: status, code: code, message: message}
}

func fieldErr(field, message string) *apiError {
	return &apiError{status: http.StatusUnprocessableEntity, code: "VALIDATION_ERROR", message: message,
		details: map[string]any{"field": field}}
}

var errEventNotFound = newErr(http.StatusNotFound, "EVENT_NOT_FOUND", "No encontramos ese evento.")
var errPhotoNotFound = newErr(http.StatusNotFound, "PHOTO_NOT_FOUND", "No encontramos esa foto.")

func (h *meHandler) writeErr(w http.ResponseWriter, r *http.Request, op string, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		details := ae.details
		if details == nil {
			details = map[string]any{}
		}
		httpx.WriteJSON(w, ae.status, httpx.ErrorBody{Error: httpx.ErrorDetail{Code: ae.code, Message: ae.message, Details: details}})
		return
	}
	if ae := fromDBError(err); ae != nil {
		h.writeErr(w, r, op, ae)
		return
	}
	h.log.ErrorContext(r.Context(), "me events "+op, "error", err)
	httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
}

// person devuelve la persona de la petición (auth.Person ya la exigió).
func person(w http.ResponseWriter, r *http.Request) (auth.PersonIdentity, bool) {
	p, ok := auth.PersonFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "NO_PERSON", "Elige una persona de prueba para continuar.")
	}
	return p, ok
}

// withPerson corre fn como la persona p, nunca como administradora: /me es
// solo lo propio, aunque la persona administre la plataforma.
func (h *meHandler) withPerson(ctx context.Context, p auth.PersonIdentity, fn func(pgx.Tx) error) error {
	return db.WithPerson(ctx, h.pool, p.UserID, false, fn)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	if err := dec.Decode(dst); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "La petición no es válida.")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "La petición no es válida.")
		return false
	}
	return true
}

// ---- Listar, crear y ver ----

func (h *meHandler) list(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	now := h.now()
	var items []ListItem
	err := h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
		q := eventdb.New(tx)
		rows, err := q.ListMyEvents(r.Context(), eventdb.ListMyEventsParams{OwnerUserID: &p.UserID, MaxRows: maxMyEvents})
		if err != nil {
			return fmt.Errorf("list my events: %w", err)
		}
		ids := make([]uuid.UUID, 0, len(rows))
		cityIDs := make([]uuid.UUID, 0, len(rows))
		for _, e := range rows {
			ids = append(ids, e.ID)
			cityIDs = append(cityIDs, e.CityID)
		}
		photos, err := q.ListEventPhotos(r.Context(), eventdb.ListEventPhotosParams{EventIds: ids, PerEvent: 1})
		if err != nil {
			return fmt.Errorf("list my event photos: %w", err)
		}
		first := make(map[uuid.UUID]place.Photo, len(photos))
		for _, ph := range photos {
			first[ph.EventID] = place.Photo{Key: ph.ImageKey, Alt: ph.Alt}
		}
		cities, err := cityRefs(r.Context(), q, cityIDs)
		if err != nil {
			return err
		}
		items = make([]ListItem, 0, len(rows))
		for _, e := range rows {
			c := cities[e.CityID]
			it := ListItem{
				ID: e.ID, Slug: e.Slug, Title: e.Title, City: c, Color: e.PageColor,
				Status: string(e.Status), LocationKind: e.LocationKind,
				StartsAt: utc(e.StartsAt), EndsAt: utc(e.EndsAt), Timezone: e.Timezone,
				Ended: !now.Before(e.EndsAt), PublicPath: publicPath(c.Slug, e.Slug), UpdatedAt: utc(e.UpdatedAt),
			}
			if ph, ok := first[e.ID]; ok {
				it.Photo = &ph
			}
			items = append(items, it)
		}
		return nil
	})
	if err != nil {
		h.writeErr(w, r, "list", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"events": items})
}

type createRequest struct {
	Title        string  `json:"title"`
	CitySlug     string  `json:"citySlug"`
	StartsAt     string  `json:"startsAt"`
	EndsAt       string  `json:"endsAt"`
	Timezone     string  `json:"timezone"`
	LocationKind string  `json:"locationKind"`
	Color        string  `json:"color"`
	JoinURL      *string `json:"joinUrl"`
}

func (h *meHandler) create(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	var req createRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	in, verr := validateCreate(req)
	if verr != nil {
		h.writeErr(w, r, "create", verr)
		return
	}
	if !h.creates.Allow("event-create:" + p.UserID.String()) {
		w.Header().Set("Retry-After", "60")
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Creaste muchos eventos seguidos. Espera un minuto e intenta de nuevo.")
		return
	}
	var out Editable
	err := h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
		q := eventdb.New(tx)
		// Tope total por persona: el conteo y la creación van en la misma
		// transacción, con un candado por persona para que dos peticiones a
		// la vez no lo pasen.
		if err := q.LockPersonEventCreation(r.Context(), p.UserID); err != nil {
			return fmt.Errorf("lock person events: %w", err)
		}
		n, err := q.CountMyEvents(r.Context(), &p.UserID)
		if err != nil {
			return fmt.Errorf("count my events: %w", err)
		}
		if int(n) >= limits.PersonEvents {
			return &apiError{status: http.StatusConflict, code: "LIMIT_REACHED",
				message: fmt.Sprintf("Llegaste al máximo de %d eventos. Escríbenos si necesitas más.", limits.PersonEvents),
				details: map[string]any{"limit": limits.PersonEvents}}
		}
		c, err := q.GetPublishedCityForEvent(r.Context(), req.CitySlug)
		if errors.Is(err, pgx.ErrNoRows) {
			return newErr(http.StatusUnprocessableEntity, "CITY_NOT_AVAILABLE", "Todavía no se pueden publicar eventos en esa ciudad.")
		}
		if err != nil {
			return fmt.Errorf("get city: %w", err)
		}
		in.CityID = c.ID
		in.OwnerUserID = &p.UserID
		slug, err := insertWithFreeSlug(r.Context(), tx, in)
		if err != nil {
			return err
		}
		out, err = h.editable(r.Context(), tx, p, slug)
		return err
	})
	if err != nil {
		h.writeErr(w, r, "create", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// validateCreate valida el cuerpo de POST /me/events y arma la fila (sin
// ciudad, dueño ni slug).
func validateCreate(req createRequest) (eventdb.InsertMyEventParams, *apiError) {
	var in eventdb.InsertMyEventParams
	title, ae := cleanTitle(req.Title)
	if ae != nil {
		return in, ae
	}
	if strings.TrimSpace(req.CitySlug) == "" {
		return in, fieldErr("citySlug", "Elige la ciudad del evento.")
	}
	if !httpx.ValidSlug(req.CitySlug) {
		return in, newErr(http.StatusUnprocessableEntity, "CITY_NOT_AVAILABLE", "Todavía no se pueden publicar eventos en esa ciudad.")
	}
	starts, ae := parseTime("startsAt", req.StartsAt)
	if ae != nil {
		return in, ae
	}
	ends, ae := parseTime("endsAt", req.EndsAt)
	if ae != nil {
		return in, ae
	}
	if ae := checkTimes(starts, ends); ae != nil {
		return in, ae
	}
	tz := req.Timezone
	if tz == "" {
		tz = DefaultTimezone
	}
	if !validTimezone(tz) {
		return in, fieldErr("timezone", "Elige una zona horaria válida.")
	}
	kind := req.LocationKind
	if kind == "" {
		kind = LocationInPerson
	}
	if kind != LocationInPerson && kind != LocationVirtual {
		return in, fieldErr("locationKind", "Elige si el evento es presencial o virtual.")
	}
	color := req.Color
	if color == "" {
		color = "green"
	}
	if !colors[color] {
		return in, fieldErr("color", "Elige un color de la lista.")
	}
	var join *string
	if req.JoinURL != nil && strings.TrimSpace(*req.JoinURL) != "" {
		if kind != LocationVirtual {
			return in, errJoinURLInPerson()
		}
		u, ae := cleanJoinURL(*req.JoinURL)
		if ae != nil {
			return in, ae
		}
		join = &u
	}
	return eventdb.InsertMyEventParams{
		Title: title, StartsAt: starts, EndsAt: ends, Timezone: tz,
		LocationKind: kind, JoinUrl: join, PageColor: color,
	}, nil
}

func (h *meHandler) get(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	var out Editable
	err := h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
		var err error
		out, err = h.editable(r.Context(), tx, p, chi.URLParam(r, "slug"))
		return err
	})
	if err != nil {
		h.writeErr(w, r, "get", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ---- Editar ----

// optional distingue un campo ausente (Set=false) de null (Null=true).
type optional[T any] struct {
	Set   bool
	Null  bool
	Value T
}

func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

// text devuelve el valor, con null como "".
func (o optional[T]) text() T { return o.Value }

type patchRequest struct {
	Title        optional[string] `json:"title"`
	Color        optional[string] `json:"color"`
	Description  optional[string] `json:"description"`
	HostName     optional[string] `json:"hostName"`
	StartsAt     optional[string] `json:"startsAt"`
	EndsAt       optional[string] `json:"endsAt"`
	Timezone     optional[string] `json:"timezone"`
	LocationKind optional[string] `json:"locationKind"`
	VenueName    optional[string] `json:"venueName"`
	Address      optional[string] `json:"address"`
	JoinURL      optional[string] `json:"joinUrl"`
	PlaceSlug    optional[string] `json:"placeSlug"`
}

func (h *meHandler) patch(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	var req patchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	slug := chi.URLParam(r, "slug")
	var out Editable
	err := h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
		q := eventdb.New(tx)
		ev, err := lockMine(r.Context(), q, p, slug)
		if err != nil {
			return err
		}
		upd, err := h.applyPatch(r.Context(), tx, ev, req)
		if err != nil {
			return err
		}
		upd.ID, upd.OwnerUserID = ev.ID, &p.UserID
		n, err := q.UpdateMyEvent(r.Context(), upd)
		if err != nil {
			return err // fromDBError lo traduce si es un CHECK
		}
		if n == 0 {
			return errEventNotFound
		}
		out, err = h.editable(r.Context(), tx, p, ev.Slug)
		return err
	})
	if err != nil {
		h.writeErr(w, r, "patch", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// applyPatch mezcla los cambios con el evento actual y los valida.
func (h *meHandler) applyPatch(ctx context.Context, tx pgx.Tx, ev eventdb.Event, req patchRequest) (eventdb.UpdateMyEventParams, error) {
	u := eventdb.UpdateMyEventParams{
		Title: ev.Title, PageColor: ev.PageColor, Description: ev.Description, HostName: ev.HostName,
		StartsAt: ev.StartsAt, EndsAt: ev.EndsAt, Timezone: ev.Timezone, LocationKind: ev.LocationKind,
		VenueName: ev.VenueName, Address: ev.Address, JoinUrl: ev.JoinUrl, StoreID: ev.StoreID,
	}
	if req.Title.Set {
		t, ae := cleanTitle(req.Title.text())
		if ae != nil {
			return u, ae
		}
		u.Title = t
	}
	if req.Color.Set {
		if !colors[req.Color.text()] {
			return u, fieldErr("color", "Elige un color de la lista.")
		}
		u.PageColor = req.Color.text()
	}
	// Textos: sin caracteres de control ni de formato bidi (text.Line y
	// text.Block). Solo la descripción admite saltos de línea.
	texts := []struct {
		field string
		in    optional[string]
		dst   *string
		max   int
		block bool
		msg   string
	}{
		{"description", req.Description, &u.Description, maxDescriptionLen, true, "La descripción puede tener hasta 2000 caracteres, sin caracteres especiales."},
		{"hostName", req.HostName, &u.HostName, maxHostNameLen, false, "El organizador puede tener hasta 80 caracteres, sin caracteres especiales."},
		{"venueName", req.VenueName, &u.VenueName, maxVenueNameLen, false, "El nombre del sitio puede tener hasta 120 caracteres, sin caracteres especiales."},
		{"address", req.Address, &u.Address, maxAddressLen, false, "La dirección puede tener hasta 200 caracteres, sin caracteres especiales."},
	}
	for _, t := range texts {
		if !t.in.Set {
			continue
		}
		var s string
		var ok bool
		if t.block {
			s, ok = text.Block(t.in.text(), t.max)
		} else {
			s, ok = text.Line(t.in.text(), 0, t.max)
		}
		if !ok {
			return u, fieldErr(t.field, t.msg)
		}
		*t.dst = s
	}
	if req.StartsAt.Set {
		s, ae := parseTime("startsAt", req.StartsAt.text())
		if ae != nil {
			return u, ae
		}
		u.StartsAt = s
	}
	if req.EndsAt.Set {
		e, ae := parseTime("endsAt", req.EndsAt.text())
		if ae != nil {
			return u, ae
		}
		u.EndsAt = e
	}
	if ae := checkTimes(u.StartsAt, u.EndsAt); ae != nil {
		return u, ae
	}
	if req.Timezone.Set {
		if !validTimezone(req.Timezone.text()) {
			return u, fieldErr("timezone", "Elige una zona horaria válida.")
		}
		u.Timezone = req.Timezone.text()
	}
	if req.LocationKind.Set {
		k := req.LocationKind.text()
		if k != LocationInPerson && k != LocationVirtual {
			return u, fieldErr("locationKind", "Elige si el evento es presencial o virtual.")
		}
		u.LocationKind = k
	}
	// El enlace existe solo en eventos virtuales: enviarlo a uno presencial
	// es un error (salvo que en el mismo cambio pase a virtual), y al pasar
	// a presencial el servidor lo borra.
	if req.JoinURL.Set {
		raw := strings.TrimSpace(req.JoinURL.text())
		switch {
		case req.JoinURL.Null || raw == "":
			u.JoinUrl = nil
		case u.LocationKind != LocationVirtual:
			return u, errJoinURLInPerson()
		default:
			link, ae := cleanJoinURL(raw)
			if ae != nil {
				return u, ae
			}
			u.JoinUrl = &link
		}
	}
	if u.LocationKind == LocationInPerson {
		u.JoinUrl = nil
	}
	if req.PlaceSlug.Set {
		s := strings.TrimSpace(req.PlaceSlug.text())
		if req.PlaceSlug.Null || s == "" {
			u.StoreID = nil
		} else if !httpx.ValidSlug(s) {
			return u, fieldErr("placeSlug", "Elige un lugar publicado de la misma ciudad.")
		} else {
			// Solo un lugar visible de la misma ciudad del evento.
			pl, err := place.Get(ctx, tx, ev.CityID, s, h.now())
			if errors.Is(err, place.ErrNotFound) {
				return u, fieldErr("placeSlug", "Elige un lugar publicado de la misma ciudad.")
			}
			if err != nil {
				return u, fmt.Errorf("get place: %w", err)
			}
			u.StoreID = &pl.ID
		}
	}
	return u, nil
}

// ---- Fotos ----

func (h *meHandler) addPhoto(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	if !h.media.AllowPersonUpload(p.UserID) {
		w.Header().Set("Retry-After", "60")
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Subiste muchas fotos seguidas. Espera un minuto e intenta de nuevo.")
		return
	}
	slug := chi.URLParam(r, "slug")
	// Antes de leer el archivo: si el evento no es suyo o ya está lleno, no
	// vale la pena recibirlo ni decodificarlo.
	var ev eventdb.Event
	err := h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
		q := eventdb.New(tx)
		var err error
		ev, err = getMine(r.Context(), q, p, slug)
		if err != nil {
			return err
		}
		return checkPhotoRoom(r.Context(), q, ev)
	})
	if err != nil {
		h.writeErr(w, r, "photo", err)
		return
	}
	up, ok := media.ReadUpload(w, r)
	if !ok {
		return
	}
	if up.Alt, ok = cleanAlt(up.Alt); !ok {
		h.writeErr(w, r, "photo", errBadAlt())
		return
	}
	key, err := h.media.SaveEventImage(r.Context(), ev.ID, up.Data)
	if err != nil {
		media.WriteSaveError(w, r, h.log, err)
		return
	}
	var out Editable
	err = h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
		q := eventdb.New(tx)
		locked, err := lockMine(r.Context(), q, p, slug)
		if err != nil {
			return err
		}
		// Otra subida pudo llenar el cupo mientras se procesaba esta.
		if err := checkPhotoRoom(r.Context(), q, locked); err != nil {
			return err
		}
		if _, err := q.InsertEventPhoto(r.Context(), eventdb.InsertEventPhotoParams{EventID: locked.ID, ImageKey: key, Alt: up.Alt}); err != nil {
			return fmt.Errorf("insert event photo: %w", err)
		}
		out, err = h.editable(r.Context(), tx, p, slug)
		return err
	})
	if err != nil {
		if rmErr := h.media.RemoveEventImage(ev.ID, key); rmErr != nil {
			h.log.WarnContext(r.Context(), "remove unused event image", "error", rmErr)
		}
		h.writeErr(w, r, "photo", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// checkPhotoRoom responde 409 PHOTO_LIMIT si el evento ya tiene todas las
// fotos que permite su plan (limits.photos, nunca más de 3).
func checkPhotoRoom(ctx context.Context, q *eventdb.Queries, ev eventdb.Event) error {
	photos, err := q.ListMyEventPhotos(ctx, ev.ID)
	if err != nil {
		return fmt.Errorf("list event photos: %w", err)
	}
	if limit := place.PhotoLimit(ev.Limits); len(photos) >= limit {
		return &apiError{status: http.StatusConflict, code: "PHOTO_LIMIT",
			message: fmt.Sprintf("Tu evento ya tiene %d fotos, el máximo de tu plan.", limit),
			details: map[string]any{"limit": limit}}
	}
	return nil
}

func (h *meHandler) photoAlt(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	var req struct {
		Alt string `json:"alt"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	alt, ok := cleanAlt(req.Alt)
	if !ok {
		h.writeErr(w, r, "photo alt", errBadAlt())
		return
	}
	h.photoChange(w, r, p, "photo alt", func(ctx context.Context, q *eventdb.Queries, ev eventdb.Event, id uuid.UUID) error {
		n, err := q.UpdateEventPhotoAlt(ctx, eventdb.UpdateEventPhotoAltParams{Alt: alt, ID: id, EventID: ev.ID})
		if err != nil {
			return fmt.Errorf("update photo alt: %w", err)
		}
		if n == 0 {
			return errPhotoNotFound
		}
		return nil
	})
}

func (h *meHandler) deletePhoto(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	var removed string
	var eventID uuid.UUID
	ok = h.photoChange(w, r, p, "photo delete", func(ctx context.Context, q *eventdb.Queries, ev eventdb.Event, id uuid.UUID) error {
		photos, err := q.ListMyEventPhotos(ctx, ev.ID)
		if err != nil {
			return fmt.Errorf("list event photos: %w", err)
		}
		found := false
		for _, ph := range photos {
			found = found || ph.ID == id
		}
		if !found {
			return errPhotoNotFound
		}
		if ev.Status == eventdb.PlaceStatusPublished && len(photos) == 1 {
			return newErr(http.StatusConflict, "LAST_PHOTO", "Un evento publicado necesita al menos una foto.")
		}
		key, err := q.DeleteEventPhoto(ctx, eventdb.DeleteEventPhotoParams{ID: id, EventID: ev.ID})
		if err != nil {
			return fmt.Errorf("delete event photo: %w", err)
		}
		removed, eventID = key, ev.ID
		return nil
	})
	// El archivo se borra después de confirmar la transacción. Las fotos
	// de ejemplo (demo/...) no son archivos de media.
	if ok && media.ValidEventKey(removed) {
		if err := h.media.RemoveEventImage(eventID, removed); err != nil {
			h.log.WarnContext(r.Context(), "remove event image", "error", err)
		}
	}
}

func (h *meHandler) orderPhotos(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	var req struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	slug := chi.URLParam(r, "slug")
	var out Editable
	err := h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
		q := eventdb.New(tx)
		ev, err := lockMine(r.Context(), q, p, slug)
		if err != nil {
			return err
		}
		photos, err := q.ListMyEventPhotos(r.Context(), ev.ID)
		if err != nil {
			return fmt.Errorf("list event photos: %w", err)
		}
		if !sameSet(photos, req.IDs) {
			return fieldErr("ids", "Envía exactamente las fotos del evento.")
		}
		for i, id := range req.IDs {
			if _, err := q.SetEventPhotoPosition(r.Context(), eventdb.SetEventPhotoPositionParams{Position: int32(i), ID: id, EventID: ev.ID}); err != nil { // #nosec G115 -- a lo sumo 3 fotos
				return fmt.Errorf("set photo position: %w", err)
			}
		}
		out, err = h.editable(r.Context(), tx, p, slug)
		return err
	})
	if err != nil {
		h.writeErr(w, r, "photo order", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// sameSet dice si ids son exactamente las fotos, sin repetir.
func sameSet(photos []eventdb.ListMyEventPhotosRow, ids []uuid.UUID) bool {
	if len(ids) != len(photos) {
		return false
	}
	want := make(map[uuid.UUID]bool, len(photos))
	for _, ph := range photos {
		want[ph.ID] = true
	}
	for _, id := range ids {
		if !want[id] {
			return false
		}
		delete(want, id)
	}
	return true
}

// photoChange corre fn sobre la foto {id} del evento {slug} (bloqueado) y
// responde el evento. Devuelve si todo salió bien.
func (h *meHandler) photoChange(w http.ResponseWriter, r *http.Request, p auth.PersonIdentity, op string,
	fn func(ctx context.Context, q *eventdb.Queries, ev eventdb.Event, id uuid.UUID) error,
) bool {
	slug := chi.URLParam(r, "slug")
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	var out Editable
	if err == nil {
		err = h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
			q := eventdb.New(tx)
			ev, err := lockMine(r.Context(), q, p, slug)
			if err != nil {
				return err
			}
			if err := fn(r.Context(), q, ev, id); err != nil {
				return err
			}
			out, err = h.editable(r.Context(), tx, p, slug)
			return err
		})
	} else {
		err = errPhotoNotFound
	}
	if err != nil {
		h.writeErr(w, r, op, err)
		return false
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return true
}

// ---- Publicar ----

func (h *meHandler) publish(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, true)
}

func (h *meHandler) unpublish(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, false)
}

func (h *meHandler) setStatus(w http.ResponseWriter, r *http.Request, publish bool) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	slug := chi.URLParam(r, "slug")
	var out Editable
	err := h.withPerson(r.Context(), p, func(tx pgx.Tx) error {
		q := eventdb.New(tx)
		ev, err := lockMine(r.Context(), q, p, slug)
		if err != nil {
			return err
		}
		// Un evento ocultado por un administrador no lo reabre su dueño: el
		// administrador lo reactiva (vuelve a borrador) y luego se publica.
		if ev.Status == eventdb.PlaceStatusSuspended {
			return newErr(http.StatusConflict, "SUSPENDED", "Un administrador ocultó este evento. No se puede publicar ni despublicar mientras siga oculto.")
		}
		params := eventdb.PublishMyEventParams{ID: ev.ID, OwnerUserID: &p.UserID}
		if publish {
			cur, err := h.editable(r.Context(), tx, p, slug)
			if err != nil {
				return err
			}
			if cur.Ended {
				return newErr(http.StatusConflict, "EVENT_ENDED", "Este evento ya terminó. Cambia la fecha para publicarlo.")
			}
			if len(cur.Missing) > 0 {
				return &apiError{status: http.StatusUnprocessableEntity, code: "NOT_READY",
					message: "Falta información para publicar el evento.",
					details: map[string]any{"missing": cur.Missing}}
			}
			_, err = q.PublishMyEvent(r.Context(), params)
			if err != nil {
				return fmt.Errorf("publish event: %w", err)
			}
		} else if _, err := q.UnpublishMyEvent(r.Context(), eventdb.UnpublishMyEventParams(params)); err != nil {
			return fmt.Errorf("unpublish event: %w", err)
		}
		out, err = h.editable(r.Context(), tx, p, slug)
		return err
	})
	if err != nil {
		h.writeErr(w, r, "status", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ---- Lectura del evento de la persona ----

func getMine(ctx context.Context, q *eventdb.Queries, p auth.PersonIdentity, slug string) (eventdb.Event, error) {
	// Una ruta imposible (NUL, UTF-8 inválido…) no existe: 404 sin consultar.
	if !httpx.ValidSlug(slug) {
		return eventdb.Event{}, errEventNotFound
	}
	ev, err := q.GetMyEvent(ctx, eventdb.GetMyEventParams{Slug: slug, OwnerUserID: &p.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ev, errEventNotFound
	}
	if err != nil {
		return ev, fmt.Errorf("get my event: %w", err)
	}
	return ev, nil
}

func lockMine(ctx context.Context, q *eventdb.Queries, p auth.PersonIdentity, slug string) (eventdb.Event, error) {
	if !httpx.ValidSlug(slug) {
		return eventdb.Event{}, errEventNotFound
	}
	ev, err := q.LockMyEvent(ctx, eventdb.LockMyEventParams{Slug: slug, OwnerUserID: &p.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ev, errEventNotFound
	}
	if err != nil {
		return ev, fmt.Errorf("lock my event: %w", err)
	}
	return ev, nil
}

// editable arma EventEditable del evento slug de la persona.
func (h *meHandler) editable(ctx context.Context, tx pgx.Tx, p auth.PersonIdentity, slug string) (Editable, error) {
	q := eventdb.New(tx)
	ev, err := getMine(ctx, q, p, slug)
	if err != nil {
		return Editable{}, err
	}
	photos, err := q.ListMyEventPhotos(ctx, ev.ID)
	if err != nil {
		return Editable{}, fmt.Errorf("list event photos: %w", err)
	}
	cities, err := cityRefs(ctx, q, []uuid.UUID{ev.CityID})
	if err != nil {
		return Editable{}, err
	}
	// El lugar solo se muestra si sigue visible y en la misma ciudad.
	var venue *PlaceRef
	if ev.StoreID != nil {
		pl, err := place.GetByID(ctx, tx, *ev.StoreID, []uuid.UUID{ev.CityID})
		switch {
		case err == nil:
			venue = &PlaceRef{Slug: pl.Slug, Name: pl.Name}
		case !errors.Is(err, place.ErrNotFound):
			return Editable{}, fmt.Errorf("get event place: %w", err)
		}
	}
	city := cities[ev.CityID]
	out := Editable{
		ID: ev.ID, Slug: ev.Slug, Title: ev.Title, City: city, Color: ev.PageColor,
		Description: ev.Description, HostName: ev.HostName,
		StartsAt: utc(ev.StartsAt), EndsAt: utc(ev.EndsAt), Timezone: ev.Timezone,
		LocationKind: ev.LocationKind, VenueName: ev.VenueName, Address: ev.Address,
		Place: venue, Status: string(ev.Status), ModerationNote: ev.ModerationNote,
		Photos: make([]EditablePhoto, 0, len(photos)), Limits: Limits{Photos: place.PhotoLimit(ev.Limits)},
		PublicPath: publicPath(city.Slug, ev.Slug), Ended: !h.now().Before(ev.EndsAt),
		CreatedAt: utc(ev.CreatedAt), UpdatedAt: utc(ev.UpdatedAt),
	}
	if ev.LocationKind == LocationVirtual {
		out.JoinURL = ev.JoinUrl
	}
	for i, ph := range photos {
		out.Photos = append(out.Photos, EditablePhoto{ID: ph.ID, Key: ph.ImageKey, Alt: ph.Alt, Position: i})
	}
	out.Missing = missing(out)
	return out, nil
}

// missing dice qué falta para publicar (contracts.md N2.4): "photos",
// "description", "address" (presencial sin dirección ni lugar) o "joinUrl"
// (virtual sin enlace).
func missing(e Editable) []string {
	out := []string{}
	if len(e.Photos) == 0 {
		out = append(out, "photos")
	}
	if utf8.RuneCountInString(strings.TrimSpace(e.Description)) < MinDescriptionLen {
		out = append(out, "description")
	}
	switch e.LocationKind {
	case LocationVirtual:
		if e.JoinURL == nil || *e.JoinURL == "" {
			out = append(out, "joinUrl")
		}
	default:
		if strings.TrimSpace(e.Address) == "" && e.Place == nil {
			out = append(out, "address")
		}
	}
	return out
}

func cityRefs(ctx context.Context, q *eventdb.Queries, ids []uuid.UUID) (map[uuid.UUID]CityRef, error) {
	rows, err := q.GetCityRefs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("city refs: %w", err)
	}
	out := make(map[uuid.UUID]CityRef, len(rows))
	for _, c := range rows {
		out[c.ID] = CityRef{Slug: c.Slug, Name: c.Name}
	}
	return out, nil
}

func publicPath(citySlug, slug string) string { return "/" + citySlug + "/" + slug }

// utc deja la fecha en UTC y sin fracciones de segundo (RFC 3339).
func utc(t time.Time) time.Time { return t.UTC().Truncate(time.Second) }
