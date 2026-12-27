// Package city lee departamentos y ciudades, y expone la API pública de la
// plataforma bajo /api/public (contracts.md N1.3), que arma con los módulos
// place y event.
//
// Ninguna ciudad tiene código propio (regla 15): una ciudad nueva se publica
// solo con datos.
package city

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/city/citydb"
	"pedidos-qr/backend/internal/place"
)

// ErrNotFound: la ciudad o el departamento no existe o no es visible.
var ErrNotFound = errors.New("city: not found")

// MaxCities acota las listas de ciudades y departamentos (Colombia tiene
// unos 1.100 municipios).
const MaxCities = 2000

// City es una ciudad publicada.
type City struct {
	ID             uuid.UUID
	Slug           string
	Name           string
	Summary        string
	CoverKey       *string
	Lat, Lng       *float64
	UpdatedAt      time.Time
	DepartmentSlug string
	DepartmentName string
}

// Department es un departamento visible: publicado y con ciudades publicadas.
type Department struct {
	ID        uuid.UUID
	Slug      string
	Name      string
	Summary   string
	CityCount int
	UpdatedAt time.Time
}

// DB es lo que necesitan las consultas: *pgxpool.Pool y pgx.Tx lo cumplen.
type DB = citydb.DBTX

// ListPublished lista las ciudades publicadas, por nombre.
func ListPublished(ctx context.Context, db DB) ([]City, error) {
	rows, err := citydb.New(db).ListPublishedCities(ctx, MaxCities)
	if err != nil {
		return nil, fmt.Errorf("list cities: %w", err)
	}
	out := make([]City, 0, len(rows))
	for _, r := range rows {
		out = append(out, fromRow(citydb.GetPublishedCityRow(r)))
	}
	return out, nil
}

// GetPublished devuelve una ciudad publicada por su ruta.
func GetPublished(ctx context.Context, db DB, slug string) (City, error) {
	row, err := citydb.New(db).GetPublishedCity(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return City{}, ErrNotFound
	}
	if err != nil {
		return City{}, fmt.Errorf("get city: %w", err)
	}
	return fromRow(row), nil
}

// ListDepartments lista los departamentos visibles, por nombre.
func ListDepartments(ctx context.Context, db DB) ([]Department, error) {
	rows, err := citydb.New(db).ListVisibleDepartments(ctx, MaxCities)
	if err != nil {
		return nil, fmt.Errorf("list departments: %w", err)
	}
	out := make([]Department, 0, len(rows))
	for _, r := range rows {
		out = append(out, Department{ID: r.ID, Slug: r.Slug, Name: r.Name, Summary: r.Summary, CityCount: int(r.CityCount), UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

// GetDepartment devuelve un departamento visible por su ruta, con sus
// ciudades publicadas.
func GetDepartment(ctx context.Context, db DB, slug string) (Department, []City, error) {
	q := citydb.New(db)
	d, err := q.GetVisibleDepartment(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return Department{}, nil, ErrNotFound
	}
	if err != nil {
		return Department{}, nil, fmt.Errorf("get department: %w", err)
	}
	rows, err := q.ListPublishedCitiesByDepartment(ctx, citydb.ListPublishedCitiesByDepartmentParams{DepartmentID: d.ID, MaxRows: MaxCities})
	if err != nil {
		return Department{}, nil, fmt.Errorf("list department cities: %w", err)
	}
	cities := make([]City, 0, len(rows))
	for _, r := range rows {
		cities = append(cities, fromRow(citydb.GetPublishedCityRow(r)))
	}
	return Department{ID: d.ID, Slug: d.Slug, Name: d.Name, Summary: d.Summary, CityCount: len(cities)}, cities, nil
}

func fromRow(r citydb.GetPublishedCityRow) City {
	return City{
		ID: r.ID, Slug: r.Slug, Name: r.Name, Summary: r.Summary, CoverKey: r.CoverKey,
		Lat: place.Float(r.Lat), Lng: place.Float(r.Lng), UpdatedAt: r.UpdatedAt,
		DepartmentSlug: r.DepartmentSlug, DepartmentName: r.DepartmentName,
	}
}

// IDs devuelve los IDs de las ciudades.
func IDs(cities []City) []uuid.UUID {
	ids := make([]uuid.UUID, len(cities))
	for i, c := range cities {
		ids[i] = c.ID
	}
	return ids
}
