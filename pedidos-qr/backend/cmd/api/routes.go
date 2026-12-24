package main

import (
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/catalog"
)

// routes registra las rutas de cada módulo bajo /api (docs/ARQUITECTURA.md, "API").
func routes(pool *pgxpool.Pool, log *slog.Logger) func(chi.Router) {
	return func(r chi.Router) {
		r.Route("/public", func(r chi.Router) {
			r.Get("/catalog/{qrToken}", catalog.PublicHandler(pool, log))
		})
	}
}
