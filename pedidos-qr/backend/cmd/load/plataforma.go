package main

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Criterios del modo plataforma para dar por buena una etapa.
const (
	platMaxFailRate  = 0.01                   // más del 1 % de fallas o 4xx inesperados
	platMaxReadP95   = 500 * time.Millisecond // lecturas públicas de la API
	platMaxWriteP95  = 2 * time.Second        // escrituras de dueños y admin
	platMaxBusyShare = 0.01                   // fotos rechazadas con 503 BUSY
	platMinUsers     = 3                      // 1 admin, al menos 1 dueño y 1 visitante
)

// Filas del informe.
const (
	pRegion   = "público: ciudad"
	pPlaces   = "público: lugares"
	pEvents   = "público: eventos"
	pPage     = "público: página"
	pDiscover = "público: descubrir"
	pSitemap  = "público: sitemap"
	pImage    = "público: imagen"
	wHome     = "web: /"
	wCity     = "web: ciudad"
	wPage     = "web: página"
	wSitemap  = "web: sitemap.xml"

	oCreatePlace = "dueño: crear lugar"
	oCreateEvent = "dueño: crear evento"
	oUpload      = "dueño: subir foto"
	oDelPhoto    = "dueño: borrar foto"
	oEdit        = "dueño: editar"
	oHours       = "dueño: horario"
	oPublish     = "dueño: publicar"
	oUnpublish   = "dueño: despublicar"
	oList        = "dueño: leer su panel"
	oGet         = "dueño: ver uno"
	oForeign     = "dueño: tocar lo ajeno"
	oNotAdmin    = "dueño: entrar a /admin"
	aList        = "admin: listar"
	aMod         = "admin: ocultar/reactivar"
	aDelete      = "admin: eliminar"
	aLog         = "admin: registro"

	tRead  = "⏱ lectura pública (API)"
	tWeb   = "⏱ páginas web"
	tWrite = "⏱ escritura"
)

type placeType struct {
	Slug        string `json:"slug"`
	PathSegment string `json:"pathSegment"`
}

// plat es una corrida del modo plataforma.
type plat struct {
	c        *client
	o        options
	st       atomic.Pointer[stats]
	reg      *registry
	owners   []*persona
	admin    *persona
	types    []placeType
	web      bool
	loadTest bool
	run      string
	imgs     [][]byte
	problems atomic.Int64
}

// problem anota un error de correctitud en la etapa y en el total.
func (p *plat) problem(name, example string) {
	p.problems.Add(1)
	p.st.Load().problem(name, example)
}

// visitorWho es un visitante anónimo (con su IP si LOAD_TEST está activo).
func (p *plat) visitorWho(i int) who {
	if !p.loadTest {
		return who{}
	}
	return who{ip: platIP(0, i)}
}

// call hace una petición y la registra. expected son respuestas que no son
// falla ("409 LIMIT_REACHED", o solo "404" para cualquier código con ese
// estado): cuentan en la columna "esper.". agg es la fila ⏱ que suma su
// tiempo si salió 2xx.
func (p *plat) call(ctx context.Context, name, method, path string, body any, w who, agg string, expected ...string) (resp, kind) {
	start := time.Now()
	r := p.c.do(ctx, method, path, body, w)
	return p.record(ctx, name, r, start, agg, expected)
}

func (p *plat) record(ctx context.Context, name string, r resp, start time.Time, agg string, expected []string) (resp, kind) {
	d := time.Since(start)
	if r.Err != nil && ctx.Err() != nil {
		return r, kSkip // la etapa terminó a mitad de la petición: no cuenta
	}
	k, why := classify(r)
	busy := r.Err == nil && r.Status == http.StatusServiceUnavailable && r.errCode() == "BUSY"
	switch {
	case busy:
		// 503 BUSY es la API frenando a propósito (cupo de decodificar
		// fotos), no una caída: se mide aparte.
		k, why = kLimited, "503 BUSY"
	case k == kBad || k == kLimited:
		status := strconv.Itoa(r.Status)
		for _, e := range expected {
			if e == why || e == status {
				k = kLimited
				break
			}
		}
	}
	st := p.st.Load()
	st.recAs(name, r, d, k, why)
	if k == kOK && agg != "" {
		st.dur(agg, d)
	}
	if r.Err == nil && r.Status >= 500 && !busy {
		p.problem("respuesta 5xx", name+": "+r.summary())
	}
	return r, k
}

func (p *plat) sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// think es una pausa al azar entre la mitad y 1,5 veces d.
func think(d time.Duration) time.Duration {
	return d/2 + time.Duration(randInt64(int64(d)))
}

