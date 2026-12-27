package place

import (
	"strings"
	"testing"
	"time"
)

func TestOpenStatus(t *testing.T) {
	bogota := Location("America/Bogota")
	if bogota == nil {
		t.Fatal("no se pudo cargar America/Bogota")
	}
	// 2027-01-06 es miércoles (3). Horas locales de Bogotá.
	at := func(day, hour, minute int) time.Time {
		return time.Date(2027, 1, day, hour, minute, 0, 0, bogota)
	}
	// Lunes a sábado de 12:00 a 15:00 y de 18:00 a 22:00; viernes y sábado
	// la noche cruza la medianoche (20:00 a 02:00); domingo cerrado.
	week := func() *Schedule {
		s := &Schedule{}
		for d := 1; d <= 4; d++ {
			s.AddHours(d, 18*60, 22*60)
			s.AddHours(d, 12*60, 15*60)
		}
		s.AddHours(5, 20*60, 2*60)
		s.AddHours(6, 20*60, 2*60)
		return s
	}

	cases := []struct {
		name       string
		sched      func() *Schedule
		now        time.Time
		state      string
		closesAt   string
		opensDay   int
		opensTime  string
		noOpensAny bool
	}{
		{name: "abierto al mediodía", sched: week, now: at(6, 13, 0), state: StateOpen, closesAt: "15:00"},
		{name: "abierto justo al abrir", sched: week, now: at(6, 18, 0), state: StateOpen, closesAt: "22:00"},
		{name: "cerrado justo al cerrar", sched: week, now: at(6, 22, 0), state: StateClosed, opensDay: 4, opensTime: "12:00"},
		{name: "cerrado entre franjas", sched: week, now: at(6, 16, 0), state: StateClosed, opensDay: 3, opensTime: "18:00"},
		{name: "cerrado de madrugada", sched: week, now: at(6, 8, 0), state: StateClosed, opensDay: 3, opensTime: "12:00"},
		// Viernes 8 a las 23:00 y sábado 9 a la 01:30: la franja del viernes sigue.
		{name: "cruce de medianoche antes", sched: week, now: at(8, 23, 0), state: StateOpen, closesAt: "02:00"},
		{name: "cruce de medianoche después", sched: week, now: at(9, 1, 30), state: StateOpen, closesAt: "02:00"},
		{name: "cruce de medianoche ya cerró", sched: week, now: at(9, 2, 0), state: StateClosed, opensDay: 6, opensTime: "20:00"},
		// Domingo 10 a la 01:00 aún corre la del sábado; a las 10:00, cerrado hasta el lunes.
		{name: "domingo de madrugada", sched: week, now: at(10, 1, 0), state: StateOpen, closesAt: "02:00"},
		{name: "domingo cerrado", sched: week, now: at(10, 10, 0), state: StateClosed, opensDay: 1, opensTime: "12:00"},
		{
			name: "día especial cerrado",
			sched: func() *Schedule {
				s := week()
				s.AddSpecial("2027-01-06", true, -1, -1)
				return s
			},
			now: at(6, 13, 0), state: StateClosed, opensDay: 4, opensTime: "12:00",
		},
		{
			name: "día especial con otro horario",
			sched: func() *Schedule {
				s := week()
				s.AddSpecial("2027-01-06", false, 9*60, 11*60)
				return s
			},
			now: at(6, 10, 0), state: StateOpen, closesAt: "11:00",
		},
		{
			name: "domingo especial abierto",
			sched: func() *Schedule {
				s := week()
				s.AddSpecial("2027-01-10", false, 10*60, 14*60)
				return s
			},
			now: at(9, 15, 0), state: StateClosed, opensDay: 6, opensTime: "20:00",
		},
		{name: "sin horario", sched: func() *Schedule { return &Schedule{} }, now: at(6, 13, 0), state: StateUnknown, noOpensAny: true},
		{
			name: "solo días especiales es desconocido",
			sched: func() *Schedule {
				s := &Schedule{}
				s.AddSpecial("2027-01-06", false, 9*60, 11*60)
				return s
			},
			now: at(6, 10, 0), state: StateUnknown, noOpensAny: true,
		},
		{
			name: "cierra a medianoche",
			sched: func() *Schedule {
				s := &Schedule{}
				s.AddHours(3, 18*60, 0)
				return s
			},
			now: at(6, 23, 59), state: StateOpen, closesAt: "00:00",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.sched().Status(tc.now, bogota)
			if got.State != tc.state {
				t.Fatalf("state = %q, want %q (%+v)", got.State, tc.state, got)
			}
			switch tc.state {
			case StateOpen:
				if got.ClosesAt == nil || *got.ClosesAt != tc.closesAt || got.OpensAt != nil {
					t.Fatalf("got %+v, want closesAt %s", got, tc.closesAt)
				}
			case StateClosed:
				if got.ClosesAt != nil || got.OpensAt == nil || got.OpensAt.Weekday != tc.opensDay || got.OpensAt.Time != tc.opensTime {
					t.Fatalf("got %+v (opensAt %+v), want opensAt %d %s", got, got.OpensAt, tc.opensDay, tc.opensTime)
				}
			default:
				if got.ClosesAt != nil || got.OpensAt != nil {
					t.Fatalf("unknown no lleva horas: %+v", got)
				}
			}
		})
	}
}

