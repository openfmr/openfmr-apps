#!/bin/sh
# Starts everything for development, at http://127.0.0.1:8091. Ctrl+C stops the app.
# With --login people log in at a Keycloak with made-up names, instead of "Start practising".
set -eu
cd "$(dirname "$0")/.."
login=
[ "${1-}" != --login ] || login=8088
if [ -n "$login" ]; then
  docker compose -f compose.yaml -f compose.login.yaml up -d --wait & engine=$!
else
  docker compose up -d --wait & engine=$!
fi
pnpm install
pnpm build
wait $engine
until curl -sf http://127.0.0.1:8090/readyz >/dev/null; do sleep 0.5; done
if [ -n "$login" ]; then
  scripts/login.sh 8090 $login
  export CLINIC_LOGIN_ISSUER="http://127.0.0.1:$login/realms/clinic" CLINIC_LOGIN_SECRET=for-trying-out-only
  echo "Log in as reception, nurse, doctor or administrator. The password is the name and -practice, such as nurse-practice."
fi
# The login screen shows the clinic's own look right after a start too.
mkdir -p bin
export CLINIC_LOOK_CACHE="${CLINIC_LOOK_CACHE-bin/look-${COMPOSE_PROJECT_NAME:-openfmr-apps}}"
exec go run ./clinic
