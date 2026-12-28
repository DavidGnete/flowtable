package place

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/place/placedb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/platform/limits"
	"pedidos-qr/backend/internal/platform/text"
	"pedidos-qr/backend/internal/tenant"
)

// Topes de lo que escribe el dueño (contracts.md N2.3).
const (
	minNameRunes        = 2
	maxNameRunes        = 80
	maxDescriptionRunes = 1000
	maxAddressRunes     = 200
	maxAltRunes         = 140
	// maxOwnedPlaces acota el listado de /me/places.
	maxOwnedPlaces = 100
	// maxJSONBody limita el cuerpo de las peticiones JSON.
	maxJSONBody = 64 << 10
	// slugAttempts: intentos de ruta antes de rendirse (después de base-20
	// se usa un sufijo aleatorio, así que casi nunca pasa del 21).
	slugAttempts = 40
)

// Colors son los colores de página (docs/diseno/DISENO.md); la base los
// vuelve a revisar con un CHECK.
var Colors = []string{"green", "wine", "blue", "yellow", "sky"}

// MeRoutes registra /me/places (crear y editar los lugares de la persona).
// Contrato: .claude/skills/plataforma/contracts.md, N2.3. Ya pasan por
// auth.Person: la persona sale SOLO de auth.PersonFromContext.
//
// stores no tiene RLS: cada operación comprueba primero que la persona es
// dueña (memberships, rol owner) y luego trabaja dentro de db.WithTenant.
func MeRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger, store *media.Store) {
	h := &meHandler{
		pool: pool, log: log, media: store, now: time.Now,
		creates: httpx.NewRateLimiter(limits.PersonCreatesPerMinute, time.Minute),
	}
	r.Get("/places", h.list)
	r.Post("/places", h.create)
	r.Get("/places/{slug}", h.get)
	r.Patch("/places/{slug}", h.patch)
	r.Put("/places/{slug}/hours", h.putHours)
	r.Put("/places/{slug}/special-days", h.putSpecialDays)
	r.Post("/places/{slug}/photos", h.uploadPhoto)
	r.Put("/places/{slug}/photos/order", h.orderPhotos)
	r.Patch("/places/{slug}/photos/{id}", h.patchPhoto)
	r.Delete("/places/{slug}/photos/{id}", h.deletePhoto)
	r.Post("/places/{slug}/publish", h.publish)
	r.Post("/places/{slug}/unpublish", h.unpublish)
}

type meHandler struct {
	pool    *pgxpool.Pool
	log     *slog.Logger
	media   *media.Store
	now     func() time.Time
	creates *httpx.RateLimiter
}

// ---------- Errores ----------

// apiError es un error con su respuesta HTTP. Las funciones de la
// transacción lo devuelven para deshacerla y responderlo tal cual.
type apiError struct {
	status  int
	code    string
	message string
	details map[string]any
}

func (e *apiError) Error() string { return e.code }

func newAPIError(status int, code, message string) *apiError {
	return &apiError{status: status, code: code, message: message}
}

// invalidField es 422 VALIDATION_ERROR con details.field.
func invalidField(field, message string) *apiError {
	return &apiError{
		status: http.StatusUnprocessableEntity, code: "VALIDATION_ERROR", message: message,
		details: map[string]any{"field": field},
	}
}

var (
	errNotFoundResp = newAPIError(http.StatusNotFound, "PLACE_NOT_FOUND", "No encontramos ese lugar.")
	errPhotoMissing = newAPIError(http.StatusNotFound, "PHOTO_NOT_FOUND", "No encontramos esa foto.")
	errSuspended    = newAPIError(http.StatusConflict, "SUSPENDED",
		"Un administrador ocultó este lugar. Revisa el motivo y escríbenos si crees que es un error.")
	errLastPhoto = newAPIError(http.StatusConflict, "LAST_PHOTO", "Un lugar publicado necesita al menos una foto.")
)

func errPhotoLimit(limit int) *apiError {
	return newAPIError(http.StatusConflict, "PHOTO_LIMIT",
		fmt.Sprintf("Tu lugar ya tiene %d fotos, el máximo de tu plan. Borra una para subir otra.", limit))
}

