package order

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/order/orderdb"
	"pedidos-qr/backend/internal/platform/db"
)

// ExpiryInterval es cada cuánto corre la tarea de vencimiento.
const ExpiryInterval = 30 * time.Second

// ExpireDue vence los pedidos sin pagar cuyo plazo pasó. Recorre los locales
// de stores_with_expired_orders() y, en cada uno, bloquea con SKIP LOCKED
// (otra instancia o un pago en curso no se esperan) y pasa cada pedido por la
// máquina de estados. Devuelve cuántos venció.
func ExpireDue(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) (int, error) {
	stores, err := orderdb.New(pool).StoresWithExpiredOrders(ctx)
	if err != nil {
		return 0, fmt.Errorf("stores with expired orders: %w", err)
	}
	total := 0
	for _, storeID := range stores {
		n := 0
		err := db.WithTenant(ctx, pool, storeID, func(tx pgx.Tx) error {
			ids, err := orderdb.New(tx).LockExpiredOrderIDs(ctx)
			if err != nil {
				return fmt.Errorf("lock expired: %w", err)
			}
			for _, id := range ids {
				if _, err := Apply(ctx, tx, storeID, id, Expire()); err != nil {
					return err
				}
				n++
			}
			return nil
		})
		if err != nil {
			// Un local con problemas no detiene a los demás.
			log.ErrorContext(ctx, "expire orders", "store_id", storeID, "error", err)
			continue
		}
		total += n
	}
	return total, nil
}

// StartExpiryWorker arranca en goroutines la tarea que vence pedidos cada
// 30 s y la de retención (borra nombres de clientes viejos, comprobantes de
// más de 30 días y archivos de comprobantes de más de 30 días, tengan o no
// fila) cada hora, y
// vuelve de inmediato. Se detienen cuando ctx termina.
func StartExpiryWorker(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger, proofs *media.Store) {
	go func() {
		t := time.NewTicker(RetentionInterval)
		defer t.Stop()
		for {
			runCtx, cancel := context.WithTimeout(ctx, RetentionInterval/2)
			n, err := ScrubCustomerNames(runCtx, pool, log)
			cancel()
			switch {
			case err != nil && ctx.Err() == nil:
				log.ErrorContext(ctx, "retention worker", "error", err)
			case n > 0:
				log.InfoContext(ctx, "customer names scrubbed", "count", n)
			}
			if proofs != nil {
				runCtx, cancel := context.WithTimeout(ctx, RetentionInterval/2)
				n, err := PurgeOldProofs(runCtx, pool, proofs, log)
				cancel()
				switch {
				case err != nil && ctx.Err() == nil:
					log.ErrorContext(ctx, "proof retention", "error", err)
				case n > 0:
					log.InfoContext(ctx, "old payment proofs deleted", "count", n)
				}
				// Archivos sin fila (o con fila ya borrada) de más de 30 días.
				swept, err := proofs.SweepOldProofs(ProofRetentionDays * 24 * time.Hour)
				switch {
				case err != nil:
					log.ErrorContext(ctx, "proof file sweep", "error", err)
				case swept > 0:
					log.InfoContext(ctx, "old proof files swept", "count", swept)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	go func() {
		t := time.NewTicker(ExpiryInterval)
		defer t.Stop()
		for {
			runCtx, cancel := context.WithTimeout(ctx, ExpiryInterval)
			n, err := ExpireDue(runCtx, pool, log)
			cancel()
			switch {
			case err != nil && ctx.Err() == nil:
				log.ErrorContext(ctx, "expiry worker", "error", err)
			case n > 0:
				log.InfoContext(ctx, "orders expired", "count", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}
