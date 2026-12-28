package text

import (
	"testing"
	"unicode"
)

// Regresión de un hallazgo de qa-fuzz, ya corregido (28 dic 2026). Antes se podía borrar junto con
// testdata/fuzz/FuzzLineAllBidiControls): Line y Block aceptan U+061C
// (ARABIC LETTER MARK), que Unicode clasifica como Bidi_Control igual que
// U+200E/U+200F. isBidi solo lista los rangos de contracts.md N2.8, así que
// la marca pasa. Esta prueba falla con la semilla "\u061Calm" hasta que
// isBidi use unicode.Bidi_Control (o agregue U+061C).

func FuzzLineAllBidiControls(f *testing.F) {
	f.Add("Fonda\u061C La Palma")
	f.Add("\u061Calm")
	f.Fuzz(func(t *testing.T, s string) {
		if out, ok := Line(s, 0, 500); ok {
			for _, r := range out {
				if unicode.Is(unicode.Bidi_Control, r) {
					t.Fatalf("Line aceptó el control bidi %U en %q", r, out)
				}
			}
		}
		if out, ok := Block(s, 5000); ok {
			for _, r := range out {
				if unicode.Is(unicode.Bidi_Control, r) {
					t.Fatalf("Block aceptó el control bidi %U en %q", r, out)
				}
			}
		}
	})
}
