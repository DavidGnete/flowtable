// Package order crea pedidos, calcula totales y aplica la máquina de estados
// (regla 11 de CLAUDE.md). Dueño: agente orders-backend.
package order

import (
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/media"
)

// Límite de pedidos por minuto, por IP y por punto QR.
const (
	orderRateLimit  = 10
	orderRateWindow = time.Minute
)

// Topes de pedidos sin pagar y sin vencer (hallazgo M4): con la foto de un QR
// nadie puede llenar la caja de pedidos falsos. Al superarlos se responde 429
// TOO_MANY_PENDING. Los pedidos vencen a los 20 minutos y liberan el cupo.
const (
	MaxPendingPerPoint = 5
	MaxPendingPerStore = 50
)

// service agrupa lo que necesitan los handlers.
type service struct {
	pool    *pgxpool.Pool
	log     *slog.Logger
	limiter *rateLimiter
	// Límites de "Ya pagué" (contracts.md §6.2).
	claimIPLimiter    *rateLimiter
	claimOrderLimiter *rateLimiter
	// Topes de pendientes (ajustables en pruebas).
	maxPendingPerPoint int32
	maxPendingPerStore int32
	// proofs guarda los comprobantes de transferencia (privados). Puede ser
	// nil en pruebas que no los usan.
	proofs *media.Store
}

func newService(pool *pgxpool.Pool, log *slog.Logger) *service {
	return &service{
		pool: pool, log: log,
		limiter:            newRateLimiter(orderRateLimit, orderRateWindow),
		claimIPLimiter:     newRateLimiter(claimIPLimit, orderRateWindow),
		claimOrderLimiter:  newRateLimiter(claimOrderLimit, orderRateWindow),
		maxPendingPerPoint: MaxPendingPerPoint,
		maxPendingPerStore: MaxPendingPerStore,
	}
}

// PublicRoutes registra, dentro de /api/public (rutas relativas, sin r.Route
// ni r.Mount porque realtime registra /orders/{trackingToken}/stream en el
// mismo router):
//
//	POST /orders
//	GET  /orders/{trackingToken}
//	POST /orders/{trackingToken}/payment-claim
func PublicRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger, proofs *media.Store) {
	s := newService(pool, log)
	s.proofs = proofs
	s.publicRoutes(r)
}

// PanelRoutes registra, dentro de /api/panel (ya pasan por auth.Panel; el
// local sale de auth.FromContext):
//
//	GET  /orders
//	POST /orders/{id}/confirm-payment (y su alias confirm-cash)
//	POST /orders/{id}/reject-payment
//	POST /orders/{id}/accept-unpaid
//	GET  /orders/{id}/proofs/{proofId}
//	POST /orders/{id}/transition
//	POST /orders/discard-pending
func PanelRoutes(r chi.Router, pool *pgxpool.Pool, log *slog.Logger, proofs *media.Store) {
	s := newService(pool, log)
	s.proofs = proofs
	s.panelRoutes(r)
}

func (s *service) publicRoutes(r chi.Router) {
	r.Post("/orders", s.createOrder)
	r.Get("/orders/{trackingToken}", s.tracking)
	r.Post("/orders/{trackingToken}/payment-claim", s.paymentClaim)
}

func (s *service) panelRoutes(r chi.Router) {
	r.Get("/orders", s.board)
	r.Post("/orders/{id}/confirm-cash", s.confirmPayment) // alias de confirm-payment
	r.Post("/orders/{id}/confirm-payment", s.confirmPayment)
	r.Post("/orders/{id}/reject-payment", s.rejectPayment)
	r.Post("/orders/{id}/accept-unpaid", s.acceptUnpaid)
	r.Get("/orders/{id}/proofs/{proofId}", s.proofImage)
	r.Post("/orders/{id}/transition", s.transition)
	r.Post("/orders/discard-pending", s.discardPending)
}
