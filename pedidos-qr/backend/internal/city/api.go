package city

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/event"
	"pedidos-qr/backend/internal/place"
	"pedidos-qr/backend/internal/platform/httpx"
)

// Topes de los listados (contracts.md N1.3).
const (
	listDefault     = 24
	listMax         = 48
	discoverDefault = 8
	discoverMax     = 24
	maxOffset       = 10_000
	sitemapMax      = 50_000
)

// eventsPath es la subruta de eventos de una ciudad (/medellin/eventos). La
// base de datos la reserva para que ningún lugar ni evento la use.
const eventsPath = "eventos"

// API atiende las rutas públicas de la plataforma.
type API struct {
	pool    *pgxpool.Pool
	log     *slog.Logger
	limiter *rateLimiter
	now     func() time.Time
}

// NewAPI arma la API pública con el reloj real.
func NewAPI(pool *pgxpool.Pool, log *slog.Logger) *API {
	return &API{pool: pool, log: log, limiter: newRateLimiter(publicRateLimit, publicRateWindow), now: time.Now}
}

// WithClock cambia el reloj con el que se calcula si un lugar está abierto y
// si un evento terminó (pruebas). Los listados de eventos usan now() de la base.
func (a *API) WithClock(now func() time.Time) *API {
	a.now = now
	return a
}

// PublicRoutes registra las rutas dentro de /api/public, cada una con el
// limitador por IP (rutas relativas, sin r.Route: el router es compartido).
func PublicRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger) {
	NewAPI(pool, log).Routes(r)
}

// Routes registra:
//
//	GET /regions
//	GET /regions/{slug}
//	GET /cities/{city}/places
//	GET /cities/{city}/events
//	GET /cities/{city}/pages/{slug}
//	GET /discover
//	GET /sitemap
func (a *API) Routes(r chi.Router) {
	r = r.With(a.limiter.middleware)
	r.Get("/regions", a.regions)
	r.Get("/regions/{slug}", a.region)
	r.Get("/cities/{city}/places", a.places)
	r.Get("/cities/{city}/events", a.events)
	r.Get("/cities/{city}/pages/{slug}", a.page)
	r.Get("/discover", a.discover)
	r.Get("/sitemap", a.sitemap)
}

// ---- Formas JSON (contracts.md N1.3) ----

// CityRef es la referencia corta a una ciudad.
type CityRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// CityCard es una ciudad en listas y buscadores.
type CityCard struct {
	Slug       string  `json:"slug"`
	Name       string  `json:"name"`
	Summary    string  `json:"summary"`
	CoverKey   *string `json:"coverKey"`
	Department CityRef `json:"department"`
}

// CityDetail es la ciudad de GET /regions/{slug}.
type CityDetail struct {
	CityCard
	Lat *float64 `json:"lat"`
	Lng *float64 `json:"lng"`
}

// PlaceTypeCount es un tipo de lugar con cuántos lugares visibles tiene.
type PlaceTypeCount struct {
	place.Type
	Count int `json:"count"`
}

// DepartmentItem es un departamento en GET /regions.
type DepartmentItem struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	CityCount int    `json:"cityCount"`
}

// DepartmentDetail es el departamento de GET /regions/{slug}.
type DepartmentDetail struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

// PlaceCard es un lugar en los listados.
type PlaceCard struct {
	Slug       string           `json:"slug"`
	Name       string           `json:"name"`
	Type       place.Type       `json:"type"`
	Summary    string           `json:"summary"`
	Color      string           `json:"color"`
	Photo      place.Photo      `json:"photo"`
	Address    string           `json:"address"`
	Lat        *float64         `json:"lat"`
	Lng        *float64         `json:"lng"`
	IsExample  bool             `json:"isExample"`
	OpenStatus place.OpenStatus `json:"openStatus"`
	City       CityRef          `json:"city"`
}

