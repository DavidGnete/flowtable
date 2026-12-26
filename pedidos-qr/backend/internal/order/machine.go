package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/order/orderdb"
)

// Máquina de estados del pedido (regla 11 de CLAUDE.md y contracts.md).
// Es el ÚNICO lugar que cambia orders.status y el estado del pago por
// transferencia ("Ya pagué" y "No llegó"). Cada cambio, en la misma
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

// MaxReasonLen es el largo máximo del motivo de cancelación o de rechazo.
const MaxReasonLen = 200

// Motivos de order_events para los cambios del pago que no cambian el estado
// (contracts.md §6.2).
const (
	ReasonPaymentClaimed  = "payment_claimed"
	ReasonPaymentRejected = "payment_rejected"
	ReasonPaymentRecorded = "payment_recorded"
)

// Errores de la máquina de estados.
var (
	ErrOrderNotFound   = errors.New("order: not found")
	ErrReasonRequired  = errors.New("order: reason required")
	ErrAlreadyPaid     = errors.New("order: already paid")
	ErrNotTransfer     = errors.New("order: not a transfer order")
	ErrOrderClosed     = errors.New("order: order closed")
	ErrNothingToReject = errors.New("order: nothing to reject")
	ErrPrepayRequired  = errors.New("order: store requires payment before preparing")
	ErrClaimLimit      = errors.New("order: too many payment claims")
)

// ClaimReviewWindow es cuánto protege un "Ya pagué" sin revisar a un pedido
// de vencer (contracts.md §6.4). Es el mismo plazo, escrito en SQL, de
// stores_with_expired_orders() (migración 00005) y de las consultas
// LockOrder, LockExpiredOrderIDs y CountPendingOrders.
const ClaimReviewWindow = 2 * time.Hour

// MaxClaimsPerOrder es el máximo de "Ya pagué" por pedido (contracts.md §6.4).
const MaxClaimsPerOrder = 3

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
	evAcceptUnpaid
	evPaymentClaimed
	evPaymentRejected
)

// Event es lo que se le pide a la máquina.
type Event struct {
	kind   eventKind
	to     Status // solo evMove
	reason string
	actor  *uuid.UUID // nil = sistema o cliente (sin login todavía)
}

// PaymentApproved es el evento de pago aprobado (caja, transferencia
// confirmada por el local o, en la fase 3, pasarela).
func PaymentApproved(actor *uuid.UUID, reason string) Event {
	return Event{kind: evPaymentApproved, reason: reason, actor: actor}
}

// Expire es el vencimiento por la tarea del sistema.
func Expire() Event { return Event{kind: evExpire, reason: "Venció sin pago"} }

// MoveTo es un cambio pedido desde la caja.
func MoveTo(to Status, reason string, actor *uuid.UUID) Event {
	return Event{kind: evMove, to: to, reason: reason, actor: actor}
}

// AcceptUnpaid manda a preparar un pedido sin pago (local con
// prepare_before_payment).
func AcceptUnpaid(actor *uuid.UUID) Event {
	return Event{kind: evAcceptUnpaid, reason: "Aceptado sin pago", actor: actor}
}

// PaymentClaimed es el "Ya pagué" del cliente (pedido por transferencia).
func PaymentClaimed() Event {
	return Event{kind: evPaymentClaimed, reason: ReasonPaymentClaimed}
}

// PaymentRejected es el "No llegó" de la caja. reason es el motivo que ve el
// cliente.
func PaymentRejected(reason string, actor *uuid.UUID) Event {
	return Event{kind: evPaymentRejected, reason: reason, actor: actor}
}

// facts es lo que la máquina sabe del pedido y del local.
type facts struct {
	status               Status
	method               orderdb.PaymentMethod
	paid                 bool
	claimed              bool // "Ya pagué" sin revisar
	claimStale           bool // ese "Ya pagué" tiene más de ClaimReviewWindow
	claims               int  // "Ya pagué" que lleva el pedido (solo evPaymentClaimed)
	pastExpiry           bool
	hasPreparation       bool
	prepareBeforePayment bool
}

