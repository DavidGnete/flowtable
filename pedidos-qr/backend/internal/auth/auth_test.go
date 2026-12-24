package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestPanel(t *testing.T) {
	storeID := uuid.New()
	resolve := func(_ context.Context, slug string) (uuid.UUID, error) {
		if slug == "mi-local" {
			return storeID, nil
		}
		return uuid.Nil, ErrStoreNotFound
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	var got Identity
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := FromContext(r.Context())
		if !ok {
			t.Fatal("handler sin identidad")
		}
		got = id
		w.WriteHeader(http.StatusNoContent)
	})

	tests := []struct {
		name    string
		devMode bool
		slug    string
		status  int
	}{
		{"dev con local", true, "mi-local", http.StatusNoContent},
		{"dev sin encabezado", true, "", http.StatusUnauthorized},
		{"dev con local inexistente", true, "otro", http.StatusUnauthorized},
		{"sin modo dev siempre rechaza", false, "mi-local", http.StatusUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got = Identity{}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/panel/store", nil)
			if tc.slug != "" {
				req.Header.Set(StoreSlugHeader, tc.slug)
			}
			rec := httptest.NewRecorder()
			Panel(resolve, tc.devMode, log)(next).ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, quería %d", rec.Code, tc.status)
			}
			if tc.status == http.StatusNoContent {
				if got.StoreID != storeID || got.Role != RoleOwner || got.UserID != nil {
					t.Fatalf("identidad = %+v", got)
				}
			}
		})
	}
}

func TestFromContextEmpty(t *testing.T) {
	if _, ok := FromContext(t.Context()); ok {
		t.Fatal("un contexto vacío no debe tener identidad")
	}
	ctx := WithIdentity(t.Context(), Identity{StoreID: uuid.Nil})
	if _, ok := FromContext(ctx); ok {
		t.Fatal("una identidad sin local no cuenta")
	}
}
