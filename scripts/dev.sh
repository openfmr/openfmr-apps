#!/bin/sh
# Starts everything for development, at http://127.0.0.1:8091. Ctrl+C stops the app.
set -eu
cd "$(dirname "$0")/.."
docker compose up -d --wait & engine=$!
pnpm install
pnpm build
wait $engine
until curl -sf http://127.0.0.1:8090/readyz >/dev/null; do sleep 0.5; done
# The login screen shows the clinic's own look right after a start too.
mkdir -p bin
export CLINIC_LOOK_CACHE="${CLINIC_LOOK_CACHE-bin/look-${COMPOSE_PROJECT_NAME:-openfmr-apps}}"
exec go run ./clinic
