package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

// Criterios para dar por buena una etapa.
const (
	maxFailRate      = 0.01            // más del 1 % de fallas o 4xx inesperados: quiebre
	maxCreateP95     = 2 * time.Second // crear pedido
	maxCashierP95    = 2 * time.Second // pedido → aparece en la caja
	deliverBudget    = 90 * time.Second
	idempotencyShare = 0.05 // parte de los pedidos que se reenvían con la misma llave
)

// Nombres de las mediciones (también son las filas del informe).
const (
	mCatalog   = "cliente: ver catálogo"
	mCreate    = "cliente: crear pedido"
	mTrackOpen = "cliente: abrir seguimiento"
	mTrackGet  = "cliente: leer seguimiento"
	mBoard     = "caja: leer tablero"
	mAdvance   = "caja: avanzar pedido"
	mCashOpen  = "caja: abrir conexión"
	mHealth    = "salud de la API"
	mToCashier = "⏱ pedido → caja"
	mToDone    = "⏱ pedido → entregado"
)

// ledger recuerda cada pedido creado y si la caja lo vio.
type ledger struct {
	mu sync.Mutex
	m  map[string]*orderRec
}

type orderRec struct {
	created, seen time.Time
	done          bool
}

func key(slug string, n int64) string { return fmt.Sprintf("%s#%d", slug, n) }

// mark anota cuándo se envió el pedido (created) o cuándo lo vio la caja;
// cuando están los dos, mide la diferencia.
func (l *ledger) mark(k string, at time.Time, created bool, st *stats) {
	l.mu.Lock()
	defer l.mu.Unlock()
	o, ok := l.m[k]
	if !ok {
		o = &orderRec{}
		l.m[k] = o
	}
	if created {
		if !o.created.IsZero() {
			return
		}
		o.created = at
	} else {
		if !o.seen.IsZero() {
			return
		}
		o.seen = at
	}
	if !o.created.IsZero() && !o.seen.IsZero() {
		st.dur(mToCashier, max(0, o.seen.Sub(o.created)))
	}
}

func (l *ledger) done(k string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if o, ok := l.m[k]; ok {
		o.done = true
	}
}

// pending cuenta los pedidos creados que la caja nunca vio y los no entregados.
func (l *ledger) pending() (lost, notDone int, example string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, o := range l.m {
		if o.created.IsZero() {
			continue
		}
		if o.seen.IsZero() {
			lost++
			example = k
		}
		if !o.done {
			notDone++
		}
	}
	return lost, notDone, example
}

type capacity struct {
	c        *client
	stores   []*testStore
	led      *ledger
	st       atomic.Pointer[stats]
	cashWait time.Duration
	think    time.Duration
	problems atomic.Int64 // de toda la corrida, también fuera de las etapas
}

// problem anota un error de correctitud en la etapa y en el total de la corrida.
func (cp *capacity) problem(name, example string) {
	cp.problems.Add(1)
	cp.st.Load().problem(name, example)
}