// PlaceDetail es la página de un lugar.
type PlaceDetail struct {
	PlaceCard
	Description string             `json:"description"`
	Photos      []place.Photo      `json:"photos"`
	Hours       []place.DayHours   `json:"hours"`
	SpecialDays []place.SpecialDay `json:"specialDays"`
	Timezone    string             `json:"timezone"`
	MenuEnabled bool               `json:"menuEnabled"`
	UpdatedAt   time.Time          `json:"updatedAt"`
}

// EventCard es un evento en los listados.
type EventCard struct {
	Slug      string      `json:"slug"`
	Title     string      `json:"title"`
	StartsAt  time.Time   `json:"startsAt"`
	EndsAt    time.Time   `json:"endsAt"`
	Timezone  string      `json:"timezone"`
	VenueName string      `json:"venueName"`
	Color     string      `json:"color"`
	Photo     place.Photo `json:"photo"`
	IsExample bool        `json:"isExample"`
	City      CityRef     `json:"city"`
	// LocationKind es "in_person" o "virtual" (N2.4).
	LocationKind string `json:"locationKind"`
}

// PlaceRef es el lugar de un evento.
type PlaceRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// EventDetail es la página de un evento.
type EventDetail struct {
	EventCard
	Description string        `json:"description"`
	HostName    string        `json:"hostName"`
	Photos      []place.Photo `json:"photos"`
	Address     string        `json:"address"`
	Lat         *float64      `json:"lat"`
	Lng         *float64      `json:"lng"`
	Place       *PlaceRef     `json:"place"`
	// JoinURL es el enlace de un evento virtual; null si es presencial.
	JoinURL   *string   `json:"joinUrl"`
	Ended     bool      `json:"ended"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// PlaceGroup son los lugares de un tipo en GET /discover.
type PlaceGroup struct {
	Type   place.Type  `json:"type"`
	Places []PlaceCard `json:"places"`
}

// SitemapEntry es una URL del mapa del sitio.
type SitemapEntry struct {
	Path      string    `json:"path"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ---- Rutas ----

// regions: GET /regions.
func (a *API) regions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cities, err := ListPublished(ctx, a.pool)
	if err != nil {
		a.fail(w, r, "regions", err)
		return
	}
	depts, err := ListDepartments(ctx, a.pool)
	if err != nil {
		a.fail(w, r, "regions", err)
		return
	}
	items := make([]DepartmentItem, 0, len(depts))
	for _, d := range depts {
		items = append(items, DepartmentItem{Slug: d.Slug, Name: d.Name, CityCount: d.CityCount})
	}
	ok(w, map[string]any{"cities": cityCards(cities), "departments": items})
}

// region: GET /regions/{slug}. Ciudad o departamento (no comparten ruta).
func (a *API) region(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	slug, valid := slugParam(r, "slug")
	if !valid {
		regionNotFound(w)
		return
	}
	c, err := GetPublished(ctx, a.pool, slug)
	switch {
	case err == nil:
		types, err := place.Types(ctx, a.pool)
		if err != nil {
			a.fail(w, r, "region", err)
			return
		}
		ids := []uuid.UUID{c.ID}
		counts, err := place.CountByType(ctx, a.pool, ids)
		if err != nil {
			a.fail(w, r, "region", err)
			return
		}
		eventCount, err := event.CountUpcoming(ctx, a.pool, ids)
		if err != nil {
			a.fail(w, r, "region", err)
			return
		}
		pt := make([]PlaceTypeCount, 0, len(types))
		for _, t := range types {
			pt = append(pt, PlaceTypeCount{Type: t, Count: counts[t.Slug]})
		}
		ok(w, map[string]any{
			"kind":       "city",
			"city":       CityDetail{CityCard: cityCard(c), Lat: c.Lat, Lng: c.Lng},
			"placeTypes": pt,
			"eventCount": eventCount,
		})
		return
	case !errors.Is(err, ErrNotFound):
		a.fail(w, r, "region", err)
		return
	}

	d, cities, err := GetDepartment(ctx, a.pool, slug)
	if errors.Is(err, ErrNotFound) {
		regionNotFound(w)
		return
	}
	if err != nil {
		a.fail(w, r, "region", err)
		return
	}
	ok(w, map[string]any{
		"kind":       "department",
		"department": DepartmentDetail{Slug: d.Slug, Name: d.Name, Summary: d.Summary},
		"cities":     cityCards(cities),
	})
}

