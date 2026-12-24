package order

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/order/orderdb"
)

// Máquina de estados del pedido (regla 11 de CLAUDE.md y contracts.md).
// Es el ÚNICO lugar que cambia orders.status. Cada cambio, en la misma
// transacción: SELECT … FOR UPDATE, UPDATE, INSERT order_events y pg_notify.

// Status es el estado de un pedido.
type Status = orderdb.OrderStatus

// Estados del pedido.
const (
	StatusAwaitingPayment = orderdb.OrderStatusAwaitingPayment
	StatusReceived        = orderdb.OrderStatusReceived
	StatusPreparing       = orderdb.OrderStatusPreparing
	StatusReady           = orderdb.OrderStatusReady
	StatusDelivered       = orderdb.OrderStatusDelivered
	StatusCancelled       = orderdb.OrderStatusCancelled
	StatusExpired         = orderdb.OrderStatusExpired
)

// MaxReasonLen es el largo máximo del motivo de cancelación.
const MaxReasonLen = 200

// Errores de la máquina de estados.
var (
	ErrOrderNotFound  = errors.New("order: not found")
	ErrReasonRequired = errors.New("order: reason required")
)

// TransitionError es una transición que la máquina no permite.
type TransitionError struct {
	From, To Status
}

func (e *TransitionError) Error() string {
	return fmt.Sprintf("order: invalid transition %s -> %s", e.From, e.To)
}

type eventKind int

const (
	evPaymentApproved eventKind = iota + 1
	evExpire
	evMove
)

// Event es lo que se le pide a la máquina.
type Event struct {
	kind   eventKind
	to     Status // solo evMove
	reason string
	actor  *uuid.UUID // nil = sistema o cliente (sin login todavía)
}

// PaymentApproved es el evento de pago aprobado (caja o, en la fase 3, pasarela).
func PaymentApproved(actor *uuid.UUID, reason string) Event {
	return Event{kind: evPaymentApproved, reason: reason, actor: actor}
}

// Expire es el vencimiento por la tarea del sistema.
func Expire() Event { return Event{kind: evExpire, reason: "Venció sin pago"} }

// MoveTo es un cambio pedido desde la caja.
func MoveTo(to Status, reason string, actor *uuid.UUID) Event {
	return Event{kind: evMove, to: to, reason: reason, actor: actor}
}

// next decide el estado siguiente. Es pura: la tabla de contracts.md vive aquí.
func next(from Status, ev Event, hasPreparation, pastExpiry bool) (to Status, latePayment bool, err error) {
	switch ev.kind {
	case evPaymentApproved:
		switch from {
		case StatusAwaitingPayment:
			return StatusReceived, false, nil
		case StatusExpired:
			return StatusReceived, true, nil
		case StatusCancelled:
			// Se registra el pago y no cambia el estado (la fase 3 alerta al dueño).
			return StatusCancelled, false, nil
		}
		return "", false, &TransitionError{From: from, To: StatusReceived}

	case evExpire:
		if from == StatusAwaitingPayment && pastExpiry {
			return StatusExpired, false, nil
		}
		return "", false, &TransitionError{From: from, To: StatusExpired}

	case evMove:
		ok := false
		switch ev.to {
		case StatusPreparing:
			ok = from == StatusReceived && hasPreparation
		case StatusReady:
			ok = from == StatusPreparing
		case StatusDelivered:
			ok = from == StatusReady || (from == StatusReceived && !hasPreparation)
		case StatusCancelled:
			switch from {
			case StatusAwaitingPayment:
				ok = true
			case StatusReceived, StatusPreparing, StatusReady:
				if ev.reason == "" {
					return "", false, ErrReasonRequired
				}
				ok = true
			}
		}
		if !ok {
			return "", false, &TransitionError{From: from, To: ev.to}
		}
		return ev.to, false, nil
	}
	return "", false, fmt.Errorf("order: unknown event %d", ev.kind)
}

// Apply bloquea el pedido y aplica el evento. tx debe venir de WithTenant
// con el mismo storeID.
func Apply(ctx context.Context, tx pgx.Tx, storeID, orderID uuid.UUID, ev Event) (Status, error) {
	q := orderdb.New(tx)
	o, err := q.LockOrder(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrOrderNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lock order: %w", err)
	}
	return applyLocked(ctx, q, storeID, o, ev)
}

// applyLocked aplica el evento a un pedido ya bloqueado con LockOrder.
func applyLocked(ctx context.Context, q *orderdb.Queries, storeID uuid.UUID, o orderdb.LockOrderRow, ev Event) (Status, error) {
	hasPreparation := false
	if ev.kind == evMove {
		s, err := q.GetOrderStoreSettings(ctx, storeID)
		if err != nil {
			return "", fmt.Errorf("store settings: %w", err)
		}
		hasPreparation = s.HasPreparation
	}
	to, late, err := next(o.Status, ev, hasPreparation, o.PastExpiry)
	if err != nil {
		return "", err
	}
	if err := q.UpdateOrderStatus(ctx, orderdb.UpdateOrderStatusParams{
		ID: o.ID, Status: to, LatePayment: late, MarkPaid: ev.kind == evPaymentApproved,
	}); err != nil {
		return "", fmt.Errorf("update order: %w", err)
	}
	from := o.Status
	if err := recordEvent(ctx, q, o.ID, &from, to, ev.actor, ev.reason); err != nil {
		return "", err
	}
	return to, nil
}

// recordEvent escribe en order_events y avisa por el canal "orders". Lo usan
// la máquina y la creación del pedido (from = nil).
func recordEvent(ctx context.Context, q *orderdb.Queries, orderID uuid.UUID, from *Status, to Status, actor *uuid.UUID, reason string) error {
	if err := q.InsertOrderEvent(ctx, orderdb.InsertOrderEventParams{
		OrderID: orderID, FromStatus: from, ToStatus: to, ActorUserID: actor, Reason: reason,
	}); err != nil {
		return fmt.Errorf("insert order event: %w", err)
	}
	if err := q.NotifyOrder(ctx, orderID); err != nil {
		return fmt.Errorf("notify order: %w", err)
	}
	return nil
}