// runCapacity sube usuarios por etapas hasta que una etapa falle.
func runCapacity(ctx context.Context, c *client, o options) int {
	r := c.do(ctx, http.MethodGet, "/api/health", nil, who{ip: "10.255.255.254"})
	if r.Header.Get("X-Load-Test") != "on" && !o.sharedIP {
		fmt.Print(`
La API no tiene activada la prueba de carga (LOAD_TEST). Sin ella todos los
usuarios virtuales salen de la misma IP y el límite de 10 pedidos por minuto
los frena en segundos: mediríamos el límite, no la capacidad.

Para activarla solo mientras pruebas:
  1. Detén make dev (Ctrl+C).
  2. En PowerShell:  $env:LOAD_TEST="true"; make dev
  3. En otra terminal: make load-capacity
  4. Al terminar, detén make dev y vuelve a abrirlo en una terminal nueva
     (o:  Remove-Item Env:LOAD_TEST; make dev).

Si de verdad quieres correrla con una sola IP: make load-capacity ARGS=-shared-ip
`)
		return 2
	}

	maxVU := o.stages[len(o.stages)-1]
	nStores := o.stores
	if nStores <= 0 {
		nStores = max(2, (maxVU+99)/100)
	}
	perStore := (maxVU + nStores - 1) / nStores
	run := time.Now().Format("1504")
	fmt.Printf("Preparando %d locales con %d mesas cada uno…\n", nStores, perStore)
	cp := &capacity{c: c, led: &ledger{m: map[string]*orderRec{}}, cashWait: o.cashierDelay, think: o.think}
	cp.st.Store(newStats())
	for i := range nStores {
		s, err := createStore(ctx, c, run, i+1, perStore)
		if err != nil {
			fmt.Println("✗ No se pudo preparar el local:", err)
			return 1
		}
		cp.stores = append(cp.stores, s)
	}
	fmt.Printf("Locales listos: %s … %s\n", cp.stores[0].slug, cp.stores[len(cp.stores)-1].slug)

	cashCtx, stopCash := context.WithCancel(ctx)
	defer stopCash()
	var cashWG sync.WaitGroup
	for _, s := range cp.stores {
		cashWG.Go(func() { cp.cashier(cashCtx, s) })
	}

	lastOK, broke := 0, ""
	for _, n := range o.stages {
		if ctx.Err() != nil {
			break
		}
		st := newStats()
		cp.st.Store(st)
		fmt.Printf("\n━━ Etapa: %d usuarios a la vez durante %s ━━\n", n, o.stage)
		docker := cp.stage(ctx, n, o.stage)
		// Por segundo se calcula sobre la etapa, sin el tiempo de cerrar pedidos.
		sum := st.print(o.stage)
		fmt.Print(docker)

		var why []string
		if sum.failRate > maxFailRate {
			why = append(why, fmt.Sprintf("%.1f %% de las peticiones fallaron", sum.failRate*100))
		}
		// Crear pedidos y avanzarlos en caja son lo que no puede fallar: se
		// miran solos para que miles de lecturas baratas no escondan sus fallas.
		for _, m := range []string{mCreate, mAdvance} {
			if f := sum.failShare[m]; f > maxFailRate {
				why = append(why, fmt.Sprintf("%s: %.1f %% fallaron", m, f*100))
			}
		}
		// TOO_MANY_PENDING: la caja no alcanzó y se acumularon pedidos sin
		// pagar. Los RATE_LIMITED no cuentan: cada usuario virtual pide desde
		// la misma mesa cada pocos segundos, más de lo que pide una mesa real
		// (10 por minuto), y salen igual en la tabla.
		if l := sum.pendingShare[mCreate]; l > maxFailRate {
			why = append(why, fmt.Sprintf("%.1f %% de los pedidos frenados porque la caja no alcanzó (429 TOO_MANY_PENDING)", l*100))
		}
		if l := sum.limitShare[mTrackOpen]; l > maxFailRate {
			why = append(why, fmt.Sprintf("%.1f %% de los seguimientos en vivo rechazados (429)", l*100))
		}
		if p := sum.p95[mCreate]; p > maxCreateP95 {
			why = append(why, "crear un pedido tarda "+ms(p)+" (p95)")
		}
		if p := sum.p95[mToCashier]; p > maxCashierP95 {
			why = append(why, "el pedido tarda "+ms(p)+" en llegar a la caja (p95)")
		}
		if sum.problems > 0 {
			why = append(why, fmt.Sprintf("%d errores de correctitud", sum.problems))
		}
		if len(why) == 0 {
			fmt.Printf("  ✓ Aguanta %d usuarios a la vez\n", n)
			lastOK = n
			continue
		}
		fmt.Printf("  ✗ Con %d usuarios: %s\n", n, strings.Join(why, "; "))
		if broke == "" {
			broke = fmt.Sprintf("%d usuarios (%s)", n, strings.Join(why, "; "))
		}
		if !o.keepGoing {
			break
		}
	}

	// Margen para que la caja termine lo que quedó.
	fmt.Println("\nEsperando 15 s a que la caja termine los pedidos en curso…")
	select {
	case <-ctx.Done():
	case <-time.After(15 * time.Second):
	}
	stopCash()
	cashWG.Wait()
	lost, notDone, ex := cp.led.pending()

	fmt.Println("\n━━━━━━━━━━━━━━━━ Resultado ━━━━━━━━━━━━━━━━")
	if lastOK > 0 {
		fmt.Printf("✓ Aguantó bien hasta %d usuarios simultáneos.\n", lastOK)
	} else {
		fmt.Println("✗ Ni la primera etapa pasó.")
	}
	if broke != "" {
		fmt.Printf("✗ Se empezó a romper con %s.\n", broke)
	} else {
		fmt.Println("  No se rompió con ninguna etapa: prueba con más (ARGS=\"-stages 500,1000,2000\").")
	}
	if lost > 0 {
		fmt.Printf("✗ %d pedidos nunca aparecieron en la caja (ej.: %s).\n", lost, ex)
	} else {
		fmt.Println("✓ Ningún pedido se perdió: todos los creados aparecieron en la caja.")
	}
	if notDone > 0 {
		fmt.Printf("  %d pedidos quedaron sin entregar al terminar (la caja no alcanzó).\n", notDone)
	}
	if p := cp.problems.Load(); p > 0 {
		fmt.Printf("✗ %d errores de correctitud en toda la corrida (incluye los de entre etapas).\n", p)
	} else {
		fmt.Println("✓ Sin errores de correctitud: totales, duplicados y aislamiento entre locales bien.")
	}
	fmt.Println("  Cada usuario virtual pide cada pocos segundos: equivale a muchos clientes reales,")
	fmt.Println("  que piden una vez cada 20–40 minutos.")
	if lost > 0 || lastOK == 0 || cp.problems.Load() > 0 {
		return 1
	}
	return 0
}

