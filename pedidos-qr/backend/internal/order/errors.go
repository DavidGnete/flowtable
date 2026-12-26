package order

import (
	"errors"
	"log/slog"
	"net/http"

	"pedidos-qr/backend/internal/platform/httpx"
)

// apiError es un error con respuesta HTTP conocida.
type apiError struct {
	status  int
	code    string
	message string
	details map[string]any
}

func (e *apiError) Error() string { return e.code }

func newAPIError(status int, code, message string) *apiError {
	return &apiError{status: status, code: code, message: message, details: map[string]any{}}
}

func (e *apiError) with(key string, v any) *apiError {
	e.details[key] = v
	return e
}

func invalidRequest(field, message string) *apiError {
	return newAPIError(http.StatusBadRequest, "INVALID_REQUEST", message).with("field", field)
}

func errQRNotFound() *apiError {
	return newAPIError(http.StatusNotFound, "QR_NOT_FOUND", "Este código QR no existe o ya no está activo.")
}

// errTooManyPending: el punto o el local ya tiene demasiados pedidos sin pagar.
func errTooManyPending() *apiError {
	return newAPIError(http.StatusTooManyRequests, "TOO_MANY_PENDING",
		"Hay demasiados pedidos sin pagar en esta mesa. Pide ayuda en la caja.")
}

// errNewProof: llegó una captura que la caja no ha visto (contracts.md §6.4).
func errNewProof() *apiError {
	return newAPIError(http.StatusConflict, "NEW_PROOF", "Llegó una captura nueva. Revísala antes de responder.")
}

func errOrderNotFound() *apiError {
	return newAPIError(http.StatusNotFound, "ORDER_NOT_FOUND", "No encontramos ese pedido.")
}

// fromMachine traduce los errores de la máquina de estados.
func fromMachine(err error) error {
	var te *TransitionError
	switch {
	case errors.As(err, &te):
		return newAPIError(http.StatusConflict, "INVALID_TRANSITION", "El pedido no puede pasar a ese estado.").
			with("from", string(te.From)).with("to", string(te.To))
	case errors.Is(err, ErrReasonRequired):
		return newAPIError(http.StatusUnprocessableEntity, "REASON_REQUIRED", "Escribe el motivo de la cancelación.")
	case errors.Is(err, ErrOrderNotFound):
		return errOrderNotFound()
	case errors.Is(err, ErrAlreadyPaid):
		return newAPIError(http.StatusConflict, "ALREADY_PAID", "Este pedido ya está pagado.")
	case errors.Is(err, ErrNotTransfer):
		return newAPIError(http.StatusConflict, "NOT_TRANSFER", "Este pedido no es por transferencia.")
	case errors.Is(err, ErrOrderClosed):
		return newAPIError(http.StatusConflict, "ORDER_CLOSED", "Este pedido ya está cerrado.")
	case errors.Is(err, ErrNothingToReject):
		return newAPIError(http.StatusConflict, "NOTHING_TO_REJECT", "Este pedido no tiene un pago por revisar.")
	case errors.Is(err, ErrClaimLimit):
		return newAPIError(http.StatusConflict, "CLAIM_LIMIT", "Ya avisaste tu pago varias veces. Acércate a la caja.")
	case errors.Is(err, ErrPrepayRequired):
		return newAPIError(http.StatusConflict, "PREPAY_REQUIRED",
			"Tu local pide el pago antes de preparar. Actívalo en Ajustes si quieres preparar sin pago.")
	}
	return err
}

// writeError responde un apiError, o 500 (registrando el error) si es otro.
func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, msg string, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		httpx.WriteJSON(w, ae.status, httpx.ErrorBody{Error: httpx.ErrorDetail{
			Code: ae.code, Message: ae.message, Details: ae.details,
		}})
		return
	}
	log.ErrorContext(r.Context(), msg, "error", err)
	httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
}
