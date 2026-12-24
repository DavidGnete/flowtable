#!/bin/sh
# Crea los roles y las bases del proyecto. Corre una sola vez:
#   - en Docker, la primera vez que arranca el volumen (docker-entrypoint-initdb.d);
#   - en CI, de forma explícita contra el servicio de PostgreSQL.
#
#   migrator  dueño de las bases y de las tablas; solo lo usan las migraciones.
#   app_api   el rol de la API: no es superusuario, no salta RLS, no es dueño de nada.
#
# Las contraseñas llegan por variables de entorno; nunca se escriben aquí.
set -eu

: "${POSTGRES_USER:?falta POSTGRES_USER}"
: "${MIGRATOR_PASSWORD:?falta MIGRATOR_PASSWORD}"
: "${APP_API_PASSWORD:?falta APP_API_PASSWORD}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
  -v migrator_pw="$MIGRATOR_PASSWORD" -v app_pw="$APP_API_PASSWORD" <<'SQL'
CREATE ROLE migrator LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
  PASSWORD :'migrator_pw';
CREATE ROLE app_api  LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT
  PASSWORD :'app_pw';

CREATE DATABASE pedidos      OWNER migrator;
CREATE DATABASE pedidos_test OWNER migrator;
SQL

for db in pedidos pedidos_test; do
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$db" <<SQL
REVOKE ALL ON DATABASE $db FROM PUBLIC;
GRANT CONNECT ON DATABASE $db TO migrator, app_api;
-- El esquema public pertenece al dueño de la base (migrator). Nadie más crea objetos.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
SQL
done