// stage corre n clientes hasta que vence d; cada uno termina el pedido en
// curso. Devuelve CPU y memoria de los contenedores tomadas en plena carga.
func (cp *capacity) stage(ctx context.Context, n int, d time.Duration) string {
	stageCtx, cancel := context.WithTimeout(ctx, d)
	defer cancel()

	var wg sync.WaitGroup
	wg.Go(func() { cp.health(stageCtx) })
	var docker string
	wg.Go(func() {
		select {
		case <-stageCtx.Done():
		case <-time.After(d * 3 / 4):
			docker = dockerStats(ctx)
		}
	})
	var points []struct {
		s *testStore
		p point
	}
	for i := 0; len(points) < n; i++ {
		for _, s := range cp.stores {
			if i < len(s.points) && len(points) < n {
				points = append(points, struct {
					s *testStore
					p point
				}{s, s.points[i]})
			}
		}
	}
	ramp := min(5*time.Second, d/4)
	for i, sp := range points {
		select {
		case <-stageCtx.Done():
		case <-time.After(ramp / time.Duration(n)):
		}
		wg.Go(func() { cp.customer(ctx, stageCtx, sp.s, sp.p, i) })
	}
	wg.Wait()
	return docker
}

func (cp *capacity) health(ctx context.Context) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			start := time.Now()
			r := cp.c.do(ctx, http.MethodGet, "/api/health", nil, who{})
			if ctx.Err() == nil {
				cp.st.Load().rec(mHealth, r, time.Since(start))
			}
		}
	}
}

func fakeIP(i int) string {
	i++
	return fmt.Sprintf("10.%d.%d.%d", 100+(i>>16)&0x3f, (i>>8)&0xff, i&0xff)
}

// timed hace una petición y la registra.
func (cp *capacity) timed(ctx context.Context, name, method, path string, body any, w who) (resp, kind) {
	start := time.Now()
	r := cp.c.do(ctx, method, path, body, w)
	if r.Err != nil && ctx.Err() != nil {
		return r, kSkip // la etapa terminó a mitad de la petición: no cuenta
	}
	return r, cp.st.Load().rec(name, r, time.Since(start))
}

