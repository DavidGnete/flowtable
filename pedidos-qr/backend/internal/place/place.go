// Package place lee los lugares públicos: tipos, fotos, horarios y estado de
// apertura (contracts.md N1.2 y N1.3). Un lugar es un store: este módulo solo
// lee sus columnas públicas y siempre con status = 'published'.
//
// No lee ciudades: las ciudades publicadas le llegan del módulo city como
// lista de IDs, y solo devuelve lugares de esas ciudades.
package place

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"pedidos-qr/backend/internal/place/placedb"
)

// ErrNotFound: el lugar no existe o no es visible. No se distingue.
var ErrNotFound = errors.New("place: not found")

// MaxPhotos es el tope de fotos de esta versión, diga lo que diga limits.
const MaxPhotos = 3

// SpecialDaysAhead son los días hacia adelante que se muestran de días especiales.
const SpecialDaysAhead = 60

// summaryRunes es el largo máximo del resumen de una tarjeta.
const summaryRunes = 160

// Type es un tipo de lugar. Es dato (place_types), nunca código (regla 10).
type Type struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	NamePlural  string `json:"namePlural"`
	PathSegment string `json:"pathSegment"`
	SchemaType  string `json:"schemaType"`
}

// Photo es una llave de imagen (stores/… o demo/…) con su texto alternativo.
type Photo struct {
	Key string `json:"key"`
	Alt string `json:"alt"`
}

// Place es un lugar visible.
type Place struct {
	ID          uuid.UUID
	Slug        string
	Name        string
	TypeSlug    string
	Description string
	Color       string
	Address     string
	Lat, Lng    *float64
	IsExample   bool
	Timezone    string
	CityID      uuid.UUID
	MenuEnabled bool
	UpdatedAt   time.Time
	// Photos: en listados solo la primera; en la página, hasta PhotoLimit.
	Photos     []Photo
	OpenStatus OpenStatus
	// Solo en la página del lugar.
	Hours       []DayHours
	SpecialDays []SpecialDay

	limits []byte // stores.limits
}

// Summary es la descripción cortada a 160 caracteres sin partir palabras.
func (p Place) Summary() string { return Summary(p.Description) }

// DB es lo que necesitan las consultas: *pgxpool.Pool y pgx.Tx lo cumplen.
type DB = placedb.DBTX

// Types lista los tipos de lugar en su orden.
func Types(ctx context.Context, db DB) ([]Type, error) {
	rows, err := placedb.New(db).ListPlaceTypes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list place types: %w", err)
	}
	out := make([]Type, 0, len(rows))
	for _, r := range rows {
		out = append(out, Type{Slug: r.Slug, Name: r.Name, NamePlural: r.NamePlural, PathSegment: r.PathSegment, SchemaType: r.SchemaType})
	}
	return out, nil
}

// ListParams filtra un listado. TypeSlug vacío trae todos los tipos.
type ListParams struct {
	CityIDs  []uuid.UUID
	TypeSlug string
	Limit    int32
	Offset   int32
}

