package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/admin"
	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/catalog"
	"pedidos-qr/backend/internal/city"
	"pedidos-qr/backend/internal/event"
	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/order"
	"pedidos-qr/backend/internal/place"
	"pedidos-qr/backend/internal/platform/config"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/realtime"
	"pedidos-qr/backend/internal/tenant"
)

// deps son las piezas compartidas que necesitan las rutas.
type deps struct {
	cfg   config.Config
	pool  *pgxpool.Pool
	log   *slog.Logger
	hub   *realtime.Hub
	media *media.Store
}

// routes registra las rutas de cada módulo bajo /api (docs/ARQUITECTURA.md, "API").
// Los módulos registran rutas relativas en el router que reciben, sin
// r.Route ni r.Mount: varios comparten prefijos (/orders).
func routes(d deps) func(chi.Router) {
	return func(r chi.Router) {
		r.Route("/public", func(r chi.Router) {
			r.Get("/catalog/{qrToken}", catalog.PublicHandler(d.pool, d.log))
			order.PublicRoutes(r, d.pool, d.log, d.media)
			realtime.PublicRoutes(r, d.hub, d.pool, d.log)
			media.PublicRoutes(r, d.media, d.log)
			// Plataforma: regiones, lugares, eventos, descubrir y sitemap (N1).
			city.PublicRoutes(r, d.pool, d.log)
		})

		r.Route("/panel", func(r chi.Router) {
			// Las rutas que cambian datos solo se aceptan desde el propio sitio (CSRF).
			r.Use(httpx.SameOrigin)
			// Listar y crear locales sin login: solo en el modo de desarrollo.
			if d.cfg.PanelDevMode {
				tenant.StoreRoutes(r, d.pool, d.log)
			}
			r.Group(func(r chi.Router) {
				r.Use(auth.Panel(slugResolver(d.pool), d.cfg.PanelDevMode, d.log))
				tenant.PanelRoutes(r, d.pool, d.log, d.cfg.PublicBaseURL)
				catalog.PanelRoutes(r, d.pool, d.log)
				media.PanelRoutes(r, d.media, d.log)
				order.PanelRoutes(r, d.pool, d.log, d.media)
				realtime.PanelRoutes(r, d.hub, d.log)
			})
		})

		// Plataforma (N2): personas de prueba, lo de cada persona y administración.
		// Sin login (N5), solo funcionan con PANEL_DEV_MODE; si no, auth.Person
		// responde 401 a todo.
		if d.cfg.PanelDevMode {
			r.Route("/dev", func(r chi.Router) {
				tenant.DevRoutes(r, d.pool, d.log)
			})
		}
		r.Route("/me", func(r chi.Router) {
			r.Use(httpx.SameOrigin)
			r.Use(auth.Person(personResolver(d.pool), d.cfg.PanelDevMode, d.log))
			place.MeRoutes(r, d.pool, d.log, d.media)
			event.MeRoutes(r, d.pool, d.log, d.media)
		})
		r.Route("/admin", func(r chi.Router) {
			r.Use(httpx.SameOrigin)
			r.Use(auth.Person(personResolver(d.pool), d.cfg.PanelDevMode, d.log))
			r.Use(auth.Admin)
			admin.Routes(r, d.pool, d.log, d.media)
		})
	}
}

// slugResolver conecta auth con tenant sin que auth importe tenant.
func slugResolver(pool *pgxpool.Pool) auth.SlugResolver {
	return func(ctx context.Context, slug string) (uuid.UUID, error) {
		id, err := tenant.ResolveSlug(ctx, pool, slug)
		if errors.Is(err, tenant.ErrNotFound) {
			return uuid.Nil, auth.ErrStoreNotFound
		}
		return id, err
	}
}

// personResolver conecta auth con las personas de prueba de tenant.
func personResolver(pool *pgxpool.Pool) auth.PersonResolver {
	return func(ctx context.Context, id uuid.UUID) (auth.PersonIdentity, error) {
		return tenant.ResolveDevPerson(ctx, pool, id)
	}
}
