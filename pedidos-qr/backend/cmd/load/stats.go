package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// kind clasifica una respuesta para el informe.
type kind int

const (
	kOK      kind = iota // 2xx
	kLimited             // 429: un límite contra abuso hizo su trabajo
	kBad                 // otro 4xx inesperado
	kFail                // 5xx, sin respuesta o tiempo agotado: la app falló
	kSkip                // cortada por nosotros (fin de etapa): no se registra
)

func classify(r resp) (kind, string) {
	switch {
	case r.Err != nil:
		var ne net.Error
		if errors.As(r.Err, &ne) && ne.Timeout() || errors.Is(r.Err, context.DeadlineExceeded) {
			return kFail, "tiempo agotado"
		}
		msg := r.Err.Error()
		switch {
		case strings.Contains(msg, "refused"):
			return kFail, "conexión rechazada"
		case strings.Contains(msg, "reset"):
			return kFail, "conexión cortada"
		case strings.Contains(msg, "EOF"):
			return kFail, "conexión cerrada"
		}
		return kFail, "sin respuesta"
	case r.Status >= 200 && r.Status < 300:
		return kOK, ""
	case r.Status == http.StatusTooManyRequests:
		return kLimited, "429 " + r.errCode()
	case r.Status >= 500:
		c := r.errCode()
		if c == "" {
			c = http.StatusText(r.Status)
		}
		return kFail, fmt.Sprintf("%d %s", r.Status, c)
	default:
		return kBad, fmt.Sprintf("%d %s", r.Status, r.errCode())
	}
}

// metric junta tiempos y resultados de un tipo de petición.
type metric struct {
	durs    []time.Duration // solo de las respuestas 2xx
	counts  [4]int
	reasons map[string]int
}

// stats son las mediciones de una etapa. Seguro para usar desde muchas goroutines.
type stats struct {
	mu      sync.Mutex
	m       map[string]*metric
	order   []string
	checks  map[string]int // problemas de correctitud (deben quedar en 0)
	samples map[string]string
	board   int // pedidos más grandes que devolvió un tablero de caja
	// limitCol es el título de la columna de límites ("429" si está vacío).
	limitCol string
}

// boardSize anota cuántos pedidos trajo un tablero.
func (s *stats) boardSize(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.board = max(s.board, n)
}

func newStats() *stats {
	return &stats{m: map[string]*metric{}, checks: map[string]int{}, samples: map[string]string{}}
}

func (s *stats) get(name string) *metric {
	m, ok := s.m[name]
	if !ok {
		m = &metric{reasons: map[string]int{}}
		s.m[name] = m
		s.order = append(s.order, name)
	}
	return m
}

// rows fija el orden de las filas del informe; las que queden sin
// peticiones no se imprimen.
func (s *stats) rows(names ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range names {
		s.get(n)
	}
}

