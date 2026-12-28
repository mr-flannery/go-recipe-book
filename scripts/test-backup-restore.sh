#!/usr/bin/env bash
# Restores a backup into a throwaway Postgres container and starts the app against it.
# Runs in GitHub Actions, where logs are public, so it must not print any data. Postgres
# errors can contain data and are only written to the file in ERROR_LOG, if set.
set -euo pipefail

backup=${1:?usage: test-backup-restore.sh <backup.sql.gz> <postgres major version>}
version=${2:?usage: test-backup-restore.sh <backup.sql.gz> <postgres major version>}
error_log=${ERROR_LOG:-/dev/null}
name=restore-test-$$

cleanup() {
  docker rm -fv "$name-app" "$name-db" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null 2>&1 || true
  docker rmi "$name" >/dev/null 2>&1 || true
}
trap cleanup EXIT

fail() {
  echo "FAILED: $1" >&2
  exit 1
}

wait_for() {
  for _ in $(seq 60); do
    if "$@" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  return 1
}

echo "Building the app..."
docker build -q -t "$name" "$(dirname "$0")/.." >/dev/null

echo "Restoring into Postgres $version..."
docker network create "$name" >/dev/null
docker run -d --name "$name-db" --network "$name" -e POSTGRES_PASSWORD=test "postgres:$version-alpine" >/dev/null
# During initialisation Postgres only listens on the socket, so check TCP.
wait_for docker exec "$name-db" pg_isready -h 127.0.0.1 -U postgres || fail "Postgres did not start"
gunzip -c "$backup" |
  docker exec -i "$name-db" psql -U postgres -q --single-transaction -v ON_ERROR_STOP=1 >/dev/null 2>"$error_log" ||
  fail "the backup could not be restored"
[ "$(docker exec "$name-db" psql -U postgres -Atc 'SELECT EXISTS (SELECT FROM recipes)')" = t ] ||
  fail "the backup contains no recipes"

# Development mode logs emails instead of sending them. Without OPENROUTER_API_KEY no
# extraction jobs run.
echo "Starting the app..."
docker run -d --name "$name-app" --network "$name" \
  -e DB_HOST="$name-db" -e DB_PORT=5432 -e DB_USER=postgres -e DB_PASSWORD=test -e DB_NAME=postgres -e DB_SSLMODE=disable \
  -e DB_ADMIN_USERNAME=RestoreTest -e DB_ADMIN_EMAIL=restore-test@example.com -e DB_ADMIN_PASSWORD='RestoreT3st!pass' \
  -e ENVIRONMENT_MODE=development "$name" >/dev/null
app_is_ready() { docker exec "$name-app" wget -qO- http://127.0.0.1:8080/api/health | grep -q '"ready":true'; }
wait_for app_is_ready || fail "the app or its migrations did not start"
docker exec "$name-app" wget -qO /dev/null http://127.0.0.1:8080/recipes || fail "the recipe list does not load"

echo "OK: the backup works with Postgres $version"
