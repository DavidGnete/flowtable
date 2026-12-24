// Package auth identifica quién usa el panel y de qué local.
//
// Fase actual: modo de desarrollo sin login (ver la skill flujo-completo).
// El local sale del encabezado X-Store-Slug. Cuando llegue el login, solo
// cambia Panel (sesión + memberships); los handlers siguen leyendo el local
// con FromContext y no cambian.
package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"pedidos-qr/backend/internal/platform/httpx"
)

// Role es el rol de quien usa el panel.
type Role string

// Roles del panel (tipo member_role de la base).
const (
	RoleOwner   Role = "owner"
	RoleCashier Role = "cashier"
)

// StoreSlugHeader identifica el local en el modo de desarrollo.
const StoreSlugHeader = "X-Store-Slug"

// Identity es quién hace la petición del panel.
type Identity struct {
	StoreID uuid.UUID
	Role    Role
	UserID  *uuid.UUID // nil mientras no hay login
}

type ctxKey struct{}

// WithIdentity guarda la identidad en el contexto. Lo usan Panel y las
// pruebas de los handlers del panel.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext devuelve la identidad del panel. Es la ÚNICA fuente del local
// en los handlers del panel: nunca un store_id del cuerpo ni de la ruta.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)
	if !ok || id.StoreID == uuid.Nil {
		return Identity{}, false
	}
	return id, true
}

// ErrStoreNotFound lo devuelve un SlugResolver cuando el local no existe o
// está inactivo.
var ErrStoreNotFound = errors.New("auth: store not found")

// SlugResolver traduce un slug al ID de un local activo. Se inyecta desde
// cmd/api (tenant.ResolveSlug) para que auth no importe tenant: tenant usa
// auth.FromContext en sus handlers del panel.
type SlugResolver func(ctx context.Context, slug string) (uuid.UUID, error)

// Panel exige una identidad de panel. Con devMode resuelve el local del
// encabezado X-Store-Slug y entra como dueño. Sin devMode (y sin login
// todavía) rechaza todo: el panel no queda abierto por accidente.
func Panel(resolve SlugResolver, devMode bool, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !devMode {
				httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Inicia sesión para usar el panel.")
				return
			}
			storeID, err := resolve(r.Context(), r.Header.Get(StoreSlugHeader))
			if errors.Is(err, ErrStoreNotFound) {
				httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
				return
			}
			if err != nil {
				log.ErrorContext(r.Context(), "panel auth", "error", err)
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
				return
			}
			ctx := WithIdentity(r.Context(), Identity{StoreID: storeID, Role: RoleOwner})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
