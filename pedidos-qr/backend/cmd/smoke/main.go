// Command smoke recorre el flujo completo de la fase 2 contra la API en
// marcha, solo por HTTP, como lo haría un usuario real: crea su propio local,
// tema, catálogo con foto, puntos QR, pide, sigue el pedido por SSE y lo
// lleva hasta entregado. Al final imprime qué funcionó y qué no, agrupado por
// el agente responsable (ver .claude/skills/flujo-completo/agents.md).
//
//	go run ./cmd/smoke                              contra la API (:8080)
//	go run ./cmd/smoke -base http://localhost:3000  pasando por el proxy de Next
//
// Sale con código 1 si algún paso falla u omite. No toca la base ni borra
// nada: cada ejecución crea locales nuevos "Smoke <hora>".
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"time"
)

// Agentes responsables (agents.md).
const (
	ownerCoord    = "coordinador"
	ownerOwner    = "owner-backend"
	ownerOrders   = "orders-backend"
	ownerRealtime = "realtime"
)

type outcome int

const (
	outOK outcome = iota
	outFail
	outSkip
	outInfo
)

type result struct {
	id, name, owner string
	out             outcome
	detail          string
	took            time.Duration
}

type runner struct {
	results []result
}

// errSkip marca un paso que no se pudo correr porque falta algo de un paso anterior.
type errSkip struct{ why string }

func (e errSkip) Error() string { return e.why }

func skip(format string, a ...any) error { return errSkip{fmt.Sprintf(format, a...)} }

// step corre fn y registra el resultado. fn devuelve un detalle para mostrar
// (código HTTP, medidas) y nil si todo cumple el contrato.
func (r *runner) step(id, name, owner string, fn func() (string, error)) bool {
	start := time.Now()
	detail, err := fn()
	res := result{id: id, name: name, owner: owner, detail: detail, took: time.Since(start)}
	var sk errSkip
	switch {
	case err == nil:
		res.out = outOK
	case errors.As(err, &sk):
		res.out = outSkip
		res.detail = sk.why
	default:
		res.out = outFail
		if detail != "" {
			res.detail = err.Error() + " | " + detail
		} else {
			res.detail = err.Error()
		}
	}
	r.results = append(r.results, res)
	r.print(res)
	return res.out == outOK
}

// info registra algo que no se verifica (p. ej. el vencimiento de 20 min).
func (r *runner) info(id, name, owner, detail string) {
	res := result{id: id, name: name, owner: owner, out: outInfo, detail: detail}
	r.results = append(r.results, res)
	r.print(res)
}

func (r *runner) print(res result) {
	mark := map[outcome]string{outOK: "✓", outFail: "✗", outSkip: "–", outInfo: "i"}[res.out]
	line := fmt.Sprintf("%s %-5s %s", mark, res.id, res.name)
	if res.detail != "" {
		line += "  →  " + res.detail
	}
	if res.out == outFail || res.out == outSkip {
		line += "  [" + res.owner + "]"
	}
	fmt.Println(line)
}

func (r *runner) summary() int {
	var ok, fail, sk, inf int
	byOwner := map[string][]result{}
	for _, res := range r.results {
		switch res.out {
		case outOK:
			ok++
		case outFail:
			fail++
			byOwner[res.owner] = append(byOwner[res.owner], res)
		case outSkip:
			sk++
			byOwner[res.owner] = append(byOwner[res.owner], res)
		case outInfo:
			inf++
		}
	}
	fmt.Println()
	fmt.Println(strings.Repeat("─", 60))
	fmt.Printf("Resumen: %d ok · %d fallidos · %d omitidos · %d sin verificar\n", ok, fail, sk, inf)
	if len(byOwner) > 0 {
		owners := make([]string, 0, len(byOwner))
		for o := range byOwner {
			owners = append(owners, o)
		}
		sort.Strings(owners)
		for _, o := range owners {
			fmt.Printf("\n%s (%d):\n", o, len(byOwner[o]))
			for _, res := range byOwner[o] {
				kind := "falla"
				if res.out == outSkip {
					kind = "omitido"
				}
				fmt.Printf("  - %s %s (%s): %s\n", res.id, res.name, kind, res.detail)
			}
		}
	}
	if fail+sk > 0 {
		return 1
	}
	return 0
}

func main() {
	base := flag.String("base", "http://localhost:8080", "URL base (API :8080 o proxy de Next :3000)")
	wait := flag.Duration("wait", 60*time.Second, "cuánto esperar a que la API responda /api/health")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Printf("Smoke del flujo completo contra %s (%s)\n\n", *base, time.Now().Format(time.RFC3339))
	r := &runner{}
	f := &flow{c: newClient(*base), r: r, ctx: ctx, wait: *wait}
	f.run()
	os.Exit(r.summary())
}
