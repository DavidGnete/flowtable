#!/bin/bash
# Despliega una versión EN LA EC2. Lo invoca deploy.yml por SSM Run Command
# después de descargar releases/<tag>/deploy.tar.gz en /opt/pedidos/releases/<tag>.
#
#   remote-deploy.sh <tag>                     migra y despliega
#   remote-deploy.sh <tag> --skip-migrations   volver atrás: solo cambia contenedores
#
# Si la versión nueva no queda sana, vuelve sola a la anterior (sin migraciones)
# y termina con error para que GitHub Actions lo marque fallido.
set -euo pipefail
source "$(dirname "$0")/common.sh"

TAG="${1:?uso: remote-deploy.sh <tag> [--skip-migrations]}"
SKIP_MIGRATIONS="${2:-}"
[[ "$TAG" =~ ^[0-9a-f]{7,40}$ ]] || die "etiqueta inválida: $TAG"

RELEASE_DIR="$(cd "$(dirname "$0")/.." && pwd)"
COMPOSE_FILE="$RELEASE_DIR/compose.prod.yaml"
[ -f "$COMPOSE_FILE" ] || die "falta $COMPOSE_FILE"

# Defensa extra (hallazgo A2): el panel sin login nunca llega a producción.
if grep -q 'PANEL_DEV_MODE' "$COMPOSE_FILE"; then
  die "compose.prod.yaml contiene PANEL_DEV_MODE: despliegue cancelado"
fi

load_config

# ---- Secretos -> archivos 600 que solo lee Docker (nunca a la salida) ----
APP_PW="$(secret_value "$APP_API_SECRET_ARN")"
MIG_PW="$(secret_value "$MIGRATOR_SECRET_ARN")"
PAY_KEY="$(secret_value "$PAYMENTS_KEY_SECRET_ARN")"
[ -n "$APP_PW" ] && [ -n "$MIG_PW" ] || die "faltan contraseñas: corre primero bootstrap-db.sh"

umask 077
{
  echo "DATABASE_URL=$(db_url app_api "$APP_PW")"
  # Contrato ola 2 (pagos): la API la leerá cuando cifre secretos de pasarela.
  [ -n "$PAY_KEY" ] && echo "PAYMENTS_MASTER_KEY=$PAY_KEY"
} > "$PEDIDOS_HOME/runtime.env.new"
echo "MIGRATIONS_DATABASE_URL=$(db_url migrator "$MIG_PW")" > "$PEDIDOS_HOME/migrate.env.new"
mv "$PEDIDOS_HOME/runtime.env.new" "$PEDIDOS_HOME/runtime.env"
mv "$PEDIDOS_HOME/migrate.env.new" "$PEDIDOS_HOME/migrate.env"
unset APP_PW MIG_PW PAY_KEY
umask 022

export IMAGE_TAG="$TAG" API_IMAGE WEB_IMAGE DOMAIN ACME_EMAIL AWS_REGION LOG_GROUP
compose() { docker compose -p pedidos -f "$COMPOSE_FILE" --project-directory "$RELEASE_DIR" "$@"; }

log "descargando imágenes $TAG…"
aws ecr get-login-password --region "$AWS_REGION" | docker login --username AWS --password-stdin "$ECR_REGISTRY" > /dev/null
compose pull --quiet
docker logout "$ECR_REGISTRY" > /dev/null

if [ "$SKIP_MIGRATIONS" != "--skip-migrations" ]; then
  # Las migraciones deben ser compatibles con la versión anterior
  # (expandir/contraer): si algo falla después, volver atrás no las deshace.
  log "migraciones (rol migrator)…"
  compose --profile tools run --rm migrate
fi

PREVIOUS=""
if [ -L "$PEDIDOS_HOME/current" ]; then
  PREVIOUS="$(basename "$(readlink -f "$PEDIDOS_HOME/current")")"
fi

log "levantando $TAG (anterior: ${PREVIOUS:-ninguna})…"
compose up -d --remove-orphans

healthy() {
  compose exec -T caddy wget -qO- -T 3 http://api:8080/api/health > /dev/null 2>&1 &&
    compose exec -T caddy wget -qO- -T 5 http://web:3000/ > /dev/null 2>&1
}

for _ in $(seq 1 30); do
  if healthy; then
    ln -sfn "$RELEASE_DIR" "$PEDIDOS_HOME/current"
    log "OK: $TAG en línea"
    # Deja solo las 10 versiones más recientes de deploy/ en disco.
    ls -1dt "$PEDIDOS_HOME"/releases/*/ 2>/dev/null | tail -n +11 | xargs -r rm -rf
    exit 0
  fi
  sleep 3
done

log "la versión $TAG no respondió sana"
compose logs --tail 50 api web || true
if [ -n "$PREVIOUS" ] && [ "$PREVIOUS" != "$TAG" ] && [ -x "$PEDIDOS_HOME/releases/$PREVIOUS/scripts/remote-deploy.sh" ]; then
  log "volviendo a $PREVIOUS…"
  "$PEDIDOS_HOME/releases/$PREVIOUS/scripts/remote-deploy.sh" "$PREVIOUS" --skip-migrations || true
fi
die "despliegue de $TAG fallido"
