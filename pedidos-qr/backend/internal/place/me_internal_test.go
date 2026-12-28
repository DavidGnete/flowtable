package place

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func ranges(rs ...string) []TimeRange {
	out := []TimeRange{}
	for _, r := range rs {
		o, c, _ := strings.Cut(r, "-")
		out = append(out, TimeRange{Opens: o, Closes: c})
	}
	return out
}

func TestValidateHours(t *testing.T) {
	allDay := []DayHours{}
	for d := 1; d <= 7; d++ {
		allDay = append(allDay, DayHours{Weekday: d, Ranges: ranges("00:00-23:59")})
	}
	ok := []struct {
		name string
		in   []DayHours
	}{
		{"vacío", nil},
		{"24 horas toda la semana", allDay},
		{"tres franjas", []DayHours{{Weekday: 1, Ranges: ranges("07:00-10:00", "12:00-15:00", "18:00-22:00")}}},
		{"cruza la medianoche sin chocar", []DayHours{
			{Weekday: 5, Ranges: ranges("20:00-02:00")},
			{Weekday: 6, Ranges: ranges("02:00-04:00", "20:00-03:00")},
		}},
		{"domingo hasta el lunes temprano", []DayHours{
			{Weekday: 7, Ranges: ranges("22:00-02:00")},
			{Weekday: 1, Ranges: ranges("08:00-12:00")},
		}},
		{"día cerrado", []DayHours{{Weekday: 2, Ranges: ranges()}}},
	}
	for _, tc := range ok {
		if _, err := validateHours(tc.in); err != nil {
			t.Errorf("%s: %v (%s)", tc.name, err, err.message)
		}
	}

	bad := []struct {
		name string
		in   []DayHours
	}{
		{"día 0", []DayHours{{Weekday: 0, Ranges: ranges("08:00-12:00")}}},
		{"día 8", []DayHours{{Weekday: 8}}},
		{"día repetido", []DayHours{{Weekday: 1}, {Weekday: 1}}},
		{"cuatro franjas", []DayHours{{Weekday: 1, Ranges: ranges("01:00-02:00", "03:00-04:00", "05:00-06:00", "07:00-08:00")}}},
		{"hora mal escrita", []DayHours{{Weekday: 1, Ranges: ranges("8:00-12:00")}}},
		{"hora imposible", []DayHours{{Weekday: 1, Ranges: ranges("24:00-12:00")}}},
		{"abre y cierra igual", []DayHours{{Weekday: 1, Ranges: ranges("08:00-08:00")}}},
		{"se cruzan", []DayHours{{Weekday: 1, Ranges: ranges("08:00-12:00", "11:00-14:00")}}},
		{"24 horas y otra franja", []DayHours{{Weekday: 1, Ranges: ranges("00:00-23:59", "10:00-11:00")}}},
		{"medianoche choca con el día siguiente", []DayHours{
			{Weekday: 2, Ranges: ranges("22:00-03:00")},
			{Weekday: 3, Ranges: ranges("02:00-05:00")},
		}},
		{"domingo choca con el lunes", []DayHours{
			{Weekday: 7, Ranges: ranges("22:00-04:00")},
			{Weekday: 1, Ranges: ranges("03:00-06:00")},
		}},
	}
	for _, tc := range bad {
		_, err := validateHours(tc.in)
		if err == nil || err.code != "VALIDATION_ERROR" || err.details["field"] != "hours" {
			t.Errorf("%s: se esperaba VALIDATION_ERROR en hours, llegó %v", tc.name, err)
		}
	}
}

func ptr(s string) *string { return &s }

func TestValidateSpecialDays(t *testing.T) {
	const today = "2026-12-27"
	ok := [][]SpecialDayInput{
		nil,
		{{Day: today, Closed: true, Note: "Cerrado por inventario"}},
		{{Day: "2027-01-01", Opens: ptr("10:00"), Closes: ptr("14:00")}, {Day: "2027-01-01", Opens: ptr("18:00"), Closes: ptr("01:00")}},
		{{Day: "2027-01-06", Closed: true, Opens: ptr("basura"), Closes: ptr("x")}}, // cerrado: las horas se ignoran
	}
	for i, in := range ok {
		rows, err := validateSpecialDays(in, today)
		if err != nil {
			t.Errorf("caso %d: %v (%s)", i, err, err.message)
			continue
		}
		for _, r := range rows {
			if r.closed && (r.opens != nil || r.closes != nil) {
				t.Errorf("caso %d: un día cerrado guarda horas", i)
			}
		}
	}

	many := make([]SpecialDayInput, MaxSpecialDays+1)
	for i := range many {
		many[i] = SpecialDayInput{Day: time.Date(2027, 2, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), Closed: true}
	}
	bad := map[string][]SpecialDayInput{
		"ayer":              {{Day: "2026-12-26", Closed: true}},
		"fecha inválida":    {{Day: "2027-02-30", Closed: true}},
		"formato":           {{Day: "27/12/2026", Closed: true}},
		"sin horas":         {{Day: today}},
		"hora mala":         {{Day: today, Opens: ptr("10"), Closes: ptr("12:00")}},
		"misma hora":        {{Day: today, Opens: ptr("10:00"), Closes: ptr("10:00")}},
		"nota larga":        {{Day: today, Closed: true, Note: strings.Repeat("a", 141)}},
		"cerrado y abierto": {{Day: today, Closed: true}, {Day: today, Opens: ptr("10:00"), Closes: ptr("12:00")}},
		"franjas se cruzan": {{Day: today, Opens: ptr("10:00"), Closes: ptr("14:00")}, {Day: today, Opens: ptr("13:00"), Closes: ptr("15:00")}},
		"más de 30":         many,
		"nota con control":  {{Day: today, Closed: true, Note: "a\x00b"}},
	}
	for name, in := range bad {
		if _, err := validateSpecialDays(in, today); err == nil || err.details["field"] != "specialDays" {
			t.Errorf("%s: se esperaba VALIDATION_ERROR en specialDays, llegó %v", name, err)
		}
	}
}

func TestMissing(t *testing.T) {
	// Solo la foto es obligatoria (descripción, dirección y horario son opcionales).
	if got := Missing(0); !slices.Equal(got, []string{"photos"}) {
		t.Errorf("sin fotos: %v", got)
	}
	for _, n := range []int{1, 3} {
		if got := Missing(n); got == nil || len(got) != 0 {
			t.Errorf("con %d fotos: %#v", n, got)
		}
	}
}

func TestSlugCandidate(t *testing.T) {
	if slugCandidate("fonda", 1) != "fonda" || slugCandidate("fonda", 2) != "fonda-2" || slugCandidate("fonda", 20) != "fonda-20" {
		t.Fatal("sufijos numéricos")
	}
	r := slugCandidate("fonda", 21)
	if !strings.HasPrefix(r, "fonda-") || len(r) != len("fonda-")+6 || strings.ContainsAny(r, "_ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		t.Errorf("sufijo aleatorio con forma de ruta: %q", r)
	}
}