// places: GET /cities/{city}/places?type=&limit=&offset=.
func (a *API) places(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	limit, offset, valid := paging(w, r, listDefault, listMax)
	if !valid {
		return
	}
	c, found := a.city(w, r)
	if !found {
		return
	}
	types, err := place.Types(ctx, a.pool)
	if err != nil {
		a.fail(w, r, "places", err)
		return
	}
	typeSlug := ""
	if seg := r.URL.Query().Get("type"); seg != "" {
		t, known := typeByPath(types, seg)
		if !known {
			regionNotFound(w)
			return
		}
		typeSlug = t.Slug
	}
	list, total, err := place.List(ctx, a.pool, place.ListParams{
		CityIDs: []uuid.UUID{c.ID}, TypeSlug: typeSlug, Limit: limit, Offset: offset,
	}, a.now())
	if err != nil {
		a.fail(w, r, "places", err)
		return
	}
	cities := map[uuid.UUID]City{c.ID: c}
	ok(w, map[string]any{"places": placeCards(list, types, cities), "total": total})
}

// events: GET /cities/{city}/events?limit=&offset=. Solo próximos.
func (a *API) events(w http.ResponseWriter, r *http.Request) {
	limit, offset, valid := paging(w, r, listDefault, listMax)
	if !valid {
		return
	}
	c, found := a.city(w, r)
	if !found {
		return
	}
	list, total, err := event.ListUpcoming(r.Context(), a.pool, []uuid.UUID{c.ID}, limit, offset)
	if err != nil {
		a.fail(w, r, "events", err)
		return
	}
	ok(w, map[string]any{"events": eventCards(list, map[uuid.UUID]City{c.ID: c}), "total": total})
}

// page: GET /cities/{city}/pages/{slug}. Lugar o evento (no comparten ruta).
func (a *API) page(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, found := a.city(w, r)
	if !found {
		return
	}
	slug, valid := slugParam(r, "slug")
	if !valid {
		pageNotFound(w)
		return
	}
	cities := map[uuid.UUID]City{c.ID: c}
	now := a.now()

	p, err := place.Get(ctx, a.pool, c.ID, slug, now)
	switch {
	case err == nil:
		types, err := place.Types(ctx, a.pool)
		if err != nil {
			a.fail(w, r, "page", err)
			return
		}
		ok(w, map[string]any{"kind": "place", "place": PlaceDetail{
			PlaceCard:   placeCard(p, types, cities),
			Description: p.Description, Photos: p.Photos, Hours: p.Hours,
			SpecialDays: p.SpecialDays, Timezone: p.Timezone, MenuEnabled: p.MenuEnabled,
			UpdatedAt: rfc3339(p.UpdatedAt),
		}})
		return
	case !errors.Is(err, place.ErrNotFound):
		a.fail(w, r, "page", err)
		return
	}

	e, err := event.Get(ctx, a.pool, c.ID, slug)
	if errors.Is(err, event.ErrNotFound) {
		pageNotFound(w)
		return
	}
	if err != nil {
		a.fail(w, r, "page", err)
		return
	}
	// El lugar del evento solo se enlaza si es visible y de la misma ciudad:
	// su página es /<ciudad del evento>/<slug del lugar>.
	var venue *PlaceRef
	if e.StoreID != nil {
		vp, err := place.GetByID(ctx, a.pool, *e.StoreID, []uuid.UUID{c.ID})
		switch {
		case err == nil:
			venue = &PlaceRef{Slug: vp.Slug, Name: vp.Name}
		case !errors.Is(err, place.ErrNotFound):
			a.fail(w, r, "page", err)
			return
		}
	}
	// Un evento virtual no tiene dirección ni coordenadas en público, y el
	// enlace solo sale si es virtual (contracts.md N2.4).
	address, lat, lng, joinURL := e.Address, e.Lat, e.Lng, (*string)(nil)
	if e.LocationKind == event.LocationVirtual {
		address, lat, lng, joinURL = "", nil, nil, e.JoinURL
	}
	ok(w, map[string]any{"kind": "event", "event": EventDetail{
		EventCard:   eventCard(e, cities),
		Description: e.Description, HostName: e.HostName, Photos: e.Photos,
		Address: address, Lat: lat, Lng: lng, Place: venue, JoinURL: joinURL,
		Ended: e.Ended(now), UpdatedAt: rfc3339(e.UpdatedAt),
	}})
}