// List devuelve una página de lugares visibles, con su primera foto y su
// estado de apertura, y el total sin paginar.
func List(ctx context.Context, db DB, p ListParams, now time.Time) ([]Place, int, error) {
	q := placedb.New(db)
	var typ *string
	if p.TypeSlug != "" {
		typ = &p.TypeSlug
	}
	rows, err := q.ListVisiblePlaces(ctx, placedb.ListVisiblePlacesParams{
		CityIds: p.CityIDs, PlaceType: typ, MaxRows: p.Limit, SkipRows: p.Offset,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list places: %w", err)
	}
	total, err := q.CountVisiblePlaces(ctx, placedb.CountVisiblePlacesParams{CityIds: p.CityIDs, PlaceType: typ})
	if err != nil {
		return nil, 0, fmt.Errorf("count places: %w", err)
	}
	places := make([]Place, 0, len(rows))
	for _, r := range rows {
		places = append(places, fromRow(placedb.GetVisiblePlaceRow(r)))
	}
	if err := fill(ctx, q, places, now, false); err != nil {
		return nil, 0, err
	}
	return places, int(total), nil
}

// CountByType cuenta los lugares visibles de cada tipo (slug del tipo).
func CountByType(ctx context.Context, db DB, cityIDs []uuid.UUID) (map[string]int, error) {
	rows, err := placedb.New(db).CountVisiblePlacesByType(ctx, cityIDs)
	if err != nil {
		return nil, fmt.Errorf("count places by type: %w", err)
	}
	out := make(map[string]int, len(rows))
	for _, r := range rows {
		out[r.PlaceType] = int(r.Places)
	}
	return out, nil
}

// Get devuelve la página de un lugar visible de la ciudad cityID (que el
// llamador ya comprobó publicada): fotos, horario, días especiales y estado.
func Get(ctx context.Context, db DB, cityID uuid.UUID, slug string, now time.Time) (Place, error) {
	q := placedb.New(db)
	row, err := q.GetVisiblePlace(ctx, placedb.GetVisiblePlaceParams{Slug: slug, CityID: &cityID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Place{}, ErrNotFound
	}
	if err != nil {
		return Place{}, fmt.Errorf("get place: %w", err)
	}
	places := []Place{fromRow(row)}
	if err := fill(ctx, q, places, now, true); err != nil {
		return Place{}, err
	}
	return places[0], nil
}

// GetByID devuelve un lugar visible de alguna de cityIDs, sin fotos ni
// horario (para enlazarlo desde un evento).
func GetByID(ctx context.Context, db DB, id uuid.UUID, cityIDs []uuid.UUID) (Place, error) {
	row, err := placedb.New(db).GetVisiblePlaceByID(ctx, placedb.GetVisiblePlaceByIDParams{ID: id, CityIds: cityIDs})
	if errors.Is(err, pgx.ErrNoRows) {
		return Place{}, ErrNotFound
	}
	if err != nil {
		return Place{}, fmt.Errorf("get place by id: %w", err)
	}
	return fromRow(placedb.GetVisiblePlaceRow(row)), nil
}

// SitemapEntry es un lugar visible para el mapa del sitio.
type SitemapEntry struct {
	Slug      string
	TypeSlug  string
	CityID    uuid.UUID
	UpdatedAt time.Time
}

// ListForSitemap lista hasta maxRows lugares visibles de cityIDs.
func ListForSitemap(ctx context.Context, db DB, cityIDs []uuid.UUID, maxRows int32) ([]SitemapEntry, error) {
	rows, err := placedb.New(db).ListVisiblePlacesForSitemap(ctx, placedb.ListVisiblePlacesForSitemapParams{CityIds: cityIDs, MaxRows: maxRows})
	if err != nil {
		return nil, fmt.Errorf("list places for sitemap: %w", err)
	}
	out := make([]SitemapEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, SitemapEntry{Slug: r.Slug, TypeSlug: r.PlaceType, CityID: r.CityID, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

func fromRow(r placedb.GetVisiblePlaceRow) Place {
	return Place{
		ID: r.ID, Slug: r.Slug, Name: r.Name, TypeSlug: r.PlaceType, Description: r.Description,
		Color: r.PageColor, Address: r.Address, Lat: Float(r.Lat), Lng: Float(r.Lng),
		IsExample: r.IsExample, Timezone: r.Timezone, CityID: r.CityID, MenuEnabled: r.MenuEnabled,
		UpdatedAt: r.UpdatedAt,
		limits:    r.Limits,
	}
}

// fill carga fotos, horario y días especiales de todos los lugares con tres
// consultas, y calcula el estado de apertura. detail agrega todas las fotos
// permitidas, la semana y los días especiales; si no, solo la primera foto.
func fill(ctx context.Context, q *placedb.Queries, places []Place, now time.Time, detail bool) error {
	if len(places) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(places))
	limits := make(map[uuid.UUID]int, len(places))
	for i, p := range places {
		ids[i] = p.ID
		limits[p.ID] = PhotoLimit(p.limits)
		if !detail {
			limits[p.ID] = 1
		}
	}

	photos, err := q.ListPlacePhotos(ctx, placedb.ListPlacePhotosParams{StoreIds: ids, PerPlace: MaxPhotos})
	if err != nil {
		return fmt.Errorf("list place photos: %w", err)
	}
	photosBy := map[uuid.UUID][]Photo{}
	for _, ph := range photos {
		if len(photosBy[ph.StoreID]) < limits[ph.StoreID] {
			photosBy[ph.StoreID] = append(photosBy[ph.StoreID], Photo{Key: ph.ImageKey, Alt: ph.Alt})
		}
	}

	hours, err := q.ListPlaceHours(ctx, ids)
	if err != nil {
		return fmt.Errorf("list place hours: %w", err)
	}
	specials, err := q.ListPlaceSpecialDays(ctx, ids)
	if err != nil {
		return fmt.Errorf("list place special days: %w", err)
	}
	sched := make(map[uuid.UUID]*Schedule, len(places))
	for _, id := range ids {
		sched[id] = &Schedule{}
	}
	for _, h := range hours {
		o, c := minutes(h.Opens), minutes(h.Closes)
		if o >= 0 && c >= 0 {
			sched[h.StoreID].AddHours(int(h.Weekday), o, c)
		}
	}
	specialsBy := map[uuid.UUID][]placedb.ListPlaceSpecialDaysRow{}
	for _, d := range specials {
		o, c := minutes(d.Opens), minutes(d.Closes)
		if d.Closed || (o >= 0 && c >= 0) {
			sched[d.StoreID].AddSpecial(d.Day, d.Closed, o, c)
		}
		specialsBy[d.StoreID] = append(specialsBy[d.StoreID], d)
	}

	for i := range places {
		p := &places[i]
		p.Photos = photosBy[p.ID]
		if p.Photos == nil {
			p.Photos = []Photo{}
		}
		loc := Location(p.Timezone)
		s := sched[p.ID]
		p.OpenStatus = s.Status(now, loc)
		if detail {
			p.Hours = s.Week()
			p.SpecialDays = upcomingSpecialDays(specialsBy[p.ID], now, loc)
		}
	}
	return nil
}

// upcomingSpecialDays deja los días especiales de hoy a SpecialDaysAhead días,
// según la fecha local del lugar.
func upcomingSpecialDays(rows []placedb.ListPlaceSpecialDaysRow, now time.Time, loc *time.Location) []SpecialDay {
	if loc == nil {
		loc = time.UTC
	}
	local := now.In(loc)
	from := local.Format(time.DateOnly)
	to := local.AddDate(0, 0, SpecialDaysAhead).Format(time.DateOnly)
	out := []SpecialDay{}
	for _, d := range rows {
		if d.Day < from || d.Day >= to { // YYYY-MM-DD se compara como texto
			continue
		}
		sd := SpecialDay{Day: d.Day, Closed: d.Closed, Note: d.Note}
		if !d.Closed {
			if o, c := minutes(d.Opens), minutes(d.Closes); o >= 0 && c >= 0 {
				os, cs := hhmm(o), hhmm(c)
				sd.Opens, sd.Closes = &os, &cs
			}
		}
		out = append(out, sd)
	}
	return out
}

// PhotoLimit es el número de fotos que entrega la API para un lugar o evento:
// limits.photos, entre 1 y MaxPhotos; 3 si no está o no es válido.
func PhotoLimit(limits []byte) int {
	var l struct {
		Photos *float64 `json:"photos"`
	}
	if err := json.Unmarshal(limits, &l); err != nil || l.Photos == nil {
		return MaxPhotos
	}
	switch n := *l.Photos; {
	case n >= MaxPhotos:
		return MaxPhotos
	case n < 1:
		return 1 // un lugar visible tiene al menos una foto
	default:
		return int(n)
	}
}

// Summary corta s a 160 caracteres sin partir palabras, con "…" si lo corta.
// Los saltos de línea y espacios repetidos quedan como un solo espacio.
func Summary(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= summaryRunes {
		return s
	}
	rs := []rune(s)
	cut := string(rs[:summaryRunes-1]) // deja espacio para "…"
	if i := strings.LastIndexByte(cut, ' '); i > 0 && rs[summaryRunes-1] != ' ' {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:-") + "…"
}

// Float convierte un numeric de PostgreSQL en *float64 (nil si es NULL).
func Float(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	return &f.Float64
}

// minutes convierte una hora de PostgreSQL en minutos desde la medianoche;
// -1 si es NULL.
func minutes(t pgtype.Time) int {
	if !t.Valid {
		return -1
	}
	return int(t.Microseconds / int64(time.Minute/time.Microsecond))
}
