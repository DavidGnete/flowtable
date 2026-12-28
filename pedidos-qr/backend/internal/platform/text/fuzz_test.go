package text

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// Pruebas fuzz de Line y Block (qa-fuzz). Invariantes: no hay pánico; si
// la función acepta, el resultado es UTF-8 válido, sin espacios al borde,
// sin caracteres de control (salvo \n y \t en Block) ni bidi, respeta el
// largo y aplicarla otra vez da lo mismo.

// contractBidi son los caracteres bidi que nombra contracts.md N2.8.
func contractBidi(r rune) bool {
	return r == '\u200E' || r == '\u200F' ||
		(r >= '\u202A' && r <= '\u202E') ||
		(r >= '\u2066' && r <= '\u2069')
}

func seedTexts(f *testing.F) {
	for _, s := range []string{
		"", " ", "Fonda La Palma", "  Café  ", "a", "dos\nlíneas", "nul\x00",
		"abc\u202Efdp.exe", "marca\u200F", "aisla\u2067do", "\xff\xfe", "\r\n",
		"Hola\r\nmundo\tcon tab", "\u00A0nbsp\u00A0", "\u0085nel", "\u3000ideo\u3000",
		"x\r\r\ny", "\u061Calm", "ze\u200Bro", "\uFEFFbom", "emoji 🎉🎉", "a\u0301",
		strings.Repeat("ñ", 200), strings.Repeat(" ", 50) + "x",
	} {
		f.Add(s, 2, 80)
	}
}

func FuzzLine(f *testing.F) {
	seedTexts(f)
	f.Fuzz(func(t *testing.T, s string, lo, hi int) {
		lo = abs(lo) % 12
		hi = abs(hi) % 300
		out, ok := Line(s, lo, hi)
		if !ok {
			return
		}
		if !utf8.ValidString(out) {
			t.Fatalf("Line(%q) devolvió UTF-8 inválido: %q", s, out)
		}
		if out != strings.TrimSpace(out) {
			t.Fatalf("Line(%q) dejó espacios al borde: %q", s, out)
		}
		for _, r := range out {
			if unicode.IsControl(r) || contractBidi(r) {
				t.Fatalf("Line(%q) aceptó el carácter %U", s, r)
			}
		}
		n := utf8.RuneCountInString(out)
		if n < lo || n > hi {
			t.Fatalf("Line(%q, %d, %d) aceptó %d caracteres", s, lo, hi, n)
		}
		again, ok2 := Line(out, lo, hi)
		if !ok2 || again != out {
			t.Fatalf("Line no es idempotente: %q -> %q (%v)", out, again, ok2)
		}
	})
}

func FuzzBlock(f *testing.F) {
	seedTexts(f)
	f.Fuzz(func(t *testing.T, s string, _, hi int) {
		hi = abs(hi) % 2000
		out, ok := Block(s, hi)
		if !ok {
			return
		}
		if !utf8.ValidString(out) {
			t.Fatalf("Block(%q) devolvió UTF-8 inválido: %q", s, out)
		}
		if out != strings.TrimSpace(out) {
			t.Fatalf("Block(%q) dejó espacios al borde: %q", s, out)
		}
		for _, r := range out {
			if (unicode.IsControl(r) && r != '\n' && r != '\t') || contractBidi(r) {
				t.Fatalf("Block(%q) aceptó el carácter %U", s, r)
			}
		}
		if strings.Contains(out, "\r") {
			t.Fatalf("Block(%q) dejó un \\r: %q", s, out)
		}
		if n := utf8.RuneCountInString(out); n > hi {
			t.Fatalf("Block(%q, %d) aceptó %d caracteres", s, hi, n)
		}
		again, ok2 := Block(out, hi)
		if !ok2 || again != out {
			t.Fatalf("Block no es idempotente: %q -> %q (%v)", out, again, ok2)
		}
	})
}

func abs(n int) int {
	if n < 0 {
		if n == -n { // math.MinInt
			return 0
		}
		return -n
	}
	return n
}