// next decide el estado siguiente. Es pura: la tabla de contracts.md (§2 y
// §6.2) vive aquí.
func next(f facts, ev Event) (to Status, latePayment bool, err error) {
	from := f.status
	switch ev.kind {
	case evPaymentApproved:
		if f.paid {
			return "", false, ErrAlreadyPaid
		}
		switch from {
		case StatusAwaitingPayment:
			return StatusReceived, false, nil
		case StatusExpired:
			return StatusReceived, true, nil
		case StatusReceived, StatusPreparing, StatusReady, StatusDelivered:
			// Preparado o entregado antes del pago: se registra, el estado sigue.
			return from, false, nil
		case StatusCancelled:
			// Se registra el pago y no cambia el estado (la fase 3 alerta al dueño).
			return StatusCancelled, false, nil
		}
		return "", false, &TransitionError{From: from, To: StatusReceived}

	case evExpire:
		// Un "Ya pagué" sin revisar lo protege solo ClaimReviewWindow.
		if from == StatusAwaitingPayment && f.pastExpiry && (!f.claimed || f.claimStale) {
			return StatusExpired, false, nil
		}
		return "", false, &TransitionError{From: from, To: StatusExpired}

	case evAcceptUnpaid:
		if !f.prepareBeforePayment {
			return "", false, ErrPrepayRequired
		}
		if from == StatusAwaitingPayment && !f.paid && f.method != orderdb.PaymentMethodOnline {
			return StatusReceived, false, nil
		}
		return "", false, &TransitionError{From: from, To: StatusReceived}

	case evPaymentClaimed:
		switch {
		case f.method != orderdb.PaymentMethodTransfer:
			return "", false, ErrNotTransfer
		case f.paid:
			return "", false, ErrAlreadyPaid
		case from == StatusCancelled:
			return "", false, ErrOrderClosed
		case f.claims >= MaxClaimsPerOrder:
			return "", false, ErrClaimLimit
		}
		return from, false, nil

	case evPaymentRejected:
		if f.method != orderdb.PaymentMethodTransfer || f.paid || !f.claimed {
			return "", false, ErrNothingToReject
		}
		if ev.reason == "" {
			return "", false, ErrReasonRequired
		}
		return from, false, nil

	case evMove:
		ok := false
		switch ev.to {
		case StatusPreparing:
			ok = from == StatusReceived && f.hasPreparation
		case StatusReady:
			ok = from == StatusPreparing
		case StatusDelivered:
			ok = from == StatusReady || (from == StatusReceived && !f.hasPreparation)
		case StatusCancelled:
			switch from {
			case StatusAwaitingPayment:
				ok = true
			case StatusReceived, StatusPreparing, StatusReady:
				if ev.reason == "" {
					return "", false, ErrReasonRequired
				}
				ok = true
			case StatusDelivered:
				// Entregado sin pagar ("No pagó"): se cierra con motivo.
				if !f.paid {
					if ev.reason == "" {
						return "", false, ErrReasonRequired
					}
					ok = true
				}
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
	f := facts{
		status: o.Status, method: o.PaymentMethod, paid: o.PaidAt.Valid,
		claimed: o.PaymentClaimed, claimStale: o.ClaimStale, pastExpiry: o.PastExpiry,
	}
	if ev.kind == evPaymentClaimed {
		n, err := q.CountOrderClaims(ctx, o.ID)
		if err != nil {
			return "", fmt.Errorf("count claims: %w", err)
		}
		f.claims = int(n)
	}
	if ev.kind == evMove || ev.kind == evAcceptUnpaid {
		s, err := q.GetOrderStoreSettings(ctx, storeID)
		if err != nil {
			return "", fmt.Errorf("store settings: %w", err)
		}
		f.hasPreparation, f.prepareBeforePayment = s.HasPreparation, s.PrepareBeforePayment
	}
	to, late, err := next(f, ev)
	if err != nil {
		return "", err
	}
	reason := ev.reason
	switch ev.kind {
	case evPaymentClaimed:
		if err := q.MarkPaymentClaimed(ctx, o.ID); err != nil {
			return "", fmt.Errorf("mark claimed: %w", err)
		}
	case evPaymentRejected:
		if err := q.MarkPaymentRejected(ctx, orderdb.MarkPaymentRejectedParams{ID: o.ID, Reason: ev.reason}); err != nil {
			return "", fmt.Errorf("mark rejected: %w", err)
		}
		reason = ReasonPaymentRejected
	default:
		if err := q.UpdateOrderStatus(ctx, orderdb.UpdateOrderStatusParams{
			ID: o.ID, Status: to, LatePayment: late, MarkPaid: ev.kind == evPaymentApproved,
		}); err != nil {
			return "", fmt.Errorf("update order: %w", err)
		}
		if ev.kind == evPaymentApproved && to == o.Status {
			reason = ReasonPaymentRecorded
		}
	}
	from := o.Status
	if err := recordEvent(ctx, q, o.ID, &from, to, ev.actor, reason); err != nil {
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
