package order

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/media"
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
// terminó (cancelado, o entregado y pagado; vencido solo hasta
// lateStreamMinutes después de vencer, por el pago tardío, o mientras tenga un
// "Ya pagué" sin revisar). storeID y orderID salen de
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
		case StatusCancelled:
			allowed = false
		case StatusDelivered:
			// Entregado sin pagar: aún falta cobrarlo (contracts.md §6.2).
			allowed = st.Recent && !st.Paid
		case StatusExpired:
			// Pago tardío posible, o "Ya pagué" esperando revisión.
			allowed = st.Recent && (st.RecentlyExpired || (st.PaymentClaimed && !st.Paid))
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

// Retención de comprobantes de pago (contracts.md §6.2): tienen datos
// personales y se borran a los ProofRetentionDays días.
const (
	ProofRetentionDays = 30
	proofPurgeBatch    = 200
)

// PurgeOldProofs borra los comprobantes de más de ProofRetentionDays días,
// local por local (stores_with_old_proofs()): primero el archivo y luego la
// fila. Si borrar el archivo falla, la fila se queda para reintentar en la
// próxima pasada. Devuelve cuántos borró.
func PurgeOldProofs(ctx context.Context, pool interface {
	db.Beginner
	orderdb.DBTX
}, proofs *media.Store, log *slog.Logger,
) (int, error) {
	stores, err := orderdb.New(pool).StoresWithOldProofs(ctx)
	if err != nil {
		return 0, fmt.Errorf("stores with old proofs: %w", err)
	}
	total := 0
	for _, storeID := range stores {
		for {
			n, failed := 0, 0
			err := db.WithTenant(ctx, pool, storeID, func(tx pgx.Tx) error {
				q := orderdb.New(tx)
				rows, err := q.ListOldProofs(ctx, orderdb.ListOldProofsParams{
					MaxAgeDays: ProofRetentionDays, BatchSize: proofPurgeBatch,
				})
				if err != nil {
					return fmt.Errorf("list old proofs: %w", err)
				}
				for _, p := range rows {
					if err := proofs.DeleteProof(p.ImageKey); err != nil {
						failed++
						log.ErrorContext(ctx, "delete proof file", "store_id", storeID, "proof_id", p.ID, "error", err)
						continue
					}
					if err := q.DeleteProofRow(ctx, p.ID); err != nil {
						return fmt.Errorf("delete proof row: %w", err)
					}
					n++
				}
				return nil
			})
			if err != nil {
				if ctx.Err() != nil {
					return total, ctx.Err()
				}
				log.ErrorContext(ctx, "purge old proofs", "store_id", storeID, "error", err)
				break
			}
			total += n
			// Lote incompleto, o con fallas (no se reintentan en esta pasada).
			if n+failed < proofPurgeBatch || failed > 0 {
				break
			}
		}
	}
	return total, nil
}