// discover: GET /discover?limit=. Ciudades publicadas, próximos eventos y un
// grupo por tipo de lugar (solo si tiene lugares), de todas las ciudades.
func (a *API) discover(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	limit, _, valid := paging(w, r, discoverDefault, discoverMax)
	if !valid {
		return
	}
	cities, err := ListPublished(ctx, a.pool)
	if err != nil {
		a.fail(w, r, "discover", err)
		return
	}
	byID := cityMap(cities)
	ids := IDs(cities)

	events, _, err := event.ListUpcoming(ctx, a.pool, ids, limit, 0)
	if err != nil {
		a.fail(w, r, "discover", err)
		return
	}
	types, err := place.Types(ctx, a.pool)
	if err != nil {
		a.fail(w, r, "discover", err)
		return
	}
	now := a.now()
	groups := []PlaceGroup{}
	for _, t := range types {
		list, _, err := place.List(ctx, a.pool, place.ListParams{CityIDs: ids, TypeSlug: t.Slug, Limit: limit}, now)
		if err != nil {
			a.fail(w, r, "discover", err)
			return
		}
		if len(list) > 0 {
			groups = append(groups, PlaceGroup{Type: t, Places: placeCards(list, types, byID)})
		}
	}
	ok(w, map[string]any{"cities": cityCards(cities), "events": eventCards(events, byID), "placeGroups": groups})
}

// sitemap: GET /sitemap. Solo lo visible: departamentos y ciudades, las
// categorías y /<ciudad>/eventos con contenido, lugares y eventos no terminados.
func (a *API) sitemap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cities, err := ListPublished(ctx, a.pool)
	if err != nil {
		a.fail(w, r, "sitemap", err)
		return
	}
	depts, err := ListDepartments(ctx, a.pool)
	if err != nil {
		a.fail(w, r, "sitemap", err)
		return
	}
	types, err := place.Types(ctx, a.pool)
	if err != nil {
		a.fail(w, r, "sitemap", err)
		return
	}
	ids := IDs(cities)
	places, err := place.ListForSitemap(ctx, a.pool, ids, sitemapMax)
	if err != nil {
		a.fail(w, r, "sitemap", err)
		return
	}
	events, err := event.ListForSitemap(ctx, a.pool, ids, sitemapMax)
	if err != nil {
		a.fail(w, r, "sitemap", err)
		return
	}
	ok(w, map[string]any{"entries": buildSitemap(cities, depts, types, places, events)})
}