// Una sola franja de 00:00 a 23:59 es abierto las 24 horas: "open" hasta
// "23:59" todo el día, también en el último minuto, y sin próxima apertura
// aunque el día siguiente también sea de 24 horas.
func TestOpenStatusAllDay(t *testing.T) {
	bogota := Location("America/Bogota")
	allWeek := &Schedule{}
	for d := 1; d <= 7; d++ {
		allWeek.AddHours(d, 0, 23*60+59)
	}
	onlyWednesday := &Schedule{}
	onlyWednesday.AddHours(3, 0, 23*60+59)
	onlyWednesday.AddHours(4, 9*60, 17*60)

	cases := []struct {
		name  string
		sched *Schedule
		now   time.Time
	}{
		{"medianoche", allWeek, time.Date(2027, 1, 6, 0, 0, 0, 0, bogota)},
		{"mediodía", allWeek, time.Date(2027, 1, 6, 12, 0, 0, 0, bogota)},
		{"23:59", allWeek, time.Date(2027, 1, 6, 23, 59, 0, 0, bogota)},
		{"23:59:59", allWeek, time.Date(2027, 1, 6, 23, 59, 59, 0, bogota)},
		{"un solo día de 24 horas", onlyWednesday, time.Date(2027, 1, 6, 23, 59, 30, 0, bogota)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.sched.Status(tc.now, bogota)
			if got.State != StateOpen || got.ClosesAt == nil || *got.ClosesAt != "23:59" || got.OpensAt != nil {
				t.Fatalf("got %+v (opensAt %+v), want open hasta 23:59 sin próxima apertura", got, got.OpensAt)
			}
		})
	}

	// Pasada la medianoche del miércoles, el jueves abre a las 9.
	got := onlyWednesday.Status(time.Date(2027, 1, 7, 0, 30, 0, 0, bogota), bogota)
	if got.State != StateClosed || got.OpensAt == nil || got.OpensAt.Weekday != 4 || got.OpensAt.Time != "09:00" {
		t.Fatalf("jueves de madrugada: %+v (opensAt %+v)", got, got.OpensAt)
	}
}

func TestOpenStatusUsesPlaceTimezone(t *testing.T) {
	s := &Schedule{}
	for d := 1; d <= 7; d++ {
		s.AddHours(d, 9*60, 17*60)
	}
	// 15:00 UTC = 10:00 en Bogotá (abierto) y 00:00 en Tokio (cerrado).
	now := time.Date(2027, 1, 6, 15, 0, 0, 0, time.UTC)
	if got := s.Status(now, Location("America/Bogota")); got.State != StateOpen {
		t.Fatalf("Bogotá: %+v", got)
	}
	if got := s.Status(now, Location("Asia/Tokyo")); got.State != StateClosed {
		t.Fatalf("Tokio: %+v", got)
	}
	if got := s.Status(now, Location("No/Existe")); got.State != StateUnknown {
		t.Fatalf("zona inválida: %+v", got)
	}
}

func TestWeekHasSevenDays(t *testing.T) {
	s := &Schedule{}
	s.AddHours(2, 18*60, 22*60)
	s.AddHours(2, 9*60, 12*60)
	w := s.Week()
	if len(w) != 7 || w[0].Weekday != 1 || w[6].Weekday != 7 {
		t.Fatalf("week = %+v", w)
	}
	if len(w[0].Ranges) != 0 || w[0].Ranges == nil {
		t.Fatalf("lunes debe ser [] (cerrado): %#v", w[0].Ranges)
	}
	if r := w[1].Ranges; len(r) != 2 || r[0].Opens != "09:00" || r[0].Closes != "12:00" || r[1].Opens != "18:00" {
		t.Fatalf("martes = %+v", r)
	}
}

func TestPhotoLimit(t *testing.T) {
	cases := map[string]int{
		`{"photos": 3}`:     3,
		`{"photos": 1}`:     1,
		`{"photos": 2}`:     2,
		`{"photos": 10}`:    MaxPhotos,
		`{"photos": 1e300}`: MaxPhotos,
		`{"photos": 0}`:     1,
		`{"photos": -4}`:    1,
		`{"photos": "dos"}`: MaxPhotos,
		`{}`:                MaxPhotos,
		`no es json`:        MaxPhotos,
	}
	for in, want := range cases {
		if got := PhotoLimit([]byte(in)); got != want {
			t.Errorf("PhotoLimit(%s) = %d, want %d", in, got, want)
		}
	}
}

func TestSummary(t *testing.T) {
	short := "Fonda paisa con  bandeja\n y arepa."
	if got := Summary(short); got != "Fonda paisa con bandeja y arepa." {
		t.Fatalf("Summary(short) = %q", got)
	}

	long := strings.Repeat("palabra ñandú ", 40)
	got := Summary(long)
	runes := []rune(got)
	if len(runes) > 160 || runes[len(runes)-1] != '…' {
		t.Fatalf("largo %d, debe ser <= 160 y terminar en …: %q", len(runes), got)
	}
	// Sin palabras partidas: todo lo que queda son palabras completas.
	for _, w := range strings.Fields(string(runes[:len(runes)-1])) {
		if w != "palabra" && w != "ñandú" {
			t.Fatalf("palabra partida %q en %q", w, got)
		}
	}

	if got := []rune(Summary(strings.Repeat("a", 200))); len(got) != 160 {
		t.Fatalf("una palabra larga se corta a 160: %d", len(got))
	}
}
