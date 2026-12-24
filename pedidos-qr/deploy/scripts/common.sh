#!/bin/bash
# Funciones compartidas por los scripts que corren EN LA EC2 (vía SSM).
# Nunca imprimen secretos: los valores van a archivos con permisos 600 o a
# variables de entorno de un proceso, nunca a argumentos ni a la salida.
set -euo pipefail

PEDIDOS_HOME=/opt/pedidos
CA_BUNDLE=/etc/pedidos/rds-ca.pem

log() { echo "[$(date -u +%H:%M:%S)] $*"; }
die() { echo "ERROR: $*" >&2; exit 1; }

# Carga la configuración no secreta de Parameter Store (KEY=valor por línea).
load_config() {
  local param region
  param="$(cat /etc/pedidos/config-param)"
  region="$(cat /etc/pedidos/region)"
  local cfg
  cfg="$(aws ssm get-parameter --region "$region" --name "$param" --query Parameter.Value --output text)"
  while IFS='=' read -r key value; do
    [[ "$key" =~ ^[A-Z0-9_]+$ ]] || continue
    export "$key=$value"
  done <<< "$cfg"
  [ -n "${DB_HOST:-}" ] || die "configuración incompleta en $param"
}

# secret_value ARN -> valor actual (stdout). Vacío si el secreto aún no tiene valor.
# Cualquier otro error (red, permisos) detiene el script: así nunca se
# confunde "no se pudo leer" con "no existe" y se pisa un secreto bueno.
secret_value() {
  local out err
  err="$(mktemp)"
  if out="$(aws secretsmanager get-secret-value --region "$AWS_REGION" --secret-id "$1" \
    --query SecretString --output text 2> "$err")"; then
    rm -f "$err"
    printf '%s' "$out"
    return 0
  fi
  if grep -q 'ResourceNotFoundException' "$err"; then
    rm -f "$err"
    return 0 # el secreto existe pero aún no tiene valor
  fi
  cat "$err" >&2
  rm -f "$err"
  die "no se pudo leer un secreto de Secrets Manager"
}

# Contraseña aleatoria solo con letras y números (segura dentro de una URL).
random_password() {
  openssl rand -base64 48 | tr -dc 'A-Za-z0-9' | head -c 40
}

put_secret() {
  # El valor viaja por un archivo temporal 600, no por la línea de comandos.
  local arn="$1" value="$2" tmp
  tmp="$(mktemp)"
  chmod 600 "$tmp"
  printf '%s' "$value" > "$tmp"
  aws secretsmanager put-secret-value --region "$AWS_REGION" --secret-id "$arn" \
    --secret-string "file://$tmp" > /dev/null
  rm -f "$tmp"
}

# URL de conexión con TLS verificado contra el bundle de CA de RDS (hallazgo P9).
db_url() {
  local user="$1" password="$2"
  echo "postgres://${user}:${password}@${DB_HOST}:${DB_PORT}/${DB_NAME}?sslmode=verify-full&sslrootcert=/etc/pedidos/rds-ca.pem"
}

# Corre psql como el usuario maestro de RDS. SQL por stdin; contraseñas por
# variables de entorno del contenedor (no aparecen en `ps`). PSQL_ENV: nombres
# de variables extra que se pasan al contenedor.
psql_master() {
  local master user pass
  master="$(secret_value "$DB_MASTER_SECRET_ARN")"
  [ -n "$master" ] || die "no se pudo leer el secreto maestro de RDS"
  user="$(jq -r .username <<< "$master")"
  pass="$(jq -r .password <<< "$master")"
  local env_args=(-e PGPASSWORD) name
  for name in ${PSQL_ENV:-}; do env_args+=(-e "$name"); done
  PGPASSWORD="$pass" docker run --rm -i --network host \
    "${env_args[@]}" \
    -v "$CA_BUNDLE:/ca.pem:ro" \
    postgres:18-alpine \
    psql "host=$DB_HOST port=$DB_PORT user=$user dbname=${PSQL_DB:-postgres} sslmode=verify-full sslrootcert=/ca.pem" \
    -v ON_ERROR_STOP=1 -q "$@"
}
