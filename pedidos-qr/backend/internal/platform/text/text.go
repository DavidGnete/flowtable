// Package text valida los textos que escriben las personas en la plataforma
// (nombres, títulos, descripciones, direcciones, motivos): UTF-8 válido, sin
// caracteres de control y sin caracteres de formato bidi, que pueden invertir
// o esconder lo que se ve en pantalla, en <title> o en los buscadores.
package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Line recorta espacios y valida una línea entre minRunes y maxRunes
// caracteres. Rechaza saltos de línea, control y bidi.
func Line(s string, minRunes, maxRunes int) (string, bool) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || strings.IndexFunc(s, forbiddenInLine) >= 0 {
		return "", false
	}
	n := utf8.RuneCountInString(s)
	return s, n >= minRunes && n <= maxRunes
}

// Block es como Line pero admite saltos de línea y tabulaciones, y no exige
// un mínimo. Normaliza \r\n a \n.
func Block(s string, maxRunes int) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if !utf8.ValidString(s) || strings.IndexFunc(s, forbiddenInBlock) >= 0 {
		return "", false
	}
	return s, utf8.RuneCountInString(s) <= maxRunes
}

func forbiddenInLine(c rune) bool {
	return unicode.IsControl(c) || isBidi(c)
}

func forbiddenInBlock(c rune) bool {
	return (unicode.IsControl(c) && c != '\n' && c != '\t') || isBidi(c)
}

// isBidi: todos los controles de dirección de Unicode (ALM, LRM, RLM,
// LRE…RLO, LRI…PDI). No rechaza otros invisibles como U+200D, que une los
// emojis compuestos (👨‍👩‍👧).
func isBidi(c rune) bool {
	return unicode.Is(unicode.Bidi_Control, c)
}
