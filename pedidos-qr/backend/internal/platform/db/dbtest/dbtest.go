// Package dbtest abre conexiones a la base de pruebas (pedidos_test).
//
// Si faltan las variables, la prueba falla: las pruebas de aislamiento son
// obligatorias y no deben saltarse en silencio.
package dbtest

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AppPool se conecta como app_api, el mismo rol que usa la API.
func AppPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return open(t, "TEST_DATABASE_URL", 0)
}

// AppPoolSingleConn es como AppPool pero con una sola conexión, para comprobar
// que nada queda pegado a la conexión entre transacciones.
func AppPoolSingleConn(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return open(t, "TEST_DATABASE_URL", 1)
}

// AdminPool se conecta como migrator (dueño de las tablas, salta RLS).
// Úsalo solo para preparar, limpiar e inspeccionar el esquema.
func AdminPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return open(t, "TEST_MIGRATIONS_DATABASE_URL", 0)
}

func open(t testing.TB, env string, maxConns int32) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(env)
	if url == "" {
		t.Fatalf("falta %s: copia .env.example a .env y corre las pruebas con make test", env)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("%s no es una URL válida de PostgreSQL", env)
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("abrir %s: %v", env, err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Fatalf("conectar con %s: %v (¿está corriendo la base? make dev o make db)", env, err)
	}
	t.Cleanup(pool.Close)
	return pool
}