// buildSitemap arma las entradas en orden: departamentos, ciudades,
// categorías, eventos de cada ciudad, lugares y eventos. Máximo sitemapMax.
func buildSitemap(cities []City, depts []Department, types []place.Type, places []place.SitemapEntry, events []event.SitemapEntry) []SitemapEntry {
	byID := cityMap(cities)
	segment := make(map[string]string, len(types))
	for _, t := range types {
		segment[t.Slug] = t.PathSegment
	}

	// Lo más reciente de cada ciudad, de cada categoría y de sus eventos.
	cityUpdated := map[uuid.UUID]time.Time{}
	type catKey struct {
		city uuid.UUID
		seg  string
	}
	catUpdated := map[catKey]time.Time{}
	eventsUpdated := map[uuid.UUID]time.Time{}
	for _, c := range cities {
		cityUpdated[c.ID] = c.UpdatedAt
	}
	for _, p := range places {
		seg, hasSeg := segment[p.TypeSlug]
		if _, known := byID[p.CityID]; !hasSeg || !known {
			continue
		}
		k := catKey{p.CityID, seg}
		catUpdated[k] = latest(catUpdated[k], p.UpdatedAt)
		cityUpdated[p.CityID] = latest(cityUpdated[p.CityID], p.UpdatedAt)
	}
	for _, e := range events {
		if _, known := byID[e.CityID]; !known {
			continue
		}
		eventsUpdated[e.CityID] = latest(eventsUpdated[e.CityID], e.UpdatedAt)
		cityUpdated[e.CityID] = latest(cityUpdated[e.CityID], e.UpdatedAt)
	}

	out := make([]SitemapEntry, 0, min(sitemapMax, len(depts)+len(cities)+len(catUpdated)+len(eventsUpdated)+len(places)+len(events)))
	add := func(path string, t time.Time) {
		if len(out) < sitemapMax {
			out = append(out, SitemapEntry{Path: path, UpdatedAt: rfc3339(t)})
		}
	}
	for _, d := range depts {
		add("/"+d.Slug, d.UpdatedAt)
	}
	for _, c := range cities {
		add("/"+c.Slug, cityUpdated[c.ID])
	}
	// Por ciudad: sus categorías con contenido, en el orden de los tipos, y
	// luego sus eventos si tiene próximos.
	for _, c := range cities {
		for _, t := range types {
			if u, has := catUpdated[catKey{c.ID, t.PathSegment}]; has {
				add("/"+c.Slug+"/"+t.PathSegment, u)
			}
		}
		if u, has := eventsUpdated[c.ID]; has {
			add("/"+c.Slug+"/"+eventsPath, u)
		}
	}
	for _, p := range places {
		if c, ok := byID[p.CityID]; ok {
			add("/"+c.Slug+"/"+p.Slug, p.UpdatedAt)
		}
	}
	for _, e := range events {
		if c, ok := byID[e.CityID]; ok {
			add("/"+c.Slug+"/"+e.Slug, e.UpdatedAt)
		}
	}
	return out
}

// ---- Ayudas ----

// city resuelve {city} a una ciudad publicada; si no, responde 404.
func (a *API) city(w http.ResponseWriter, r *http.Request) (City, bool) {
	slug, valid := slugParam(r, "city")
	if !valid {
		regionNotFound(w)
		return City{}, false
	}
	c, err := GetPublished(r.Context(), a.pool, slug)
	if errors.Is(err, ErrNotFound) {
		regionNotFound(w)
		return City{}, false
	}
	if err != nil {
		a.fail(w, r, "city", err)
		return City{}, false
	}
	return c, true
}

// slugParam lee una ruta de la URL en minúsculas. Las que no tienen forma de
// ruta (letras, números y guiones) no llegan a la base.
func slugParam(r *http.Request, name string) (string, bool) {
	s := strings.ToLower(chi.URLParam(r, name))
	if s == "" || len(s) > 120 {
		return "", false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return "", false
		}
	}
	return s, true
}

// paging lee limit (1..max, def) y offset (0..maxOffset). Si no son válidos
// responde 400 y devuelve false.
func paging(w http.ResponseWriter, r *http.Request, def, maxLimit int) (int32, int32, bool) {
	q := r.URL.Query()
	limit, okL := intParam(q.Get("limit"), def, 1, maxLimit)
	offset, okO := intParam(q.Get("offset"), 0, 0, maxOffset)
	if !okL || !okO {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST",
			"limit debe estar entre 1 y "+strconv.Itoa(maxLimit)+" y offset entre 0 y "+strconv.Itoa(maxOffset)+".")
		return 0, 0, false
	}
	return int32(limit), int32(offset), true // #nosec G115 -- acotados arriba
}

