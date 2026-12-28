package place

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"pedidos-qr/backend/internal/tenant"
)

// Pruebas fuzz de la validación del horario, los días especiales, la ruta
// (slug) y las funciones puras de lugares (qa-fuzz).

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// hhmmFrom arma una hora casi siempre bien formada; a veces, basura.
func hhmmFrom(a, b byte) string {
	switch a % 16 {
	case 0:
		return string([]byte{a, b, ':', b, a}) // forma rara
	case 1:
		return "24:00"
	}
	return fmt.Sprintf("%02d:%02d", int(a)%24, int(b)%60)
}

// hoursFrom convierte bytes en un horario: 5 bytes por franja (día, abre,
// cierra). Un día puede repetirse y salirse de 1..7.
func hoursFrom(data []byte) []DayHours {
	byDay := map[int]int{}
	var days []DayHours
	for i := 0; i+5 <= len(data) && len(days) < 12; i += 5 {
		wd := int(data[i]) % 9 // 0 y 8 son inválidos
		rg := TimeRange{Opens: hhmmFrom(data[i+1], data[i+2]), Closes: hhmmFrom(data[i+3], data[i+4])}
		if data[i]&0x80 != 0 { // día nuevo aunque se repita
			days = append(days, DayHours{Weekday: wd, Ranges: []TimeRange{rg}})
			continue
		}
		if idx, ok := byDay[wd]; ok {
			days[idx].Ranges = append(days[idx].Ranges, rg)
			continue
		}
		byDay[wd] = len(days)
		days = append(days, DayHours{Weekday: wd, Ranges: []TimeRange{rg}})
	}
	return days
}

// spanMinutes es lo que dura una franja según el contrato: 00:00–23:59 es el
// día completo y closes <= opens termina al día siguiente.
func spanMinutes(o, c int) int {
	switch {
	case o == 0 && c == 23*60+59:
		return 24 * 60
	case c <= o:
		return c + 24*60 - o
	}
	return c - o
}

// weekCovered marca, minuto a minuto, la semana (circular). Devuelve si
// alguna franja se cruza con otra.
func weekCovered(rows []hourRow) (*[minutesPerWeek]bool, bool) {
	var week [minutesPerWeek]bool
	overlap := false
	for _, r := range rows {
		start := (r.weekday-1)*minutesPerDay + r.opens
		for m := range spanMinutes(r.opens, r.closes) {
			i := (start + m) % minutesPerWeek
			if week[i] {
				overlap = true
			}
			week[i] = true
		}
	}
	return &week, overlap
}

func FuzzValidateHours(f *testing.F) {
	f.Add([]byte{1, 8, 0, 17, 0}, uint16(600))
	f.Add([]byte{1, 22, 0, 2, 0, 2, 1, 0, 3, 0}, uint16(1500))                                 // cruce lunes → martes
	f.Add([]byte{7, 22, 0, 4, 0, 1, 3, 0, 5, 0}, uint16(10079))                                // cruce domingo → lunes
	f.Add([]byte{3, 0, 0, 23, 59, 4, 0, 0, 23, 59}, uint16(4000))                              // dos días de 24 horas
	f.Add([]byte{2, 8, 0, 9, 0, 2, 10, 0, 11, 0, 2, 12, 0, 13, 0, 2, 14, 0, 15, 0}, uint16(0)) // 4 franjas
	f.Add([]byte{0x81, 8, 0, 9, 0, 0x81, 10, 0, 11, 0}, uint16(0))                             // día repetido
	f.Fuzz(func(t *testing.T, data []byte, at uint16) {
		days := hoursFrom(data)
		rows, ae := validateHours(days)

		// ¿Qué esperaría alguien que lee el contrato?
		valid := true
		seen := map[int]bool{}
		var want []hourRow
		for _, d := range days {
			if d.Weekday < 1 || d.Weekday > 7 || seen[d.Weekday] || len(d.Ranges) > MaxRangesPerDay {
				valid = false
				break
			}
			seen[d.Weekday] = true
			for _, rg := range d.Ranges {
				o, ok1 := parseHHMM(rg.Opens)
				c, ok2 := parseHHMM(rg.Closes)
				if !ok1 || !ok2 || o == c {
					valid = false
					break
				}
				want = append(want, hourRow{weekday: d.Weekday, opens: o, closes: c})
			}
		}
		var week *[minutesPerWeek]bool
		if valid {
			var overlap bool
			week, overlap = weekCovered(want)
			valid = !overlap
		}
		if (ae == nil) != valid {
			t.Fatalf("validateHours(%+v): aceptó=%v, esperado=%v (%v)", days, ae == nil, valid, ae)
		}
		if ae != nil {
			return
		}
		perDay := map[int]int{}
		for _, r := range rows {
			perDay[r.weekday]++
			if perDay[r.weekday] > MaxRangesPerDay {
				t.Fatalf("más de %d franjas el día %d", MaxRangesPerDay, r.weekday)
			}
			if r.opens == r.closes || r.opens < 0 || r.opens >= minutesPerDay || r.closes < 0 || r.closes >= minutesPerDay {
				t.Fatalf("franja aceptada inválida: %+v", r)
			}
		}

		// El estado de apertura debe coincidir con el horario aceptado. Lunes
		// 28 dic 2026 en UTC: sin cambios de hora.
		var s Schedule
		for _, r := range rows {
			s.AddHours(r.weekday, r.opens, r.closes)
		}
		m := int(at) % minutesPerWeek
		now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC).Add(time.Duration(m) * time.Minute)
		st := s.Status(now, time.UTC)
		if len(rows) == 0 {
			if st.State != StateUnknown {
				t.Fatalf("sin horario el estado debe ser unknown, fue %q", st.State)
			}
			return
		}
		if open := st.State == StateOpen; open != week[m] {
			t.Fatalf("minuto %d de la semana: Status=%q, el horario dice abierto=%v (%+v)", m, st.State, week[m], rows)
		}
		if st.State == StateOpen && st.ClosesAt == nil {
			t.Fatal("abierto sin hora de cierre")
		}
		if st.State == StateClosed && st.OpensAt != nil && (st.OpensAt.Weekday < 1 || st.OpensAt.Weekday > 7) {
			t.Fatalf("próxima apertura con día %d", st.OpensAt.Weekday)
		}
		// Week devuelve los 7 días con las mismas franjas.
		if w := s.Week(); len(w) != 7 {
			t.Fatalf("Week devolvió %d días", len(w))
		}
	})
}

