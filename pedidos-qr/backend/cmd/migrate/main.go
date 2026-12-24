// Command migrate aplica las migraciones de db/migrations con goose,
// conectado como el rol migrator (dueño de las tablas).
//
//	go run ./cmd/migrate up
//	go run ./cmd/migrate -url-env TEST_MIGRATIONS_DATABASE_URL up
//	go run ./cmd/migrate status | down | version
//
// La URL se lee de una variable de entorno, nunca de un argumento, para que
// la contraseña no quede en el historial ni en la salida de make.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib" // driver database/sql que necesita goose
	"github.com/pressly/goose/v3"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migrate failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	dir := flag.String("dir", envOr("MIGRATIONS_DIR", "../db/migrations"), "carpeta de migraciones")
	urlEnv := flag.String("url-env", "MIGRATIONS_DATABASE_URL", "variable de entorno con la URL de la base")
	flag.Parse()

	command := flag.Arg(0)
	switch command {
	case "up", "down", "status", "version":
	default:
		return errors.New("uso: migrate [-dir carpeta] [-url-env VARIABLE] up|down|status|version")
	}

	url := os.Getenv(*urlEnv)
	if url == "" {
		return fmt.Errorf("falta %s", *urlEnv)
	}

	conn, err := sql.Open("pgx", url)
	if err != nil {
		return errors.New("URL de la base inválida")
	}
	defer func() { _ = conn.Close() }()

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.RunContext(context.Background(), command, conn, *dir)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
