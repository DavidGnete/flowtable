#!/bin/bash
# Prepara RDS: equivalente de db/init/00-roles.sh para producción.
# Corre EN LA EC2 vía SSM (docs/OPERACION.md, primer despliegue). Idempotente:
# se puede repetir, y rotate-secret.sh lo usa para sincronizar contraseñas.
#
#   1. Genera los secretos que aún no tienen valor (migrator, app_api, llave
#      maestra de pagos). Nunca los imprime.
#   2. Con el usuario maestro de RDS crea (o actualiza) los roles:
#        migrator  dueño de la base y de las tablas; solo migraciones.
#        app_api   la API: sin superusuario, sin BYPASSRLS, sin tablas, NOINHERIT.
#   3. Crea la base "pedidos" con dueño migrator y cierra el acceso de PUBLIC.
#
# Uso: bootstrap-db.sh
set -euo pipefail
source "$(dirname "$0")/common.sh"

load_config

ensure_secret() {
  local arn="$1" generator="$2" current
  current="$(secret_value "$arn")" # se detiene si no puede leer
  if [ -z "$current" ]; then
    log "generando valor inicial de ${arn##*:}…"
    put_secret "$arn" "$($generator)"
  fi
}

payments_key() { openssl rand -base64 32; }

ensure_secret "$MIGRATOR_SECRET_ARN" random_password
ensure_secret "$APP_API_SECRET_ARN" random_password
ensure_secret "$PAYMENTS_KEY_SECRET_ARN" payments_key

MIGRATOR_PASSWORD="$(secret_value "$MIGRATOR_SECRET_ARN")"
APP_API_PASSWORD="$(secret_value "$APP_API_SECRET_ARN")"
export MIGRATOR_PASSWORD APP_API_PASSWORD
[ -n "$MIGRATOR_PASSWORD" ] && [ -n "$APP_API_PASSWORD" ] || die "no se pudieron leer los secretos"

log "creando o actualizando roles y base en $DB_HOST…"
# Las contraseñas entran al contenedor como variables de entorno y psql las
# lee con \getenv: nunca aparecen en argumentos, en la salida ni en el log.
PSQL_ENV="MIGRATOR_PASSWORD APP_API_PASSWORD" psql_master <<'SQL'
\getenv migrator_pw MIGRATOR_PASSWORD
\getenv app_pw APP_API_PASSWORD

SELECT NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'migrator') AS create_migrator \gset
\if :create_migrator
  CREATE ROLE migrator LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    PASSWORD :'migrator_pw';
\else
  -- Un maestro sin superusuario no puede repetir NOSUPERUSER etc.; ya quedaron al crear.
  ALTER ROLE migrator LOGIN
    PASSWORD :'migrator_pw';
\endif

SELECT NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_api') AS create_app \gset
\if :create_app
  CREATE ROLE app_api LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT
    PASSWORD :'app_pw';
\else
  ALTER ROLE app_api LOGIN NOINHERIT
    PASSWORD :'app_pw';
\endif

-- En RDS el maestro no es superusuario: para crear una base con dueño
-- migrator (y ajustar sus permisos) necesita poder hacer SET ROLE migrator.
GRANT migrator TO CURRENT_USER WITH INHERIT FALSE, SET TRUE;

SELECT NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'pedidos') AS create_db \gset
\if :create_db
  CREATE DATABASE pedidos OWNER migrator;
\endif

-- El maestro también necesita CONNECT para repetir este script y para soporte.
SELECT current_user AS master_user \gset
SET ROLE migrator;
REVOKE ALL ON DATABASE pedidos FROM PUBLIC;
GRANT CONNECT ON DATABASE pedidos TO migrator, app_api, :"master_user";
RESET ROLE;

\connect pedidos
SET ROLE migrator;
-- El esquema public pertenece al dueño de la base (migrator). Nadie más crea objetos.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
RESET ROLE;
SQL

log "listo: roles migrator y app_api, base pedidos (las migraciones corren al desplegar)"
