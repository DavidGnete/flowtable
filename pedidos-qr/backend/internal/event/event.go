// Package event lee los eventos públicos (contracts.md N1.2 y N1.3) y, desde
// N2, deja que cada persona cree y edite los suyos (me.go, contracts.md N2.4).
//
// La parte pública no lee ciudades: las ciudades publicadas le llegan del
// módulo city como lista de IDs, y solo devuelve eventos de esas ciudades.
// La parte de la persona sí lee la ruta y el nombre de la ciudad (me.sql),
// porque city importa event y no puede ser al revés.
package event

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/event/eventdb"
	"pedidos-qr/backend/internal/place"
)

// ErrNotFound: el evento no existe o no es visible. No se distingue.
var ErrNotFound = errors.New("event: not found")

// Event es un evento visible.
type Event struct {
	ID          uuid.UUID
	Slug        string
	Title       string
	Description string
	HostName    string
	StartsAt    time.Time
	EndsAt      time.Time
	Timezone    string
	VenueName   string
	Address     string
	Lat, Lng    *float64
	Color       string
	IsExample   bool
	CityID      uuid.UUID
	StoreID     *uuid.UUID // lugar donde ocurre, si lo hay (puede no ser visible)
	UpdatedAt   time.Time
	// LocationKind es "in_person" o "virtual". JoinURL solo existe si es virtual.
	LocationKind string
	JoinURL      *string
	// En listados solo la primera foto; en la página, hasta place.PhotoLimit.
	Photos []place.Photo

	limits []byte // events.limits
}

// Ended dice si el evento ya terminó en el instante now.
func (e Event) Ended(now time.Time) bool { return !now.Before(e.EndsAt) }

// DB es lo que necesitan las consultas: *pgxpool.Pool y pgx.Tx lo cumplen.
type DB = eventdb.DBTX

// ListUpcoming devuelve una página de eventos visibles que no han terminado,
// por fecha de inicio, con su primera foto, y el total sin paginar.
func ListUpcoming(ctx context.Context, db DB, cityIDs []uuid.UUID, limit, offset int32) ([]Event, int, error) {
	q := eventdb.New(db)
	rows, err := q.ListUpcomingEvents(ctx, eventdb.ListUpcomingEventsParams{CityIds: cityIDs, MaxRows: limit, SkipRows: offset})
	if err != nil {
		return nil, 0, fmt.Errorf("list events: %w", err)
	}
	total, err := CountUpcoming(ctx, db, cityIDs)
	if err != nil {
		return nil, 0, err
	}
	events := make([]Event, 0, len(rows))
	for _, r := range rows {
		events = append(events, fromRow(eventdb.GetVisibleEventRow(r)))
	}
	if err := fillPhotos(ctx, q, events, false); err != nil {
		return nil, 0, err
	}
	return events, total, nil
}

// CountUpcoming cuenta los eventos visibles que no han terminado.
func CountUpcoming(ctx context.Context, db DB, cityIDs []uuid.UUID) (int, error) {
	n, err := eventdb.New(db).CountUpcomingEvents(ctx, cityIDs)
	if err != nil {
		return 0, fmt.Errorf("count events: %w", err)
	}
	return int(n), nil
}

// Get devuelve la página de un evento visible de la ciudad cityID (que el
// llamador ya comprobó publicada), aunque haya terminado.
func Get(ctx context.Context, db DB, cityID uuid.UUID, slug string) (Event, error) {
	q := eventdb.New(db)
	row, err := q.GetVisibleEvent(ctx, eventdb.GetVisibleEventParams{Slug: slug, CityID: cityID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, fmt.Errorf("get event: %w", err)
	}
	events := []Event{fromRow(row)}
	if err := fillPhotos(ctx, q, events, true); err != nil {
		return Event{}, err
	}
	return events[0], nil
}

// SitemapEntry es un evento visible no terminado para el mapa del sitio.
type SitemapEntry struct {
	Slug      string
	CityID    uuid.UUID
	UpdatedAt time.Time
}

// ListForSitemap lista hasta maxRows eventos visibles no terminados.
func ListForSitemap(ctx context.Context, db DB, cityIDs []uuid.UUID, maxRows int32) ([]SitemapEntry, error) {
	rows, err := eventdb.New(db).ListUpcomingEventsForSitemap(ctx, eventdb.ListUpcomingEventsForSitemapParams{CityIds: cityIDs, MaxRows: maxRows})
	if err != nil {
		return nil, fmt.Errorf("list events for sitemap: %w", err)
	}
	out := make([]SitemapEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, SitemapEntry{Slug: r.Slug, CityID: r.CityID, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

func fromRow(r eventdb.GetVisibleEventRow) Event {
	return Event{
		ID: r.ID, Slug: r.Slug, Title: r.Title, Description: r.Description, HostName: r.HostName,
		StartsAt: r.StartsAt, EndsAt: r.EndsAt, Timezone: r.Timezone, VenueName: r.VenueName,
		Address: r.Address, Lat: place.Float(r.Lat), Lng: place.Float(r.Lng), Color: r.PageColor,
		IsExample: r.IsExample, CityID: r.CityID, StoreID: r.StoreID, UpdatedAt: r.UpdatedAt,
		LocationKind: r.LocationKind, JoinURL: r.JoinUrl,
		limits: r.Limits,
	}
}

// fillPhotos carga las fotos de todos los eventos con una consulta: todas las
// permitidas si detail, si no solo la primera. Mismo tope que los lugares.
func fillPhotos(ctx context.Context, q *eventdb.Queries, events []Event, detail bool) error {
	if len(events) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(events))
	limits := make(map[uuid.UUID]int, len(events))
	for i, e := range events {
		ids[i] = e.ID
		limits[e.ID] = 1
		if detail {
			limits[e.ID] = place.PhotoLimit(e.limits)
		}
	}
	rows, err := q.ListEventPhotos(ctx, eventdb.ListEventPhotosParams{EventIds: ids, PerEvent: place.MaxPhotos})
	if err != nil {
		return fmt.Errorf("list event photos: %w", err)
	}
	by := map[uuid.UUID][]place.Photo{}
	for _, r := range rows {
		if len(by[r.EventID]) < limits[r.EventID] {
			by[r.EventID] = append(by[r.EventID], place.Photo{Key: r.ImageKey, Alt: r.Alt})
		}
	}
	for i := range events {
		events[i].Photos = by[events[i].ID]
		if events[i].Photos == nil {
			events[i].Photos = []place.Photo{}
		}
	}
	return nil
}
