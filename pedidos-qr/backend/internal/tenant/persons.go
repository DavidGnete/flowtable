package tenant

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/auth"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant/tenantdb"
)

// ResolveDevPerson busca una persona de prueba (users.is_dev) por id. Es el
// auth.PersonResolver del modo de desarrollo sin login.
func ResolveDevPerson(ctx context.Context, db tenantdb.DBTX, id uuid.UUID) (auth.PersonIdentity, error) {
	row, err := tenantdb.New(db).GetDevPerson(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.PersonIdentity{}, auth.ErrPersonNotFound
	}
	if err != nil {
		return auth.PersonIdentity{}, fmt.Errorf("dev person: %w", err)
	}
	return auth.PersonIdentity{UserID: row.ID, Name: row.Name, IsAdmin: row.IsPlatformAdmin}, nil
}

// DevPerson es una persona de prueba para el selector del frontend.
type DevPerson struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	IsAdmin bool      `json:"isAdmin"`
}

// DevRoutes registra GET /dev/persons. Solo se monta con PANEL_DEV_MODE.
func DevRoutes(r chi.Router, db tenantdb.DBTX, log *slog.Logger) {
	r.Get("/persons", func(w http.ResponseWriter, r *http.Request) {
		rows, err := tenantdb.New(db).ListDevPersons(r.Context())
		if err != nil {
			log.ErrorContext(r.Context(), "list dev persons", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
			return
		}
		out := make([]DevPerson, 0, len(rows))
		for _, p := range rows {
			out = append(out, DevPerson{ID: p.ID, Name: p.Name, IsAdmin: p.IsPlatformAdmin})
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"persons": out})
	})
}