func errNotReady(missing []string) *apiError {
	return &apiError{
		status: http.StatusUnprocessableEntity, code: "NOT_READY",
		message: "Aún falta información para publicar tu lugar.",
		details: map[string]any{"missing": missing},
	}
}

// fail responde err: un apiError tal cual, "no es tuyo" como 404 y el resto
// como 500 (con log, sin detalles al cliente).
func (h *meHandler) fail(w http.ResponseWriter, r *http.Request, what string, err error) {
	var ae *apiError
	switch {
	case errors.As(err, &ae):
		if ae.details != nil {
			httpx.WriteJSON(w, ae.status, httpx.ErrorBody{Error: httpx.ErrorDetail{Code: ae.code, Message: ae.message, Details: ae.details}})
			return
		}
		httpx.WriteError(w, ae.status, ae.code, ae.message)
	case errors.Is(err, errPlaceNotFound):
		httpx.WriteError(w, errNotFoundResp.status, errNotFoundResp.code, errNotFoundResp.message)
	default:
		h.log.ErrorContext(r.Context(), what, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
	}
}

// ---------- Utilidades ----------

// person devuelve la persona de la petición (auth.Person ya corrió).
func person(w http.ResponseWriter, r *http.Request) (auth.PersonIdentity, bool) {
	p, ok := auth.PersonFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "NO_PERSON", "Elige una persona de prueba para continuar.")
		return auth.PersonIdentity{}, false
	}
	return p, true
}

// decodeJSON lee el cuerpo en dst. Los campos desconocidos se ignoran.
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

func validColor(c string) bool {
	for _, v := range Colors {
		if v == c {
			return true
		}
	}
	return false
}

// slugCandidate devuelve base, base-2 … base-20 y luego base-<aleatorio>.
func slugCandidate(base string, attempt int) string {
	switch {
	case attempt == 1:
		return base
	case attempt <= 20:
		return base + "-" + strconv.Itoa(attempt)
	}
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return base + "-" + hex.EncodeToString(b)
}

// isSlugConflict: la ruta la tomó otro (índice único) o es reservada (trigger).
func isSlugConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "23505" || pgErr.Code == "23514")
}

// mutate resuelve el lugar de la persona, abre db.WithTenant, bloquea la
// fila del lugar (y pone updated_at al día), corre fn y responde el
// PlaceEditable actualizado. Si fn falla, nada se guarda. Devuelve si se
// guardó (la respuesta ya está escrita en los dos casos).
func (h *meHandler) mutate(w http.ResponseWriter, r *http.Request, status int, what string,
	fn func(ctx context.Context, q *placedb.Queries, id uuid.UUID, locked placedb.LockOwnedPlaceRow) error,
) bool {
	p, ok := person(w, r)
	if !ok {
		return false
	}
	ctx := r.Context()
	id, err := ownedPlaceID(ctx, h.pool, p.UserID, chi.URLParam(r, "slug"))
	if err != nil {
		h.fail(w, r, what, err)
		return false
	}
	var out Editable
	err = db.WithTenant(ctx, h.pool, id, func(tx pgx.Tx) error {
		q := placedb.New(tx)
		locked, err := q.LockOwnedPlace(ctx, placedb.LockOwnedPlaceParams{ID: id, UserID: p.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errPlaceNotFound
		}
		if err != nil {
			return fmt.Errorf("lock place: %w", err)
		}
		if err := fn(ctx, q, id, locked); err != nil {
			return err
		}
		out, err = loadEditable(ctx, q, id, h.now())
		return err
	})
	if err != nil {
		h.fail(w, r, what, err)
		return false
	}
	httpx.WriteJSON(w, status, out)
	return true
}

// ---------- Listar, crear y ver ----------

func (h *meHandler) list(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rows, err := placedb.New(h.pool).ListOwnedPlaces(ctx, placedb.ListOwnedPlacesParams{UserID: p.UserID, MaxRows: maxOwnedPlaces})
	if err != nil {
		h.fail(w, r, "list owned places", err)
		return
	}
	out := make([]ListItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, ListItem{
			ID: row.ID, Slug: row.Slug, Name: row.Name,
			Type: Type{
				Slug: row.TypeSlug, Name: row.TypeName, NamePlural: row.NamePlural,
				PathSegment: row.PathSegment, SchemaType: row.SchemaType,
			},
			City:   CityRef{Slug: row.CitySlug, Name: row.CityName},
			Color:  row.PageColor,
			Status: row.Status, PublicPath: PublicPath(row.CitySlug, row.Slug), UpdatedAt: row.UpdatedAt,
		})
	}
	// La primera foto de cada lugar: place_photos tiene RLS por local, así
	// que se fija el local de cada uno dentro de una sola transacción.
	if len(out) > 0 {
		err = pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
			q := placedb.New(tx)
			for i := range out {
				if err := db.SetTenant(ctx, tx, out[i].ID); err != nil {
					return err
				}
				ph, err := q.FirstPlacePhoto(ctx, out[i].ID)
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				if err != nil {
					return fmt.Errorf("first photo: %w", err)
				}
				out[i].Photo = &Photo{Key: ph.ImageKey, Alt: ph.Alt}
			}
			return nil
		})
		if err != nil {
			h.fail(w, r, "list owned places photos", err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"places": out})
}