// Status con zonas que cambian de hora (las que más se rompen) no debe
// entrar en pánico ni dar un estado incoherente.
func FuzzScheduleStatusDST(f *testing.F) {
	f.Add([]byte{7, 1, 30, 3, 30, 1, 2, 0, 2, 30}, int64(1774749600), uint8(0))
	f.Add([]byte{1, 0, 0, 23, 59}, int64(1762045200), uint8(3))
	f.Fuzz(func(t *testing.T, data []byte, unix int64, z uint8) {
		zones := []string{"America/New_York", "Europe/Madrid", "America/Santiago",
			"Australia/Lord_Howe", "Pacific/Apia", "America/Havana", "America/Bogota"}
		loc := Location(zones[int(z)%len(zones)])
		if loc == nil {
			t.Skip("sin zona")
		}
		rows, ae := validateHours(hoursFrom(data))
		if ae != nil {
			return
		}
		var s Schedule
		for _, r := range rows {
			s.AddHours(r.weekday, r.opens, r.closes)
		}
		now := time.Unix(1_767_225_600+unix%(5*365*24*3600), 0) // 2026–2031
		st := s.Status(now, loc)
		switch st.State {
		case StateOpen:
			if st.ClosesAt == nil {
				t.Fatal("abierto sin hora de cierre")
			}
		case StateClosed:
			if st.OpensAt != nil && (st.OpensAt.Weekday < 1 || st.OpensAt.Weekday > 7) {
				t.Fatalf("día de apertura %d", st.OpensAt.Weekday)
			}
		case StateUnknown:
			if len(rows) > 0 {
				t.Fatal("unknown con horario")
			}
		default:
			t.Fatalf("estado %q", st.State)
		}
	})
}

