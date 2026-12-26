// Command load somete la app en marcha (make dev) a muchos usuarios a la vez,
// solo por HTTP, para ver cuánto aguanta y dónde se rompe.
//
//	go run ./cmd/load -mode abuse      un atacante desde una sola IP: los
//	                                   límites deben frenarlo sin caerse
//	go run ./cmd/load -mode capacity   sube usuarios por etapas hasta que una
//	                                   etapa falle (necesita LOAD_TEST=true)
//
// Cada usuario virtual ve el catálogo, pide, sigue su pedido en vivo hasta
// entregado y vuelve a pedir. Cada local tiene una caja virtual que confirma
// el pago y avanza los pedidos. Además de tiempos y errores, revisa que ningún
// pedido se pierda o duplique, que los totales cuadren y que ningún local vea
// pedidos de otro. Crea locales nuevos "Carga …" y no borra nada.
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
}

func main() {
	os.Exit(run())
}

func run() int {
	var o options
	base := flag.String("base", "http://localhost:3000", "URL de la app (3000: pasando por Next; 8080: directo a la API)")
	stages := flag.String("stages", "10,25,50,100,200,400,800", "usuarios simultáneos de cada etapa")
	timeout := flag.Duration("timeout", 10*time.Second, "tiempo máximo de cada petición")
	flag.StringVar(&o.mode, "mode", "capacity", "capacity | abuse")
	flag.DurationVar(&o.stage, "stage", 30*time.Second, "duración de cada etapa")
	flag.IntVar(&o.stores, "stores", 0, "locales a crear (0: uno por cada 100 usuarios, mínimo 2)")
	flag.DurationVar(&o.think, "think", 6*time.Second, "pausa media de cada cliente entre pedidos")
	flag.DurationVar(&o.cashierDelay, "cashier-delay", 300*time.Millisecond, "lo que tarda la caja en cada clic")
	flag.BoolVar(&o.keepGoing, "keep-going", false, "seguir con las etapas siguientes aunque una falle")
	flag.BoolVar(&o.sharedIP, "shared-ip", false, "correr capacity sin LOAD_TEST (todos con tu IP)")
	flag.IntVar(&o.flood, "flood", 3000, "abuse: lecturas del catálogo")
	flag.IntVar(&o.floodConc, "flood-conc", 200, "abuse: lecturas a la vez")
	flag.Parse()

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
	}
	fmt.Fprintf(os.Stderr, "-mode: %q no existe (capacity o abuse)\n", o.mode)
	return 2
}
