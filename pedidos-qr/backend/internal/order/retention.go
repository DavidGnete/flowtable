package order

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/order/orderdb"
	"pedidos-qr/backend/internal/platform/db"
)

// Retención de datos (hallazgos B3 y M1 de docs/SEGURIDAD-HALLAZGOS.md).
const (
	// TrackingMaxAgeDays: después de esto el seguimiento público (GET y
	// stream) responde 404, aunque alguien conserve el enlace.
	TrackingMaxAgeDays = 7
	// CustomerNameRetentionDays: después de esto se borra el nombre del
	// cliente del pedido (Ley 1581 de 2012).
	CustomerNameRetentionDays = 90
	// lateStreamMinutes: un pedido vencido aún puede pagarse tarde en caja;
	// su stream público se acepta este tiempo después de vencer.
	lateStreamMinutes = 120
	// RetentionInterval: cada cuánto corre la limpieza de nombres.
	RetentionInterval = time.Hour
	// scrubBatch: pedidos por transacción en la limpieza.
	scrubBatch = 500
)

// PublicStreamAllowed dice si el cliente puede abrir (o seguir con) el stream
// público de un pedido: existe, es de los últimos TrackingMaxAgeDays días y no
// terminó (entregado o cancelado; vencido solo hasta lateStreamMinutes después
// de vencer, por el pago tardío). storeID y orderID salen de
// tenant.ResolveTracking.
func PublicStreamAllowed(ctx context.Context, pool db.Beginner, storeID, orderID uuid.UUID) (bool, error) {
	var allowed bool
	err := db.WithTenant(ctx, pool, storeID, func(tx pgx.Tx) error {
		st, err := orderdb.New(tx).GetOrderStreamState(ctx, orderdb.GetOrderStreamStateParams{
			ID: orderID, MaxAgeDays: TrackingMaxAgeDays, LatePaymentMinutes: lateStreamMinutes,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("stream state: %w", err)
		}
		switch st.Status {
		case StatusDelivered, StatusCancelled:
			allowed = false
		case StatusExpired:
			allowed = st.Recent && st.RecentlyExpired
		default:
			allowed = st.Recent
		}
		return nil
	})
	return allowed, err
}

// ScrubCustomerNames borra (deja vacío) el nombre del cliente de los pedidos con
// más de CustomerNameRetentionDays días, local por local y por lotes con
// SKIP LOCKED. Devuelve cuántos pedidos limpió.
func ScrubCustomerNames(ctx context.Context, pool interface {
	db.Beginner
	orderdb.DBTX
}, log *slog.Logger,
) (int64, error) {
	stores, err := orderdb.New(pool).ListStoreIDs(ctx)
	if err != nil {
		return 0, fmt.Errorf("list stores: %w", err)
	}
	var total int64
	for _, storeID := range stores {
		for {
			var n int64
			err := db.WithTenant(ctx, pool, storeID, func(tx pgx.Tx) error {
				var err error
				n, err = orderdb.New(tx).ScrubOldCustomerNames(ctx, orderdb.ScrubOldCustomerNamesParams{
					MaxAgeDays: CustomerNameRetentionDays, BatchSize: scrubBatch,
				})
				return err
			})
			if err != nil {
				if ctx.Err() != nil {
					return total, ctx.Err()
				}
				log.ErrorContext(ctx, "scrub customer names", "store_id", storeID, "error", err)
				break
			}
			total += n
			if n < scrubBatch {
				break
			}
		}
	}
	return total, nil
}
