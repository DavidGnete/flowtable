package tenant

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/tenant/tenantdb"
	"pedidos-qr/backend/internal/tenant/theme"
)

// themeInput es el cuerpo de PUT /panel/theme. Lo que no venga sale del preset.
type themeInput struct {
	Preset string `json:"preset"`
	Brand  string `json:"brand,omitempty"`
	Layout string `json:"layout,omitempty"`
	Font   string `json:"font,omitempty"`
	Radius string `json:"radius,omitempty"`
}

// ContrastFailure es un par de colores del tema que no llega a theme.MinContrast.
type ContrastFailure struct {
	Foreground string  `json:"foreground"` // nombre del campo: "text", "muted", "onBrand"
	Background string  `json:"background"` // "background", "surface", "brand"
	Ratio      float64 `json:"ratio"`      // con dos decimales
	Min        float64 `json:"min"`
}

// ContrastFailures revisa los pares de docs/DISENO.md ("Reglas de seguridad del tema").
func ContrastFailures(t theme.Theme) []ContrastFailure {
	pairs := []struct{ fgName, fg, bgName, bg string }{
		{"text", t.Text, "background", t.Background},
		{"text", t.Text, "surface", t.Surface},
		{"muted", t.Muted, "background", t.Background},
		{"muted", t.Muted, "surface", t.Surface},
		{"onBrand", t.OnBrand, "brand", t.Brand},
	}
	var out []ContrastFailure
	for _, p := range pairs {
		if c := theme.Contrast(p.fg, p.bg); c < theme.MinContrast {
			out = append(out, ContrastFailure{
				Foreground: p.fgName, Background: p.bgName,
				Ratio: math.Floor(c*100) / 100, Min: theme.MinContrast,
			})
		}
	}
	return out
}

func (h *adminHandler) getTheme(w http.ResponseWriter, r *http.Request) {
	id, ok := storeID(w, r)
	if !ok {
		return
	}
	row, err := tenantdb.New(h.pool).GetPanelStore(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
		return
	}
	if err != nil {
		h.internal(w, r, "get theme", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, theme.Resolve(row.Theme))
}

func (h *adminHandler) putTheme(w http.ResponseWriter, r *http.Request) {
	id, ok := storeID(w, r)
	if !ok {
		return
	}
	var in themeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Brand = strings.ToLower(strings.TrimSpace(in.Brand))
	if !slices.Contains(theme.PresetNames(), in.Preset) {
		invalid(w, "preset", "Elige un estilo de la lista.")
		return
	}
	raw, err := json.Marshal(in)
	if err != nil {
		h.internal(w, r, "marshal theme", err)
		return
	}
	// Resolve descarta en silencio lo inválido; aquí se rechaza.
	t := theme.Resolve(raw)
	for _, f := range []struct{ name, got, want, msg string }{
		{"brand", in.Brand, t.Brand, "El color debe tener el formato #RRGGBB."},
		{"layout", in.Layout, t.Layout, "Elige una forma de mostrar los productos de la lista."},
		{"font", in.Font, t.Font, "Elige una letra de la lista."},
		{"radius", in.Radius, t.Radius, "Elige un tipo de esquinas de la lista."},
	} {
		if f.got != "" && f.got != f.want {
			invalid(w, f.name, f.msg)
			return
		}
	}

	if fails := ContrastFailures(t); len(fails) > 0 {
		details := map[string]any{"pairs": fails}
		if s, ok := SuggestBrand(t.Brand); ok && s != t.Brand && slices.ContainsFunc(fails, func(f ContrastFailure) bool { return f.Background == "brand" }) {
			details["suggestedBrand"] = s
		}
		writeErrorDetails(w, http.StatusUnprocessableEntity, "THEME_CONTRAST",
			"Algunos colores no se leen bien juntos. Prueba con un color más oscuro o más claro.", details)
		return
	}

	n, err := tenantdb.New(h.pool).SetStoreTheme(r.Context(), tenantdb.SetStoreThemeParams{ID: id, Theme: raw})
	if err != nil {
		h.internal(w, r, "set theme", err)
		return
	}
	if n == 0 {
		httpx.WriteError(w, http.StatusUnauthorized, "NO_STORE", "No encontramos ese local.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, t)
}

// SuggestBrand propone el color más cercano a brand que sí cumple el contraste
// con su texto (oscureciéndolo o aclarándolo de a poco).
func SuggestBrand(brand string) (string, bool) {
	if theme.Contrast(theme.OnBrand(brand), brand) >= theme.MinContrast {
		return brand, true
	}
	r, g, b, ok := parseHex(brand)
	if !ok {
		return "", false
	}
	for step := 1; step <= 100; step++ {
		k := float64(step) / 100
		for _, target := range []float64{0, 255} {
			c := fmt.Sprintf("#%02x%02x%02x", mix(r, target, k), mix(g, target, k), mix(b, target, k))
			if theme.Contrast(theme.OnBrand(c), c) >= theme.MinContrast {
				return c, true
			}
		}
	}
	return "", false
}

func mix(v uint8, target, k float64) uint8 {
	return uint8(math.Round(float64(v) + (target-float64(v))*k))
}

func parseHex(s string) (r, g, b uint8, ok bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	var c [3]uint8
	for i := range c {
		v, err := strconv.ParseUint(s[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return 0, 0, 0, false
		}
		c[i] = uint8(v) // #nosec G115 -- ParseUint con bitSize 8 acota el valor
	}
	return c[0], c[1], c[2], true
}
