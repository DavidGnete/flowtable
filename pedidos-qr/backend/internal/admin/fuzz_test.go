package admin

import (
	"strconv"
	"strings"
	"testing"

	"pedidos-qr/backend/internal/admin/admindb"
)

// Pruebas fuzz de los parámetros de /api/admin (qa-fuzz): el patrón de
// ILIKE no deja comodines sin escapar, y limit/offset quedan en su rango.

// unescapeLike lee el patrón como lo hace ILIKE con el escape por defecto
// (\). Devuelve el texto literal y si había algún comodín sin escapar.
func unescapeLike(p string) (string, bool) {
	var b strings.Builder
	wild := false
	for i := 0; i < len(p); i++ {
		switch c := p[i]; c {
		case '\\':
			if i+1 >= len(p) {
				return "", true // escape colgando: ILIKE da error
			}
			i++
			b.WriteByte(p[i])
		case '%', '_':
			wild = true
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), wild
}

func FuzzLikePattern(f *testing.F) {
	for _, s := range []string{"", "fonda", "100%", "a_b", `c:\x`, `\`, `\%`, "%%", "__", "ñandú", `\\_%`, "\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p := likePattern(s)
		if s == "" {
			if p != "" {
				t.Fatalf("likePattern(\"\") = %q", p)
			}
			return
		}
		if len(p) < 2 || p[0] != '%' || p[len(p)-1] != '%' {
			t.Fatalf("likePattern(%q) = %q no busca en cualquier parte", s, p)
		}
		mid := p[1 : len(p)-1]
		lit, wild := unescapeLike(mid)
		if wild {
			t.Fatalf("likePattern(%q) = %q deja comodines sin escapar", s, p)
		}
		if lit != s {
			t.Fatalf("likePattern(%q) busca %q", s, lit)
		}
	})
}

func FuzzAdminParams(f *testing.F) {
	for _, s := range []string{"", "0", "1", "50", "100", "101", "-1", "1e3", "0x10", " 5", "+5", "05",
		"9223372036854775808", "-9223372036854775809", "2147483648", "١٢", "100000", "100001"} {
		f.Add(s, "place")
	}
	f.Fuzz(func(t *testing.T, s, status string) {
		for _, c := range []struct{ def, lo, hi int }{{listDefault, 1, listMax}, {0, 0, maxOffset}, {actionsDefault, 1, actionsMax}} {
			n, ok := intParam(s, c.def, c.lo, c.hi)
			if !ok {
				if n != 0 {
					t.Fatalf("intParam(%q) = %d con error", s, n)
				}
				continue
			}
			if s == "" {
				if int(n) != c.def {
					t.Fatalf("intParam(\"\") = %d, quería %d", n, c.def)
				}
				continue
			}
			if int(n) < c.lo || int(n) > c.hi {
				t.Fatalf("intParam(%q, %d..%d) = %d", s, c.lo, c.hi, n)
			}
			if want, err := strconv.Atoi(s); err != nil || want != int(n) {
				t.Fatalf("intParam(%q) = %d, Atoi = %d, %v", s, n, want, err)
			}
		}
		if validStatus(admindb.PlaceStatus(status)) {
			switch status {
			case "draft", "in_review", "published", "suspended":
			default:
				t.Fatalf("validStatus aceptó %q", status)
			}
		}
	})
}
