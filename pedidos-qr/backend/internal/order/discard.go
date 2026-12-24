package order

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/order/orderdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
)

// DiscardReason es el motivo que queda en order_events.
const DiscardReason = "Descartado desde la caja"

// DiscardPendingRequest es el cuerpo de POST /panel/orders/discard-pending.
type DiscardPendingRequest struct {
	ServicePointID uuid.UUID `json:"servicePointId"`
}

// DiscardPendingResponse es la respuesta: cuántos pedidos se cancelaron.
type DiscardPendingResponse struct {
	Cancelled int `json:"cancelled"`
}

func errPointNotFound() *apiError {
	return newAPIError(http.StatusNotFound, "POINT_NOT_FOUND", "No encontramos ese punto.")
}

func (s *service) discardPending(w http.ResponseWriter, r *http.Request) {
	who, ok := identity(w, r)
	if !ok {
		return
	}
	var req DiscardPendingRequest
	if err := decodeStrict(w, r, &req); err != nil {
		writeError(w, r, s.log, "discard pending", err)
		return
	}
	if req.ServicePointID == uuid.Nil {
		writeError(w, r, s.log, "discard pending", invalidRequest("servicePointId", "Falta el punto."))
		return
	}
	n, err := DiscardPending(r.Context(), s.pool, who, req.ServicePointID)
	if err != nil {
		writeError(w, r, s.log, "discard pending", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, DiscardPendingResponse{Cancelled: n})
}

// DiscardPending cancela, con la máquina de estados, los pedidos del punto
// que esperan pago en caja y no están pagados. Todo en una transacción; cada
// cancelación deja su evento y su NOTIFY. Un punto de otro local no existe
// para RLS: responde POINT_NOT_FOUND.
func DiscardPending(ctx context.Context, pool db.Beginner, who auth.Identity, pointID uuid.UUID) (int, error) {
	n := 0
	err := db.WithTenant(ctx, pool, who.StoreID, func(tx pgx.Tx) error {
		q := orderdb.New(tx)
		exists, err := q.ServicePointExists(ctx, pointID)
		if err != nil {
			return fmt.Errorf("point exists: %w", err)
		}
		if !exists {
			return errPointNotFound()
		}
		rows, err := q.LockDiscardableOrders(ctx, pointID)
		if err != nil {
			return fmt.Errorf("lock pending: %w", err)
		}
		for _, o := range rows {
			if _, err := applyLocked(ctx, q, who.StoreID, orderdb.LockOrderRow(o),
				MoveTo(StatusCancelled, DiscardReason, who.UserID)); err != nil {
				return fromMachine(err)
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}
