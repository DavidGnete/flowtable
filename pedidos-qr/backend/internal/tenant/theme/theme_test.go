package theme

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestPresetsMatchFrontend(t *testing.T) {
	front, err := os.ReadFile("../../../../frontend/lib/theme/presets.json")
	if err != nil {
		t.Fatalf("leer presets del frontend: %v", err)
	}
	var a, b any
	if err := json.Unmarshal(presetsJSON, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(front, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("backend/internal/tenant/theme/presets.json difiere de frontend/lib/theme/presets.json: copia el del frontend")
	}
}

func TestEveryPresetIsValidAndAccessible(t *testing.T) {
	for _, name := range PresetNames() {
		p, ok := Preset(name)
		if !ok {
			t.Fatalf("falta el preset %s", name)
		}
		// El onBrand escrito en el preset coincide con el que calcula el servidor.
		if got := OnBrand(p.Brand); got != p.OnBrand {
			t.Errorf("%s: OnBrand(%s) = %s, el preset dice %s", name, p.Brand, got, p.OnBrand)
		}
		pairs := map[string][2]string{
			"text/background":  {p.Text, p.Background},
			"text/surface":     {p.Text, p.Surface},
			"muted/background": {p.Muted, p.Background},
			"muted/surface":    {p.Muted, p.Surface},
			"onBrand/brand":    {p.OnBrand, p.Brand},
		}
		for pair, c := range pairs {
			if r := Contrast(c[0], c[1]); r < MinContrast {
				t.Errorf("%s: contraste %s = %.2f, mínimo %.1f", name, pair, r, MinContrast)
			}
		}
	}
}

func TestResolve(t *testing.T) {
	horno, _ := Preset("horno")
	vitrina, _ := Preset(DefaultPreset)

	cases := []struct {
		name string
		raw  string
		want func() Theme
	}{
		{"vacío usa el preset por defecto", ``, func() Theme { return vitrina }},
		{"JSON dañado usa el preset por defecto", `{"preset":`, func() Theme { return vitrina }},
		{"preset inexistente", `{"preset":"neon"}`, func() Theme { return vitrina }},
		{"solo preset", `{"preset":"horno"}`, func() Theme { return horno }},
		{"override válido", `{"preset":"horno","brand":"#0b57a4","layout":"lista"}`, func() Theme {
			t := horno
			t.Brand, t.OnBrand, t.Layout = "#0b57a4", "#ffffff", "lista"
			return t
		}},
		{"brand claro cambia onBrand a casi negro", `{"preset":"horno","brand":"#f5d90a"}`, func() Theme {
			t := horno
			t.Brand, t.OnBrand = "#f5d90a", "#14181c"
			return t
		}},
		{"valores inválidos se ignoran", `{"preset":"horno","brand":"red","text":"#FFF","background":"#ffffff;}body{","font":"comic","radius":"x","layout":"grid"}`, func() Theme { return horno }},
		{"onBrand guardado se ignora", `{"preset":"horno","onBrand":"#000000"}`, func() Theme { return horno }},
		{"logo y portada válidos", `{"preset":"horno","logoKey":"stores/0b6f3c1e-2a4d-4c8e-9f10-1a2b3c4d5e6f/9c8b7a6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d.jpg","coverKey":"demo/portada.jpg"}`, func() Theme {
			t := horno
			t.LogoKey = "stores/0b6f3c1e-2a4d-4c8e-9f10-1a2b3c4d5e6f/9c8b7a6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d.jpg"
			t.CoverKey = "demo/portada.jpg"
			return t
		}},
		{"llaves de imagen inválidas se ignoran", `{"preset":"horno","logoKey":"../../etc/passwd","coverKey":"https://otro.com/x.jpg"}`, func() Theme { return horno }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := Resolve([]byte(tc.raw)), tc.want(); got != want {
				t.Fatalf("\ngot  %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestContrast(t *testing.T) {
	if r := Contrast("#000000", "#ffffff"); math.Abs(r-21) > 0.01 {
		t.Errorf("negro/blanco = %.2f, want 21", r)
	}
	if r := Contrast("#777777", "#777777"); r != 1 {
		t.Errorf("mismo color = %.2f, want 1", r)
	}
	if r := Contrast("nope", "#ffffff"); r != 1 {
		t.Errorf("color inválido = %.2f, want 1", r)
	}
}

func TestImageKeysAreNullWhenEmpty(t *testing.T) {
	out, err := json.Marshal(Resolve([]byte(`{"preset":"barra","coverKey":"demo/portada.jpg"}`)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(`"logoKey":null`)) || !bytes.Contains(out, []byte(`"coverKey":"demo/portada.jpg"`)) {
		t.Fatalf("tema = %s", out)
	}
}

func TestResolvedThemeJSONHasOnlySafeValues(t *testing.T) {
	out, err := json.Marshal(Resolve([]byte(`{"preset":"barra","brand":"</style><script>"}`)))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("script")) {
		t.Fatalf("el tema resuelto contiene valores sin validar: %s", out)
	}
}
