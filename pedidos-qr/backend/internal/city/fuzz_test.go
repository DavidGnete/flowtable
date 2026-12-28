package city

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"

	"github.com/go-chi/chi/v5"

	"pedidos-qr/backend/internal/place"
)

// Pruebas fuzz de los parámetros de la API pública de ciudades (qa-fuzz):
// paginación y rutas que llegan por la URL.

var slugParamRe = regexp.MustCompile(`^[a-z0-9-]{1,120}$`)

func FuzzCityParams(f *testing.F) {
	for _, s := range []string{"", "medellin", "MEDELLIN", "a/b", "..", "%2e", "\u212Aelvin", "İ", "ſ",
		"-", "a\x00", "10", "-1", "48", "49", "10000", "10001", "9223372036854775808", "1e2", " 1"} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, slug, num string) {
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("region", slug)
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
		if s, ok := slugParam(r, "region"); ok && !slugParamRe.MatchString(s) {
			t.Fatalf("slugParam(%q) = %q", slug, s)
		}

		q := url.Values{}
		q.Set("limit", num)
		q.Set("offset", num)
		pr := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?"+q.Encode(), nil)
		rec := httptest.NewRecorder()
		limit, offset, ok := paging(rec, pr, listDefault, listMax)
		if ok {
			if limit < 1 || limit > listMax || offset < 0 || offset > maxOffset {
				t.Fatalf("paging(%q) = %d, %d", num, limit, offset)
			}
		} else if rec.Code != http.StatusBadRequest {
			t.Fatalf("paging(%q) rechazó con %d", num, rec.Code)
		}

		types := []place.Type{{Slug: "restaurant", PathSegment: "restaurantes"}, {Slug: "hotel", PathSegment: "hoteles"}}
		if tp, ok := typeByPath(types, slug); ok {
			if tp.PathSegment != "restaurantes" && tp.PathSegment != "hoteles" {
				t.Fatalf("typeByPath(%q) = %+v", slug, tp)
			}
		}
	})
}
