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
