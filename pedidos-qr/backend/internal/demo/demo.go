// Package demo crea los locales ficticios de la demo (make seed).
//
// Usa el rol app_api y las mismas consultas que la aplicación: el seed
// también comprueba que el aislamiento funciona. Correrlo dos veces no
// duplica nada.
package demo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/catalog/catalogdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/tenant"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// Store resume un local sembrado y sus puntos QR.
type Store struct {
	Slug    string
	Name    string
	Created bool // false si ya existía
	Points  []Point
}

// Point es un punto QR con su token.
type Point struct {
	Label string
	Token string
}

// Slugs devuelve los slugs de los tres locales de la demo.
func Slugs() []string {
	out := make([]string, len(stores))
	for i, s := range stores {
		out[i] = s.Slug
	}
	return out
}

// Seed crea los tres locales si no existen y devuelve sus puntos QR.
func Seed(ctx context.Context, pool *pgxpool.Pool) ([]Store, error) {
	out := make([]Store, 0, len(stores))
	for _, spec := range stores {
		s, err := ensure(ctx, pool, spec)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", spec.Slug, err)
		}
		out = append(out, s)
	}
	return out, nil
}

// SeedEmpty crea un local sin productos para ver el estado "catálogo vacío".
func SeedEmpty(ctx context.Context, pool *pgxpool.Pool) (Store, error) {
	return ensure(ctx, pool, emptyStore)
}

// SetOpen abre o cierra un local de la demo por su slug.
func SetOpen(ctx context.Context, pool *pgxpool.Pool, slug string, open bool) error {
	n, err := tenantdb.New(pool).SetStoreOpenBySlug(ctx, tenantdb.SetStoreOpenBySlugParams{Slug: slug, IsOpen: open})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("no existe el local %q", slug)
	}
	return nil
}

func ensure(ctx context.Context, pool *pgxpool.Pool, spec storeSpec) (Store, error) {
	q := tenantdb.New(pool)
	out := Store{Slug: spec.Slug, Name: spec.Name}

	id, err := q.GetStoreIDBySlug(ctx, spec.Slug)
	switch {
	case err == nil:
		// Ya existe: solo se leen sus puntos.
	case errors.Is(err, pgx.ErrNoRows):
		id, err = create(ctx, pool, spec)
		if err != nil {
			return Store{}, err
		}
		out.Created = true
	default:
		return Store{}, err
	}

	err = db.WithTenant(ctx, pool, id, func(tx pgx.Tx) error {
		points, err := tenantdb.New(tx).ListActiveServicePoints(ctx)
		if err != nil {
			return err
		}
		for _, p := range points {
			out.Points = append(out.Points, Point{Label: p.Label, Token: p.QrToken})
		}
		return nil
	})
	return out, err
}

func create(ctx context.Context, pool *pgxpool.Pool, spec storeSpec) (uuid.UUID, error) {
	themeJSON, err := json.Marshal(map[string]string{"preset": spec.Preset})
	if err != nil {
		return uuid.Nil, err
	}

	// El local y su catálogo se crean en una sola transacción: si algo falla,
	// no queda un local a medias. stores no tiene RLS, así que se inserta
	// antes de fijar app.store_id.
	var id uuid.UUID
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		id, err = tenantdb.New(tx).InsertStore(ctx, tenantdb.InsertStoreParams{
			Slug: spec.Slug, Name: spec.Name, BusinessType: spec.BusinessType,
			DefaultTaxBps: spec.DefaultTaxBps, HasPreparation: spec.HasPreparation,
			AcceptsTips: spec.AcceptsTips, AcceptsOnline: false, AcceptsCounter: true,
			IsOpen: true, Theme: themeJSON,
		})
		if err != nil {
			return fmt.Errorf("insert store: %w", err)
		}
		if err := db.SetTenant(ctx, tx, id); err != nil {
			return err
		}
		return fill(ctx, tx, spec)
	})
	return id, err
}

func fill(ctx context.Context, tx pgx.Tx, spec storeSpec) error {
	tq, cq := tenantdb.New(tx), catalogdb.New(tx)

	for _, p := range spec.Points {
		if _, err := tq.CreateServicePoint(ctx, tenantdb.CreateServicePointParams{
			Label: p.Label, Kind: tenantdb.PointKind(p.Kind),
			Fulfillment: tenantdb.Fulfillment(p.Fulfillment), QrToken: tenant.NewToken(),
		}); err != nil {
			return fmt.Errorf("point %s: %w", p.Label, err)
		}
	}

	for ci, c := range spec.Categories {
		cat, err := cq.CreateCategory(ctx, catalogdb.CreateCategoryParams{Name: c.Name, Position: int32(ci)})
		if err != nil {
			return fmt.Errorf("category %s: %w", c.Name, err)
		}
		for pi, p := range c.Products {
			pid, err := cq.InsertProduct(ctx, catalogdb.InsertProductParams{
				CategoryID: cat.ID, Name: p.Name, Description: p.Description,
				PriceCents: p.PriceCents, ImageKey: imageKey(p.Image), Sku: optional(p.SKU),
				TaxRateBps: p.TaxBps, IsAgeRestricted: p.AgeRestricted,
				IsAvailable: !p.SoldOut, Position: int32(pi),
			})
			if err != nil {
				return fmt.Errorf("product %s: %w", p.Name, err)
			}
			for gi, g := range p.Groups {
				gid, err := cq.InsertModifierGroup(ctx, catalogdb.InsertModifierGroupParams{
					ProductID: pid, Name: g.Name, MinSelect: g.Min, MaxSelect: g.Max, Position: int32(gi),
				})
				if err != nil {
					return fmt.Errorf("group %s/%s: %w", p.Name, g.Name, err)
				}
				for mi, m := range g.Modifiers {
					if _, err := cq.InsertModifier(ctx, catalogdb.InsertModifierParams{
						GroupID: gid, Name: m.Name, PriceCents: m.PriceCents,
						IsAvailable: true, Position: int32(mi),
					}); err != nil {
						return fmt.Errorf("modifier %s/%s: %w", g.Name, m.Name, err)
					}
				}
			}
		}
	}
	return nil
}

func imageKey(file string) *string {
	if file == "" {
		return nil
	}
	k := "demo/" + file
	return &k
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