// rec registra una petición y devuelve su clase.
func (s *stats) rec(name string, r resp, d time.Duration) kind {
	k, why := classify(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.get(name)
	m.counts[k]++
	if k == kOK {
		m.durs = append(m.durs, d)
	} else {
		m.reasons[why]++
		if _, ok := s.samples[name+why]; !ok && k != kLimited {
			s.samples[name+why] = r.summary()
		}
	}
	return k
}

// recAs registra una petición ya clasificada por quien llama (p. ej. un 409
// LIMIT_REACHED que la prueba espera cuenta como límite, no como falla).
func (s *stats) recAs(name string, r resp, d time.Duration, k kind, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.get(name)
	m.counts[k]++
	if k == kOK {
		m.durs = append(m.durs, d)
		return
	}
	m.reasons[why]++
	if _, ok := s.samples[name+why]; !ok && k != kLimited {
		s.samples[name+why] = r.summary()
	}
}

// dur registra una duración medida a mano (p. ej. pedido → caja).
func (s *stats) dur(name string, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.get(name)
	m.counts[kOK]++
	m.durs = append(m.durs, d)
}

// problem cuenta un error de correctitud, con un ejemplo para el informe.
func (s *stats) problem(name, example string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checks[name]++
	if _, ok := s.samples["check:"+name]; !ok {
		s.samples["check:"+name] = example
	}
}

func pct(durs []time.Duration, p float64) time.Duration {
	if len(durs) == 0 {
		return 0
	}
	i := int(float64(len(durs)-1) * p)
	return durs[i]
}

func ms(d time.Duration) string {
	switch {
	case d >= 10*time.Second:
		return fmt.Sprintf("%.0f s", d.Seconds())
	case d >= time.Second:
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
	return fmt.Sprintf("%d ms", d.Milliseconds())
}

// summary es lo que importa de una etapa para decidir si pasó.
type summary struct {
	total, fails, bad, limited int
	failRate                   float64
	p95                        map[string]time.Duration
	problems                   int
	// Por fila: parte de fallas (5xx, red, 4xx inesperado) y parte de 429.
	failShare, limitShare map[string]float64
	// Parte de 429 TOO_MANY_PENDING: la caja no da abasto (los RATE_LIMITED
	// de la prueba vienen de mesas virtuales que piden más de 10 por minuto).
	pendingShare map[string]float64
	count        map[string]int
	// reasons cuenta las respuestas que no fueron 2xx por fila y motivo
	// ("fila|409 LIMIT_REACHED").
	reasons map[string]int
}

// print escribe la tabla de la etapa y devuelve el resumen.
func (s *stats) print(elapsed time.Duration) summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := summary{p95: map[string]time.Duration{}, failShare: map[string]float64{},
		limitShare: map[string]float64{}, pendingShare: map[string]float64{}, count: map[string]int{}, reasons: map[string]int{}}
	limitCol := s.limitCol
	if limitCol == "" {
		limitCol = "429"
	}
	fmt.Printf("  %-26s %8s %7s %7s %7s %7s %6s %6s %6s\n", "", "total", "por s", "p50", "p95", "p99", limitCol, "4xx", "fallas")
	for _, name := range s.order {
		m := s.m[name]
		slices.Sort(m.durs)
		n := m.counts[kOK] + m.counts[kLimited] + m.counts[kBad] + m.counts[kFail]
		if n == 0 {
			continue
		}
		sum.p95[name] = pct(m.durs, 0.95)
		sum.count[name] = n
		for why, c := range m.reasons {
			sum.reasons[name+"|"+why] = c
		}
		if n > 0 {
			sum.failShare[name] = float64(m.counts[kFail]+m.counts[kBad]) / float64(n)
			sum.limitShare[name] = float64(m.counts[kLimited]) / float64(n)
			sum.pendingShare[name] = float64(m.reasons["429 TOO_MANY_PENDING"]) / float64(n)
		}
		// Las filas ⏱ son tiempos medidos, no peticiones: no cuentan en el total.
		if !strings.HasPrefix(name, "⏱") {
			sum.total += n
			sum.fails += m.counts[kFail]
			sum.bad += m.counts[kBad]
			sum.limited += m.counts[kLimited]
		}
		rate := ""
		if elapsed > 0 && !strings.HasPrefix(name, "⏱") {
			rate = fmt.Sprintf("%.1f", float64(n)/elapsed.Seconds())
		}
		fmt.Printf("  %-26s %8d %7s %7s %7s %7s %6d %6d %6d\n", name, n, rate,
			ms(pct(m.durs, 0.50)), ms(pct(m.durs, 0.95)), ms(pct(m.durs, 0.99)),
			m.counts[kLimited], m.counts[kBad], m.counts[kFail])
	}
	if sum.total > 0 {
		sum.failRate = float64(sum.fails+sum.bad) / float64(sum.total)
	}
	if s.board > 0 {
		fmt.Printf("  Tablero de caja más grande: %d pedidos\n", s.board)
	}
	var reasons []string
	for _, name := range s.order {
		for why, n := range s.m[name].reasons {
			reasons = append(reasons, fmt.Sprintf("    %s · %s: %d", name, why, n))
		}
	}
	if len(reasons) > 0 {
		sort.Strings(reasons)
		fmt.Println("  Respuestas que no fueron 2xx:")
		for _, r := range reasons {
			fmt.Println(r)
		}
	}
	var probs []string
	for name, n := range s.checks {
		sum.problems += n
		probs = append(probs, fmt.Sprintf("    ✗ %s: %d (ej.: %s)", name, n, s.samples["check:"+name]))
	}
	if len(probs) > 0 {
		sort.Strings(probs)
		fmt.Println("  Problemas de correctitud:")
		for _, p := range probs {
			fmt.Println(p)
		}
	}
	var ex []string
	for k, v := range s.samples {
		if !strings.HasPrefix(k, "check:") {
			ex = append(ex, "    "+v)
		}
	}
	if len(ex) > 0 {
		sort.Strings(ex)
		if len(ex) > 6 {
			ex = ex[:6]
		}
		fmt.Println("  Ejemplos de fallas:")
		for _, e := range ex {
			fmt.Println(e)
		}
	}
	return sum
}

// dockerStats devuelve CPU y memoria de los contenedores de la app (vacío si
// docker no responde). Se toma a mitad de la carga, no al final.
func dockerStats(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "stats", "--no-stream", "--format",
		"{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}").Output()
	if err != nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("  Contenedores en plena carga (CPU · memoria):\n")
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, "\t")
		if len(f) == 3 && strings.HasPrefix(f[0], "pedidos-qr") {
			fmt.Fprintf(&b, "    %-22s %8s  %s\n", f[0], f[1], f[2])
		}
	}
	return b.String()
}

func sortDur(d []time.Duration) { slices.Sort(d) }
