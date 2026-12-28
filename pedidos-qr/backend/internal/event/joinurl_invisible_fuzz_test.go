package event

import (
	"testing"
	"unicode"
)

// Regresión de un hallazgo de qa-fuzz, ya corregido (28 dic 2026). Antes se podía borrar junto con
// testdata/fuzz/FuzzJoinURLNoInvisible): cleanJoinURL acepta caracteres de
// formato invisibles (categoría Cf), entre ellos los bidi U+202E (RLO),
// U+2066–U+2069 y U+200E/U+200F, y los de ancho cero U+200B/U+2060/U+FEFF.
// El resto de textos de un evento los rechaza (contracts.md N2.8), pero el
// enlace no: "https://a.co/\u202Egpj.exe" se ve en pantalla como
// "https://a.co/exe.jpg". Esta prueba falla hasta que cleanJoinURL rechace
// unicode.Cf (o use text.Line para el filtro de caracteres).

func FuzzJoinURLNoInvisible(f *testing.F) {
	f.Add("https://a.co/\u202Egpj.exe")
	f.Add("https://ex\u200Bample.com/")
	f.Fuzz(func(t *testing.T, raw string) {
		out, ae := cleanJoinURL(raw)
		if ae != nil {
			return
		}
		for _, r := range out {
			if unicode.Is(unicode.Cf, r) {
				t.Fatalf("cleanJoinURL aceptó el carácter invisible %U en %q", r, out)
			}
		}
	})
}
