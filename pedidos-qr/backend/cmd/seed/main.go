// Command seed crea los locales de la demo y muestra sus QR.
//
//	make seed                          crea los tres locales (si no existen) y,
//	                                   con APP_ENV=development, los datos de
//	                                   ejemplo de la plataforma (ciudades,
//	                                   lugares y eventos)
//	make seed ARGS="platform"          solo los datos de la plataforma
//	make seed ARGS="close pizzeria"    cierra un local (estado "local cerrado")
//	make seed ARGS="open pizzeria"     lo vuelve a abrir
//	make seed ARGS="empty"             crea un local sin productos
//	go run ./cmd/seed baseurl          imprime PUBLIC_BASE_URL=... (lo usa make dev)
//
// Los locales del menú se crean con DATABASE_URL (rol app_api), igual que la
// API. Los datos de la plataforma usan MIGRATIONS_DATABASE_URL, porque app_api
// no puede escribir ciudades ni eventos (ver platform.go).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"

	"github.com/skip2/go-qrcode"

	"pedidos-qr/backend/internal/demo"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/tenant"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("seed failed", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// make dev guarda esta línea en .env.dev para que la API arme las URLs
	// de los QR con la misma base que imprime el seed. No toca la base.
	if len(args) > 0 && args[0] == "baseurl" {
		fmt.Printf("PUBLIC_BASE_URL=%s\n", baseURL())
		return nil
	}

	ctx := context.Background()
	if len(args) > 0 && args[0] == "platform" {
		sum, err := seedPlatform(ctx)
		if err != nil {
			return err
		}
		printPlatform(baseURL(), sum)
		return nil
	}

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("falta DATABASE_URL")
	}
	pool, err := db.NewPool(ctx, url, 2)
	if err != nil {
		return err
	}
	defer pool.Close()

	base := baseURL()
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "":
		stores, err := demo.Seed(ctx, pool)
		if err != nil {
			return err
		}
		for _, s := range stores {
			printStore(base, s)
		}
		fmt.Printf("QR inválido (para ver ese estado):\n  %s/m/%s\n\n", base, tenant.NewToken())
		printHints(base)

		sum, err := seedPlatform(ctx)
		switch {
		case errors.Is(err, errPlatformEnv):
			// Fuera de desarrollo solo se crean los locales del menú, como antes.
			fmt.Printf("\nDatos de la plataforma: no se cargaron (%v).\n", err)
		case err != nil:
			return fmt.Errorf("datos de la plataforma: %w", err)
		default:
			printPlatform(base, sum)
		}
		return nil

	case "empty":
		s, err := demo.SeedEmpty(ctx, pool)
		if err != nil {
			return err
		}
		printStore(base, s)
		return nil

	case "open", "close":
		if len(args) < 2 {
			return fmt.Errorf("uso: seed %s <pizzeria|bar|papeleria>", cmd)
		}
		slug := args[1]
		if !strings.HasPrefix(slug, "demo-") {
			slug = "demo-" + slug
		}
		if err := demo.SetOpen(ctx, pool, slug, cmd == "open"); err != nil {
			return err
		}
		state := map[string]string{"open": "abierto", "close": "cerrado"}[cmd]
		fmt.Printf("%s quedó %s.\n", slug, state)
		return nil

	default:
		return fmt.Errorf("comando desconocido %q (usa: empty, platform, open <local>, close <local>)", cmd)
	}
}

func printStore(base string, s demo.Store) {
	status := "ya existía"
	if s.Created {
		status = "creado"
	}
	fmt.Printf("== %s (%s, %s)\n", s.Name, s.Slug, status)
	for _, p := range s.Points {
		fmt.Printf("  %-8s %s/m/%s\n", p.Label, base, p.Token)
	}
	// El QR del primer punto, para escanearlo con el celular.
	if len(s.Points) > 0 && !strings.Contains(base, "localhost") {
		if q, err := qrcode.New(base+"/m/"+s.Points[0].Token, qrcode.Low); err == nil {
			fmt.Printf("\n  QR de %s:\n%s\n", s.Points[0].Label, indent(q.ToSmallString(false)))
		}
	}
	fmt.Println()
}

func printPlatform(base string, s platformSummary) {
	fmt.Printf("\n== Plataforma (datos de ejemplo)\n")
	fmt.Printf("  %d departamento, %d ciudades, %d lugares y %d eventos\n", s.Departments, s.Cities, s.Places, s.Events)
	for _, c := range seedCities {
		state := "publicada"
		if !c.Published {
			state = "sin publicar, responde 404"
		}
		fmt.Printf("  %-10s %s/%s (%s)\n", c.Name, base, c.Slug, state)
	}
	fmt.Printf("  %d personas de prueba (elígelas arriba en /publicar, /panel o /admin):\n", s.Persons)
	for _, p := range seedPersons {
		note := ""
		switch {
		case p.Admin:
			note = " (administradora)"
		case p.Email == seedOwnerEmail:
			note = " (dueña de los lugares y eventos de ejemplo)"
		}
		fmt.Printf("    %s%s\n", p.Name, note)
	}
	fmt.Println()
}

func printHints(base string) {
	if strings.Contains(base, "localhost") {
		fmt.Println("Para abrir los QR desde tu celular: pon WEB_BIND=0.0.0.0 en .env,")
		fmt.Println("reinicia make dev y vuelve a correr make seed.")
		return
	}
	fmt.Println("Abre las URLs desde un celular conectado al mismo wifi que este equipo.")
	fmt.Println("Si no cargan, permite el puerto 3000 en el firewall de Windows para redes privadas.")
}

// baseURL decide qué URL imprimir: PUBLIC_BASE_URL si está; la IP de la red
// local si el frontend acepta conexiones de otros equipos; si no, localhost.
func baseURL() string {
	if u := strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/"); u != "" {
		return u
	}
	if os.Getenv("WEB_BIND") == "0.0.0.0" {
		if ip := lanIP(); ip != "" {
			return "http://" + ip + ":3000"
		}
	}
	return "http://localhost:3000"
}

// lanIP busca la IPv4 privada de la tarjeta de red real (wifi o cable),
// ignorando las virtuales de Docker, WSL y similares.
func lanIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	virtual := []string{"vethernet", "wsl", "docker", "virtualbox", "vmware", "hyper-v", "loopback", "tailscale", "zerotier"}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		skip := false
		for _, v := range virtual {
			if strings.Contains(name, v) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				if ip4 := ipNet.IP.To4(); ip4 != nil && ip4.IsPrivate() {
					return ip4.String()
				}
			}
		}
	}
	return ""
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return strings.Join(lines, "\n")
}
