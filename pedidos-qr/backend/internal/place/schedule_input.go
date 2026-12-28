package place

import (
	"fmt"
	"sort"
	"time"

	"pedidos-qr/backend/internal/platform/text"
)

// Validación del horario y de los días especiales que envía el dueño
// (contracts.md N2.3). Todo se valida en el servidor (regla 12).

// Topes del horario y de los días especiales.
const (
	MaxRangesPerDay = 3
	MaxSpecialDays  = 30
	maxNoteRunes    = 140
	minutesPerDay   = 24 * 60
	minutesPerWeek  = 7 * minutesPerDay
)

var weekdayNames = [8]string{"", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado", "domingo"}

// hourRow es una franja validada, en minutos desde la medianoche.
type hourRow struct {
	weekday        int
	opens, closes  int
	opensS, closeS string
}

// specialRow es un día especial validado.
type specialRow struct {
	day           string
	closed        bool
	opens, closes *string
	note          string
}

// SpecialDayInput es un día especial tal como llega del dueño.
type SpecialDayInput struct {
	Day    string  `json:"day"`
	Closed bool    `json:"closed"`
	Opens  *string `json:"opens"`
	Closes *string `json:"closes"`
	Note   string  `json:"note"`
}

// parseHHMM lee "HH:MM" (24 h) y devuelve los minutos desde la medianoche.
func parseHHMM(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	for _, i := range []int{0, 1, 3, 4} {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	if h > 23 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// duration es lo que dura una franja: closes <= opens cruza la medianoche y
// 00:00–23:59 es el día completo ("Abierto 24 horas").
func duration(opens, closes int) int {
	switch {
	case opens == 0 && closes == allDayCloses:
		return minutesPerDay
	case closes <= opens:
		return closes + minutesPerDay - opens
	}
	return closes - opens
}

// validateHours revisa el horario semanal: días 1 a 7 sin repetir, máximo 3
// franjas por día, horas "HH:MM" distintas y sin cruces en toda la semana
// (también los de una franja que pasa la medianoche con la del día siguiente).
func validateHours(days []DayHours) ([]hourRow, *apiError) {
	seen := map[int]bool{}
	var rows []hourRow
	for _, d := range days {
		if d.Weekday < 1 || d.Weekday > 7 {
			return nil, invalidField("hours", "Cada día debe ir de 1 (lunes) a 7 (domingo).")
		}
		if seen[d.Weekday] {
			return nil, invalidField("hours", fmt.Sprintf("El %s aparece dos veces.", weekdayNames[d.Weekday]))
		}
		seen[d.Weekday] = true
		if len(d.Ranges) > MaxRangesPerDay {
			return nil, invalidField("hours", fmt.Sprintf("El %s tiene más de %d franjas.", weekdayNames[d.Weekday], MaxRangesPerDay))
		}
		for _, rg := range d.Ranges {
			o, ok1 := parseHHMM(rg.Opens)
			c, ok2 := parseHHMM(rg.Closes)
			if !ok1 || !ok2 {
				return nil, invalidField("hours", "Escribe las horas como HH:MM, por ejemplo 08:30.")
			}
			if o == c {
				return nil, invalidField("hours", fmt.Sprintf("Una franja del %s abre y cierra a la misma hora.", weekdayNames[d.Weekday]))
			}
			rows = append(rows, hourRow{weekday: d.Weekday, opens: o, closes: c, opensS: rg.Opens, closeS: rg.Closes})
		}
	}
	if wd, ok := weekOverlap(rows); ok {
		return nil, invalidField("hours", fmt.Sprintf("Las franjas del %s se cruzan.", weekdayNames[wd]))
	}
	return rows, nil
}

// weekOverlap busca dos franjas que se crucen en la semana (lunes 00:00 a
// domingo 24:00, y de domingo a lunes). Devuelve el día de la segunda.
func weekOverlap(rows []hourRow) (int, bool) {
	type iv struct{ start, end, weekday int }
	ivs := make([]iv, 0, len(rows))
	for _, r := range rows {
		s := (r.weekday-1)*minutesPerDay + r.opens
		ivs = append(ivs, iv{s, s + duration(r.opens, r.closes), r.weekday})
	}
	if len(ivs) < 2 {
		return 0, false
	}
	sort.Slice(ivs, func(i, j int) bool { return ivs[i].start < ivs[j].start })
	for i := 1; i < len(ivs); i++ {
		if ivs[i].start < ivs[i-1].end {
			return ivs[i].weekday, true
		}
	}
	// La última franja del domingo puede seguir el lunes temprano.
	if last := ivs[len(ivs)-1]; last.end-minutesPerWeek > ivs[0].start {
		return ivs[0].weekday, true
	}
	return 0, false
}

// validateSpecialDays revisa los días especiales: máximo 30, fecha real de
// hoy (en la zona del lugar) en adelante, cerrado o con su franja, nota
// corta y, si un día tiene varias filas, sin cierres mezclados ni cruces.
func validateSpecialDays(in []SpecialDayInput, today string) ([]specialRow, *apiError) {
	if len(in) > MaxSpecialDays {
		return nil, invalidField("specialDays", fmt.Sprintf("Puedes tener máximo %d días especiales.", MaxSpecialDays))
	}
	type dayInfo struct {
		closed bool
		rows   int
		spans  []hourRow
	}
	byDay := map[string]*dayInfo{}
	out := make([]specialRow, 0, len(in))
	for _, d := range in {
		t, err := time.Parse(time.DateOnly, d.Day)
		if err != nil || t.Format(time.DateOnly) != d.Day {
			return nil, invalidField("specialDays", "Escribe la fecha como AAAA-MM-DD.")
		}
		if d.Day < today { // YYYY-MM-DD se compara como texto
			return nil, invalidField("specialDays", "Los días especiales van de hoy en adelante.")
		}
		note, ok := text.Line(d.Note, 0, maxNoteRunes)
		if !ok {
			return nil, invalidField("specialDays", "La nota puede tener máximo 140 caracteres.")
		}
		info := byDay[d.Day]
		if info == nil {
			info = &dayInfo{}
			byDay[d.Day] = info
		}
		info.rows++
		if info.rows > MaxRangesPerDay {
			return nil, invalidField("specialDays", fmt.Sprintf("El %s tiene más de %d franjas.", d.Day, MaxRangesPerDay))
		}
		row := specialRow{day: d.Day, closed: d.Closed, note: note}
		if d.Closed {
			info.closed = true
		} else {
			if d.Opens == nil || d.Closes == nil {
				return nil, invalidField("specialDays", "Escribe a qué hora abre y cierra, o márcalo como cerrado.")
			}
			o, ok1 := parseHHMM(*d.Opens)
			c, ok2 := parseHHMM(*d.Closes)
			if !ok1 || !ok2 {
				return nil, invalidField("specialDays", "Escribe las horas como HH:MM, por ejemplo 08:30.")
			}
			if o == c {
				return nil, invalidField("specialDays", fmt.Sprintf("El %s abre y cierra a la misma hora.", d.Day))
			}
			os, cs := *d.Opens, *d.Closes
			row.opens, row.closes = &os, &cs
			info.spans = append(info.spans, hourRow{weekday: 1, opens: o, closes: c})
		}
		if info.closed && info.rows > 1 {
			return nil, invalidField("specialDays", fmt.Sprintf("El %s está cerrado y también tiene horario.", d.Day))
		}
		out = append(out, row)
	}
	for day, info := range byDay {
		if _, ok := dayOverlap(info.spans); ok {
			return nil, invalidField("specialDays", fmt.Sprintf("Las franjas del %s se cruzan.", day))
		}
	}
	return out, nil
}

// dayOverlap busca cruces entre las franjas de un mismo día.
func dayOverlap(spans []hourRow) (int, bool) {
	if len(spans) < 2 {
		return 0, false
	}
	type iv struct{ start, end int }
	ivs := make([]iv, 0, len(spans))
	for _, s := range spans {
		ivs = append(ivs, iv{s.opens, s.opens + duration(s.opens, s.closes)})
	}
	sort.Slice(ivs, func(i, j int) bool { return ivs[i].start < ivs[j].start })
	for i := 1; i < len(ivs); i++ {
		if ivs[i].start < ivs[i-1].end {
			return i, true
		}
	}
	return 0, false
}
