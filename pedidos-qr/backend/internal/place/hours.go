package place

import (
	"fmt"
	"sort"
	"sync"
	"time"
	_ "time/tzdata" // la imagen de desarrollo (alpine) no trae zonas horarias
)

// Estados de OpenStatus.
const (
	StateOpen    = "open"
	StateClosed  = "closed"
	StateUnknown = "unknown"
)

// OpenStatus dice si el lugar está abierto ahora (contracts.md N1.3). Se
// calcula con la hora del lugar (stores.timezone) y sus días especiales.
type OpenStatus struct {
	State    string    `json:"state"`
	ClosesAt *string   `json:"closesAt"` // "HH:MM" si está abierto
	OpensAt  *NextOpen `json:"opensAt"`  // próxima apertura si está cerrado
}

// NextOpen es la próxima apertura: día ISO (1 = lunes … 7 = domingo) y hora.
type NextOpen struct {
	Weekday int    `json:"weekday"`
	Time    string `json:"time"`
}

// DayHours es el horario de un día de la semana. Ranges vacío = cerrado.
type DayHours struct {
	Weekday int         `json:"weekday"`
	Ranges  []TimeRange `json:"ranges"`
}

// TimeRange es una franja "HH:MM". Closes < Opens cruza la medianoche.
type TimeRange struct {
	Opens  string `json:"opens"`
	Closes string `json:"closes"`
}

// SpecialDay es un festivo, cierre u horario distinto.
type SpecialDay struct {
	Day    string  `json:"day"` // YYYY-MM-DD
	Closed bool    `json:"closed"`
	Opens  *string `json:"opens"`
	Closes *string `json:"closes"`
	Note   string  `json:"note"`
}

// span es una franja en minutos desde la medianoche (0 … 1439).
type span struct{ opens, closes int }

// special es la regla de un día especial. Si alguna fila del día dice
// cerrado, el día queda cerrado.
type special struct {
	closed bool
	spans  []span
}

// Schedule es el horario de un lugar: semanal (1 … 7) y días especiales.
type Schedule struct {
	weekly  [8][]span
	special map[string]*special
}

// HasHours dice si el lugar tiene horario regular. Sin él, el estado es
// "unknown" aunque tenga días especiales.
func (s *Schedule) HasHours() bool {
	for d := 1; d <= 7; d++ {
		if len(s.weekly[d]) > 0 {
			return true
		}
	}
	return false
}

// AddHours agrega una franja regular. weekday va de 1 (lunes) a 7 (domingo).
func (s *Schedule) AddHours(weekday, opensMin, closesMin int) {
	if weekday < 1 || weekday > 7 {
		return
	}
	s.weekly[weekday] = append(s.weekly[weekday], span{opensMin, closesMin})
	sort.SliceStable(s.weekly[weekday], func(i, j int) bool {
		return s.weekly[weekday][i].opens < s.weekly[weekday][j].opens
	})
}

// AddSpecial agrega un día especial ("YYYY-MM-DD"). Si closed es false,
// opensMin y closesMin son su franja.
func (s *Schedule) AddSpecial(day string, closed bool, opensMin, closesMin int) {
	if s.special == nil {
		s.special = map[string]*special{}
	}
	sp := s.special[day]
	if sp == nil {
		sp = &special{}
		s.special[day] = sp
	}
	if closed {
		sp.closed, sp.spans = true, nil
		return
	}
	if !sp.closed {
		sp.spans = append(sp.spans, span{opensMin, closesMin})
		sort.SliceStable(sp.spans, func(i, j int) bool { return sp.spans[i].opens < sp.spans[j].opens })
	}
}

// spansOn devuelve las franjas que empiezan el día day (a medianoche local).
func (s *Schedule) spansOn(day time.Time) []span {
	if sp, ok := s.special[day.Format(time.DateOnly)]; ok {
		return sp.spans
	}
	return s.weekly[isoWeekday(day)]
}