// runPlataforma prepara las personas, corre las etapas, revisa la base y limpia.
func runPlataforma(ctx context.Context, c *client, base string, o options) int {
	c.limitConns(o.maxConns)
	pool, err := openPlatDB(ctx)
	if err != nil {
		fmt.Println("✗", err)
		return 2
	}
	defer pool.Close()

	if o.cleanupOnly {
		if err := cleanupPlatform(context.WithoutCancel(ctx), c, pool, nil); err != nil {
			fmt.Println("✗", err)
			return 1
		}
		return 0
	}

	maxVU := o.stages[len(o.stages)-1]
	if maxVU > o.maxUsers {
		fmt.Printf("✗ La etapa más grande (%d) pasa el tope de seguridad -max-users %d. Súbelo a propósito si tu equipo aguanta.\n", maxVU, o.maxUsers)
		return 2
	}
	if o.stages[0] < platMinUsers {
		fmt.Printf("✗ Cada etapa necesita al menos %d usuarios (1 admin, 1 dueño y 1 visitante).\n", platMinUsers)
		return 2
	}
	if o.ownerShare <= 0 || o.ownerShare >= 1 {
		fmt.Println("✗ -owners debe estar entre 0 y 1 (p. ej. 0.2).")
		return 2
	}

	p := &plat{c: c, o: o, reg: newRegistry(), run: time.Now().Format("0102-1504")}
	p.st.Store(newStats())
	switch o.web {
	case "on":
		p.web = true
	case "auto":
		u, err := url.Parse(base)
		p.web = err == nil && u.Port() == "3000"
	}
	r := c.do(ctx, http.MethodGet, "/api/health", nil, who{ip: "10.255.255.253"})
	p.loadTest = r.Header.Get("X-Load-Test") == "on"
	if !p.loadTest {
		fmt.Println(`
  ⚠ La API no tiene LOAD_TEST: todos los usuarios virtuales salen de tu IP y
    los límites por IP (120 lecturas por minuto por ruta) los frenan pronto.
    Verás muchos 429 RATE_LIMITED: no son fallas, pero la prueba mide el
    límite y no la capacidad. Para medir capacidad: $env:LOAD_TEST="true"; make dev`)
	}

	// La ciudad y sus tipos de lugar salen de la API (nada de tipos fijos).
	r = c.do(ctx, http.MethodGet, "/api/public/regions/"+o.city, nil, who{ip: "10.255.255.253"})
	var region struct {
		Kind       string      `json:"kind"`
		PlaceTypes []placeType `json:"placeTypes"`
	}
	if r.Status != http.StatusOK || r.decode(&region) != nil || region.Kind != "city" || len(region.PlaceTypes) == 0 {
		fmt.Printf("✗ La ciudad %q no está publicada o no tiene tipos de lugar: %s\n", o.city, r.summary())
		return 2
	}
	p.types = region.PlaceTypes
	r = c.do(ctx, http.MethodGet, "/api/dev/persons", nil, who{ip: "10.255.255.253"})
	if r.Status != http.StatusOK {
		fmt.Println("✗ La API no tiene PANEL_DEV_MODE: sin él no hay personas de prueba (/api/me y /api/admin responden 401).")
		return 2
	}
	if p.imgs, err = testJPEGs(6); err != nil {
		fmt.Println("✗ No se pudieron generar las fotos:", err)
		return 1
	}

	// Lo que haya quedado de una corrida anterior se borra primero.
	if o.cleanup {
		if l, err := countLeftovers(ctx, pool); err == nil && !l.empty() {
			fmt.Println("Quedaron datos de una corrida anterior; se borran primero:")
			if err := cleanupPlatform(ctx, c, pool, nil); err != nil {
				fmt.Println("✗", err)
				return 1
			}
		}
	}

	nOwners := ownersFor(maxVU, o.ownerShare)
	fmt.Printf("Creando %d personas de prueba (\"%s NNN\") y 1 admin en la base…\n", nOwners, platPersonPrefix)
	p.owners, p.admin, err = createPersons(ctx, pool, p.run, nOwners)
	if err != nil {
		fmt.Println("✗", err)
		return 1
	}
	for _, ow := range p.owners {
		if p.loadTest {
			ow.ip = platIP(1, ow.idx)
		}
	}
	if p.loadTest {
		p.admin.ip = platIP(2, 1)
	}
	// Calentar Next: la primera visita a cada página la compila (next dev).
	if p.web {
		fmt.Println("Calentando las páginas de Next…")
		for _, path := range []string{"/", "/" + o.city, "/sitemap.xml"} {
			c.do(ctx, http.MethodGet, path, nil, who{ip: "10.255.255.253"})
		}
	}

	code := p.stages(ctx, pool)

	// Ctrl+C otra vez corta el programa (la limpieza se puede repetir con
	// -cleanup-only).
	if o.releaseSignal != nil {
		o.releaseSignal()
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	fmt.Println("\n━━━━━━━━━━━━━━━━ Limpieza ━━━━━━━━━━━━━━━━")
	if !o.cleanup {
		fmt.Println("  -cleanup=false: quedan las personas \"Carga N2…\" y lo que crearon.")
		fmt.Println("  Para borrarlo después: make load-plataforma ARGS=-cleanup-only")
		return code
	}
	if err := cleanupPlatform(cctx, c, pool, p.admin); err != nil {
		fmt.Println("  ✗", err)
		return 1
	}
	return code
}

// ownersFor es cuántos de n usuarios son dueños (al menos 1, y siempre
// queda al menos 1 visitante además del admin).
func ownersFor(n int, share float64) int {
	return max(1, min(n-2, int(math.Round(float64(n)*share))))
}

// stageResult es una fila del resumen final.
type stageResult struct {
	users             int
	rps               float64
	readP95, writeP95 time.Duration
	failRate          float64
	ok                bool
	why               string
}

// stages corre las etapas hasta que una falle (o hasta -max-duration) y
// después las revisiones finales. Devuelve el código de salida.
func (p *plat) stages(ctx context.Context, pool *pgxpool.Pool) int {
	runCtx, cancel := context.WithTimeout(ctx, p.o.maxDuration)
	defer cancel()

	var results []stageResult
	lastOK, broke := 0, ""
	for _, n := range p.o.stages {
		if runCtx.Err() != nil {
			break
		}
		st := newStats()
		st.limitCol = "esper."
		st.rows(pRegion, pPlaces, pEvents, pPage, pImage, pDiscover, pSitemap, tRead,
			wHome, wCity, wPage, wSitemap, tWeb,
			oCreatePlace, oCreateEvent, oUpload, oDelPhoto, oEdit, oHours, oPublish, oUnpublish,
			oList, oGet, oForeign, oNotAdmin, aList, aMod, aDelete, aLog, tWrite, mHealth)
		p.st.Store(st)
		owners := ownersFor(n, p.o.ownerShare)
		visitors := n - owners - 1
		fmt.Printf("\n━━ Etapa: %d usuarios a la vez durante %s (%d visitantes, %d dueños, 1 admin) ━━\n",
			n, p.o.stage, visitors, owners)
		started := time.Now()
		docker := p.stage(runCtx, n, owners, visitors)
		elapsed := min(time.Since(started), p.o.stage)
		sum := st.print(elapsed)
		fmt.Print(docker)
		rps := 0.0
		if elapsed > 0 {
			rps = float64(sum.total) / elapsed.Seconds()
		}
		fmt.Printf("  Total: %d peticiones, %.1f por segundo; lugares y eventos de la prueba: %d\n", sum.total, rps, p.reg.len())

		var why []string
		if sum.failRate > platMaxFailRate {
			why = append(why, fmt.Sprintf("%.1f %% de las peticiones fallaron", sum.failRate*100))
		}
		if d := sum.p95[tRead]; d > platMaxReadP95 {
			why = append(why, "las lecturas públicas tardan "+ms(d)+" (p95)")
		}
		if d := sum.p95[tWrite]; d > platMaxWriteP95 {
			why = append(why, "las escrituras tardan "+ms(d)+" (p95)")
		}
		if n := sum.count[oUpload]; n > 0 {
			if b := float64(sum.reasons[oUpload+"|503 BUSY"]) / float64(n); b > platMaxBusyShare {
				why = append(why, fmt.Sprintf("%.1f %% de las fotos rechazadas por saturación (503 BUSY)", b*100))
			}
		}
		if sum.problems > 0 {
			why = append(why, fmt.Sprintf("%d errores de correctitud", sum.problems))
		}
		res := stageResult{users: n, rps: rps, readP95: sum.p95[tRead], writeP95: sum.p95[tWrite], failRate: sum.failRate}
		if len(why) == 0 {
			fmt.Printf("  ✓ Aguanta %d usuarios a la vez\n", n)
			lastOK = n
			res.ok = true
			results = append(results, res)
			continue
		}
		res.why = strings.Join(why, "; ")
		results = append(results, res)
		fmt.Printf("  ✗ Con %d usuarios: %s\n", n, res.why)
		if broke == "" {
			broke = fmt.Sprintf("%d usuarios (%s)", n, res.why)
		}
		if !p.o.keepGoing {
			break
		}
	}
	timedOut := runCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil

	// Revisiones finales, ya sin carga.
	fmt.Println("\n━━━━━━━━━━━━━━━━ Revisión final (sin carga) ━━━━━━━━━━━━━━━━")
	final := newStats()
	p.st.Store(final)
	fctx, fcancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
	defer fcancel()
	var finalProblems []string
	if bad, err := dbChecks(fctx, pool); err != nil {
		finalProblems = append(finalProblems, "no se pudo revisar la base: "+err.Error())
	} else {
		finalProblems = append(finalProblems, bad...)
	}
	finalProblems = append(finalProblems, p.publicSweep(fctx, pool)...)
	if len(finalProblems) == 0 {
		fmt.Println("  ✓ Base: ningún lugar o evento con más de 3 fotos, ninguna persona sobre 20 lugares o 50 eventos,")
		fmt.Println("    rutas únicas y cada lugar con su único dueño.")
		fmt.Println("  ✓ Público: lo oculto, eliminado o en borrador no sale en listas ni sitemap, y lo publicado sí.")
	}
	for _, f := range finalProblems {
		fmt.Println("  ✗", f)
	}

	fmt.Println("\n━━━━━━━━━━━━━━━━ Resultado ━━━━━━━━━━━━━━━━")
	fmt.Printf("  %8s %9s %14s %12s %8s  %s\n", "usuarios", "pet./s", "lectura p95", "escrit. p95", "fallas", "")
	for _, r := range results {
		mark := "✓"
		if !r.ok {
			mark = "✗ " + r.why
		}
		fmt.Printf("  %8d %9.1f %14s %12s %7.2f%%  %s\n", r.users, r.rps, ms(r.readP95), ms(r.writeP95), r.failRate*100, mark)
	}
	if lastOK > 0 {
		fmt.Printf("✓ Aguantó bien hasta %d usuarios simultáneos.\n", lastOK)
	} else {
		fmt.Println("✗ Ni la primera etapa pasó.")
	}
	switch {
	case broke != "":
		fmt.Printf("✗ Se empezó a romper con %s.\n", broke)
	case timedOut:
		fmt.Printf("  Se cortó por -max-duration (%s) antes de terminar las etapas.\n", p.o.maxDuration)
	case ctx.Err() != nil:
		fmt.Println("  Cortada con Ctrl+C.")
	default:
		fmt.Println("  No se rompió con ninguna etapa: prueba con más (ARGS=\"-stages 400,600,800 -max-users 1000\").")
	}
	if n := p.problems.Load(); n > 0 || len(finalProblems) > 0 {
		fmt.Printf("✗ Errores de correctitud: %d durante la carga y %d en la revisión final.\n", n, len(finalProblems))
		return 1
	}
	fmt.Println("✓ Sin errores de correctitud: aislamiento entre personas, topes, rutas únicas y moderación bien.")
	if lastOK == 0 {
		return 1
	}
	return 0
}

// stage corre una etapa: 1 admin, owners dueños y visitors visitantes,
// hasta que vence -stage. Devuelve CPU y memoria de los contenedores.
func (p *plat) stage(ctx context.Context, n, owners, visitors int) string {
	stageCtx, cancel := context.WithTimeout(ctx, p.o.stage)
	defer cancel()

	var wg sync.WaitGroup
	wg.Go(func() { p.health(stageCtx) })
	var docker string
	wg.Go(func() {
		select {
		case <-stageCtx.Done():
		case <-time.After(p.o.stage * 3 / 4):
			docker = dockerStats(ctx)
		}
	})
	ramp := min(5*time.Second, p.o.stage/4)
	step := ramp / time.Duration(n)
	wg.Go(func() { p.adminLoop(ctx, stageCtx) })
	for i := range owners {
		ow := p.owners[i]
		wg.Go(func() { p.ownerLoop(ctx, stageCtx, ow) })
		p.sleep(stageCtx, step)
	}
	for i := range visitors {
		wg.Go(func() { p.visitor(stageCtx, i) })
		p.sleep(stageCtx, step)
	}
	wg.Wait()
	return docker
}

func (p *plat) health(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.call(ctx, mHealth, http.MethodGet, "/api/health", nil, who{}, "")
		}
	}
}
