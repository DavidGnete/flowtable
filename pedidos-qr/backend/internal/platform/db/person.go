package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrNoPerson indica que se intentó una operación de persona sin identidad.
var ErrNoPerson = errors.New("db: person id is required")

// WithPerson ejecuta fn en una transacción con la persona userID: fija
// app.user_id y, si isAdmin, app.is_admin = 'on'. Las políticas RLS de las
// tablas que pertenecen a una persona (events, event_photos) leen esos
// valores. Igual que WithTenant, viven solo dentro de esta transacción.
//
// Para datos de un lugar (stores y sus tablas con store_id) se sigue usando
// WithTenant después de comprobar que la persona es miembro del lugar.
func WithPerson(ctx context.Context, db Beginner, userID uuid.UUID, isAdmin bool, fn func(pgx.Tx) error) error {
	if userID == uuid.Nil {
		return ErrNoPerson
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := SetPerson(ctx, tx, userID, isAdmin); err != nil {
			return err
		}
		return fn(tx)
	})
}

// SetPerson fija la persona en una transacción ya abierta.
func SetPerson(ctx context.Context, tx pgx.Tx, userID uuid.UUID, isAdmin bool) error {
	if userID == uuid.Nil {
		return ErrNoPerson
	}
	admin := ""
	if isAdmin {
		admin = "on"
	}
	if _, err := tx.Exec(ctx,
		"SELECT set_config('app.user_id', $1, true), set_config('app.is_admin', $2, true)",
		userID.String(), admin); err != nil {
		return fmt.Errorf("set person: %w", err)
	}
	return nil
}
