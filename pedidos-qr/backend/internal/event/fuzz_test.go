package event

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// Pruebas fuzz de las validaciones puras de eventos (qa-fuzz): joinUrl,
// fechas y zona horaria, slug desde el título y el cuerpo de creación.

// dbJoinURL es el CHECK de events.join_url (migración 00007). En Go, \s es
// solo ASCII; el carácter de espacio Unicode se revisa aparte.
var dbJoinURL = regexp.MustCompile(`^https://[^\s<>"]+$`)

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// tzRe es la forma de un nombre IANA: segmentos sin "." ni vacíos.
var tzRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+\-]*(/[A-Za-z0-9_+\-]+)*$`)

func checkJoinURL(t *testing.T, raw, out string) {
	t.Helper()
	if !strings.HasPrefix(out, "https://") {
		t.Fatalf("cleanJoinURL(%q) aceptó %q sin https://", raw, out)
	}
	if len(out) > maxJoinURLLen || utf8.RuneCountInString(out) > maxJoinURLLen {
		t.Fatalf("cleanJoinURL(%q) aceptó %d bytes", raw, len(out))
	}
	if !dbJoinURL.MatchString(out) {
		t.Fatalf("cleanJoinURL(%q) = %q no cumple el CHECK de la base", raw, out)
	}
	for _, r := range out {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '<' || r == '>' || r == '"' {
			t.Fatalf("cleanJoinURL(%q) aceptó el carácter %U", raw, r)
		}
	}
	u, err := url.Parse(out)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		t.Fatalf("cleanJoinURL(%q) = %q no es un https con host: %v", raw, out, err)
	}
	again, ae := cleanJoinURL(out)
	if ae != nil || again != out {
		t.Fatalf("cleanJoinURL no es idempotente: %q -> %q", out, again)
	}
}

func FuzzCleanJoinURL(f *testing.F) {
	for _, s := range []string{
		"https://meet.example.com/abc-defg-hij", " https://zoom.example.com/j/123 ", "http://x.co",
		"https://", "https:///path", "https://user:pw@evil.co", "https://a b.co", "https://a.co/<script>",
		"https://a.co/\"x", "https://a.co/\u00A0", "https://a.co/\u2028", "https://a.co/\x7f",
		"javascript:alert(1)", "HTTPS://A.CO", "https://[::1]/", "https://%zz", "https://a.co#frag",
		"https://a.co/" + strings.Repeat("a", 490), "https://a.co\\@evil.co", "https://a.co/\u202Egpj.exe",
		"https://ex\u200Bample.com",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		out, ae := cleanJoinURL(raw)
		if ae != nil {
			if out != "" {
				t.Fatalf("cleanJoinURL(%q) devolvió %q con error", raw, out)
			}
			return
		}
		// El cuerpo llega por JSON, que cambia el UTF-8 inválido por U+FFFD;
		// aquí solo se revisa lo que sí puede llegar a la base.
		if !utf8.ValidString(raw) {
			return
		}
		checkJoinURL(t, raw, out)
	})
}

func FuzzSlugify(f *testing.F) {
	for _, s := range []string{
		"Feria de las Flores 2026", "", "🎉🎉", "---", "Ñandú & Café", "  a  b  ", "ÀÉÎÕÜ",
		"İstanbul", "\u212Aelvin", "ſtraße", strings.Repeat("ab-", 40), strings.Repeat("x", 61),
		strings.Repeat("a ", 30) + "b", "a\x00b", "\xff\xfe", "admin", "eventos",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, title string) {
		s := Slugify(title)
		if !slugRe.MatchString(s) {
			t.Fatalf("Slugify(%q) = %q no cumple %s", title, s, slugRe)
		}
		if len(s) > maxSlugLen {
			t.Fatalf("Slugify(%q) = %q mide %d (> %d)", title, s, len(s), maxSlugLen)
		}
		if again := Slugify(s); again != s {
			t.Fatalf("Slugify no es idempotente: %q -> %q", s, again)
		}
		// Los sufijos que prueba insertWithFreeSlug también deben cumplir el
		// CHECK de la ruta.
		for _, suf := range []string{"-2", "-50", "-0a1b2c3d"} {
			if !slugRe.MatchString(s + suf) {
				t.Fatalf("la ruta %q no cumple %s", s+suf, slugRe)
			}
		}
	})
}

func FuzzEventTimes(f *testing.F) {
	f.Add("2026-12-31T20:00:00-05:00", "2026-12-31T23:00:00-05:00", "America/Bogota")
	f.Add("2026-12-31T20:00:00Z", "2027-01-30T20:00:01Z", "UTC")
	f.Add("1999-12-31T23:59:59-23:59", "2100-12-31T23:59:59+23:59", "Local")
	f.Add("2026-02-29T00:00:00Z", "2026-13-01T00:00:00Z", "../../etc/passwd")
	f.Add(" 2026-01-01T00:00:00.999999999+05:30 ", "2026-01-01T00:00:00Z", "America/Argentina/Buenos_Aires")
	f.Add("2026-01-01t00:00:00z", "2026-01-01T00:00:00+24:00", "Etc/GMT+5")
	f.Add("", "", "")
	f.Fuzz(func(t *testing.T, a, b, tz string) {
		starts, ae1 := parseTime("startsAt", a)
		ends, ae2 := parseTime("endsAt", b)
		for _, p := range []struct {
			in string
			tm time.Time
			ae *apiError
		}{{a, starts, ae1}, {b, ends, ae2}} {
			if p.ae != nil {
				continue
			}
			if y := p.tm.Year(); y < 2000 || y > 2100 {
				t.Fatalf("parseTime(%q) aceptó el año %d", p.in, y)
			}
			// La API responde en UTC (utc()): esa forma sí debe ir y volver.
			// La ida y vuelta con el desfase original la revisa
			// FuzzParseTimeStrict (hallazgo, archivo aparte).
			back, err := time.Parse(time.RFC3339, p.tm.UTC().Format(time.RFC3339Nano))
			if err != nil || !back.Equal(p.tm) {
				t.Fatalf("parseTime(%q) no sobrevive a ida y vuelta en UTC: %v", p.in, err)
			}
		}
		if ae1 == nil && ae2 == nil {
			if ae := checkTimes(starts, ends); ae == nil {
				if !ends.After(starts) || ends.Sub(starts) > MaxDuration {
					t.Fatalf("checkTimes aceptó %v .. %v", starts, ends)
				}
			} else if ends.After(starts) && ends.Sub(starts) <= MaxDuration {
				t.Fatalf("checkTimes rechazó %v .. %v", starts, ends)
			}
		}
		if validTimezone(tz) {
			if len(tz) > 64 || !tzRe.MatchString(tz) {
				t.Fatalf("validTimezone aceptó %q", tz)
			}
		}
	})
}

func FuzzValidateCreate(f *testing.F) {
	f.Add("Feria de las Flores", "medellin", "2026-08-01T10:00:00-05:00", "2026-08-01T18:00:00-05:00", "", "", "", "")
	f.Add("Charla", "medellin", "2026-08-01T10:00:00Z", "2026-08-01T11:00:00Z", "UTC", "virtual", "wine", "https://meet.example.com/x")
	f.Add("x", " ", "2026-08-01T10:00:00Z", "2026-08-01T09:00:00Z", "Mars/Olympus", "hybrid", "pink", "http://x")
	f.Add("Charla\u202E", "c", "2026-08-01T10:00:00Z", "2026-09-01T10:00:00Z", "", "in_person", "", "https://a.co")
	f.Fuzz(func(t *testing.T, title, city, starts, ends, tz, kind, color, join string) {
		req := createRequest{Title: title, CitySlug: city, StartsAt: starts, EndsAt: ends,
			Timezone: tz, LocationKind: kind, Color: color}
		if join != "" {
			req.JoinURL = &join
		}
		in, ae := validateCreate(req)
		if ae != nil {
			return
		}
		if n := utf8.RuneCountInString(in.Title); n < minTitleLen || n > maxTitleLen {
			t.Fatalf("título aceptado con %d caracteres: %q", n, in.Title)
		}
		if !in.EndsAt.After(in.StartsAt) || in.EndsAt.Sub(in.StartsAt) > MaxDuration {
			t.Fatalf("fechas aceptadas: %v .. %v", in.StartsAt, in.EndsAt)
		}
		if in.LocationKind != LocationInPerson && in.LocationKind != LocationVirtual {
			t.Fatalf("tipo aceptado: %q", in.LocationKind)
		}
		if !colors[in.PageColor] {
			t.Fatalf("color aceptado: %q", in.PageColor)
		}
		if in.JoinUrl != nil {
			if in.LocationKind != LocationVirtual {
				t.Fatalf("joinUrl aceptado en un evento presencial: %q", *in.JoinUrl)
			}
			if utf8.ValidString(join) {
				checkJoinURL(t, join, *in.JoinUrl)
			}
		}
	})
}