func (cp *capacity) sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// customer es un cliente: ve el catálogo, pide y sigue su pedido hasta
// entregado; luego piensa un rato y vuelve a pedir. Sale cuando vence la
// etapa (stageCtx), pero termina antes el pedido en curso (ctx).
func (cp *capacity) customer(ctx, stageCtx context.Context, s *testStore, pt point, id int) {
	w := who{ip: fakeIP(id)}
	for stageCtx.Err() == nil {
		think := cp.think/2 + rand.N(cp.think) //nolint:gosec // pausas de simulación, no seguridad
		r, k := cp.timed(stageCtx, mCatalog, http.MethodGet, "/api/public/catalog/"+pt.QRToken, nil, w)
		if k != kOK {
			cp.sleep(stageCtx, think)
			continue
		}
		var cat struct {
			Categories []struct {
				Products []product `json:"products"`
			} `json:"categories"`
		}
		if err := r.decode(&cat); err != nil {
			cp.problem("catálogo ilegible", err.Error())
			cp.sleep(stageCtx, think)
			continue
		}
		var prods []product
		for _, c := range cat.Categories {
			for _, p := range c.Products {
				if p.IsAvailable {
					prods = append(prods, p)
				}
			}
		}
		if len(prods) == 0 {
			cp.problem("catálogo vacío", pt.QRToken)
			cp.sleep(stageCtx, think)
			continue
		}

		items, want := pickItems(prods)
		body := map[string]any{
			"qrToken": pt.QRToken, "customerName": fmt.Sprintf("%s c%04d", s.tag, id),
			"paymentMethod": "counter", "tip": map[string]any{"kind": "none"}, "notes": "", "items": items,
		}
		key := uuid.NewString()
		posted := time.Now()
		r, k = cp.timed(ctx, mCreate, http.MethodPost, "/api/public/orders", body,
			who{ip: w.ip, headers: map[string]string{"Idempotency-Key": key}})
		if k != kOK {
			cp.sleep(stageCtx, think)
			continue
		}
		var oc orderCreated
		if err := r.decode(&oc); err != nil || oc.TrackingToken == "" {
			cp.problem("respuesta de pedido incompleta", r.summary())
			continue
		}
		cp.led.mark(key2(s, oc), posted, true, cp.st.Load())
		if oc.TotalCents != want {
			cp.problem("total mal calculado", fmt.Sprintf("esperaba %d, llegó %d", want, oc.TotalCents))
		}
		if rand.Float64() < idempotencyShare { //nolint:gosec // simulación
			again, k2 := cp.timed(ctx, mCreate, http.MethodPost, "/api/public/orders", body,
				who{ip: w.ip, headers: map[string]string{"Idempotency-Key": key}})
			var oc2 orderCreated
			if k2 == kOK && (again.decode(&oc2) != nil || oc2.TrackingToken != oc.TrackingToken) {
				cp.problem("pedido duplicado al reenviar", fmt.Sprintf("%s ≠ %s", oc2.TrackingToken, oc.TrackingToken))
			}
		}

		if cp.follow(ctx, w, oc, want) {
			cp.st.Load().dur(mToDone, time.Since(posted))
			cp.led.done(key2(s, oc))
		}
		cp.sleep(stageCtx, think)
	}
}

func key2(s *testStore, oc orderCreated) string { return key(s.slug, oc.Number) }

// pickItems elige de 1 a 3 productos y calcula el total que debería cobrar el servidor.
func pickItems(prods []product) ([]map[string]any, int64) {
	var items []map[string]any
	var total int64
	for _, i := range rand.Perm(len(prods))[:1+rand.IntN(min(3, len(prods)))] { //nolint:gosec // simulación
		p := prods[i]
		qty := int64(1 + rand.IntN(2)) //nolint:gosec // simulación
		unit := p.PriceCents
		mods := []string{}
		for _, g := range p.ModifierGroups {
			if len(g.Modifiers) == 0 {
				continue
			}
			take := g.MinSelect
			if take == 0 && g.MaxSelect > 0 && rand.IntN(2) == 0 { //nolint:gosec // simulación
				take = 1
			}
			for _, m := range g.Modifiers[:min(take, len(g.Modifiers))] {
				mods = append(mods, m.ID)
				unit += m.PriceCents
			}
		}
		items = append(items, map[string]any{"productId": p.ID, "modifierIds": mods, "quantity": qty, "notes": ""})
		total += unit * qty
	}
	return items, total
}

// follow abre el seguimiento en vivo y espera a que el pedido quede entregado.
func (cp *capacity) follow(ctx context.Context, w who, oc orderCreated, want int64) bool {
	ctx, cancel := context.WithTimeout(ctx, deliverBudget)
	defer cancel()
	path := "/api/public/orders/" + oc.TrackingToken
	checked := false
	read := func() (string, bool) {
		r, k := cp.timed(ctx, mTrackGet, http.MethodGet, path, nil, w)
		if k != kOK {
			return "", false
		}
		var t tracking
		if err := r.decode(&t); err != nil {
			return "", false
		}
		if !checked {
			checked = true
			if t.TotalCents != want || t.Number != oc.Number {
				cp.problem("seguimiento con datos de otro pedido", fmt.Sprintf("#%d total %d", t.Number, t.TotalCents))
			}
		}
		return t.Status, true
	}

	for ctx.Err() == nil {
		start := time.Now()
		s, r := cp.c.openSSE(ctx, path+"/stream", w)
		if ctx.Err() != nil {
			break
		}
		if s == nil && r.Status == http.StatusNotFound {
			// El servidor no deja seguir en vivo un pedido terminado: puede
			// que la caja ya lo haya entregado. No es una falla; se consulta.
			st, ok := read()
			if ok && st == "delivered" {
				return true
			}
			if ok && (st == "cancelled" || st == "expired") {
				cp.problem("pedido "+st+" sin que nadie lo cancelara", oc.TrackingToken)
				return false
			}
			if ok {
				cp.st.Load().rec(mTrackOpen, r, time.Since(start)) // 404 con el pedido vivo: sí es falla
			}
			cp.sleep(ctx, 2*time.Second)
			continue
		}
		cp.st.Load().rec(mTrackOpen, r, time.Since(start))
		if s == nil {
			// Sin stream (p. ej. límite de conexiones): se consulta cada 2 s, como la web.
			if st, ok := read(); ok && st == "delivered" {
				return true
			}
			cp.sleep(ctx, 2*time.Second)
			continue
		}
		for range s.Events {
			if st, ok := read(); ok && st == "delivered" {
				s.Close()
				return true
			} else if ok && (st == "cancelled" || st == "expired") {
				s.Close()
				cp.problem("pedido "+st+" sin que nadie lo cancelara", oc.TrackingToken)
				return false
			}
		}
		s.Close()
		// El servidor cerró el stream: un último vistazo.
		if st, ok := read(); ok && st == "delivered" {
			return true
		}
		cp.sleep(ctx, time.Second)
	}
	if ctx.Err() == context.DeadlineExceeded {
		cp.problem(fmt.Sprintf("pedido sin entregar tras %s", deliverBudget), oc.TrackingToken)
	}
	return false
}