func (h *meHandler) create(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	var in struct {
		Name     string  `json:"name"`
		TypeSlug string  `json:"typeSlug"`
		CitySlug string  `json:"citySlug"`
		Color    *string `json:"color"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name, ok := text.Line(in.Name, minNameRunes, maxNameRunes)
	if !ok {
		h.fail(w, r, "", invalidField("name", "El nombre debe tener entre 2 y 80 caracteres, sin caracteres especiales."))
		return
	}
	color := Colors[0]
	if in.Color != nil {
		if !validColor(*in.Color) {
			h.fail(w, r, "", invalidField("color", "Elige un color de la lista."))
			return
		}
		color = *in.Color
	}
	// Tipo y ciudad van a la base como texto: sin NUL ni bytes inválidos.
	if !httpx.ValidSlug(in.TypeSlug) {
		h.fail(w, r, "", invalidField("typeSlug", "Elige un tipo de lugar de la lista."))
		return
	}
	if !httpx.ValidSlug(in.CitySlug) {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "CITY_NOT_AVAILABLE", "Esa ciudad todavía no está disponible.")
		return
	}
	if !h.creates.Allow(p.UserID.String()) {
		w.Header().Set("Retry-After", "60")
		httpx.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Creaste muchos lugares seguidos. Espera un minuto e intenta de nuevo.")
		return
	}
	ctx := r.Context()
	q := placedb.New(h.pool)
	typ, err := q.GetPlaceType(ctx, in.TypeSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		h.fail(w, r, "", invalidField("typeSlug", "Elige un tipo de lugar de la lista."))
		return
	}
	if err != nil {
		h.fail(w, r, "get place type", err)
		return
	}
	city, err := q.GetPublishedCityBySlug(ctx, in.CitySlug)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "CITY_NOT_AVAILABLE", "Esa ciudad todavía no está disponible.")
		return
	}
	if err != nil {
		h.fail(w, r, "get city", err)
		return
	}

	var out Editable
	err = pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := placedb.New(tx)
		// Tope total por persona (contracts.md N2.8): el conteo y la creación
		// van en la misma transacción, con un candado por persona para que
		// dos peticiones a la vez no lo pasen.
		if err := q.LockPersonPlaceCreation(ctx, p.UserID); err != nil {
			return fmt.Errorf("lock person places: %w", err)
		}
		n, err := q.CountOwnedPlaces(ctx, p.UserID)
		if err != nil {
			return fmt.Errorf("count owned places: %w", err)
		}
		if int(n) >= limits.PersonPlaces {
			return &apiError{status: http.StatusConflict, code: "LIMIT_REACHED",
				message: fmt.Sprintf("Llegaste al máximo de %d lugares. Escríbenos si necesitas más.", limits.PersonPlaces),
				details: map[string]any{"limit": limits.PersonPlaces}}
		}
		id, err := insertWithFreeSlug(ctx, tx, q, tenant.Slugify(name), placedb.InsertPlaceParams{
			Name: name, CityID: &city.ID, PlaceType: &typ.Slug, PageColor: color, CreatedBy: &p.UserID,
		})
		if err != nil {
			return err
		}
		if err := q.InsertOwnerMembership(ctx, placedb.InsertOwnerMembershipParams{StoreID: id, UserID: p.UserID}); err != nil {
			return fmt.Errorf("insert membership: %w", err)
		}
		if err := db.SetTenant(ctx, tx, id); err != nil {
			return err
		}
		out, err = loadEditable(ctx, q, id, h.now())
		return err
	})
	if err != nil {
		h.fail(w, r, "create place", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// insertWithFreeSlug crea el lugar con la primera ruta libre: base, base-2,
// base-3… Una ruta está ocupada si es de otro lugar o evento, o es una
// subruta de ciudad ("eventos", las categorías). Cada intento va en un
// punto de guardado: si otro la toma al mismo tiempo, se prueba la siguiente.
func insertWithFreeSlug(ctx context.Context, tx pgx.Tx, q *placedb.Queries, base string, arg placedb.InsertPlaceParams) (uuid.UUID, error) {
	for i := 1; i <= slugAttempts; i++ {
		slug := slugCandidate(base, i)
		taken, err := q.PageSlugTaken(ctx, slug)
		if err != nil {
			return uuid.Nil, fmt.Errorf("slug taken: %w", err)
		}
		if taken {
			continue
		}
		arg.Slug = slug
		var id uuid.UUID
		err = pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
			var err error
			id, err = placedb.New(sp).InsertPlace(ctx, arg)
			return err
		})
		if isSlugConflict(err) {
			continue
		}
		if err != nil {
			return uuid.Nil, fmt.Errorf("insert place: %w", err)
		}
		return id, nil
	}
	return uuid.Nil, errors.New("insert place: no free slug")
}

func (h *meHandler) get(w http.ResponseWriter, r *http.Request) {
	p, ok := person(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	id, err := ownedPlaceID(ctx, h.pool, p.UserID, chi.URLParam(r, "slug"))
	if err != nil {
		h.fail(w, r, "get place", err)
		return
	}
	var out Editable
	err = db.WithTenant(ctx, h.pool, id, func(tx pgx.Tx) error {
		var err error
		out, err = loadEditable(ctx, placedb.New(tx), id, h.now())
		return err
	})
	if err != nil {
		h.fail(w, r, "get place", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ---------- Editar ----------

func (h *meHandler) patch(w http.ResponseWriter, r *http.Request) {
	// El slug no se edita: la URL es estable para Google aunque cambie el nombre.
	var in struct {
		Name        *string `json:"name"`
		TypeSlug    *string `json:"typeSlug"`
		Color       *string `json:"color"`
		Description *string `json:"description"`
		Address     *string `json:"address"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.TypeSlug != nil && !httpx.ValidSlug(*in.TypeSlug) {
		h.fail(w, r, "", invalidField("typeSlug", "Elige un tipo de lugar de la lista."))
		return
	}
	upd := placedb.UpdatePlaceParams{PlaceType: in.TypeSlug}
	if in.Name != nil {
		name, ok := text.Line(*in.Name, minNameRunes, maxNameRunes)
		if !ok {
			h.fail(w, r, "", invalidField("name", "El nombre debe tener entre 2 y 80 caracteres, sin caracteres especiales."))
			return
		}
		upd.Name = &name
	}
	if in.Color != nil {
		if !validColor(*in.Color) {
			h.fail(w, r, "", invalidField("color", "Elige un color de la lista."))
			return
		}
		upd.PageColor = in.Color
	}
	if in.Description != nil {
		d, ok := text.Block(*in.Description, maxDescriptionRunes)
		if !ok {
			h.fail(w, r, "", invalidField("description", "La descripción puede tener máximo 1000 caracteres, sin caracteres especiales."))
			return
		}
		upd.Description = &d
	}
	if in.Address != nil {
		a, ok := text.Line(*in.Address, 0, maxAddressRunes)
		if !ok {
			h.fail(w, r, "", invalidField("address", "La dirección puede tener máximo 200 caracteres, sin caracteres especiales."))
			return
		}
		upd.Address = &a
	}
	h.mutate(w, r, http.StatusOK, "update place", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, _ placedb.LockOwnedPlaceRow) error {
		if in.TypeSlug != nil {
			if _, err := q.GetPlaceType(ctx, *in.TypeSlug); errors.Is(err, pgx.ErrNoRows) {
				return invalidField("typeSlug", "Elige un tipo de lugar de la lista.")
			} else if err != nil {
				return fmt.Errorf("get place type: %w", err)
			}
		}
		upd.ID = id
		if err := q.UpdatePlace(ctx, upd); err != nil {
			return fmt.Errorf("update place: %w", err)
		}
		return nil
	})
}

