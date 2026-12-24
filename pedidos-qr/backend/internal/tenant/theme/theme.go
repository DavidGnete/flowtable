// Package theme resuelve y valida el tema visual de cada local
// (docs/DISENO.md, "Tema por local").
//
// El tema se guarda en stores.theme como JSON con overrides sobre un preset.
// Resolve nunca falla: lo que no pase la validación se reemplaza por el valor
// del preset. Así el servidor solo emite colores #RRGGBB y opciones de lista,
// nunca CSS libre.
package theme

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

// presets.json es copia de frontend/lib/theme/presets.json. Una prueba
// verifica que ambos sean idénticos.
//
//go:embed presets.json
var presetsJSON []byte

// Theme es el tema completo y validado que recibe el frontend.
type Theme struct {
	Preset     string `json:"preset"`
	Brand      string `json:"brand"`
	OnBrand    string `json:"onBrand"`
	Background string `json:"background"`
	Surface    string `json:"surface"`
	Text       string `json:"text"`
	Muted      string `json:"muted"`
	Border     string `json:"border"`
	Font       string `json:"font"`
	Radius     string `json:"radius"`
	Layout     string `json:"layout"`
}

// DefaultPreset se usa si el local no tiene preset o el guardado no existe.
const DefaultPreset = "vitrina"

// Texto sobre el color de marca: blanco o casi negro, el de mayor contraste.
const (
	white     = "#ffffff"
	nearBlack = "#14181c"
)

// MinContrast es el contraste mínimo exigido (WCAG AA para texto normal).
const MinContrast = 4.5

var (
	hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	fonts    = set("editorial", "cercana", "directa")
	radii    = set("recto", "suave", "redondo")
	layouts  = set("fotos", "lista", "carta")
	presets  = mustLoadPresets()
)

// PresetNames lista los presets disponibles.
func PresetNames() []string {
	return []string{"horno", "barra", "miga", "grano", "vitrina"}
}

// Preset devuelve un preset por nombre.
func Preset(name string) (Theme, bool) {
	t, ok := presets[name]
	return t, ok
}

// stored es lo que puede venir de stores.theme. Todo es opcional.
type stored struct {
	Preset     string `json:"preset"`
	Brand      string `json:"brand"`
	Background string `json:"background"`
	Surface    string `json:"surface"`
	Text       string `json:"text"`
	Muted      string `json:"muted"`
	Border     string `json:"border"`
	Font       string `json:"font"`
	Radius     string `json:"radius"`
	Layout     string `json:"layout"`
}

// Resolve combina el preset con los overrides guardados y valida cada campo.
func Resolve(raw []byte) Theme {
	var s stored
	if len(raw) > 0 {
		// Un JSON dañado no debe tumbar el catálogo: se usa el preset.
		_ = json.Unmarshal(raw, &s)
	}

	t, ok := presets[s.Preset]
	if !ok {
		t = presets[DefaultPreset]
	}

	color(&t.Brand, s.Brand)
	color(&t.Background, s.Background)
	color(&t.Surface, s.Surface)
	color(&t.Text, s.Text)
	color(&t.Muted, s.Muted)
	color(&t.Border, s.Border)
	option(&t.Font, s.Font, fonts)
	option(&t.Radius, s.Radius, radii)
	option(&t.Layout, s.Layout, layouts)

	// onBrand siempre se calcula: no se acepta del cliente.
	t.OnBrand = OnBrand(t.Brand)
	return t
}

// OnBrand elige blanco o casi negro, el de mayor contraste con brand.
func OnBrand(brand string) string {
	if Contrast(brand, white) >= Contrast(brand, nearBlack) {
		return white
	}
	return nearBlack
}

// Contrast devuelve la razón de contraste WCAG 2 entre dos colores #rrggbb
// (de 1 a 21). Con un color inválido devuelve 1.
func Contrast(a, b string) float64 {
	la, okA := luminance(a)
	lb, okB := luminance(b)
	if !okA || !okB {
		return 1
	}
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(hex string) (float64, bool) {
	if !hexColor.MatchString(hex) {
		return 0, false
	}
	channel := func(i int) float64 {
		v, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(1) + 0.7152*channel(3) + 0.0722*channel(5), true
}

func color(dst *string, v string) {
	if hexColor.MatchString(v) {
		*dst = v
	}
}

func option(dst *string, v string, allowed map[string]bool) {
	if allowed[v] {
		*dst = v
	}
}

func set(values ...string) map[string]bool {
	m := make(map[string]bool, len(values))
	for _, v := range values {
		m[v] = true
	}
	return m
}

func mustLoadPresets() map[string]Theme {
	var m map[string]Theme
	if err := json.Unmarshal(presetsJSON, &m); err != nil {
		panic(fmt.Sprintf("theme: presets.json inválido: %v", err))
	}
	for name, t := range m {
		t.Preset = name
		m[name] = t
	}
	return m
}
