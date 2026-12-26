package tenant

import (
	"log/slog"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultPublicBaseURL se usa si PUBLIC_BASE_URL no está configurada.
const DefaultPublicBaseURL = "http://localhost:3000"

// StoreRoutes registra, dentro de /api/panel y SIN auth.Panel (solo se
// monta con PANEL_DEV_MODE):
//
//	GET  /stores
//	POST /stores
func StoreRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger) {
	h := &adminHandler{pool: pool, log: log}
	r.Get("/stores", h.listStores)
	r.Post("/stores", h.createStore)
}

// PanelRoutes registra, dentro de /api/panel (ya pasan por auth.Panel):
//
//	GET/PATCH /store
//	GET/PUT   /theme
//	GET/POST  /service-points
//	PATCH     /service-points/{id}
//	POST      /service-points/{id}/regenerate
//	GET       /service-points/{id}/qr.png
//	GET/PUT   /payment-methods
//
// publicBaseURL (sin "/" final) arma la URL de cada QR: publicBaseURL + "/m/" + token.
func PanelRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger, publicBaseURL string) {
	base := strings.TrimRight(publicBaseURL, "/")
	if base == "" {
		base = DefaultPublicBaseURL
	}
	h := &adminHandler{pool: pool, log: log, publicBaseURL: base}
	r.Get("/store", h.getStore)
	r.Patch("/store", h.patchStore)
	r.Get("/theme", h.getTheme)
	r.Put("/theme", h.putTheme)
	r.Get("/service-points", h.listPoints)
	r.Post("/service-points", h.createPoints)
	r.Patch("/service-points/{id}", h.patchPoint)
	r.Post("/service-points/{id}/regenerate", h.regeneratePoint)
	r.Get("/service-points/{id}/qr.png", h.pointQR)
	r.Get("/payment-methods", h.getPaymentMethods)
	r.Put("/payment-methods", h.putPaymentMethods)
}