func (h *meHandler) putHours(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hours []DayHours `json:"hours"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	rows, apiErr := validateHours(in.Hours)
	if apiErr != nil {
		h.fail(w, r, "", apiErr)
		return
	}
	h.mutate(w, r, http.StatusOK, "put hours", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, _ placedb.LockOwnedPlaceRow) error {
		if err := q.DeletePlaceHours(ctx, id); err != nil {
			return fmt.Errorf("delete hours: %w", err)
		}
		for _, row := range rows {
			if err := q.InsertPlaceHour(ctx, placedb.InsertPlaceHourParams{
				StoreID: id, Weekday: int16(row.weekday), Opens: row.opensS, Closes: row.closeS, // #nosec G115 -- weekday validado entre 1 y 7
			}); err != nil {
				return fmt.Errorf("insert hour: %w", err)
			}
		}
		return nil
	})
}

func (h *meHandler) putSpecialDays(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SpecialDays []SpecialDayInput `json:"specialDays"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.SpecialDays) > MaxSpecialDays {
		h.fail(w, r, "", invalidField("specialDays", fmt.Sprintf("Puedes tener máximo %d días especiales.", MaxSpecialDays)))
		return
	}
	h.mutate(w, r, http.StatusOK, "put special days", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, locked placedb.LockOwnedPlaceRow) error {
		// "Hoy" es el del lugar, con su zona horaria.
		loc := Location(locked.Timezone)
		if loc == nil {
			loc = time.UTC
		}
		rows, apiErr := validateSpecialDays(in.SpecialDays, h.now().In(loc).Format(time.DateOnly))
		if apiErr != nil {
			return apiErr
		}
		if err := q.DeletePlaceSpecialDays(ctx, id); err != nil {
			return fmt.Errorf("delete special days: %w", err)
		}
		for _, row := range rows {
			if err := q.InsertPlaceSpecialDay(ctx, placedb.InsertPlaceSpecialDayParams{
				StoreID: id, Day: row.day, Closed: row.closed, Opens: row.opens, Closes: row.closes, Note: row.note,
			}); err != nil {
				return fmt.Errorf("insert special day: %w", err)
			}
		}
		return nil
	})
}

// ---------- Publicar ----------

func (h *meHandler) publish(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, http.StatusOK, "publish place", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, locked placedb.LockOwnedPlaceRow) error {
		if locked.Status == "suspended" {
			return errSuspended
		}
		photos, err := q.CountPlacePhotos(ctx, id)
		if err != nil {
			return fmt.Errorf("count photos: %w", err)
		}
		if missing := Missing(int(photos)); len(missing) > 0 {
			return errNotReady(missing)
		}
		if err := q.PublishPlace(ctx, id); err != nil {
			return fmt.Errorf("publish place: %w", err)
		}
		return nil
	})
}

func (h *meHandler) unpublish(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, http.StatusOK, "unpublish place", func(ctx context.Context, q *placedb.Queries, id uuid.UUID, locked placedb.LockOwnedPlaceRow) error {
		// Un suspendido no vuelve a borrador por su dueño: eso lo deja listo
		// para publicar de nuevo. Solo un administrador lo reactiva.
		if locked.Status == "suspended" {
			return errSuspended
		}
		if err := q.UnpublishPlace(ctx, id); err != nil {
			return fmt.Errorf("unpublish place: %w", err)
		}
		return nil
	})
}
