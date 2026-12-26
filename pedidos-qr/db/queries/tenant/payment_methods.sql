-- Medios de pago por transferencia del local (pay-owner-backend, contracts.md §6.1).
-- store_payment_methods tiene RLS: todas corren dentro de WithTenant.
-- stores no tiene RLS: esas consultas filtran por el id de auth.FromContext.

-- name: LockStorePaymentOptions :one
-- Bloquea la fila del local: serializa los cambios de medios de pago y de
-- las opciones de pago del local (PATCH /store y PUT /payment-methods).
SELECT accepts_counter, accepts_transfer
FROM stores
WHERE id = @id
FOR UPDATE;

-- name: ListPaymentMethods :many
SELECT id, provider, account_type, account_number, holder_name, qr_image_key,
       note, position, is_active, updated_at
FROM store_payment_methods
ORDER BY position, created_at, id;

-- name: CountActivePaymentMethods :one
SELECT count(*) FROM store_payment_methods WHERE is_active;

-- name: InsertPaymentMethod :one
INSERT INTO store_payment_methods (
  store_id, provider, account_type, account_number, holder_name,
  qr_image_key, note, position, is_active
) VALUES (
  current_setting('app.store_id')::uuid, @provider, @account_type, @account_number,
  @holder_name, sqlc.narg(qr_image_key), @note, @position, @is_active
)
RETURNING id;

-- name: UpdatePaymentMethodIfChanged :execrows
-- Solo toca la fila (y su updated_at) si cambió algún valor.
UPDATE store_payment_methods SET
  provider       = @provider,
  account_type   = @account_type,
  account_number = @account_number,
  holder_name    = @holder_name,
  qr_image_key   = sqlc.narg(qr_image_key),
  note           = @note,
  position       = @position,
  is_active      = @is_active,
  updated_at     = now()
WHERE id = @id
  AND (provider, account_type, account_number, holder_name, qr_image_key,
       note, position, is_active)
      IS DISTINCT FROM
      (@provider::text, @account_type::text, @account_number::text, @holder_name::text,
       sqlc.narg(qr_image_key)::text, @note::text, @position::integer, @is_active::boolean);

-- name: DeletePaymentMethodsExcept :execrows
DELETE FROM store_payment_methods WHERE NOT (id = ANY(@keep::uuid[]));

-- name: TouchPaymentMethods :exec
-- Un borrado también es un cambio de la lista: se marca en las que quedan
-- (no hay otra columna donde guardar la fecha del borrado).
UPDATE store_payment_methods SET updated_at = now();

-- name: DisableStoreTransfer :exec
UPDATE stores SET accepts_transfer = false WHERE id = @id;
