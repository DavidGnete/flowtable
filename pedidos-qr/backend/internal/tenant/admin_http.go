package tenant

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/platform/httpx"
)

// adminHandler atiende el panel del dueño: locales, tema y puntos QR.
type adminHandler struct {
	pool          *pgxpool.Pool
	log           *slog.Logger
	publicBaseURL string
}

// maxJSONBody limita el cuerpo de las peticiones JSON del panel.
const maxJSONBody = 64 << 10

// storeID devuelve el local de la petición. Es la ÚNICA fuente del local en
// el panel. Si falta (no debería: auth.Panel corre antes), responde 401.
func storeID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, ok := auth.FromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
		return uuid.Nil, false
	}
	return id.StoreID, true
}

// decodeJSON lee el cuerpo en dst. Los campos desconocidos se ignoran (el
// panel puede reenviar el objeto completo). Responde 400 si no es JSON válido.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	if err := dec.Decode(dst); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "La petición no es válida.")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "La petición no es válida.")
		return false
	}
	return true
}

// writeErrorDetails responde un error con details.
func writeErrorDetails(w http.ResponseWriter, status int, code, message string, details map[string]any) {
	httpx.WriteJSON(w, status, httpx.ErrorBody{Error: httpx.ErrorDetail{Code: code, Message: message, Details: details}})
}

// invalid responde 422 VALIDATION_ERROR señalando el campo.
func invalid(w http.ResponseWriter, field, message string) {
	writeErrorDetails(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", message, map[string]any{"field": field})
}

func (h *adminHandler) internal(w http.ResponseWriter, r *http.Request, what string, err error) {
	h.log.ErrorContext(r.Context(), what, "error", err)
	httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
}

// cleanText recorta espacios y valida largo en caracteres (1..max).
func cleanText(s string, maxLen int) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	return s, n >= 1 && n <= maxLen && utf8.ValidString(s)
}

// isUniqueViolation dice si err es una violación de la restricción única dada.
func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && (constraint == "" || pgErr.ConstraintName == constraint)
}

func parseID(raw string) (uuid.UUID, bool) {
	id, err := uuid.Parse(raw)
	return id, err == nil
}
