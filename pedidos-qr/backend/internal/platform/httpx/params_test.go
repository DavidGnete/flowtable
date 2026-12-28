package httpx

import (
	"strings"
	"testing"
)

func TestValidSlug(t *testing.T) {
	for _, s := range []string{"fonda-la-palma", "medellin", "a", "charla-2", strings.Repeat("a", 120)} {
		if !ValidSlug(s) {
			t.Errorf("ValidSlug(%q) = false, quería true", s)
		}
	}
	for _, s := range []string{
		"", "\x00", "a\x00b", "\xff", "💩", "Fonda", "con espacio", "../x", "a/b", "a%00",
		"ñandu", strings.Repeat("a", 121),
	} {
		if ValidSlug(s) {
			t.Errorf("ValidSlug(%q) = true, quería false", s)
		}
	}
}

func TestValidText(t *testing.T) {
	for _, s := range []string{"", "Café", "100%", "a_b", "💩", "' OR '1'='1"} {
		if !ValidText(s) {
			t.Errorf("ValidText(%q) = false, quería true", s)
		}
	}
	// El NUL es UTF-8 válido, pero PostgreSQL lo rechaza (hallazgo B1).
	for _, s := range []string{"\x00", "a\x00", "\xff", "ok\xfe"} {
		if ValidText(s) {
			t.Errorf("ValidText(%q) = true, quería false", s)
		}
	}
}
