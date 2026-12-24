package order

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/order/orderdb"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
)

// TransitionRequest es el cuerpo de POST /panel/orders/{id}/transition.
type TransitionRequest struct {
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// identity lee el local del panel. Es la única fuente del local (auth).
func identity(w http.ResponseWriter, r *http.Request) (auth.Identity, bool) {
	id, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
	}
	return id, ok
}

func (s *service) board(w http.ResponseWriter, r *http.Request) {
	who, ok := identity(w, r)
	if !ok {
		return
	}
	var b Board
	err := db.WithTenant(r.Context(), s.pool, who.StoreID, func(tx pgx.Tx) error {
		var err error
		b, err = LoadBoard(r.Context(), tx, who.StoreID)
		return err
	})
	if err != nil {
		writeError(w, r, s.log, "order board", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, b)
}

func (s *service) confirmCash(w http.ResponseWriter, r *http.Request) {
	who, ok := identity(w, r)
	if !ok {
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, s.log, "confirm cash", errOrderNotFound())
		return
	}
	out, err := ConfirmCash(r.Context(), s.pool, who, orderID)
	if err != nil {
		writeError(w, r, s.log, "confirm cash", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ConfirmCash registra el pago en caja de un pedido y aplica el evento de
// pago aprobado, en una transacción.
func ConfirmCash(ctx context.Context, pool db.Beginner, who auth.Identity, orderID uuid.UUID) (BoardOrder, error) {
	var out BoardOrder
	err := db.WithTenant(ctx, pool, who.StoreID, func(tx pgx.Tx) error {
		q := orderdb.New(tx)
		o, err := q.LockOrder(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errOrderNotFound()
		}
		if err != nil {
			return fmt.Errorf("lock order: %w", err)
		}
		if o.PaidAt.Valid {
			return newAPIError(http.StatusConflict, "ALREADY_PAID", "Este pedido ya está pagado.")
		}
		if o.PaymentMethod != orderdb.PaymentMethodCounter ||
			(o.Status != StatusAwaitingPayment && o.Status != StatusExpired) {
			return fromMachine(&TransitionError{From: o.Status, To: StatusReceived})
		}
		// payments exige amount_cents > 0: un pedido gratis no deja pago.
		if o.TotalCents > 0 {
			if err := q.InsertCounterPayment(ctx, orderdb.InsertCounterPaymentParams{
				OrderID:     o.ID,
				Reference:   "counter-" + o.ID.String(),
				AmountCents: o.TotalCents,
				ConfirmedBy: who.UserID,
			}); err != nil {
				return fmt.Errorf("insert payment: %w", err)
			}
		}
		if _, err := applyLocked(ctx, q, who.StoreID, o, PaymentApproved(who.UserID, "Pago confirmado en caja")); err != nil {
			return fromMachine(err)
		}
		out, err = loadBoardOrder(ctx, q, o.ID)
		return err
	})
	return out, err
}

func (s *service) transition(w http.ResponseWriter, r *http.Request) {
	who, ok := identity(w, r)
	if !ok {
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, r, s.log, "order transition", errOrderNotFound())
		return
	}
	var req TransitionRequest
	if err := decodeStrict(w, r, &req); err != nil {
		writeError(w, r, s.log, "order transition", err)
		return
	}
	to := Status(req.To)
	if !validStatus(to) {
		writeError(w, r, s.log, "order transition", invalidRequest("to", "Ese estado no existe."))
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > MaxReasonLen {
		writeError(w, r, s.log, "order transition", invalidRequest("reason", "El motivo puede tener máximo 200 caracteres."))
		return
	}
	out, err := Transition(r.Context(), s.pool, who, orderID, to, reason)
	if err != nil {
		writeError(w, r, s.log, "order transition", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Transition aplica un cambio de estado pedido desde la caja.
func Transition(ctx context.Context, pool db.Beginner, who auth.Identity, orderID uuid.UUID, to Status, reason string) (BoardOrder, error) {
	var out BoardOrder
	err := db.WithTenant(ctx, pool, who.StoreID, func(tx pgx.Tx) error {
		if _, err := Apply(ctx, tx, who.StoreID, orderID, MoveTo(to, reason, who.UserID)); err != nil {
			return fromMachine(err)
		}
		var err error
		out, err = loadBoardOrder(ctx, orderdb.New(tx), orderID)
		return err
	})
	return out, err
}

func validStatus(s Status) bool {
	switch s {
	case StatusAwaitingPayment, StatusReceived, StatusPreparing, StatusReady,
		StatusDelivered, StatusCancelled, StatusExpired:
		return true
	}
	return false
}
