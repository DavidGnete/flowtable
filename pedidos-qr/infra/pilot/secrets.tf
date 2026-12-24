# Secretos de la app. Terraform crea solo el contenedor del secreto, SIN valor:
# así ninguna contraseña queda en el estado de Terraform ni en el repositorio.
# deploy/scripts/bootstrap-db.sh, que corre en la EC2 por SSM, genera los
# valores la primera vez (y rotate-secret.sh los cambia).
#
# Cifrado con la llave administrada de AWS (aws/secretsmanager), sin costo.

locals {
  app_secrets = {
    migrator_password = "Contraseña del rol migrator (dueño de las tablas; solo migraciones)."
    app_api_password  = "Contraseña del rol app_api (la API; sin BYPASSRLS ni tablas propias)."
    # Contrato para la ola 2 (pagos): la API la leerá de PAYMENTS_MASTER_KEY,
    # 32 bytes en base64, para cifrar con AES-256-GCM las llaves de Wompi de cada local.
    payments_master_key = "Llave maestra AES-256-GCM (base64, 32 bytes) de los secretos de pasarela."
  }
}

resource "aws_secretsmanager_secret" "app" {
  for_each = local.app_secrets

  name        = "${var.project}/${var.environment}/${each.key}"
  description = each.value

  # Si se borra por error, hay 30 días para recuperarlo.
  recovery_window_in_days = 30
}
