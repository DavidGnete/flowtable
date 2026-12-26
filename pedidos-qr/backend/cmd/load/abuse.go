package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// abuse es un atacante con una sola IP (la tuya). Los límites deben frenarlo
// sin que la app se caiga ni deje de responder a los demás.
type abuse struct {
	c       *client
	s       *testStore
	prods   []product
	failed  int
	skipped int
}

func (a *abuse) check(id, name string, ok bool, detail string) {
	mark := "✓"
	if !ok {
		mark = "✗"
		a.failed++
	}
	fmt.Printf("%s %-4s %-58s %s\n", mark, id, name, detail)
}

// skip marca una comprobación que no se pudo correr (no cuenta como pasada).
func (a *abuse) skip(id, name, why string) {
	a.skipped++
	fmt.Printf("· %-4s %-58s no se pudo probar: %s\n", id, name, why)
}

// burst hace n peticiones con hasta conc a la vez y cuenta resultados por clase.
func burst(n, conc int, f func(i int) resp) (counts [4]int, oks []resp, durs []time.Duration, reasons map[string]int) {
	var mu sync.Mutex
	reasons = map[string]int{}
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup
	for i := range n {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			start := time.Now()
			r := f(i)
			d := time.Since(start)
			k, why := classify(r)
			mu.Lock()
			defer mu.Unlock()
			counts[k]++
			if k == kOK {
				oks = append(oks, r)
				durs = append(durs, d)
			} else {
				reasons[why]++
			}
		})
	}
	wg.Wait()
	return counts, oks, durs, reasons
}

func fmtReasons(m map[string]int) string {
	var out []string
	for k, v := range m {
		out = append(out, fmt.Sprintf("%s ×%d", k, v))
	}
	return strings.Join(out, ", ")
}

func (a *abuse) orderBody(token string) map[string]any {
	items, _ := pickItems(a.prods)
	return map[string]any{
		"qrToken": token, "customerName": a.s.tag + " atacante", "paymentMethod": "counter",
		"tip": map[string]any{"kind": "none"}, "notes": "", "items": items,
	}
}

