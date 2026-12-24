#!/bin/bash
# Rota la contraseña de un rol de la base. Corre EN LA EC2 vía SSM.
#
#   rotate-secret.sh app_api
#   rotate-secret.sh migrator
#
# Pasos: genera una contraseña nueva -> la guarda en Secrets Manager ->
# bootstrap-db.sh la aplica en RDS (ALTER ROLE) -> redespliega la versión
# actual para que la API use la nueva. Corte de unos segundos.
#
# La llave maestra de pagos NO se rota con este script: cambiarla exige
# volver a cifrar los secretos de pasarela guardados (tarea de código, ola 2).
# La contraseña maestra de RDS la rota RDS (consola o CLI, ver OPERACION.md).
set -euo pipefail
source "$(dirname "$0")/common.sh"

ROLE="${1:?uso: rotate-secret.sh app_api|migrator}"
load_config

case "$ROLE" in
  app_api) ARN="$APP_API_SECRET_ARN" ;;
  migrator) ARN="$MIGRATOR_SECRET_ARN" ;;
  *) die "rol desconocido: $ROLE" ;;
esac

[ -L "$PEDIDOS_HOME/current" ] || die "no hay una versión desplegada"
CURRENT_DIR="$(readlink -f "$PEDIDOS_HOME/current")"
TAG="$(basename "$CURRENT_DIR")"

log "rotando la contraseña de $ROLE…"
put_secret "$ARN" "$(random_password)"
"$(dirname "$0")/bootstrap-db.sh"
"$CURRENT_DIR/scripts/remote-deploy.sh" "$TAG" --skip-migrations
log "listo: $ROLE con contraseña nueva; la versión $TAG sigue en línea"
