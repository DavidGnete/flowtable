package place

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/place/placedb"
	"pedidos-qr/backend/internal/platform/httpx"
)

// Lugares de la persona (contracts.md N2.3): lo que ve y edita su dueño.

// MissingPhotos es lo único que puede faltar para publicar
// (PlaceEditable.missing y NOT_READY): nombre, tipo y ciudad se piden al
// crear, y descripción, dirección y horario son opcionales (decisión del
// usuario, 27 dic 2026; la página pública oculta lo que falte).
const MissingPhotos = "photos"

// CityRef es la ciudad de un lugar.
type CityRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// EditablePhoto es una foto del lugar, con su id para editarla.
type EditablePhoto struct {
	ID       uuid.UUID `json:"id"`
	Key      string    `json:"key"`
	Alt      string    `json:"alt"`
	Position int32     `json:"position"`
}

// EditableSpecialDay es un día especial con su id.
type EditableSpecialDay struct {
	ID     uuid.UUID `json:"id"`
	Day    string    `json:"day"` // YYYY-MM-DD
	Closed bool      `json:"closed"`
	Opens  *string   `json:"opens"`
	Closes *string   `json:"closes"`
	Note   string    `json:"note"`
}

// Limits son los topes efectivos del lugar (regla 12).
type Limits struct {
	Photos int `json:"photos"`
}

// Editable es PlaceEditable (contracts.md N2.3).
type Editable struct {
	ID             uuid.UUID            `json:"id"`
	Slug           string               `json:"slug"`
	Name           string               `json:"name"`
	Type           Type                 `json:"type"`
	City           CityRef              `json:"city"`
	Color          string               `json:"color"`
	Description    string               `json:"description"`
	Address        string               `json:"address"`
	Lat            *float64             `json:"lat"`
	Lng            *float64             `json:"lng"`
	Status         string               `json:"status"`
	ModerationNote string               `json:"moderationNote"`
	Photos         []EditablePhoto      `json:"photos"`
	Hours          []DayHours           `json:"hours"`
	SpecialDays    []EditableSpecialDay `json:"specialDays"`
	Limits         Limits               `json:"limits"`
	MenuEnabled    bool                 `json:"menuEnabled"`
	PublicPath     string               `json:"publicPath"`
	Missing        []string             `json:"missing"`
	CreatedAt      time.Time            `json:"createdAt"`
	UpdatedAt      time.Time            `json:"updatedAt"`
}

// ListItem es un lugar en el listado de la persona.
type ListItem struct {
	ID         uuid.UUID `json:"id"`
	Slug       string    `json:"slug"`
	Name       string    `json:"name"`
	Type       Type      `json:"type"`
	City       CityRef   `json:"city"`
	Color      string    `json:"color"`
	Status     string    `json:"status"`
	Photo      *Photo    `json:"photo"`
	PublicPath string    `json:"publicPath"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// errPlaceNotFound: el lugar no existe, está eliminado o no es de la persona.
// No se distingue (404 PLACE_NOT_FOUND).
var errPlaceNotFound = errors.New("place: not owned")

// PublicPath es la ruta pública de un lugar: /<ciudad>/<slug>.
func PublicPath(citySlug, slug string) string {
	return "/" + citySlug + "/" + slug
}

// Missing dice qué le falta a un lugar para publicarse: solo la primera
// foto. Nombre, tipo y ciudad siempre están (se piden al crear y no se
// pueden vaciar).
func Missing(photos int) []string {
	out := []string{}
	if photos < 1 {
		out = append(out, MissingPhotos)
	}
	return out
}

// ownedPlaceID devuelve el id del lugar slug si la persona es su dueña y no
// está eliminado; si no, errPlaceNotFound.
func ownedPlaceID(ctx context.Context, db DB, userID uuid.UUID, slug string) (uuid.UUID, error) {
	// Una ruta imposible (NUL, UTF-8 inválido, mayúsculas…) no existe: 404
	// sin consultar la base, que con un NUL respondería un error (500).
	if !httpx.ValidSlug(slug) {
		return uuid.Nil, errPlaceNotFound
	}
	id, err := placedb.New(db).GetOwnedPlaceID(ctx, placedb.GetOwnedPlaceIDParams{Slug: slug, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errPlaceNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("owned place: %w", err)
	}
	return id, nil
}

// loadEditable arma el PlaceEditable. Corre dentro de db.WithTenant del
// lugar: fotos, horario y días especiales de un borrador no son públicos.
func loadEditable(ctx context.Context, q *placedb.Queries, id uuid.UUID, now time.Time) (Editable, error) {
	row, err := q.GetEditablePlace(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Editable{}, errPlaceNotFound
	}
	if err != nil {
		return Editable{}, fmt.Errorf("get editable place: %w", err)
	}

	photoRows, err := q.ListEditablePhotos(ctx, id)
	if err != nil {
		return Editable{}, fmt.Errorf("list editable photos: %w", err)
	}
	photos := make([]EditablePhoto, 0, len(photoRows))
	for _, p := range photoRows {
		photos = append(photos, EditablePhoto{ID: p.ID, Key: p.ImageKey, Alt: p.Alt, Position: p.Position})
	}

	hourRows, err := q.ListPlaceHours(ctx, []uuid.UUID{id})
	if err != nil {
		return Editable{}, fmt.Errorf("list place hours: %w", err)
	}
	var sched Schedule
	for _, h := range hourRows {
		if o, c := minutes(h.Opens), minutes(h.Closes); o >= 0 && c >= 0 {
			sched.AddHours(int(h.Weekday), o, c)
		}
	}

	loc := Location(row.Timezone)
	if loc == nil {
		loc = time.UTC
	}
	dayRows, err := q.ListEditableSpecialDays(ctx, placedb.ListEditableSpecialDaysParams{
		StoreID: id, FromDay: now.In(loc).Format(time.DateOnly),
	})
	if err != nil {
		return Editable{}, fmt.Errorf("list special days: %w", err)
	}
	days := make([]EditableSpecialDay, 0, len(dayRows))
	for _, d := range dayRows {
		sd := EditableSpecialDay{ID: d.ID, Day: d.Day, Closed: d.Closed, Note: d.Note}
		if !d.Closed {
			if o, c := minutes(d.Opens), minutes(d.Closes); o >= 0 && c >= 0 {
				os, cs := hhmm(o), hhmm(c)
				sd.Opens, sd.Closes = &os, &cs
			}
		}
		days = append(days, sd)
	}

	return Editable{
		ID: row.ID, Slug: row.Slug, Name: row.Name,
		Type: Type{
			Slug: row.TypeSlug, Name: row.TypeName, NamePlural: row.NamePlural,
			PathSegment: row.PathSegment, SchemaType: row.SchemaType,
		},
		City:           CityRef{Slug: row.CitySlug, Name: row.CityName},
		Color:          row.PageColor,
		Description:    row.Description,
		Address:        row.Address,
		Lat:            Float(row.Lat),
		Lng:            Float(row.Lng),
		Status:         row.Status,
		ModerationNote: row.ModerationNote,
		Photos:         photos,
		Hours:          sched.Week(),
		SpecialDays:    days,
		Limits:         Limits{Photos: PhotoLimit(row.Limits)},
		MenuEnabled:    row.MenuEnabled,
		PublicPath:     PublicPath(row.CitySlug, row.Slug),
		Missing:        Missing(len(photos)),
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}, nil
}