func FuzzValidateSpecialDays(f *testing.F) {
	f.Add(`[{"day":"2026-12-31","closed":true,"note":"Fin de año"}]`)
	f.Add(`[{"day":"2026-12-31","opens":"22:00","closes":"02:00"},{"day":"2026-12-31","opens":"01:00","closes":"03:00"}]`)
	f.Add(`[{"day":"2026-12-31","opens":"22:00","closes":"04:00"},{"day":"2027-01-01","opens":"02:00","closes":"05:00"}]`)
	f.Add(`[{"day":"2026-02-29","closed":true},{"day":"2026-12-27","closed":true}]`)
	f.Add(`[{"day":"2026-12-30","closed":true},{"day":"2026-12-30","opens":"08:00","closes":"09:00"}]`)
	f.Add(`[{"day":"+2026-12-30","closed":true},{"day":"2026-12-30 ","closed":true}]`)
	f.Add(`[{"day":"9999-12-31","opens":"00:00","closes":"23:59","note":"\u202e"}]`)
	f.Fuzz(func(t *testing.T, raw string) {
		var in []SpecialDayInput
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			return
		}
		const today = "2026-12-28"
		rows, ae := validateSpecialDays(in, today)
		if ae != nil {
			return
		}
		if len(rows) > MaxSpecialDays {
			t.Fatalf("aceptó %d días especiales", len(rows))
		}
		type minuteSpan struct{ start, end int }
		perDay := map[string][]minuteSpan{}
		closedDay := map[string]bool{}
		count := map[string]int{}
		for _, r := range rows {
			d, err := time.Parse(time.DateOnly, r.day)
			if err != nil || d.Format(time.DateOnly) != r.day || r.day < today {
				t.Fatalf("fecha aceptada: %q", r.day)
			}
			if !utf8.ValidString(r.note) || utf8.RuneCountInString(r.note) > maxNoteRunes {
				t.Fatalf("nota aceptada: %q", r.note)
			}
			count[r.day]++
			if count[r.day] > MaxRangesPerDay {
				t.Fatalf("más de %d filas el %s", MaxRangesPerDay, r.day)
			}
			if r.closed {
				closedDay[r.day] = true
				continue
			}
			if r.opens == nil || r.closes == nil {
				t.Fatalf("franja sin horas el %s", r.day)
			}
			o, ok1 := parseHHMM(*r.opens)
			c, ok2 := parseHHMM(*r.closes)
			if !ok1 || !ok2 || o == c {
				t.Fatalf("franja aceptada %q–%q", *r.opens, *r.closes)
			}
			perDay[r.day] = append(perDay[r.day], minuteSpan{o, o + spanMinutes(o, c)})
		}
		for day, spans := range perDay {
			if closedDay[day] {
				t.Fatalf("el %s está cerrado y tiene franjas", day)
			}
			for i := range spans {
				for j := i + 1; j < len(spans); j++ {
					if spans[i].start < spans[j].end && spans[j].start < spans[i].end {
						t.Fatalf("franjas cruzadas el %s: %+v", day, spans)
					}
				}
			}
		}
	})
}

func FuzzPlaceSlug(f *testing.F) {
	for _, s := range []string{
		"Fonda La Palma", "", "🎉", "&&&", "Ñandú & Café", "İstanbul", "\u212Aelvin",
		strings.Repeat("ab-", 30), strings.Repeat("x", 51), "a\x00b", "\xff", "  -a-  ",
	} {
		f.Add(s, uint8(1))
	}
	f.Fuzz(func(t *testing.T, name string, attempt uint8) {
		base := tenant.Slugify(name)
		if !slugRe.MatchString(base) || len(base) > 50 {
			t.Fatalf("tenant.Slugify(%q) = %q", name, base)
		}
		if again := tenant.Slugify(base); again != base {
			t.Fatalf("Slugify no es idempotente: %q -> %q", base, again)
		}
		c := slugCandidate(base, int(attempt%45)+1)
		if !slugRe.MatchString(c) || !strings.HasPrefix(c, base) {
			t.Fatalf("slugCandidate(%q, %d) = %q", base, attempt, c)
		}
	})
}

func FuzzPlacePure(f *testing.F) {
	f.Add(0, []byte(`{"photos":3}`), "Una descripción corta.")
	f.Add(-1, []byte(`{"photos":1e400}`), strings.Repeat("palabra ", 40))
	f.Add(5, []byte(`{"photos":-0.5}`), strings.Repeat("x", 300))
	f.Add(1, []byte(`{"photos":"3"}`), "\xff\xfe "+strings.Repeat("ñ", 170))
	f.Fuzz(func(t *testing.T, photos int, limits []byte, desc string) {
		m := Missing(photos)
		if m == nil {
			t.Fatal("Missing devolvió nil (debe ser [] en JSON)")
		}
		if want := photos < 1; want != (len(m) == 1 && m[0] == MissingPhotos) || len(m) > 1 {
			t.Fatalf("Missing(%d) = %v", photos, m)
		}
		if n := PhotoLimit(limits); n < 1 || n > MaxPhotos {
			t.Fatalf("PhotoLimit(%q) = %d", limits, n)
		}
		sum := Summary(desc)
		if utf8.RuneCountInString(sum) > summaryRunes {
			t.Fatalf("Summary mide %d caracteres", utf8.RuneCountInString(sum))
		}
		if utf8.ValidString(desc) && !utf8.ValidString(sum) {
			t.Fatalf("Summary(%q) devolvió UTF-8 inválido", desc)
		}
	})
}
