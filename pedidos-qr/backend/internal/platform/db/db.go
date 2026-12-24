// Package db abre el pool de PostgreSQL y aplica el aislamiento entre locales.
package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoTenant indica que se intentó consultar datos de negocio sin un local.
var ErrNoTenant = errors.New("db: store id is required")

// Beginner es lo que necesita WithTenant: *pgxpool.Pool y pgx.Conn lo cumplen.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// WithTenant ejecuta fn en una transacción limitada al local storeID.
//
// Fija app.store_id con set_config(..., true): el valor vive solo dentro de
// esta transacción, así que no pasa a la siguiente petición que use la misma
// conexión del pool. Las políticas RLS filtran cada fila con ese valor.
// Si fn devuelve error, la transacción se revierte.
func WithTenant(ctx context.Context, db Beginner, storeID uuid.UUID, fn func(pgx.Tx) error) error {
	if storeID == uuid.Nil {
		return ErrNoTenant
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := SetTenant(ctx, tx, storeID); err != nil {
			return err
		}
		return fn(tx)
	})
}

// SetTenant fija el local en una transacción ya abierta. Úsala solo cuando
// la misma transacción debe tocar primero tablas sin RLS (p. ej. crear el
// local y luego su catálogo); en todo lo demás, usa WithTenant.
func SetTenant(ctx context.Context, tx pgx.Tx, storeID uuid.UUID) error {
	if storeID == uuid.Nil {
		return ErrNoTenant
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.store_id', $1, true)", storeID.String()); err != nil {
		return fmt.Errorf("set tenant: %w", err)
	}
	return nil
}

// NewPool abre el pool de la API.
func NewPool(ctx context.Context, url string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// No se envuelve err: podría incluir la URL con la contraseña.
		return nil, errors.New("db: invalid DATABASE_URL")
	}
	cfg.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return pool, nil
}

// CheckAppRole falla si el rol conectado puede saltarse RLS: superusuario,
// BYPASSRLS, o dueño (directo o heredado) de alguna tabla de public.
// La API lo llama al arrancar para no correr nunca con el rol equivocado.
func CheckAppRole(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
},
) error {
	const sql = `
SELECT r.rolname, r.rolsuper, r.rolbypassrls,
       EXISTS (
         SELECT 1 FROM pg_class c
         JOIN pg_namespace n ON n.oid = c.relnamespace
         WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
           AND pg_has_role(r.oid, c.relowner, 'USAGE')
       ) AS owns_tables
FROM pg_roles r
WHERE r.rolname = current_user`

	var (
		name                         string
		super, bypass, ownsAnyTables bool
	)
	if err := q.QueryRow(ctx, sql).Scan(&name, &super, &bypass, &ownsAnyTables); err != nil {
		return fmt.Errorf("db: check role: %w", err)
	}
	switch {
	case super:
		return fmt.Errorf("db: role %q is superuser; the API must not bypass RLS", name)
	case bypass:
		return fmt.Errorf("db: role %q has BYPASSRLS; the API must not bypass RLS", name)
	case ownsAnyTables:
		return fmt.Errorf("db: role %q owns tables; table owners bypass RLS", name)
	}
	return nil
}