func intParam(s string, def, lo, hi int) (int, bool) {
	if s == "" {
		return def, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, false
	}
	return n, true
}

func typeByPath(types []place.Type, seg string) (place.Type, bool) {
	for _, t := range types {
		if strings.EqualFold(t.PathSegment, seg) {
			return t, true
		}
	}
	return place.Type{}, false
}

func cityMap(cities []City) map[uuid.UUID]City {
	m := make(map[uuid.UUID]City, len(cities))
	for _, c := range cities {
		m[c.ID] = c
	}
	return m
}

func cityCard(c City) CityCard {
	return CityCard{
		Slug: c.Slug, Name: c.Name, Summary: c.Summary, CoverKey: c.CoverKey,
		Department: CityRef{Slug: c.DepartmentSlug, Name: c.DepartmentName},
	}
}

func cityCards(cities []City) []CityCard {
	out := make([]CityCard, 0, len(cities))
	for _, c := range cities {
		out = append(out, cityCard(c))
	}
	return out
}

func placeCard(p place.Place, types []place.Type, cities map[uuid.UUID]City) PlaceCard {
	t := place.Type{Slug: p.TypeSlug}
	for _, tt := range types {
		if tt.Slug == p.TypeSlug {
			t = tt
			break
		}
	}
	var photo place.Photo
	if len(p.Photos) > 0 {
		photo = p.Photos[0]
	}
	c := cities[p.CityID]
	return PlaceCard{
		Slug: p.Slug, Name: p.Name, Type: t, Summary: p.Summary(), Color: p.Color,
		Photo: photo, Address: p.Address, Lat: p.Lat, Lng: p.Lng, IsExample: p.IsExample,
		OpenStatus: p.OpenStatus, City: CityRef{Slug: c.Slug, Name: c.Name},
	}
}

func placeCards(list []place.Place, types []place.Type, cities map[uuid.UUID]City) []PlaceCard {
	out := make([]PlaceCard, 0, len(list))
	for _, p := range list {
		out = append(out, placeCard(p, types, cities))
	}
	return out
}

func eventCard(e event.Event, cities map[uuid.UUID]City) EventCard {
	var photo place.Photo
	if len(e.Photos) > 0 {
		photo = e.Photos[0]
	}
	c := cities[e.CityID]
	return EventCard{
		Slug: e.Slug, Title: e.Title, StartsAt: rfc3339(e.StartsAt), EndsAt: rfc3339(e.EndsAt),
		Timezone: e.Timezone, VenueName: e.VenueName, Color: e.Color, Photo: photo,
		IsExample: e.IsExample, City: CityRef{Slug: c.Slug, Name: c.Name}, LocationKind: e.LocationKind,
	}
}

func eventCards(list []event.Event, cities map[uuid.UUID]City) []EventCard {
	out := make([]EventCard, 0, len(list))
	for _, e := range list {
		out = append(out, eventCard(e, cities))
	}
	return out
}

// rfc3339 deja la fecha en UTC y sin fracciones de segundo.
func rfc3339(t time.Time) time.Time { return t.UTC().Truncate(time.Second) }

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func ok(w http.ResponseWriter, v any) {
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.WriteJSON(w, http.StatusOK, v)
}

func regionNotFound(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusNotFound, "REGION_NOT_FOUND", "No encontramos esta ciudad o región.")
}

func pageNotFound(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusNotFound, "PAGE_NOT_FOUND", "No encontramos esta página.")
}

func (a *API) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	a.log.ErrorContext(r.Context(), "public "+op, "error", err)
	httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "No pudimos cargar esta página. Intenta de nuevo.")
}