func runAbuse(ctx context.Context, c *client, o options) int {
	fmt.Println("Preparando un local de prueba…")
	s, err := createStore(ctx, c, "abuso "+time.Now().Format("1504"), 0, 3)
	if err != nil {
		fmt.Println("✗ No se pudo preparar el local:", err)
		return 1
	}
	a := &abuse{c: c, s: s}
	r := c.do(ctx, http.MethodGet, "/api/public/catalog/"+s.points[0].QRToken, nil, who{})
	var cat struct {
		Categories []struct {
			Products []product `json:"products"`
		} `json:"categories"`
	}
	if err := expect(r, http.StatusOK); err != nil || r.decode(&cat) != nil {
		fmt.Println("✗ No se pudo leer el catálogo:", r.summary())
		return 1
	}
	for _, c := range cat.Categories {
		a.prods = append(a.prods, c.Products...)
	}
	fmt.Printf("Local %s listo. Todo sale de tu IP, sin X-Load-Test-IP.\n\n", s.slug)

	// Vigila la salud de la API durante todo el ataque.
	hctx, stopHealth := context.WithCancel(ctx)
	hs := newStats()
	var hwg sync.WaitGroup
	hwg.Go(func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-hctx.Done():
				return
			case <-t.C:
				start := time.Now()
				r := c.do(hctx, http.MethodGet, "/api/health", nil, who{})
				if hctx.Err() == nil {
					hs.rec(mHealth, r, time.Since(start))
				}
			}
		}
	})

	var tracking string
	const ipLimit, pointLimit = 10, 5
	frozen := "tu IP ya está frenada por una corrida anterior (espera 1 min y repite)"
	a1ok := 0

	// A1. La misma llave varias veces a la vez: un solo pedido. Solo 4 envíos:
	// cada uno gasta cupo del límite por IP y A2 necesita 6 para llenar una mesa.
	{
		key := uuid.NewString()
		body := a.orderBody(s.points[0].QRToken)
		counts, oks, _, reasons := burst(4, 4, func(int) resp {
			return c.do(ctx, http.MethodPost, "/api/public/orders", body,
				who{headers: map[string]string{"Idempotency-Key": key}})
		})
		tokens := map[string]bool{}
		for _, r := range oks {
			var oc orderCreated
			if r.decode(&oc) == nil {
				tokens[oc.TrackingToken] = true
				tracking = oc.TrackingToken
			}
		}
		a1ok = counts[kOK]
		const name = "4 envíos simultáneos con la misma llave → 1 pedido"
		if counts[kOK] == 0 && counts[kLimited] > 0 {
			a.skip("A1", name, frozen)
		} else {
			a.check("A1", name, len(tokens) == 1 && counts[kFail] == 0,
				fmt.Sprintf("%d pedidos distintos; %s", len(tokens), fmtReasons(reasons)))
		}
	}

	// A2. 120 pedidos de golpe a una sola mesa: el límite por IP (10/min,
	// contando los de A1) y el tope de 5 sin pagar por mesa deben aguantar
	// aunque lleguen todos a la vez.
	// El límite por IP corre antes que el tope por mesa: los rechazados por
	// TOO_MANY_PENDING ya gastaron cupo de la IP y cuentan para los 10.
	var a2limited map[string]int
	a2skipped, passedIP := false, 0
	{
		p := s.points[1]
		counts, _, _, reasons := burst(120, 60, func(int) resp {
			return c.do(ctx, http.MethodPost, "/api/public/orders", a.orderBody(p.QRToken),
				who{headers: map[string]string{"Idempotency-Key": uuid.NewString()}})
		})
		a2limited = reasons
		passedIP = counts[kOK] + reasons["429 TOO_MANY_PENDING"]
		const name = "120 pedidos de golpe desde una IP → máx. 10 por minuto"
		if a1ok == 0 && passedIP == 0 {
			a2skipped = true
			a.skip("A2", name, frozen)
		} else {
			a.check("A2", name,
				a1ok+passedIP <= ipLimit && counts[kFail] == 0 && counts[kBad] == 0,
				fmt.Sprintf("pasaron el límite por IP %d (+%d de A1), aceptados %d, frenados %d (%s), fallas %d",
					passedIP, a1ok, counts[kOK], counts[kLimited], fmtReasons(reasons), counts[kFail]))
		}
	}

	// A3. Esa mesa nunca pasa de 5 pedidos sin pagar, aunque lleguen a la vez.
	{
		const name = "pedidos sin pagar en una mesa ≤ 5 (llegando a la vez)"
		r := c.do(ctx, http.MethodGet, "/api/panel/orders", nil, who{slug: s.slug})
		var b board
		ok := expect(r, http.StatusOK) == nil && r.decode(&b) == nil
		n := 0
		for _, o := range b.Orders {
			if o.Status == "awaiting_payment" && o.PointLabel == s.points[1].Label {
				n++
			}
		}
		pendingHit := a2limited["429 TOO_MANY_PENDING"] > 0
		switch {
		case !ok:
			a.check("A3", name, false, "no se pudo leer la caja: "+r.summary())
		case n > pointLimit:
			a.check("A3", name, false, fmt.Sprintf("%d pedidos sin pagar en %s", n, s.points[1].Label))
		case a2skipped:
			a.skip("A3", name, frozen)
		case !pendingHit && passedIP <= pointLimit:
			// Llegaron 5 o menos a la mesa: el tope nunca se puso a prueba.
			a.skip("A3", name, fmt.Sprintf("solo %d pedidos pasaron el límite por IP; hacen falta 6", passedIP))
		default:
			a.check("A3", name, pendingHit, fmt.Sprintf("%d sin pagar en %s; el resto, 429 TOO_MANY_PENDING", n, s.points[1].Label))
		}
	}

	// A4. Muchas pestañas siguiendo el mismo pedido → máx. 10.
	if tracking != "" {
		var conns []*sseConn
		var mu sync.Mutex
		counts, _, _, reasons := burst(30, 30, func(int) resp {
			sse, r := c.openSSE(ctx, "/api/public/orders/"+tracking+"/stream", who{})
			if sse != nil {
				mu.Lock()
				conns = append(conns, sse)
				mu.Unlock()
			}
			return r
		})
		for _, s := range conns {
			s.Close()
		}
		a.check("A4", "30 conexiones en vivo al mismo pedido → exactamente 10", counts[kOK] == 10 && counts[kFail] == 0,
			fmt.Sprintf("abiertas %d, frenadas %d (%s)", counts[kOK], counts[kLimited], fmtReasons(reasons)))
	} else {
		a.skip("A4", "30 conexiones en vivo al mismo pedido → exactamente 10", "no hubo pedido; "+frozen)
	}

	// A5. Muchas pantallas de caja del mismo local → máx. 20.
	{
		var conns []*sseConn
		var mu sync.Mutex
		counts, _, _, reasons := burst(40, 40, func(int) resp {
			sse, r := c.openSSE(ctx, "/api/panel/orders/stream", who{slug: s.slug})
			if sse != nil {
				mu.Lock()
				conns = append(conns, sse)
				mu.Unlock()
			}
			return r
		})
		for _, s := range conns {
			s.Close()
		}
		a.check("A5", "40 pantallas de caja del mismo local → exactamente 20", counts[kOK] == 20 && counts[kFail] == 0,
			fmt.Sprintf("abiertas %d, frenadas %d (%s)", counts[kOK], counts[kLimited], fmtReasons(reasons)))
	}

	// A6. Basura: JSON roto, QR inexistentes, cuerpos enormes. Nunca un 500.
	{
		huge := []byte(`{"qrToken":"` + strings.Repeat("x", 512<<10) + `"}`)
		counts, _, _, reasons := burst(600, 100, func(i int) resp {
			switch i % 4 {
			case 0:
				return c.do(ctx, http.MethodPost, "/api/public/orders", []byte(`{"qrToken": [`),
					who{headers: map[string]string{"Idempotency-Key": uuid.NewString()}})
			case 1:
				return c.do(ctx, http.MethodGet, "/api/public/catalog/"+strings.Repeat("A", 22), nil, who{})
			case 2:
				return c.do(ctx, http.MethodGet, "/api/public/orders/no-existe-"+uuid.NewString()[:8], nil, who{})
			default:
				return c.do(ctx, http.MethodPost, "/api/public/orders", huge,
					who{headers: map[string]string{"Idempotency-Key": uuid.NewString()}})
			}
		})
		a.check("A6", "600 peticiones basura → solo errores 4xx, ningún 500", counts[kFail] == 0,
			fmt.Sprintf("4xx %d, 429 %d, fallas %d (%s)", counts[kBad], counts[kLimited], counts[kFail], fmtReasons(reasons)))
	}

	// A7. Inundar el catálogo (no tiene límite): la API debe seguir respondiendo.
	{
		token := s.points[0].QRToken
		start := time.Now()
		counts, _, durs, reasons := burst(o.flood, o.floodConc, func(int) resp {
			return c.do(ctx, http.MethodGet, "/api/public/catalog/"+token, nil, who{})
		})
		el := time.Since(start)
		sortDur(durs)
		a.check("A7", fmt.Sprintf("%d lecturas del catálogo, %d a la vez", o.flood, o.floodConc), counts[kOK] == o.flood,
			fmt.Sprintf("%.0f por s, p95 %s, no-2xx %d %s", float64(o.flood)/el.Seconds(), ms(pct(durs, 0.95)),
				o.flood-counts[kOK], fmtReasons(reasons)))
	}

	stopHealth()
	hwg.Wait()
	hs.mu.Lock()
	hm := hs.get(mHealth)
	sortDur(hm.durs)
	hp95, hfail, hn := pct(hm.durs, 0.95), hm.counts[kFail], len(hm.durs)
	hs.mu.Unlock()
	a.check("A8", "la API siguió respondiendo durante todo el ataque", hn > 0 && hfail == 0 && hp95 < time.Second,
		fmt.Sprintf("salud p95 %s, %d muestras, fallas %d", ms(hp95), hn, hfail))
	err = waitHealth(ctx, c, 5*time.Second)
	a.check("A9", "la API responde al terminar", err == nil, "")
	fmt.Print(dockerStats(ctx))

	fmt.Println()
	if a.failed > 0 {
		fmt.Printf("✗ %d comprobaciones fallaron.\n", a.failed)
		return 1
	}
	if a.skipped > 0 {
		fmt.Printf("· %d comprobaciones no se pudieron correr: repite en 1 minuto.\n", a.skipped)
		return 1
	}
	fmt.Println("✓ Los límites frenaron el abuso y la app no se cayó.")
	fmt.Println("  Tu IP queda frenada para pedidos durante 1 minuto.")
	return 0
}
