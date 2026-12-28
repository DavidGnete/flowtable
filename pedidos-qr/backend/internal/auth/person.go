package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"pedidos-qr/backend/internal/platform/httpx"
)

// Personas (N2 de la plataforma). Mientras no hay login (N5), en desarrollo
// la persona se elige entre las personas de prueba (users.is_dev) con el
// encabezado X-Dev-Person o la cookie dev_person, con su id. Fuera de
// desarrollo no hay forma de entrar: Person responde 401. Cuando llegue el
// login, solo cambia cómo se resuelve la persona (sesión); los handlers
// siguen leyendo PersonFromContext.

// DevPersonHeader y DevPersonCookie identifican a la persona de prueba.
const (
	DevPersonHeader = "X-Dev-Person"
	DevPersonCookie = "dev_person"
)

// PersonIdentity es la persona que hace la petición.
type PersonIdentity struct {
	UserID  uuid.UUID
	Name    string
	IsAdmin bool
}

type personKey struct{}

// WithPerson guarda la persona en el contexto (lo usan Person y las pruebas).
func WithPerson(ctx context.Context, p PersonIdentity) context.Context {
	return context.WithValue(ctx, personKey{}, p)
}

// PersonFromContext devuelve la persona. Es la ÚNICA fuente de "quién" en
// los handlers de /me y /admin: nunca un user_id del cuerpo ni de la ruta.
func PersonFromContext(ctx context.Context) (PersonIdentity, bool) {
	p, ok := ctx.Value(personKey{}).(PersonIdentity)
	if !ok || p.UserID == uuid.Nil {
		return PersonIdentity{}, false
	}
	return p, true
}

// ErrPersonNotFound lo devuelve un PersonResolver cuando el id no es una
// persona de prueba válida.
var ErrPersonNotFound = errors.New("auth: person not found")

// PersonResolver busca una persona de prueba (users.is_dev) por id. Se
// inyecta desde cmd/api para que auth no dependa de las consultas.
type PersonResolver func(ctx context.Context, id uuid.UUID) (PersonIdentity, error)

// Person exige una persona. Con devMode la toma del encabezado X-Dev-Person
// (o de la cookie dev_person) y solo acepta personas de prueba. Sin devMode
// rechaza todo hasta que exista el login.
func Person(resolve PersonResolver, devMode bool, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !devMode {
				httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Inicia sesión para continuar.")
				return
			}
			raw := r.Header.Get(DevPersonHeader)
			if raw == "" {
				if c, err := r.Cookie(DevPersonCookie); err == nil {
					raw = c.Value
				}
			}
			id, err := uuid.Parse(raw)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "NO_PERSON", "Elige una persona de prueba para continuar.")
				return
			}
			p, err := resolve(r.Context(), id)
			if errors.Is(err, ErrPersonNotFound) {
				httpx.WriteError(w, http.StatusUnauthorized, "NO_PERSON", "Elige una persona de prueba para continuar.")
				return
			}
			if err != nil {
				log.ErrorContext(r.Context(), "person auth", "error", err)
				httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL", "Algo falló. Intenta de nuevo.")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPerson(r.Context(), p)))
		})
	}
}

// Admin exige que la persona (ya resuelta por Person) sea administradora de
// la plataforma.
func Admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PersonFromContext(r.Context())
		if !ok || !p.IsAdmin {
			httpx.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Esta sección es solo para administradores.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
