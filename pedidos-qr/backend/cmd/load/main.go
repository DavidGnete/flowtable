// Command load somete la app en marcha (make dev) a muchos usuarios a la vez,
// solo por HTTP, para ver cuánto aguanta y dónde se rompe.
//
//	go run ./cmd/load -mode abuse      un atacante desde una sola IP: los
//	                                   límites deben frenarlo sin caerse
//	go run ./cmd/load -mode capacity   sube usuarios por etapas hasta que una
//	                                   etapa falle (necesita LOAD_TEST=true)
//	go run ./cmd/load -mode plataforma visitantes, dueños y un admin de la
//	                                   plataforma (N1 y N2) por etapas
//
// capacity: cada usuario virtual ve el catálogo, pide, sigue su pedido en
// vivo hasta entregado y vuelve a pedir. Cada local tiene una caja virtual
// que confirma el pago y avanza los pedidos. Además de tiempos y errores,
// revisa que ningún pedido se pierda o duplique, que los totales cuadren y
// que ningún local vea pedidos de otro. Crea locales nuevos "Carga …" y no
// borra nada.
//
// plataforma: crea personas de prueba "Carga N2 persona NNN" directo en la
// base (solo en desarrollo), las pone a crear y editar lugares y eventos
// mientras muchos visitantes leen las páginas públicas y un admin modera; al
// terminar borra todo lo que crearon (-cleanup).
// Guía: docs/PRUEBAS-DE-CARGA.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"
)

type options struct {
	mode         string
	stages       []int
	stage        time.Duration
	stores       int
	think        time.Duration
	cashierDelay time.Duration
	keepGoing    bool
	sharedIP     bool
	flood        int
	floodConc    int

	// Modo plataforma.
	city        string
	ownerShare  float64
	visitThink  time.Duration
	ownerThink  time.Duration
	maxUsers    int
	maxConns    int
	maxDuration time.Duration
	cleanup     bool
	cleanupOnly bool
	web         string // auto | on | off
	// releaseSignal deja de atrapar Ctrl+C: el segundo Ctrl+C corta el programa.
	releaseSignal func()
}

func main() {
	os.Exit(run())
}

func run() int {
	var o options
	base := flag.String("base", "http://localhost:3000", "URL de la app (3000: pasando por Next; 8080: directo a la API)")
	stages := flag.String("stages", "", "usuarios simultáneos de cada etapa (capacity: 10,25,50,100,200,400,800; plataforma: 25,50,100,200,400)")
	timeout := flag.Duration("timeout", 10*time.Second, "tiempo máximo de cada petición")
	flag.StringVar(&o.mode, "mode", "capacity", "capacity | abuse | plataforma")
	flag.DurationVar(&o.stage, "stage", 30*time.Second, "duración de cada etapa")
	flag.IntVar(&o.stores, "stores", 0, "locales a crear (0: uno por cada 100 usuarios, mínimo 2)")
	flag.DurationVar(&o.think, "think", 6*time.Second, "pausa media de cada cliente entre pedidos")
	flag.DurationVar(&o.cashierDelay, "cashier-delay", 300*time.Millisecond, "lo que tarda la caja en cada clic")
	flag.BoolVar(&o.keepGoing, "keep-going", false, "seguir con las etapas siguientes aunque una falle")
	flag.BoolVar(&o.sharedIP, "shared-ip", false, "correr capacity sin LOAD_TEST (todos con tu IP)")
	flag.IntVar(&o.flood, "flood", 3000, "abuse: lecturas del catálogo")
	flag.IntVar(&o.floodConc, "flood-conc", 200, "abuse: lecturas a la vez")
	flag.StringVar(&o.city, "city", "medellin", "plataforma: ciudad publicada donde se crea todo")
	flag.Float64Var(&o.ownerShare, "owners", 0.2, "plataforma: parte de los usuarios que son dueños (el resto, visitantes y 1 admin)")
	flag.DurationVar(&o.visitThink, "visit-think", 3*time.Second, "plataforma: pausa media de un visitante entre páginas")
	flag.DurationVar(&o.ownerThink, "owner-think", 2*time.Second, "plataforma: pausa media de un dueño entre acciones")
	flag.IntVar(&o.maxUsers, "max-users", 1000, "plataforma: tope de seguridad de usuarios a la vez (no deja pedir etapas más grandes)")
	flag.IntVar(&o.maxConns, "max-conns", 512, "plataforma: tope de conexiones abiertas a la vez contra la app")
	flag.DurationVar(&o.maxDuration, "max-duration", 20*time.Minute, "plataforma: tiempo máximo de todas las etapas juntas (la limpieza corre igual)")
	flag.BoolVar(&o.cleanup, "cleanup", true, "plataforma: al terminar, borrar todo lo que crearon las personas \"Carga N2…\"")
	flag.BoolVar(&o.cleanupOnly, "cleanup-only", false, "plataforma: solo borrar lo que dejó una corrida anterior y salir")
	flag.StringVar(&o.web, "web", "auto", "plataforma: visitar también las páginas de Next (auto: solo si -base es :3000; on | off)")
	flag.Parse()

	if *stages == "" {
		*stages = "10,25,50,100,200,400,800"
		if o.mode == "plataforma" {
			*stages = "25,50,100,200,400"
		}
	}
	for _, s := range strings.Split(*stages, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 1 {
			fmt.Fprintf(os.Stderr, "-stages: %q no es un número válido\n", s)
			return 2
		}
		if len(o.stages) > 0 && n <= o.stages[len(o.stages)-1] {
			fmt.Fprintln(os.Stderr, "-stages: deben ir de menor a mayor")
			return 2
		}
		o.stages = append(o.stages, n)
	}
	if o.think < 200*time.Millisecond {
		o.think = 200 * time.Millisecond
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	o.releaseSignal = stop

	c := newClient(*base, *timeout)
	fmt.Printf("Prueba de carga contra %s (modo %s)\n", *base, o.mode)
	if err := waitHealth(ctx, c, 30*time.Second); err != nil {
		fmt.Println("✗", err, "— ¿está corriendo make dev?")
		return 1
	}

	switch o.mode {
	case "capacity":
		return runCapacity(ctx, c, o)
	case "abuse":
		return runAbuse(ctx, c, o)
	case "plataforma":
		return runPlataforma(ctx, c, *base, o)
	}
	fmt.Fprintf(os.Stderr, "-mode: %q no existe (capacity, abuse o plataforma)\n", o.mode)
	return 2
}
