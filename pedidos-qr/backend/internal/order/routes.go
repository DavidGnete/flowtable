// Package order crea pedidos, calcula totales y aplica la máquina de estados
// (regla 11 de CLAUDE.md). Dueño: agente orders-backend.
package order

import (
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Límite de pedidos por minuto, por IP y por punto QR.
const (
	orderRateLimit  = 10
	orderRateWindow = time.Minute
)

// service agrupa lo que necesitan los handlers.
type service struct {
	pool    *pgxpool.Pool
	log     *slog.Logger
	limiter *rateLimiter
}

func newService(pool *pgxpool.Pool, log *slog.Logger) *service {
	return &service{pool: pool, log: log, limiter: newRateLimiter(orderRateLimit, orderRateWindow)}
}

// PublicRoutes registra, dentro de /api/public (rutas relativas, sin r.Route
// ni r.Mount porque realtime registra /orders/{trackingToken}/stream en el
// mismo router):
//
//	POST /orders
//	GET  /orders/{trackingToken}
func PublicRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger) {
	newService(pool, log).publicRoutes(r)
}

// PanelRoutes registra, dentro de /api/panel (ya pasan por auth.Panel; el
// local sale de auth.FromContext):
//
//	GET  /orders
//	POST /orders/{id}/confirm-cash
//	POST /orders/{id}/transition
func PanelRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger) {
	newService(pool, log).panelRoutes(r)
}

func (s *service) publicRoutes(r chi.Router) {
	r.Post("/orders", s.createOrder)
	r.Get("/orders/{trackingToken}", s.tracking)
}

func (s *service) panelRoutes(r chi.Router) {
	r.Get("/orders", s.board)
	r.Post("/orders/{id}/confirm-cash", s.confirmCash)
	r.Post("/orders/{id}/transition", s.transition)
}