// Week devuelve los 7 días, de lunes a domingo.
func (s *Schedule) Week() []DayHours {
	out := make([]DayHours, 0, 7)
	for d := 1; d <= 7; d++ {
		ranges := make([]TimeRange, 0, len(s.weekly[d]))
		for _, sp := range s.weekly[d] {
			ranges = append(ranges, TimeRange{Opens: hhmm(sp.opens), Closes: hhmm(sp.closes)})
		}
		out = append(out, DayHours{Weekday: d, Ranges: ranges})
	}
	return out
}

// allDayCloses es el cierre de la franja de 24 horas: 00:00 a 23:59 significa
// abierto todo el día (hasta la medianoche), y se muestra como "23:59".
const allDayCloses = 23*60 + 59

// Status calcula el estado de apertura en el instante now, con la hora local
// de loc. Una franja con closes <= opens termina al día siguiente; la de
// 00:00 a 23:59 cubre el día completo.
func (s *Schedule) Status(now time.Time, loc *time.Location) OpenStatus {
	if loc == nil || !s.HasHours() {
		return OpenStatus{State: StateUnknown}
	}
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)

	// ¿Abierto? Cuentan las franjas de hoy y las de ayer que cruzan la medianoche.
	// Con varias franjas abiertas a la vez, manda la que cierra más tarde. No
	// se encadenan días: un día de 24 horas responde "23:59" aunque el
	// siguiente también lo sea, y estando abierto no hay próxima apertura.
	var closes time.Time
	closesMin := -1
	for d := -1; d <= 0; d++ {
		day := today.AddDate(0, 0, d)
		for _, sp := range s.spansOn(day) {
			start, end := bounds(day, sp, loc)
			if !local.Before(start) && local.Before(end) && end.After(closes) {
				closes, closesMin = end, sp.closes
			}
		}
	}
	if closesMin >= 0 {
		c := hhmm(closesMin)
		return OpenStatus{State: StateOpen, ClosesAt: &c}
	}

	// Cerrado: la primera franja que empieza después de ahora, hasta 8 días.
	for d := 0; d <= 7; d++ {
		day := today.AddDate(0, 0, d)
		for _, sp := range s.spansOn(day) { // ordenadas por apertura
			start, _ := bounds(day, sp, loc)
			if start.After(local) {
				return OpenStatus{State: StateClosed, OpensAt: &NextOpen{Weekday: isoWeekday(day), Time: hhmm(sp.opens)}}
			}
		}
	}
	return OpenStatus{State: StateClosed}
}

func bounds(day time.Time, sp span, loc *time.Location) (time.Time, time.Time) {
	start := atMinute(day, sp.opens, loc)
	next := day.AddDate(0, 0, 1)
	switch {
	case sp.opens == 0 && sp.closes == allDayCloses:
		return start, atMinute(next, 0, loc) // 24 horas: hasta la medianoche
	case sp.closes <= sp.opens:
		return start, atMinute(next, sp.closes, loc)
	}
	return start, atMinute(day, sp.closes, loc)
}

func atMinute(day time.Time, m int, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), m/60, m%60, 0, 0, loc)
}

// isoWeekday: 1 = lunes … 7 = domingo.
func isoWeekday(t time.Time) int {
	if wd := int(t.Weekday()); wd != 0 {
		return wd
	}
	return 7
}

func hhmm(m int) string {
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

// locations guarda las zonas ya cargadas: LoadLocation lee un archivo cada vez.
var locations sync.Map // string -> *time.Location

// Location carga la zona horaria del lugar. Devuelve nil si no es válida: el
// estado de apertura queda "unknown" en vez de calcularse con otra hora.
func Location(name string) *time.Location {
	if v, ok := locations.Load(name); ok {
		return v.(*time.Location)
	}
	loc, err := time.LoadLocation(name)
	if err != nil || name == "" || name == "Local" {
		return nil
	}
	locations.Store(name, loc)
	return loc
}