// cashier es la caja de un local: escucha en vivo, lee el tablero y avanza
// cada pedido (pago → preparar → listo → entregado) como lo haría una persona.
func (cp *capacity) cashier(ctx context.Context, s *testStore) {
	w := who{slug: s.slug}
	wake := make(chan struct{}, 1)
	poke := func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}

	// Conexión en vivo, con reconexión.
	go func() {
		for ctx.Err() == nil {
			start := time.Now()
			sse, r := cp.c.openSSE(ctx, "/api/panel/orders/stream", w)
			if ctx.Err() != nil {
				return
			}
			cp.st.Load().rec(mCashOpen, r, time.Since(start))
			if sse == nil {
				cp.sleep(ctx, 2*time.Second)
				continue
			}
			for range sse.Events {
				poke()
			}
			sse.Close()
		}
	}()

	var mu sync.Mutex
	acted := map[string]string{} // id → estado sobre el que ya se actuó
	// Clics en vuelo a la vez. Holgado: si la caja virtual se atrasa, la
	// prueba mediría su propio límite y no el de la app.
	sem := make(chan struct{}, 64)
	tick := time.NewTicker(3 * time.Second) // respaldo si el stream se cae
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-tick.C:
		}
		r, k := cp.timed(ctx, mBoard, http.MethodGet, "/api/panel/orders", nil, w)
		if k != kOK {
			continue
		}
		var b board
		if err := r.decode(&b); err != nil {
			cp.problem("tablero de caja ilegible", err.Error())
			continue
		}
		cp.st.Load().boardSize(len(b.Orders))
		seenAt := time.Now()
		for _, o := range b.Orders {
			if !strings.HasPrefix(o.CustomerName, s.tag+" ") {
				cp.problem("pedido de otro local en la caja", s.slug+" ve a "+o.CustomerName)
				continue
			}
			cp.led.mark(key(s.slug, o.Number), seenAt, false, cp.st.Load())
			next := nextStep(o.Status, b.HasPreparation)
			mu.Lock()
			if next == nil || acted[o.ID] == o.Status {
				mu.Unlock()
				continue
			}
			acted[o.ID] = o.Status
			mu.Unlock()
			go func() {
				// La pausa del "clic" va antes de tomar cupo: no ocupa la caja.
				cp.sleep(ctx, cp.cashWait)
				select {
				case sem <- struct{}{}:
				case <-ctx.Done():
					return
				}
				defer func() { <-sem }()
				if ctx.Err() != nil {
					return
				}
				_, k := cp.timed(ctx, mAdvance, http.MethodPost, "/api/panel/orders/"+o.ID+next.path, next.body, w)
				if k != kOK {
					mu.Lock()
					delete(acted, o.ID) // se reintenta en la próxima lectura
					mu.Unlock()
				}
			}()
		}
	}
}

type step struct {
	path string
	body any
}

func nextStep(status string, prep bool) *step {
	to := func(s string) *step { return &step{"/transition", map[string]any{"to": s}} }
	switch status {
	case "awaiting_payment":
		return &step{"/confirm-cash", nil}
	case "received":
		if prep {
			return to("preparing")
		}
		return to("ready")
	case "preparing":
		return to("ready")
	case "ready":
		return to("delivered")
	}
	return nil
}
